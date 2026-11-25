import 'dart:convert';
import 'dart:io';

import 'package:drift/native.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/network/mirror_health_manager.dart';
import 'package:yszhp_app/core/network/openlist_client.dart';
import 'package:yszhp_app/core/network/rate_limiter.dart';
import 'package:yszhp_app/core/storage/app_database.dart';
import 'package:yszhp_app/core/storage/storage_manager.dart';
import 'package:yszhp_app/features/catalog/catalog_repository.dart';
import 'package:yszhp_app/features/catalog/catalog_source.dart';

void main() {
  group('CatalogSource (tree-manifest + OpenList fallback) & SWR', () {
    test('loads gzipped tree-manifest, handles 304 ETag, and falls back to OpenList on 404', () async {
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      var manifestMode = '200';
      var listCalls = 0;

      final manifestData = <Map<String, dynamic>>[
        {'path': '/中文类', 'name': '中文类', 'is_dir': true, 'size': 0},
        {'path': '/中文类/讲义.docx', 'name': '讲义.docx', 'is_dir': false, 'size': 1234, 'modified': '2026-11-25T10:00:00Z'},
        {'path': '/中文类/讲义.pdf', 'name': '讲义.pdf', 'is_dir': false, 'size': 2345, 'modified': '2026-11-25T10:00:00Z'},
      ];
      final gzBytes = gzip.encode(utf8.encode(jsonEncode(manifestData)));

      server.listen((req) {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        if (req.uri.path == '/dl/tree-manifest.json.gz') {
          if (manifestMode == '404') {
            req.response..statusCode = 404..close();
            return;
          }
          if (req.headers.value('if-none-match') == '"v1"') {
            req.response..statusCode = 304..close();
            return;
          }
          req.response
            ..statusCode = 200
            ..headers.set('ETag', '"v1"')
            ..add(gzBytes)
            ..close();
          return;
        }
        if (req.uri.path == '/api/fs/list') {
          listCalls++;
          req.response
            ..statusCode = 200
            ..headers.contentType = ContentType.json
            ..write(
              jsonEncode({
                'code': 200,
                'message': 'success',
                'data': {
                  'content': [
                    {
                      'name': '数学类',
                      'size': 0,
                      'is_dir': true,
                      'modified': '2026-11-25T12:00:00Z',
                    },
                  ],
                  'total': 1,
                },
              }),
            )
            ..close();
          return;
        }
        req.response..statusCode = 404..close();
      });

      final base = 'http://127.0.0.1:${server.port}';
      final db = AppDatabase(NativeDatabase.memory());
      final client = OpenListClient.create(
        baseUrl: base,
        rateLimiter: RequestRateLimiter(minAllowedInterval: Duration.zero, minInterval: Duration.zero),
        tokenProvider: () => null,
        refreshTokenCallback: () async => null,
      );
      final source = CompositeCatalogSource(openListClient: client);
      final repo = CatalogRepository(
        database: db,
        source: source,
        healthManager: MirrorHealthManager(defaultMirror: base, fallbackOrder: <String>[base]),
      );

      // 1) 200 gzipped manifest + 自动关联伴生 PDF
      final mode1 = await repo.syncManifestIfAvailable();
      expect(mode1, CatalogMode.treeManifest);
      final docxNode = await db.getNodeByPath('/中文类/讲义.docx');
      expect(docxNode?.companionPdfPath, '/中文类/讲义.pdf');

      // 2) 304 ETag 跳过重建
      final mode2 = await repo.syncManifestIfAvailable();
      expect(mode2, CatalogMode.treeManifest);
      expect(repo.currentStatus.lastMessage, contains('304'));

      // 3) 404 回退到 OpenList 按需加载
      manifestMode = '404';
      final mode3 = await repo.syncManifestIfAvailable(force: true);
      expect(mode3, CatalogMode.openListOnDemand);

      final rootNodes = await repo.refreshDirectory('/', force: true);
      expect(listCalls, 1);
      expect(rootNodes.any((n) => n.name == '数学类'), isTrue);

      repo.dispose();
      await db.close();
      await server.close(force: true);
    });

    test('RequestRateLimiter enforces spacing between calls', () async {
      var virtualNow = DateTime.utc(2026, 11, 26, 0, 0, 0);
      final delays = <Duration>[];
      final limiter = RequestRateLimiter(
        minInterval: const Duration(seconds: 2),
        minAllowedInterval: const Duration(seconds: 2),
        now: () => virtualNow,
        delay: (d) async {
          delays.add(d);
          virtualNow = virtualNow.add(d);
        },
      );

      await Future.wait(<Future<int>>[
        limiter.schedule(() async => 1),
        limiter.schedule(() async => 2),
        limiter.schedule(() async => 3),
      ]);

      expect(delays, <Duration>[
        const Duration(seconds: 2),
        const Duration(seconds: 2),
      ]);
    });

    test('L3 offline file is preserved and marked remoteHasUpdate when remote fingerprint changes', () async {
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      var version = 1;

      server.listen((req) {
        if (req.uri.path == '/api/fs/list') {
          req.response
            ..statusCode = 200
            ..headers.contentType = ContentType.json
            ..write(
              jsonEncode({
                'code': 200,
                'message': 'success',
                'data': {
                  'content': [
                    {
                      'name': '高数勘误版.pdf',
                      'size': version == 1 ? 100 : 200,
                      'is_dir': false,
                      'modified': version == 1 ? '2026-11-20T00:00:00Z' : '2026-11-26T00:00:00Z',
                    },
                  ],
                  'total': 1,
                },
              }),
            )
            ..close();
        }
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_l3_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      await storage.ensureInitialized();

      const remotePath = '/高等数学/高数勘误版.pdf';
      final localPath = await storage.buildTargetPath(
        remotePath: remotePath,
        fileName: '高数勘误版.pdf',
        tier: StorageTierConstants.offline,
        subject: '高等数学',
      );
      await File(localPath).writeAsBytes(List<int>.filled(100, 1));
      await storage.registerCachedFile(
        remotePath: remotePath,
        localPath: localPath,
        tier: StorageTierConstants.offline,
        subject: '高等数学',
        sizeBytes: 100,
        fingerprint: StorageManager.computeFingerprint(
          size: 100,
          modified: DateTime.utc(2026, 11, 20),
          hashInfo: 'null',
        ),
      );

      final client = OpenListClient.create(
        baseUrl: base,
        rateLimiter: RequestRateLimiter(minAllowedInterval: Duration.zero, minInterval: Duration.zero),
        tokenProvider: () => null,
        refreshTokenCallback: () async => null,
      );
      final repo = CatalogRepository(
        database: db,
        source: CompositeCatalogSource(openListClient: client),
        healthManager: MirrorHealthManager(defaultMirror: base, fallbackOrder: <String>[base]),
      );

      version = 2;
      await repo.refreshDirectory('/高等数学', force: true);

      final cached = await storage.resolveCachedFile(remotePath);
      expect(cached, isNotNull);
      expect(cached!.remoteHasUpdate, isTrue);
      expect(await File(localPath).exists(), isTrue);

      repo.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });
  });
}
