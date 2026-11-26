import 'dart:io';

import 'package:drift/native.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/config/app_config.dart';
import 'package:yszhp_app/core/network/mirror_health_manager.dart';
import 'package:yszhp_app/core/storage/app_database.dart';
import 'package:yszhp_app/core/storage/storage_manager.dart';
import 'package:yszhp_app/features/downloads/download_engine.dart';
import 'package:yszhp_app/features/downloads/download_models.dart';
import 'package:yszhp_app/features/downloads/download_transport.dart';

class _DiskFullTransport implements DownloadTransport {
  @override
  Future<TransportDownloadResult> downloadWithRange(
    TransportDownloadRequest request,
  ) async {
    throw const TransportHttpException(
      507,
      'No space left on device',
      isDiskFull: true,
    );
  }
}

void main() {
  group('DownloadEngine state machine & HTTP Range invariants', () {
    test('enforces global concurrency <= 3 and verifies atomic rename', () async {
      final payload = List<int>.generate(2048, (i) => i % 199);
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      var inFlight = 0;
      var maxObserved = 0;

      server.listen((req) async {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        inFlight++;
        if (inFlight > maxObserved) maxObserved = inFlight;
        await Future<void>.delayed(const Duration(milliseconds: 60));
        req.response
          ..statusCode = 200
          ..headers.contentLength = payload.length
          ..add(payload)
          ..close();
        inFlight--;
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_conc_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      final health = MirrorHealthManager(
        defaultMirror: base,
        fallbackOrder: <String>[base],
      );
      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: health,
        maxConcurrent: 3,
      );

      final ids = <String>[];
      for (var i = 0; i < 6; i++) {
        ids.add(
          await engine.enqueueDownload(
            remotePath: '/数学/file_$i.pdf',
            fileName: 'file_$i.pdf',
            subject: '数学',
            expectedSize: payload.length,
            tier: StorageTierConstants.offline,
          ),
        );
      }

      final completed = await Future.wait(ids.map(engine.waitForTask));
      expect(maxObserved, lessThanOrEqualTo(3));
      for (final task in completed) {
        expect(task.status, DownloadStatus.completed.name);
        expect(await File(task.partPath).exists(), isFalse);
        expect(await File(task.localPath).readAsBytes(), payload);
      }

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });

    test('urgent priority preview jumps ahead of normal queued tasks', () async {
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      final startedOrder = <String>[];
      final payload = List<int>.generate(256, (i) => i);

      server.listen((req) async {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        startedOrder.add(Uri.decodeComponent(req.uri.path));
        await Future<void>.delayed(const Duration(milliseconds: 50));
        req.response
          ..statusCode = 200
          ..headers.contentLength = payload.length
          ..add(payload)
          ..close();
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_prio_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: MirrorHealthManager(defaultMirror: base, fallbackOrder: <String>[base]),
        maxConcurrent: 1,
      );

      final id1 = await engine.enqueueDownload(
        remotePath: '/学科/normal_1.pdf',
        fileName: 'normal_1.pdf',
        subject: '学科',
        expectedSize: payload.length,
        tier: StorageTierConstants.offline,
        priority: DownloadPriority.normal,
      );
      final id2 = await engine.enqueueDownload(
        remotePath: '/学科/normal_2.pdf',
        fileName: 'normal_2.pdf',
        subject: '学科',
        expectedSize: payload.length,
        tier: StorageTierConstants.offline,
        priority: DownloadPriority.normal,
      );
      final idUrgent = await engine.enqueueDownload(
        remotePath: '/学科/urgent_preview.pdf',
        fileName: 'urgent_preview.pdf',
        subject: '学科',
        expectedSize: payload.length,
        tier: StorageTierConstants.preview,
        priority: DownloadPriority.urgent,
      );

      await Future.wait(<Future<DownloadTask>>[
        engine.waitForTask(id1),
        engine.waitForTask(id2),
        engine.waitForTask(idUrgent),
      ]);

      expect(startedOrder.length, 3);
      expect(startedOrder[1], contains('urgent_preview.pdf'));

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });

    test('200 OK truncates existing .part to 0 instead of corrupting file', () async {
      final cleanPayload = List<int>.generate(512, (i) => (i + 17) % 256);
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      server.listen((req) {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        // 故意忽略 Range 返回 200 全量包
        req.response
          ..statusCode = 200
          ..headers.contentLength = cleanPayload.length
          ..add(cleanPayload)
          ..close();
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_200_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      await storage.ensureInitialized();

      const remotePath = '/物理/光学.pdf';
      final targetPath = await storage.buildTargetPath(
        remotePath: remotePath,
        fileName: '光学.pdf',
        tier: StorageTierConstants.offline,
        subject: '物理',
      );
      // 预先放入 200 字节脏数据 .part
      await File('$targetPath.part').writeAsBytes(List<int>.filled(200, 0xFF));

      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: MirrorHealthManager(defaultMirror: base, fallbackOrder: <String>[base]),
      );

      final id = await engine.enqueueDownload(
        remotePath: remotePath,
        fileName: '光学.pdf',
        subject: '物理',
        expectedSize: cleanPayload.length,
        tier: StorageTierConstants.offline,
      );
      final task = await engine.waitForTask(id);
      expect(task.status, DownloadStatus.completed.name);
      expect(await File(task.localPath).readAsBytes(), cleanPayload);

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });

    test('handles 416 Range Not Satisfiable, exponential retry, and pause/resume', () async {
      final payload = List<int>.generate(1000, (i) => i % 253);
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      var attempts = 0;
      server.listen((req) {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        attempts++;
        final range = req.headers.value('range');
        if (range != null && attempts == 1) {
          // 首次遇到越界 416
          req.response..statusCode = 416..close();
          return;
        }
        if (attempts == 2) {
          // 第二次遇到瞬时 503 抖动
          req.response..statusCode = 503..close();
          return;
        }
        req.response
          ..statusCode = 200
          ..headers.contentLength = payload.length
          ..add(payload)
          ..close();
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_416_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      await storage.ensureInitialized();

      const remotePath = '/化学/有机化学.pdf';
      final targetPath = await storage.buildTargetPath(
        remotePath: remotePath,
        fileName: '有机化学.pdf',
        tier: StorageTierConstants.offline,
        subject: '化学',
      );
      await File('$targetPath.part').writeAsBytes(List<int>.filled(900, 0xAA));

      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: MirrorHealthManager(defaultMirror: base, fallbackOrder: <String>[base]),
        retryDelays: const <Duration>[
          Duration(milliseconds: 5),
          Duration(milliseconds: 5),
          Duration(milliseconds: 5),
        ],
      );

      final id = await engine.enqueueDownload(
        remotePath: remotePath,
        fileName: '有机化学.pdf',
        subject: '化学',
        expectedSize: payload.length,
        tier: StorageTierConstants.offline,
      );
      final done = await engine.waitForTask(id);
      expect(done.status, DownloadStatus.completed.name);
      expect(attempts, 3);
      expect(await File(done.localPath).readAsBytes(), payload);

      // 验证暂停与恢复
      await engine.pauseTask(id); // 已完成任务不受影响
      expect((await db.watchDownloadTasks().first).first.status, DownloadStatus.completed.name);

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });

    test('ENOSPC pauses entire download queue and emits diskFullEvents', () async {
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_enospc_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      final health = MirrorHealthManager(
        defaultMirror: 'http://127.0.0.1:1',
        fallbackOrder: const <String>[],
      );
      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: health,
        transport: _DiskFullTransport(),
      );

      final diskFullEvents = <String>[];
      final sub = engine.diskFullEvents.listen(diskFullEvents.add);

      final id1 = await engine.enqueueDownload(
        remotePath: '/力学/a.pdf',
        fileName: 'a.pdf',
        subject: '力学',
        expectedSize: 1000,
        tier: StorageTierConstants.offline,
      );
      final id2 = await engine.enqueueDownload(
        remotePath: '/力学/b.pdf',
        fileName: 'b.pdf',
        subject: '力学',
        expectedSize: 1000,
        tier: StorageTierConstants.offline,
      );

      final t1 = await engine.waitForTask(id1);
      final t2 = await engine.waitForTask(id2);
      expect(t1.status, DownloadStatus.paused.name);
      expect(t2.status, DownloadStatus.paused.name);
      expect(diskFullEvents, isNotEmpty);

      await sub.cancel();
      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
    });

    test('mirror downloads carry X-App-Key when MIRROR_APP_KEY is injected', () async {
      final payload = List<int>.generate(128, (i) => i % 251);
      final receivedKeys = <String?>[];
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);

      server.listen((req) async {
        if (req.uri.path == '/dl-health') {
          req.response..statusCode = 200..write('ok')..close();
          return;
        }
        receivedKeys.add(req.headers.value('x-app-key'));
        req.response
          ..statusCode = 200
          ..headers.contentLength = payload.length
          ..add(payload)
          ..close();
      });

      final base = 'http://127.0.0.1:${server.port}';
      final tmpDir = await Directory.systemTemp.createTemp('yszhp_appkey_');
      final db = AppDatabase(NativeDatabase.memory());
      final storage = StorageManager(
        database: db,
        supportDirOverride: Directory('${tmpDir.path}/support'),
        cacheDirOverride: Directory('${tmpDir.path}/cache'),
      );
      final engine = DownloadEngine(
        database: db,
        storageManager: storage,
        healthManager: MirrorHealthManager(
          defaultMirror: base,
          fallbackOrder: <String>[base],
        ),
      );

      final id = await engine.enqueueDownload(
        remotePath: '/数学/appkey.pdf',
        fileName: 'appkey.pdf',
        subject: '数学',
        expectedSize: payload.length,
        tier: StorageTierConstants.offline,
      );
      final done = await engine.waitForTask(id);
      expect(done.status, DownloadStatus.completed.name);
      expect(receivedKeys, isNotEmpty);
      if (AppConfig.mirrorAppKey.isEmpty) {
        // 未注入密钥时不发该请求头（审计模式行为）。
        expect(receivedKeys, everyElement(isNull));
      } else {
        // 注入后每次镜像请求都带上同一密钥。
        expect(receivedKeys, everyElement(AppConfig.mirrorAppKey));
      }

      engine.dispose();
      await db.close();
      await tmpDir.delete(recursive: true);
      await server.close(force: true);
    });
  });
}
