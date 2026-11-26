import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:drift/drift.dart';

import '../../core/config/app_config.dart';
import '../../core/network/mirror_health_manager.dart';
import '../../core/network/mirror_path.dart';
import '../../core/network/openlist_client.dart';
import '../../core/storage/app_database.dart';
import '../../core/storage/storage_manager.dart';
import '../catalog/catalog_repository.dart';
import 'download_models.dart';
import 'download_transport.dart';

typedef SignedUrlRefresher = Future<OpenListFsItem> Function(String remotePath);

/// 下载队列与断点续传调度引擎。
///
/// 关键约束：
/// - 全局最大并发 <= 3，单文件单连接；
/// - 持久化存储 OpenList 逻辑路径 `remotePath`；
/// - 遇镜像节点故障按 `h1 -> us1 -> dl` 回退；
/// - 遇直链签名过期（401/403）回调 `/api/fs/get` 换链校验指纹后继续 Range 续传；
/// - 网络抖动按 `1s -> 3s -> 9s` 指数退避重试 3 次；
/// - 遇 `ENOSPC` 立即暂停整个队列并发送清理缓存事件。
class DownloadEngine {
  DownloadEngine({
    required AppDatabase database,
    required StorageManager storageManager,
    required MirrorHealthManager healthManager,
    DownloadTransport? transport,
    MobileBackgroundDownloadBridge? mobileBridge,
    this._signedUrlRefresher,
    List<Duration>? retryDelays,
    this.maxConcurrent = AppConfig.maxConcurrentDownloads,
  }) : _db = database,
       _storage = storageManager,
       _health = healthManager,
       _transport = transport ?? DioRangeDownloadTransport(),
       _mobileBridge = mobileBridge ?? MobileBackgroundDownloadBridge(),
       _retryDelays = retryDelays ?? AppConfig.downloadRetryDelays;

  final AppDatabase _db;
  final StorageManager _storage;
  final MirrorHealthManager _health;
  final DownloadTransport _transport;
  final MobileBackgroundDownloadBridge _mobileBridge;
  final SignedUrlRefresher? _signedUrlRefresher;
  final List<Duration> _retryDelays;
  final int maxConcurrent;

  final Map<String, Future<void>> _activeFutures = <String, Future<void>>{};
  final Map<String, CancelToken> _cancelTokens = <String, CancelToken>{};
  final Map<String, String> _directUrls = <String, String>{};
  final Map<String, String> _fingerprints = <String, String>{};
  final Set<String> _userPausedIds = <String>{};
  final Set<String> _userCanceledIds = <String>{};

  final StreamController<String> _diskFullController =
      StreamController<String>.broadcast();

  Stream<String> get diskFullEvents => _diskFullController.stream;
  int get activeDownloadCount => _activeFutures.length;

  /// 冷启动恢复：将异常中断残留的 `running` 任务置为 `paused` 并核对 `.part` 大小。
  Future<int> initialize() async {
    await _storage.ensureInitialized();
    await _mobileBridge.configureIfSupported();

    final staleRunning = await (_db.select(_db.downloadTasks)
          ..where((t) => t.status.equals(DownloadStatus.running.name)))
        .get();

    for (final task in staleRunning) {
      final partFile = File(task.partPath);
      final bytes = await partFile.exists() ? await partFile.length() : 0;
      await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(task.id)))
          .write(
        DownloadTasksCompanion(
          status: Value(DownloadStatus.paused.name),
          downloadedBytes: Value(bytes),
          updatedAt: Value(DateTime.now()),
        ),
      );
    }

    final pausedCount = await (_db.select(_db.downloadTasks)
          ..where((t) => t.status.equals(DownloadStatus.paused.name)))
        .get();
    _pumpQueue();
    return pausedCount.length;
  }

  static String taskIdFor(String remotePath, String tier) {
    final normalized = normalizeLogicalPath(remotePath);
    final digest = sha256.convert(utf8.encode('$tier|$normalized')).toString();
    return digest.substring(0, 24);
  }

  Future<String> enqueueDownload({
    required String remotePath,
    required String fileName,
    required String subject,
    required int expectedSize,
    required String tier,
    String? modified,
    String? fingerprint,
    DownloadPriority priority = DownloadPriority.normal,
    String? directSignedUrl,
  }) async {
    final normalized = normalizeLogicalPath(remotePath);
    final id = taskIdFor(normalized, tier);
    _userPausedIds.remove(id);
    _userCanceledIds.remove(id);
    if (directSignedUrl != null && directSignedUrl.isNotEmpty) {
      _directUrls[id] = directSignedUrl;
    }
    if (fingerprint != null && fingerprint.isNotEmpty) {
      _fingerprints[id] = fingerprint;
    }

    final existing = await (_db.select(_db.downloadTasks)
          ..where((t) => t.id.equals(id)))
        .getSingleOrNull();

    final targetPath = await _storage.buildTargetPath(
      remotePath: normalized,
      fileName: fileName,
      tier: tier,
      subject: subject,
    );
    final partPath = '$targetPath.part';
    final now = DateTime.now();

    if (existing != null) {
      if (existing.status == DownloadStatus.completed.name &&
          await File(existing.localPath).exists() &&
          (fingerprint == null ||
              fingerprint.isEmpty ||
              existing.modified == modified)) {
        return id;
      }

      if (existing.status == DownloadStatus.running.name ||
          existing.status == DownloadStatus.queued.name) {
        if (priority.value < existing.priority) {
          await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(id)))
              .write(
            DownloadTasksCompanion(
              priority: Value(priority.value),
              updatedAt: Value(now),
            ),
          );
        }
        _pumpQueue();
        return id;
      }

      final partBytes = await File(partPath).exists()
          ? await File(partPath).length()
          : 0;
      await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(id)))
          .write(
        DownloadTasksCompanion(
          status: Value(DownloadStatus.queued.name),
          priority: Value(priority.value),
          expectedSize: Value(expectedSize),
          downloadedBytes: Value(partBytes),
          modified: Value(modified),
          localPath: Value(targetPath),
          partPath: Value(partPath),
          retryCount: const Value(0),
          errorMessage: const Value(null),
          updatedAt: Value(now),
        ),
      );
      _pumpQueue();
      return id;
    }

    final partBytes =
        await File(partPath).exists() ? await File(partPath).length() : 0;
    await _db.into(_db.downloadTasks).insert(
      DownloadTasksCompanion.insert(
        id: id,
        remotePath: normalized,
        fileName: fileName,
        subject: Value(subject),
        tier: tier,
        status: DownloadStatus.queued.name,
        priority: Value(priority.value),
        expectedSize: Value(expectedSize),
        downloadedBytes: Value(partBytes),
        modified: Value(modified),
        localPath: targetPath,
        partPath: partPath,
        createdAt: now,
        updatedAt: now,
      ),
    );
    _pumpQueue();
    return id;
  }

  /// 等待指定下载任务进入终态或被暂停/取消。
  Future<DownloadTask> waitForTask(String taskId) async {
    final completer = Completer<DownloadTask>();
    late final StreamSubscription<DownloadTask?> sub;
    sub = (_db.select(_db.downloadTasks)..where((t) => t.id.equals(taskId)))
        .watchSingleOrNull()
        .listen((task) {
          if (task == null) {
            if (!completer.isCompleted) {
              completer.completeError(StateError('下载任务已移除: $taskId'));
            }
            sub.cancel();
            return;
          }
          if (task.status == DownloadStatus.completed.name ||
              task.status == DownloadStatus.failed.name ||
              task.status == DownloadStatus.canceled.name ||
              task.status == DownloadStatus.paused.name) {
            if (!completer.isCompleted) {
              completer.complete(task);
            }
            sub.cancel();
          }
        });
    return completer.future;
  }

  /// 受控遍历整门课目录并将所有非目录文件加入 L3 离线队列。
  Future<int> enqueueDirectory(
    CatalogRepository catalogRepository,
    String dirPath, {
    bool Function()? isCanceled,
  }) async {
    final files = await catalogRepository.collectFilesRecursively(
      dirPath,
      isCanceled: isCanceled,
    );
    var count = 0;
    for (final file in files) {
      if (isCanceled?.call() == true) break;
      await enqueueDownload(
        remotePath: file.path,
        fileName: file.name,
        subject: file.subject,
        expectedSize: file.size,
        tier: StorageTierConstants.offline,
        modified: file.modified?.toUtc().toIso8601String(),
        fingerprint: file.fingerprint,
        priority: DownloadPriority.normal,
      );
      count++;
    }
    return count;
  }

  Future<void> pauseTask(String taskId) async {
    _userPausedIds.add(taskId);
    _cancelTokens[taskId]?.cancel('user_paused');
    final existing = await (_db.select(_db.downloadTasks)
          ..where((t) => t.id.equals(taskId)))
        .getSingleOrNull();
    if (existing == null) return;
    if (existing.status == DownloadStatus.completed.name) return;

    final partBytes = await File(existing.partPath).exists()
        ? await File(existing.partPath).length()
        : existing.downloadedBytes;
    await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(taskId)))
        .write(
      DownloadTasksCompanion(
        status: Value(DownloadStatus.paused.name),
        downloadedBytes: Value(partBytes),
        updatedAt: Value(DateTime.now()),
      ),
    );
  }

  Future<void> resumeTask(String taskId) async {
    _userPausedIds.remove(taskId);
    _userCanceledIds.remove(taskId);
    await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(taskId)))
        .write(
      DownloadTasksCompanion(
        status: Value(DownloadStatus.queued.name),
        retryCount: const Value(0),
        errorMessage: const Value(null),
        updatedAt: Value(DateTime.now()),
      ),
    );
    _pumpQueue();
  }

  Future<void> cancelTask(String taskId) async {
    _userCanceledIds.add(taskId);
    _cancelTokens[taskId]?.cancel('user_canceled');
    final existing = await (_db.select(_db.downloadTasks)
          ..where((t) => t.id.equals(taskId)))
        .getSingleOrNull();
    if (existing != null) {
      try {
        final partFile = File(existing.partPath);
        if (await partFile.exists()) {
          await partFile.delete();
        }
      } catch (_) {}
      await (_db.delete(_db.downloadTasks)..where((t) => t.id.equals(taskId)))
          .go();
    }
  }

  Future<void> pauseAll({String? reason}) async {
    final active = await (_db.select(_db.downloadTasks)
          ..where(
            (t) =>
                t.status.equals(DownloadStatus.queued.name) |
                t.status.equals(DownloadStatus.running.name),
          ))
        .get();

    for (final task in active) {
      _userPausedIds.add(task.id);
      _cancelTokens[task.id]?.cancel('queue_paused');
      final partBytes = await File(task.partPath).exists()
          ? await File(task.partPath).length()
          : task.downloadedBytes;
      await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(task.id)))
          .write(
        DownloadTasksCompanion(
          status: Value(DownloadStatus.paused.name),
          downloadedBytes: Value(partBytes),
          errorMessage: Value(reason),
          updatedAt: Value(DateTime.now()),
        ),
      );
    }
  }

  Future<void> resumeAllPaused() async {
    final paused = await (_db.select(_db.downloadTasks)
          ..where(
            (t) =>
                t.status.equals(DownloadStatus.paused.name) |
                t.status.equals(DownloadStatus.failed.name),
          ))
        .get();
    for (final task in paused) {
      _userPausedIds.remove(task.id);
      await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(task.id)))
          .write(
        DownloadTasksCompanion(
          status: Value(DownloadStatus.queued.name),
          retryCount: const Value(0),
          errorMessage: const Value(null),
          updatedAt: Value(DateTime.now()),
        ),
      );
    }
    _pumpQueue();
  }

  Future<void> clearCompleted() async {
    await (_db.delete(_db.downloadTasks)
          ..where(
            (t) =>
                t.status.equals(DownloadStatus.completed.name) |
                t.status.equals(DownloadStatus.canceled.name),
          ))
        .go();
  }

  bool _pumping = false;

  void _pumpQueue() {
    if (_pumping) return;
    _pumping = true;
    scheduleMicrotask(() async {
      try {
        while (_activeFutures.length < maxConcurrent) {
          final nextList = await (_db.select(_db.downloadTasks)
                ..where((t) => t.status.equals(DownloadStatus.queued.name))
                ..orderBy(<OrderingTerm Function(DownloadTasks)>[
                  (t) => OrderingTerm.asc(t.priority),
                  (t) => OrderingTerm.asc(t.createdAt),
                ])
                ..limit(1))
              .get();

          if (nextList.isEmpty) {
            break;
          }
          final task = nextList.first;
          if (_activeFutures.containsKey(task.id)) {
            break;
          }

          await (_db.update(_db.downloadTasks)
                ..where((t) => t.id.equals(task.id)))
              .write(
            DownloadTasksCompanion(
              status: Value(DownloadStatus.running.name),
              updatedAt: Value(DateTime.now()),
            ),
          );

          final future = _executeTask(task).whenComplete(() {
            _activeFutures.remove(task.id);
            _cancelTokens.remove(task.id);
            _pumpQueue();
          });
          _activeFutures[task.id] = future;
        }
      } finally {
        _pumping = false;
      }
    });
  }

  Future<void> _executeTask(DownloadTask initialTask) async {
    var task = initialTask;
    var currentMirror = await _health.selectActiveMirror();
    final fallbackQueue = _health.getFallbackChain(failedMirror: currentMirror);
    var directUrl = _directUrls[task.id];
    var retryIndex = 0;

    while (true) {
      if (_userPausedIds.contains(task.id) || _userCanceledIds.contains(task.id)) {
        return;
      }

      final cancelToken = CancelToken();
      _cancelTokens[task.id] = cancelToken;

      final targetUrl = (directUrl != null && directUrl.isNotEmpty)
          ? directUrl
          : buildMirrorDownloadUrl(currentMirror, task.remotePath);

      await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(task.id)))
          .write(
        DownloadTasksCompanion(
          activeMirror: Value(directUrl != null ? 'direct-signed' : currentMirror),
          updatedAt: Value(DateTime.now()),
        ),
      );

      var lastPersistAt = DateTime.fromMillisecondsSinceEpoch(0);
      try {
        final result = await _transport.downloadWithRange(
          TransportDownloadRequest(
            taskId: task.id,
            url: targetUrl,
            partPath: task.partPath,
            finalPath: task.localPath,
            expectedSize: task.expectedSize,
            etag: task.etag,
            // 镜像直链带 App 鉴权头；源站签名直链不需要。
            headers: directUrl == null
                ? AppConfig.mirrorAuthHeaders
                : const <String, String>{},
            cancelToken: cancelToken,
            onProgress: (downloaded, total) {
              final now = DateTime.now();
              if (now.difference(lastPersistAt).inMilliseconds >= 250 ||
                  (total > 0 && downloaded >= total)) {
                lastPersistAt = now;
                unawaited(
                  (_db.update(_db.downloadTasks)
                        ..where((t) => t.id.equals(task.id)))
                      .write(
                    DownloadTasksCompanion(
                      downloadedBytes: Value(downloaded),
                      expectedSize: total > 0
                          ? Value(total)
                          : const Value.absent(),
                      updatedAt: Value(now),
                    ),
                  ),
                );
              }
            },
          ),
        );

        final finalFp = _fingerprints[task.id] ??
            StorageManager.computeFingerprint(
              size: result.sizeBytes,
              modified: task.modified != null
                  ? DateTime.tryParse(task.modified!)
                  : null,
            );

        await _storage.registerCachedFile(
          remotePath: task.remotePath,
          localPath: result.localPath,
          tier: task.tier,
          subject: task.subject,
          sizeBytes: result.sizeBytes,
          fingerprint: finalFp,
        );

        await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(task.id)))
            .write(
          DownloadTasksCompanion(
            status: Value(DownloadStatus.completed.name),
            downloadedBytes: Value(result.sizeBytes),
            expectedSize: Value(result.sizeBytes),
            etag: Value(result.etag),
            errorMessage: const Value(null),
            updatedAt: Value(DateTime.now()),
          ),
        );
        return;
      } on TransportCanceledException {
        return;
      } on TransportHttpException catch (e) {
        if (e.isDiskFull) {
          await pauseAll(reason: '设备剩余存储空间不足，已暂停队列，请清理临时缓存');
          if (!_diskFullController.isClosed) {
            _diskFullController.add(e.message);
          }
          return;
        }

        // 直链签名（?sign=）过期 401/403：回调 /api/fs/get 重新换链并比对文件是否变化
        if ((e.statusCode == 401 || e.statusCode == 403) &&
            _signedUrlRefresher != null) {
          try {
            final refreshed = await _signedUrlRefresher(task.remotePath);
            final newRawUrl = refreshed.rawUrl;
            final newMod = refreshed.modified?.toUtc().toIso8601String();
            final fileChanged = (task.expectedSize > 0 &&
                    refreshed.size > 0 &&
                    refreshed.size != task.expectedSize) ||
                (task.modified != null &&
                    newMod != null &&
                    task.modified != newMod);

            if (fileChanged) {
              final pf = File(task.partPath);
              if (await pf.exists()) {
                await pf.delete();
              }
              task = task.copyWith(
                expectedSize: refreshed.size,
                modified: Value(newMod),
                downloadedBytes: 0,
              );
              await (_db.update(_db.downloadTasks)
                    ..where((t) => t.id.equals(task.id)))
                  .write(
                DownloadTasksCompanion(
                  expectedSize: Value(refreshed.size),
                  modified: Value(newMod),
                  downloadedBytes: const Value(0),
                  updatedAt: Value(DateTime.now()),
                ),
              );
            }
            if (newRawUrl != null && newRawUrl.isNotEmpty) {
              directUrl = newRawUrl;
              _directUrls[task.id] = newRawUrl;
              continue;
            }
          } catch (refreshErr) {
            await _markFailed(task, '签名直链刷新失败：$refreshErr');
            return;
          }
        }

        // 镜像模式 404/5xx：尝试按 h1 -> us1 -> dl 回退
        if (directUrl == null && fallbackQueue.isNotEmpty) {
          _health.markNodeUnhealthy(currentMirror, reason: e.message);
          currentMirror = fallbackQueue.removeAt(0);
          continue;
        }

        // 416 Range mismatch 清理分片后可重试
        if (retryIndex < _retryDelays.length) {
          await Future<void>.delayed(_retryDelays[retryIndex]);
          retryIndex++;
          await _incrementRetry(task.id, retryIndex);
          continue;
        }

        await _markFailed(task, e.message);
        return;
      } catch (e) {
        if (e is FileSystemException &&
            (e.osError?.errorCode == 28 || e.osError?.errorCode == 112)) {
          await pauseAll(reason: '设备剩余存储空间不足，已暂停队列');
          if (!_diskFullController.isClosed) {
            _diskFullController.add(e.message);
          }
          return;
        }

        if (directUrl == null && fallbackQueue.isNotEmpty) {
          _health.markNodeUnhealthy(currentMirror, reason: e.toString());
          currentMirror = fallbackQueue.removeAt(0);
          continue;
        }

        if (retryIndex < _retryDelays.length) {
          await Future<void>.delayed(_retryDelays[retryIndex]);
          retryIndex++;
          await _incrementRetry(task.id, retryIndex);
          continue;
        }

        await _markFailed(task, e.toString());
        return;
      }
    }
  }

  Future<void> _incrementRetry(String taskId, int retryCount) async {
    await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(taskId)))
        .write(
      DownloadTasksCompanion(
        retryCount: Value(retryCount),
        updatedAt: Value(DateTime.now()),
      ),
    );
  }

  Future<void> _markFailed(DownloadTask task, String message) async {
    final partBytes = await File(task.partPath).exists()
        ? await File(task.partPath).length()
        : task.downloadedBytes;
    await (_db.update(_db.downloadTasks)..where((t) => t.id.equals(task.id)))
        .write(
      DownloadTasksCompanion(
        status: Value(DownloadStatus.failed.name),
        downloadedBytes: Value(partBytes),
        errorMessage: Value(message),
        updatedAt: Value(DateTime.now()),
      ),
    );
  }

  void dispose() {
    for (final ct in _cancelTokens.values) {
      ct.cancel('engine_disposed');
    }
    _diskFullController.close();
  }
}
