import 'dart:io';

import 'package:dio/dio.dart';
import 'package:drift/native.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/config/app_config.dart';
import 'package:yszhp_app/core/network/mirror_health_manager.dart';
import 'package:yszhp_app/core/network/mirror_path.dart';
import 'package:yszhp_app/core/network/openlist_client.dart';
import 'package:yszhp_app/core/network/rate_limiter.dart';
import 'package:yszhp_app/core/storage/app_database.dart';
import 'package:yszhp_app/core/storage/storage_manager.dart';
import 'package:yszhp_app/features/catalog/catalog_repository.dart';
import 'package:yszhp_app/features/catalog/catalog_source.dart';
import 'package:yszhp_app/features/downloads/download_engine.dart';
import 'package:yszhp_app/features/downloads/download_models.dart';
import 'package:yszhp_app/features/search/search_service.dart';

const bool _runLiveSmoke = bool.fromEnvironment('RUN_LIVE_SMOKE');

void main() {
  test(
    'Live read-only smoke: health check, 48-subject browse, Range resume download, PDF validation',
    () async {
      // 1) 健康检查
      final health = MirrorHealthManager();
      final statuses = await health.probeAllNodes();
      for (final s in statuses) {
        // ignore: avoid_print
        print('[HEALTH] ${s.baseUrl} -> healthy=${s.healthy} (${s.latencyMs}ms)');
      }
      final dlStatus = statuses.firstWhere(
        (s) => s.baseUrl == AppConfig.defaultMirrorBase,
      );
      expect(dlStatus.healthy, isTrue);

      // 2) 真实只读目录浏览 + FTS5 检索
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_live_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      await storage.ensureInitialized();

      final client = OpenListClient.create(
        rateLimiter: RequestRateLimiter(
          minInterval: const Duration(milliseconds: 2000),
          minAllowedInterval: const Duration(milliseconds: 2000),
        ),
        tokenProvider: () => null,
        refreshTokenCallback: () async => null,
      );
      final repo = CatalogRepository(
        database: db,
        source: CompositeCatalogSource(openListClient: client),
        healthManager: health,
      );

      final mode = await repo.syncManifestIfAvailable();
      // ignore: avoid_print
      print('[MANIFEST] fallback mode=$mode (${repo.currentStatus.lastMessage})');

      final rootNodes = await repo.refreshDirectory('/', force: true);
      // ignore: avoid_print
      print('[BROWSE /] count=${rootNodes.length}');
      expect(rootNodes.length, greaterThanOrEqualTo(48));

      final search = SearchService(database: db, openListClient: client);
      final localHits = await search.searchLocal('中文');
      expect(localHits.any((r) => r.node.name == '中文类'), isTrue);

      final reviewFiles = await repo.refreshDirectory('/中文类/复习资料', force: true);
      final target = reviewFiles.firstWhere(
        (n) => n.name == '语言学概论知识梳理(期末重点).pdf',
      );
      expect(target.size, 380042);

      // 3) 真实 Range 断点续传：先取前 1024 字节写入 .part，再交给 DownloadEngine 走 Range: bytes=1024- 续传完成
      final dio = Dio();
      final url = buildMirrorDownloadUrl(AppConfig.defaultMirrorBase, target.path);
      final firstChunkResp = await dio.get<List<int>>(
        url,
        options: Options(
          responseType: ResponseType.bytes,
          headers: const <String, String>{'Range': 'bytes=0-1023'},
        ),
      );
      expect(firstChunkResp.statusCode, 206);
      expect(firstChunkResp.data?.length, 1024);

      final expectedFinalPath = await storage.buildTargetPath(
        remotePath: target.path,
        fileName: target.name,
        tier: StorageTierConstants.preview,
        subject: target.subject,
      );
      await File('$expectedFinalPath.part').writeAsBytes(firstChunkResp.data!);

      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: health,
      );
      final taskId = await engine.enqueueDownload(
        remotePath: target.path,
        fileName: target.name,
        subject: target.subject,
        expectedSize: target.size,
        tier: StorageTierConstants.preview,
        modified: target.modified?.toUtc().toIso8601String(),
        fingerprint: target.fingerprint,
        priority: DownloadPriority.urgent,
      );

      final completed = await engine.waitForTask(taskId);
      expect(completed.status, DownloadStatus.completed.name);
      expect(completed.downloadedBytes, 380042);

      // 4) 校验落盘 PDF 字节完整性与 PDF 文件头
      final savedFile = File(completed.localPath);
      expect(await savedFile.exists(), isTrue);
      final bytes = await savedFile.readAsBytes();
      expect(bytes.length, 380042);
      expect(String.fromCharCodes(bytes.sublist(0, 5)), '%PDF-');
      // ignore: avoid_print
      print('[DOWNLOAD+PDF] verified ${completed.localPath} (${bytes.length} bytes, header=%PDF-)');

      engine.dispose();
      repo.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
    },
    skip: !_runLiveSmoke,
    timeout: const Timeout(Duration(minutes: 2)),
  );
}
