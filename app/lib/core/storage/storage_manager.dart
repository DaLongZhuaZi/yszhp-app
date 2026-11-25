import 'dart:convert';
import 'dart:io';

import 'package:crypto/crypto.dart';
import 'package:drift/drift.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';

import '../config/app_config.dart';
import '../utils/format_utils.dart';
import 'app_database.dart';
import 'native_bridge.dart';

class StorageTierConstants {
  static const String preview = 'preview';
  static const String offline = 'offline';
}

class SubjectStorageUsage {
  const SubjectStorageUsage({
    required this.subject,
    required this.fileCount,
    required this.totalBytes,
  });

  final String subject;
  final int fileCount;
  final int totalBytes;
}

class StorageOverview {
  const StorageOverview({
    required this.l1MetadataBytes,
    required this.l2PreviewBytes,
    required this.l2PreviewCount,
    required this.l3OfflineBytes,
    required this.l3OfflineCount,
    required this.subjectUsages,
  });

  final int l1MetadataBytes;
  final int l2PreviewBytes;
  final int l2PreviewCount;
  final int l3OfflineBytes;
  final int l3OfflineCount;
  final List<SubjectStorageUsage> subjectUsages;
}

/// 三层隔离存储管理器：
/// - L1：元数据与索引数据库（`ApplicationSupportDirectory/db`）
/// - L2：临时预览 LRU 缓存（`ApplicationCacheDirectory/preview_cache`，默认上限 1GB）
/// - L3：显式离线资料库（`ApplicationSupportDirectory/offline_vault`，永不自动淘汰，iOS 排除 iCloud 备份）
class StorageManager {
  StorageManager({
    required AppDatabase database,
    NativePlatformBridge nativeBridge = const NativePlatformBridge(),
    Directory? supportDirOverride,
    Directory? cacheDirOverride,
    int l2CapBytes = AppConfig.defaultL2CacheLimitMb * 1024 * 1024,
  }) : _db = database,
       _nativeBridge = nativeBridge,
       _supportDirOverride = supportDirOverride,
       _cacheDirOverride = cacheDirOverride,
       _l2CapBytes = l2CapBytes;

  final AppDatabase _db;
  final NativePlatformBridge _nativeBridge;
  final Directory? _supportDirOverride;
  final Directory? _cacheDirOverride;
  int _l2CapBytes;

  Directory? _l1Dir;
  Directory? _l2Dir;
  Directory? _l3Dir;

  int get l2CapBytes => _l2CapBytes;

  void updateL2CapMb(int mb) {
    _l2CapBytes = mb * 1024 * 1024;
  }

  Future<void> ensureInitialized() async {
    final support = _supportDirOverride ?? await getApplicationSupportDirectory();
    final cache = _cacheDirOverride ?? await getApplicationCacheDirectory();

    _l1Dir = Directory(p.join(support.path, 'db'));
    _l2Dir = Directory(p.join(cache.path, 'preview_cache'));
    _l3Dir = Directory(p.join(support.path, 'offline_vault'));

    await _l1Dir!.create(recursive: true);
    await _l2Dir!.create(recursive: true);
    await _l3Dir!.create(recursive: true);

    await _nativeBridge.excludeFromBackup(_l3Dir!.path);
  }

  Future<Directory> getL2Directory() async {
    if (_l2Dir == null) await ensureInitialized();
    return _l2Dir!;
  }

  Future<Directory> getL3Directory() async {
    if (_l3Dir == null) await ensureInitialized();
    return _l3Dir!;
  }

  static String computeFingerprint({
    required int size,
    DateTime? modified,
    String hashInfo = '',
  }) {
    final modStr = modified?.toUtc().toIso8601String() ?? '';
    return '$size|$modStr|$hashInfo';
  }

  String _shortHash(String input) =>
      sha256.convert(utf8.encode(input)).toString().substring(0, 16);

  Future<String> buildTargetPath({
    required String remotePath,
    required String fileName,
    required String tier,
    required String subject,
  }) async {
    await ensureInitialized();
    final safeName = sanitizeFileName(fileName);
    final hashPrefix = _shortHash(remotePath);
    if (tier == StorageTierConstants.offline) {
      final safeSubj = sanitizeFileName(subject.isEmpty ? '其他' : subject);
      final subjDir = Directory(p.join(_l3Dir!.path, safeSubj));
      await subjDir.create(recursive: true);
      return p.join(subjDir.path, '${hashPrefix}_$safeName');
    }
    return p.join(_l2Dir!.path, '${hashPrefix}_$safeName');
  }

  /// 查询本地有效缓存（优先 L3 离线库，其次 L2 临时缓存）。
  ///
  /// - 若 L2 指纹变化：静默删除旧缓存并返回 null。
  /// - 若 L3 指纹变化：**绝不删旧文件**，标记 `remoteHasUpdate = true` 并仍返回可用旧文件。
  Future<CachedFile?> resolveCachedFile(
    String remotePath, {
    String? remoteFingerprint,
  }) async {
    final row = await (_db.select(_db.cachedFiles)
          ..where((t) => t.remotePath.equals(remotePath)))
        .getSingleOrNull();
    if (row == null) return null;

    final file = File(row.localPath);
    if (!await file.exists()) {
      await (_db.delete(_db.cachedFiles)
            ..where((t) => t.remotePath.equals(remotePath)))
          .go();
      return null;
    }

    final hasChanged = remoteFingerprint != null &&
        remoteFingerprint.isNotEmpty &&
        row.fingerprint.isNotEmpty &&
        remoteFingerprint != row.fingerprint;

    if (hasChanged) {
      if (row.tier == StorageTierConstants.preview) {
        await _deleteFileQuietly(file);
        await (_db.delete(_db.cachedFiles)
              ..where((t) => t.remotePath.equals(remotePath)))
            .go();
        return null;
      } else {
        await (_db.update(_db.cachedFiles)
              ..where((t) => t.remotePath.equals(remotePath)))
            .write(const CachedFilesCompanion(remoteHasUpdate: Value(true)));
        return row.copyWith(remoteHasUpdate: true);
      }
    }

    final now = DateTime.now();
    await (_db.update(_db.cachedFiles)
          ..where((t) => t.remotePath.equals(remotePath)))
        .write(CachedFilesCompanion(lastAccessedAt: Value(now)));
    return row.copyWith(lastAccessedAt: now);
  }

  /// 登记完成落盘的缓存文件，若属于 L2 则触发 LRU 淘汰。
  Future<void> registerCachedFile({
    required String remotePath,
    required String localPath,
    required String tier,
    required String subject,
    required int sizeBytes,
    required String fingerprint,
  }) async {
    await _db.into(_db.cachedFiles).insertOnConflictUpdate(
      CachedFilesCompanion.insert(
        remotePath: remotePath,
        localPath: localPath,
        tier: tier,
        subject: Value(subject),
        sizeBytes: Value(sizeBytes),
        fingerprint: Value(fingerprint),
        lastAccessedAt: DateTime.now(),
        remoteHasUpdate: const Value(false),
      ),
    );
    if (tier == StorageTierConstants.preview) {
      await evictL2IfNeeded();
    }
  }

  /// 将已有 L2 预览缓存转存为 L3 离线库（零重复下载）。
  Future<CachedFile?> promotePreviewToOffline({
    required String remotePath,
    required String fileName,
    required String subject,
  }) async {
    final existing = await resolveCachedFile(remotePath);
    if (existing == null) return null;
    if (existing.tier == StorageTierConstants.offline) return existing;

    final destPath = await buildTargetPath(
      remotePath: remotePath,
      fileName: fileName,
      tier: StorageTierConstants.offline,
      subject: subject,
    );
    final srcFile = File(existing.localPath);
    if (!await srcFile.exists()) return null;

    await srcFile.copy(destPath);
    await _deleteFileQuietly(srcFile);

    await _db.into(_db.cachedFiles).insertOnConflictUpdate(
      CachedFilesCompanion.insert(
        remotePath: remotePath,
        localPath: destPath,
        tier: StorageTierConstants.offline,
        subject: Value(subject),
        sizeBytes: Value(existing.sizeBytes),
        fingerprint: Value(existing.fingerprint),
        lastAccessedAt: DateTime.now(),
        remoteHasUpdate: Value(existing.remoteHasUpdate),
      ),
    );
    return resolveCachedFile(remotePath);
  }

  /// 按 LRU 顺序清理超出配额的 L2 临时预览缓存（默认 1GB；低空间模式收缩至 300MB）。
  Future<int> evictL2IfNeeded({
    int? maxBytes,
    bool lowDiskMode = false,
  }) async {
    final configured = maxBytes ?? _l2CapBytes;
    final cap = lowDiskMode && configured > AppConfig.lowDiskL2CapBytes
        ? AppConfig.lowDiskL2CapBytes
        : configured;

    final rows = await (_db.select(_db.cachedFiles)
          ..where((t) => t.tier.equals(StorageTierConstants.preview))
          ..orderBy(<OrderingTerm Function(CachedFiles)>[
            (t) => OrderingTerm.asc(t.lastAccessedAt),
          ]))
        .get();

    var total = rows.fold<int>(0, (acc, r) => acc + r.sizeBytes);
    var evictedBytes = 0;

    for (final row in rows) {
      if (total <= cap) break;
      await _deleteFileQuietly(File(row.localPath));
      await (_db.delete(_db.cachedFiles)
            ..where((t) => t.remotePath.equals(row.remotePath)))
          .go();
      total -= row.sizeBytes;
      evictedBytes += row.sizeBytes;
    }
    return evictedBytes;
  }

  Future<void> clearAllL2PreviewCache() async {
    final rows = await (_db.select(_db.cachedFiles)
          ..where((t) => t.tier.equals(StorageTierConstants.preview)))
        .get();
    for (final row in rows) {
      await _deleteFileQuietly(File(row.localPath));
    }
    await (_db.delete(_db.cachedFiles)
          ..where((t) => t.tier.equals(StorageTierConstants.preview)))
        .go();
    if (_l2Dir != null && await _l2Dir!.exists()) {
      await for (final entity in _l2Dir!.list()) {
        if (entity is File && !entity.path.endsWith('.part')) {
          await _deleteFileQuietly(entity);
        }
      }
    }
  }

  Future<List<SubjectStorageUsage>> getL3SubjectUsage() async {
    final rows = await (_db.select(_db.cachedFiles)
          ..where((t) => t.tier.equals(StorageTierConstants.offline)))
        .get();

    final map = <String, List<CachedFile>>{};
    for (final r in rows) {
      final subj = r.subject.isEmpty ? '其他' : r.subject;
      map.putIfAbsent(subj, () => <CachedFile>[]).add(r);
    }

    final usages = map.entries
        .map(
          (e) => SubjectStorageUsage(
            subject: e.key,
            fileCount: e.value.length,
            totalBytes: e.value.fold<int>(0, (sum, item) => sum + item.sizeBytes),
          ),
        )
        .toList()
      ..sort((a, b) => b.totalBytes.compareTo(a.totalBytes));
    return usages;
  }

  /// 一键清理指定学科的显式离线资料（考完释放空间）。
  Future<int> clearSubjectOfflineFiles(String subject) async {
    final rows = await (_db.select(_db.cachedFiles)
          ..where(
            (t) =>
                t.tier.equals(StorageTierConstants.offline) &
                t.subject.equals(subject),
          ))
        .get();
    var freed = 0;
    for (final row in rows) {
      await _deleteFileQuietly(File(row.localPath));
      freed += row.sizeBytes;
    }
    await (_db.delete(_db.cachedFiles)
          ..where(
            (t) =>
                t.tier.equals(StorageTierConstants.offline) &
                t.subject.equals(subject),
          ))
        .go();
    await (_db.delete(_db.downloadTasks)
          ..where(
            (t) =>
                t.tier.equals(StorageTierConstants.offline) &
                t.subject.equals(subject) &
                t.status.equals('completed'),
          ))
        .go();
    return freed;
  }

  Future<void> removeOfflineFile(String remotePath) async {
    final row = await (_db.select(_db.cachedFiles)
          ..where((t) => t.remotePath.equals(remotePath)))
        .getSingleOrNull();
    if (row != null) {
      await _deleteFileQuietly(File(row.localPath));
      await (_db.delete(_db.cachedFiles)
            ..where((t) => t.remotePath.equals(remotePath)))
          .go();
    }
  }

  Future<StorageOverview> getStorageOverview() async {
    await ensureInitialized();
    var l1Bytes = 0;
    if (_l1Dir != null && await _l1Dir!.exists()) {
      await for (final entity in _l1Dir!.list(recursive: true)) {
        if (entity is File) {
          l1Bytes += await entity.length();
        }
      }
    }

    final allCached = await _db.select(_db.cachedFiles).get();
    var l2Bytes = 0;
    var l2Count = 0;
    var l3Bytes = 0;
    var l3Count = 0;
    for (final r in allCached) {
      if (r.tier == StorageTierConstants.preview) {
        l2Bytes += r.sizeBytes;
        l2Count++;
      } else if (r.tier == StorageTierConstants.offline) {
        l3Bytes += r.sizeBytes;
        l3Count++;
      }
    }

    final usages = await getL3SubjectUsage();
    return StorageOverview(
      l1MetadataBytes: l1Bytes,
      l2PreviewBytes: l2Bytes,
      l2PreviewCount: l2Count,
      l3OfflineBytes: l3Bytes,
      l3OfflineCount: l3Count,
      subjectUsages: usages,
    );
  }

  Future<void> _deleteFileQuietly(File file) async {
    try {
      if (await file.exists()) {
        await file.delete();
      }
    } catch (_) {
      // 忽略并发删除竞争错误
    }
  }
}
