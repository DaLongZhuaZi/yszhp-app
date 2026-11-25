import 'dart:async';

import 'package:drift/drift.dart';

import '../../core/network/mirror_health_manager.dart';
import '../../core/network/mirror_path.dart';
import '../../core/storage/app_database.dart';
import '../../core/utils/pinyin_utils.dart';
import 'catalog_source.dart';

class CatalogSyncStatus {
  const CatalogSyncStatus({
    required this.mode,
    required this.indexedCount,
    this.isSyncing = false,
    this.lastMessage,
    this.lastSyncedAt,
  });

  final CatalogMode mode;
  final int indexedCount;
  final bool isSyncing;
  final String? lastMessage;
  final DateTime? lastSyncedAt;

  CatalogSyncStatus copyWith({
    CatalogMode? mode,
    int? indexedCount,
    bool? isSyncing,
    String? lastMessage,
    DateTime? lastSyncedAt,
  }) {
    return CatalogSyncStatus(
      mode: mode ?? this.mode,
      indexedCount: indexedCount ?? this.indexedCount,
      isSyncing: isSyncing ?? this.isSyncing,
      lastMessage: lastMessage ?? this.lastMessage,
      lastSyncedAt: lastSyncedAt ?? this.lastSyncedAt,
    );
  }
}

/// 目录树与 SWR 本地缓存仓库。
///
/// 策略：
/// 1. 启动时优先探测 `tree-manifest.json.gz`，命中 200 时 1 次请求重建全站索引；
/// 2. 命中 404 或失败时无缝切换至 OpenList 按需逐层列举（禁止爬虫式递归）；
/// 3. 任何目录先通过 `watchDirectory` 秒开本地 SQLite 缓存，后台静默刷新比对指纹。
class CatalogRepository {
  CatalogRepository({
    required AppDatabase database,
    required CatalogSource source,
    required MirrorHealthManager healthManager,
    Duration swrTtl = const Duration(minutes: 5),
  }) : _db = database,
       _source = source,
       _healthManager = healthManager,
       _swrTtl = swrTtl;

  final AppDatabase _db;
  final CatalogSource _source;
  final MirrorHealthManager _healthManager;
  final Duration _swrTtl;

  final Map<String, Future<List<FsNode>>> _inFlightDirs =
      <String, Future<List<FsNode>>>{};
  final StreamController<CatalogSyncStatus> _statusController =
      StreamController<CatalogSyncStatus>.broadcast();

  CatalogSyncStatus _status = const CatalogSyncStatus(
    mode: CatalogMode.openListOnDemand,
    indexedCount: 0,
  );

  CatalogSyncStatus get currentStatus => _status;
  Stream<CatalogSyncStatus> get statusStream => _statusController.stream;

  void _emitStatus(CatalogSyncStatus next) {
    _status = next;
    if (!_statusController.isClosed) {
      _statusController.add(next);
    }
  }

  /// 尝试拉取全站静态清单；404 时优雅回退到 OpenList 按需模式。
  Future<CatalogMode> syncManifestIfAvailable({bool force = false}) async {
    final existingCount = await _db.countIndexedNodes();
    _emitStatus(
      _status.copyWith(
        isSyncing: true,
        indexedCount: existingCount,
        lastMessage: '正在检查目录清单...',
      ),
    );

    final mirror = await _healthManager.selectActiveMirror();
    final etag = force ? null : await _db.getMeta('manifest_etag');
    final result = await _source.tryLoadManifest(
      mirrorBase: mirror,
      ifNoneMatch: etag,
    );

    switch (result.status) {
      case ManifestLoadStatus.updated:
        final companions = result.nodes.map(_toCompanion).toList();
        await _db.replaceFullTree(companions);
        if (result.etag != null && result.etag!.isNotEmpty) {
          await _db.setMeta('manifest_etag', result.etag!);
        }
        final now = DateTime.now();
        await _db.setMeta('manifest_synced_at', now.toIso8601String());
        _emitStatus(
          CatalogSyncStatus(
            mode: CatalogMode.treeManifest,
            indexedCount: companions.length,
            isSyncing: false,
            lastMessage: '已通过静态清单同步 ${companions.length} 条索引',
            lastSyncedAt: now,
          ),
        );
        return CatalogMode.treeManifest;

      case ManifestLoadStatus.notModified:
        final now = DateTime.now();
        _emitStatus(
          CatalogSyncStatus(
            mode: CatalogMode.treeManifest,
            indexedCount: existingCount,
            isSyncing: false,
            lastMessage: '本地静态清单已是最新 (304)',
            lastSyncedAt: now,
          ),
        );
        return CatalogMode.treeManifest;

      case ManifestLoadStatus.notFound:
      case ManifestLoadStatus.failed:
        _emitStatus(
          CatalogSyncStatus(
            mode: CatalogMode.openListOnDemand,
            indexedCount: existingCount,
            isSyncing: false,
            lastMessage:
                result.errorMessage ?? '静态清单不可用，已切换为按需目录加载 (SWR)',
            lastSyncedAt: _status.lastSyncedAt,
          ),
        );
        return CatalogMode.openListOnDemand;
    }
  }

  Stream<List<FsNode>> watchDirectory(String path) {
    final normalized = normalizeLogicalPath(path);
    return _db.watchDirectoryChildren(normalized);
  }

  Future<List<FsNode>> getCachedDirectory(String path) {
    final normalized = normalizeLogicalPath(path);
    return _db.getDirectoryChildren(normalized);
  }

  /// SWR 刷新单层目录：
  /// - 立即返回已有缓存（若仍在 TTL 内且非强制刷新）；
  /// - 后台或按需发起一次单层只读请求，顺手沉淀进 FTS5 索引库。
  Future<List<FsNode>> refreshDirectory(
    String path, {
    bool force = false,
  }) async {
    final normalized = normalizeLogicalPath(path);
    final inFlight = _inFlightDirs[normalized];
    if (inFlight != null) {
      return inFlight;
    }

    if (!force) {
      final cached = await _db.getDirectoryChildren(normalized);
      final syncedAtStr = await _db.getMeta('dir_sync_$normalized');
      final syncedAt = syncedAtStr != null ? DateTime.tryParse(syncedAtStr) : null;
      if (cached.isNotEmpty &&
          syncedAt != null &&
          DateTime.now().difference(syncedAt) < _swrTtl) {
        return cached;
      }
    }

    final future = _fetchAndStoreDirectory(normalized);
    _inFlightDirs[normalized] = future;
    try {
      return await future;
    } finally {
      _inFlightDirs.remove(normalized);
    }
  }

  Future<List<FsNode>> _fetchAndStoreDirectory(String normalized) async {
    final nodes = await _source.fetchDirectory(normalized);
    final companions = nodes.map(_toCompanion).toList();
    await _db.replaceDirectoryChildren(normalized, companions);
    await _db.setMeta('dir_sync_$normalized', DateTime.now().toIso8601String());
    final count = await _db.countIndexedNodes();
    _emitStatus(_status.copyWith(indexedCount: count));
    return _db.getDirectoryChildren(normalized);
  }

  /// 仅用于用户显式点击「下载整科目录」时的受控 BFS 遍历（单线程经节流源列举）。
  Future<List<FsNode>> collectFilesRecursively(
    String rootDirPath, {
    bool Function()? isCanceled,
  }) async {
    final root = normalizeLogicalPath(rootDirPath);
    final queue = <String>[root];
    final visited = <String>{};
    final files = <FsNode>[];

    while (queue.isNotEmpty) {
      if (isCanceled?.call() == true) {
        break;
      }
      final currentDir = queue.removeAt(0);
      if (!visited.add(currentDir)) continue;

      final children = await refreshDirectory(currentDir);
      for (final node in children) {
        if (isCanceled?.call() == true) break;
        if (node.isDir) {
          queue.add(node.path);
        } else {
          files.add(node);
        }
      }
    }

    return files;
  }

  FsNodesCompanion _toCompanion(CatalogNodeInput node) {
    final pinyinSource = node.subject.isNotEmpty && node.parentPath != '/'
        ? '${node.subject} ${node.name}'
        : node.name;
    final keys = buildPinyinKeys(pinyinSource);

    return FsNodesCompanion.insert(
      path: node.path,
      parentPath: node.parentPath,
      name: node.name,
      size: Value(node.size),
      modified: Value(node.modified),
      isDir: Value(node.isDir),
      subject: Value(node.subject),
      ext: Value(node.ext),
      fingerprint: Value(node.fingerprint),
      hashInfo: Value(node.hashInfo),
      companionPdfPath: Value(node.companionPdfPath),
      pinyinFull: Value(keys.full),
      pinyinAbbr: Value(keys.abbr),
      cachedAt: DateTime.now(),
    );
  }

  void dispose() {
    _statusController.close();
  }
}
