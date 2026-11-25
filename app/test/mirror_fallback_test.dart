import 'dart:io';

import 'package:drift/native.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/network/mirror_health_manager.dart';
import 'package:yszhp_app/core/network/openlist_client.dart';
import 'package:yszhp_app/core/storage/app_database.dart';
import 'package:yszhp_app/core/storage/storage_manager.dart';
import 'package:yszhp_app/features/downloads/download_engine.dart';
import 'package:yszhp_app/features/downloads/download_models.dart';

void main() {
  group('MirrorHealthManager fallback & signed URL recovery', () {
    test('selectActiveMirror probes dl first and falls back strictly h1 -> us1 -> dl', () async {
      final dlServer = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      final h1Server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      final us1Server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      var dlHealthy = false;
      var h1Healthy = false;
      var us1Healthy = true;

      void attachHealth(HttpServer s, bool Function() isOk) {
        s.listen((req) {
          if (req.uri.path == '/dl-health' && isOk()) {
            req.response
              ..statusCode = 200
              ..write('ok')
              ..close();
          } else {
            req.response
              ..statusCode = 404
              ..write('unhealthy')
              ..close();
          }
        });
      }

      attachHealth(dlServer, () => dlHealthy);
      attachHealth(h1Server, () => h1Healthy);
      attachHealth(us1Server, () => us1Healthy);

      final dlBase = 'http://127.0.0.1:${dlServer.port}';
      final h1Base = 'http://127.0.0.1:${h1Server.port}';
      final us1Base = 'http://127.0.0.1:${us1Server.port}';

      final manager = MirrorHealthManager(
        defaultMirror: dlBase,
        fallbackOrder: <String>[h1Base, us1Base, dlBase],
        cacheTtl: Duration.zero,
      );

      // dl 挂 + h1 挂 -> 回退到 us1
      expect(await manager.selectActiveMirror(forceRefresh: true), us1Base);

      // h1 恢复 -> 按 h1 -> us1 -> dl 优先选 h1
      h1Healthy = true;
      expect(await manager.selectActiveMirror(forceRefresh: true), h1Base);

      // dl 恢复 -> 优先主入口 dl
      dlHealthy = true;
      expect(await manager.selectActiveMirror(forceRefresh: true), dlBase);

      // getFallbackChain 保持 h1 -> us1 -> dl 顺序且排除当前失败节点
      expect(manager.getFallbackChain(failedMirror: dlBase), <String>[h1Base, us1Base]);
      expect(manager.getFallbackChain(failedMirror: h1Base), <String>[us1Base, dlBase]);

      await dlServer.close(force: true);
      await h1Server.close(force: true);
      await us1Server.close(force: true);
    });

    test('DownloadEngine falls back across h1 -> us1 when primary mirror fails with 502', () async {
      final payload = List<int>.generate(4096, (i) => i % 251);

      final dlServer = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      final h1Server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      final us1Server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      dlServer.listen((req) {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
        } else {
          req.response..statusCode = 502..write('bad gateway')..close();
        }
      });
      h1Server.listen((req) {
        req.response..statusCode = 503..write('busy')..close();
      });
      us1Server.listen((req) {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
        } else {
          req.response
            ..statusCode = 200
            ..headers.contentLength = payload.length
            ..add(payload)
            ..close();
        }
      });

      final dlBase = 'http://127.0.0.1:${dlServer.port}';
      final h1Base = 'http://127.0.0.1:${h1Server.port}';
      final us1Base = 'http://127.0.0.1:${us1Server.port}';

      final tmpDir = await Directory.systemTemp.createTemp('yszhp_fb_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      final health = MirrorHealthManager(
        defaultMirror: dlBase,
        fallbackOrder: <String>[h1Base, us1Base, dlBase],
      );
      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: health,
        retryDelays: const <Duration>[Duration(milliseconds: 5)],
      );

      final id = await engine.enqueueDownload(
        remotePath: '/中文类/测试.bin',
        fileName: '测试.bin',
        subject: '中文类',
        expectedSize: payload.length,
        tier: StorageTierConstants.offline,
      );

      final task = await engine.waitForTask(id);
      expect(task.status, DownloadStatus.completed.name);
      expect(task.activeMirror, us1Base);
      expect(await File(task.localPath).readAsBytes(), payload);

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await dlServer.close(force: true);
      await h1Server.close(force: true);
      await us1Server.close(force: true);
    });

    test('signed URL 403 expiration triggers /api/fs/get refresh and resumes Range seamlessly', () async {
      final payload = List<int>.generate(1024, (i) => (i * 7) % 256);
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      final seenRanges = <String?>[];
      server.listen((req) {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        final sign = req.uri.queryParameters['sign'];
        if (sign == 'expired') {
          req.response..statusCode = 403..write('expired sign')..close();
          return;
        }
        final range = req.headers.value('range');
        seenRanges.add(range);
        if (range != null && range.startsWith('bytes=')) {
          final start = int.parse(range.substring(6).split('-').first);
          final slice = payload.sublist(start);
          req.response
            ..statusCode = 206
            ..headers.set('Content-Range', 'bytes $start-${payload.length - 1}/${payload.length}')
            ..headers.contentLength = slice.length
            ..add(slice)
            ..close();
        } else {
          req.response
            ..statusCode = 200
            ..headers.contentLength = payload.length
            ..add(payload)
            ..close();
        }
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_sign_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      await storage.ensureInitialized();

      const remotePath = '/信息类/数据结构.pdf';
      const tier = StorageTierConstants.offline;
      final targetPath = await storage.buildTargetPath(
        remotePath: remotePath,
        fileName: '数据结构.pdf',
        tier: tier,
        subject: '信息类',
      );
      // 预先写入前 400 字节的 .part 模拟已暂停的旧分片
      await File('$targetPath.part').writeAsBytes(payload.sublist(0, 400));

      var refreshCount = 0;
      final modifiedUtc = DateTime.utc(2026, 11, 20, 12, 0);
      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: MirrorHealthManager(defaultMirror: base, fallbackOrder: <String>[base]),
        signedUrlRefresher: (path) async {
          refreshCount++;
          return OpenListFsItem(
            name: '数据结构.pdf',
            size: payload.length,
            isDir: false,
            modified: modifiedUtc,
            created: modifiedUtc,
            sign: 'fresh',
            thumb: '',
            type: 0,
            hashInfoRaw: 'null',
            rawUrl: '$base/p/数据结构.pdf?sign=fresh',
          );
        },
        retryDelays: const <Duration>[Duration(milliseconds: 5)],
      );

      final id = await engine.enqueueDownload(
        remotePath: remotePath,
        fileName: '数据结构.pdf',
        subject: '信息类',
        expectedSize: payload.length,
        tier: tier,
        modified: modifiedUtc.toIso8601String(),
        directSignedUrl: '$base/p/数据结构.pdf?sign=expired',
      );

      final done = await engine.waitForTask(id);
      expect(done.status, DownloadStatus.completed.name);
      expect(refreshCount, 1);
      expect(seenRanges, <String?>['bytes=400-']);
      expect(await File(done.localPath).readAsBytes(), payload);

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });
  });
}
