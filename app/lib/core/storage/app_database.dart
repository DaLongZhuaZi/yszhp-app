import 'dart:io';

import 'package:drift/drift.dart';
import 'package:drift/native.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';

part 'app_database.g.dart';

class FsNodes extends Table {
  TextColumn get path => text()();
  TextColumn get parentPath => text()();
  TextColumn get name => text()();
  IntColumn get size => integer().withDefault(const Constant(0))();
  DateTimeColumn get modified => dateTime().nullable()();
  BoolColumn get isDir => boolean().withDefault(const Constant(false))();
  TextColumn get subject => text().withDefault(const Constant(''))();
  TextColumn get ext => text().withDefault(const Constant(''))();
  TextColumn get fingerprint => text().withDefault(const Constant(''))();
  TextColumn get hashInfo => text().withDefault(const Constant(''))();
  TextColumn get companionPdfPath => text().nullable()();
  TextColumn get pinyinFull => text().withDefault(const Constant(''))();
  TextColumn get pinyinAbbr => text().withDefault(const Constant(''))();
  DateTimeColumn get cachedAt => dateTime()();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{path};
}

class CachedFiles extends Table {
  TextColumn get remotePath => text()();
  TextColumn get localPath => text()();
  TextColumn get tier => text()(); // 'preview' | 'offline'
  TextColumn get subject => text().withDefault(const Constant(''))();
  IntColumn get sizeBytes => integer().withDefault(const Constant(0))();
  TextColumn get fingerprint => text().withDefault(const Constant(''))();
  DateTimeColumn get lastAccessedAt => dateTime()();
  BoolColumn get remoteHasUpdate =>
      boolean().withDefault(const Constant(false))();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{remotePath};
}

class DownloadTasks extends Table {
  TextColumn get id => text()();
  TextColumn get remotePath => text()();
  TextColumn get fileName => text()();
  TextColumn get subject => text().withDefault(const Constant(''))();
  TextColumn get tier => text()(); // 'preview' | 'offline'
  TextColumn get status => text()(); // queued | running | paused | completed | failed | canceled
  IntColumn get priority => integer().withDefault(const Constant(1))(); // 0 urgent, 1 normal
  IntColumn get expectedSize => integer().withDefault(const Constant(0))();
  IntColumn get downloadedBytes => integer().withDefault(const Constant(0))();
  TextColumn get etag => text().nullable()();
  TextColumn get modified => text().nullable()();
  TextColumn get localPath => text()();
  TextColumn get partPath => text()();
  TextColumn get activeMirror => text().withDefault(const Constant(''))();
  IntColumn get retryCount => integer().withDefault(const Constant(0))();
  TextColumn get errorMessage => text().nullable()();
  DateTimeColumn get createdAt => dateTime()();
  DateTimeColumn get updatedAt => dateTime()();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{id};
}

class Favorites extends Table {
  TextColumn get remotePath => text()();
  TextColumn get name => text()();
  BoolColumn get isDir => boolean().withDefault(const Constant(false))();
  TextColumn get subject => text().withDefault(const Constant(''))();
  IntColumn get size => integer().withDefault(const Constant(0))();
  DateTimeColumn get createdAt => dateTime()();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{remotePath};
}

class RecentItems extends Table {
  TextColumn get remotePath => text()();
  TextColumn get name => text()();
  TextColumn get subject => text().withDefault(const Constant(''))();
  IntColumn get size => integer().withDefault(const Constant(0))();
  TextColumn get ext => text().withDefault(const Constant(''))();
  DateTimeColumn get lastOpenedAt => dateTime()();
  IntColumn get lastPage => integer().withDefault(const Constant(1))();
  IntColumn get totalPages => integer().withDefault(const Constant(0))();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{remotePath};
}

class ReadingProgress extends Table {
  TextColumn get remotePath => text()();
  IntColumn get lastPage => integer().withDefault(const Constant(1))();
  IntColumn get totalPages => integer().withDefault(const Constant(0))();
  DateTimeColumn get updatedAt => dateTime()();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{remotePath};
}

class SyncMeta extends Table {
  TextColumn get key => text()();
  TextColumn get value => text()();
  DateTimeColumn get updatedAt => dateTime()();

  @override
  Set<Column<Object>> get primaryKey => <Column<Object>>{key};
}

@DriftDatabase(
  tables: <Type>[
    FsNodes,
    CachedFiles,
    DownloadTasks,
    Favorites,
    RecentItems,
    ReadingProgress,
    SyncMeta,
  ],
)
class AppDatabase extends _$AppDatabase {
  AppDatabase([QueryExecutor? executor])
    : super(executor ?? _openDefaultConnection());

  @override
  int get schemaVersion => 1;

  @override
  MigrationStrategy get migration => MigrationStrategy(
    onCreate: (Migrator m) async {
      await m.createAll();
      await _createFtsAndIndexes();
    },
    onUpgrade: (Migrator m, int from, int to) async {
      await _createFtsAndIndexes();
    },
  );

  static QueryExecutor _openDefaultConnection() {
    return LazyDatabase(() async {
      final supportDir = await getApplicationSupportDirectory();
      final dbDir = Directory(p.join(supportDir.path, 'db'));
      await dbDir.create(recursive: true);
      final file = File(p.join(dbDir.path, 'yszhp.sqlite'));
      return NativeDatabase.createInBackground(file);
    });
  }

  Future<void> _createFtsAndIndexes() async {
    await customStatement(
      '''
      CREATE VIRTUAL TABLE IF NOT EXISTS fs_nodes_fts USING fts5(
        path UNINDEXED,
        name,
        subject,
        pinyin_full,
        pinyin_abbr,
        tokenize='trigram'
      )
      ''',
    );
    await customStatement(
      'CREATE INDEX IF NOT EXISTS idx_fs_nodes_parent ON fs_nodes(parent_path)',
    );
    await customStatement(
      'CREATE INDEX IF NOT EXISTS idx_fs_nodes_subject ON fs_nodes(subject)',
    );
    await customStatement(
      'CREATE INDEX IF NOT EXISTS idx_cached_files_tier_lru ON cached_files(tier, last_accessed_at)',
    );
    await customStatement(
      'CREATE INDEX IF NOT EXISTS idx_download_tasks_status ON download_tasks(status, priority, created_at)',
    );
  }

  /// 监听指定目录子节点（目录优先，随后按文件名排序）。
  Stream<List<FsNode>> watchDirectoryChildren(String parentPath) {
    return (select(fsNodes)
          ..where((t) => t.parentPath.equals(parentPath))
          ..orderBy(<OrderingTerm Function(FsNodes)>[
            (t) => OrderingTerm.desc(t.isDir),
            (t) => OrderingTerm.asc(t.name),
          ]))
        .watch();
  }

  Future<List<FsNode>> getDirectoryChildren(String parentPath) {
    return (select(fsNodes)
          ..where((t) => t.parentPath.equals(parentPath))
          ..orderBy(<OrderingTerm Function(FsNodes)>[
            (t) => OrderingTerm.desc(t.isDir),
            (t) => OrderingTerm.asc(t.name),
          ]))
        .get();
  }

  Future<FsNode?> getNodeByPath(String path) {
    return (select(fsNodes)..where((t) => t.path.equals(path))).getSingleOrNull();
  }

  /// 批量写入节点并同步更新 FTS5 trigram 虚表。
  Future<void> upsertFsNodesWithFts(List<FsNodesCompanion> entries) async {
    if (entries.isEmpty) return;
    await transaction(() async {
      await batch((b) {
        b.insertAllOnConflictUpdate(fsNodes, entries);
      });
      for (final entry in entries) {
        final pathVal = entry.path.value;
        await customStatement(
          'DELETE FROM fs_nodes_fts WHERE path = ?',
          <Object>[pathVal],
        );
        await customStatement(
          'INSERT INTO fs_nodes_fts(path, name, subject, pinyin_full, pinyin_abbr) VALUES (?, ?, ?, ?, ?)',
          <Object>[
            pathVal,
            entry.name.value,
            entry.subject.present ? entry.subject.value : '',
            entry.pinyinFull.present ? entry.pinyinFull.value : '',
            entry.pinyinAbbr.present ? entry.pinyinAbbr.value : '',
          ],
        );
      }
    });
  }

  /// 用单层列表结果更新目录缓存（SWR），同时比对 L3 离线文件指纹是否变化。
  Future<void> replaceDirectoryChildren(
    String parentPath,
    List<FsNodesCompanion> entries,
  ) async {
    await transaction(() async {
      final existing = await (select(fsNodes)
            ..where((t) => t.parentPath.equals(parentPath)))
          .get();
      final incomingPaths = entries.map((e) => e.path.value).toSet();

      for (final old in existing) {
        if (!incomingPaths.contains(old.path)) {
          await (delete(fsNodes)..where((t) => t.path.equals(old.path))).go();
          await customStatement(
            'DELETE FROM fs_nodes_fts WHERE path = ?',
            <Object>[old.path],
          );
        }
      }

      if (entries.isNotEmpty) {
        await batch((b) {
          b.insertAllOnConflictUpdate(fsNodes, entries);
        });
        for (final entry in entries) {
          final pathVal = entry.path.value;
          await customStatement(
            'DELETE FROM fs_nodes_fts WHERE path = ?',
            <Object>[pathVal],
          );
          await customStatement(
            'INSERT INTO fs_nodes_fts(path, name, subject, pinyin_full, pinyin_abbr) VALUES (?, ?, ?, ?, ?)',
            <Object>[
              pathVal,
              entry.name.value,
              entry.subject.present ? entry.subject.value : '',
              entry.pinyinFull.present ? entry.pinyinFull.value : '',
              entry.pinyinAbbr.present ? entry.pinyinAbbr.value : '',
            ],
          );
        }
      }

      await _markUpdatedOfflineFilesLocked(entries);
    });
  }

  /// 全量替换清单索引（用于 tree-manifest.json.gz 全量重建）。
  Future<void> replaceFullTree(List<FsNodesCompanion> entries) async {
    await transaction(() async {
      await delete(fsNodes).go();
      await customStatement('DELETE FROM fs_nodes_fts');
      if (entries.isNotEmpty) {
        const chunkSize = 400;
        for (var i = 0; i < entries.length; i += chunkSize) {
          final chunk = entries.sublist(
            i,
            i + chunkSize > entries.length ? entries.length : i + chunkSize,
          );
          await batch((b) {
            b.insertAllOnConflictUpdate(fsNodes, chunk);
          });
          for (final entry in chunk) {
            await customStatement(
              'INSERT INTO fs_nodes_fts(path, name, subject, pinyin_full, pinyin_abbr) VALUES (?, ?, ?, ?, ?)',
              <Object>[
                entry.path.value,
                entry.name.value,
                entry.subject.present ? entry.subject.value : '',
                entry.pinyinFull.present ? entry.pinyinFull.value : '',
                entry.pinyinAbbr.present ? entry.pinyinAbbr.value : '',
              ],
            );
          }
        }
      }
      await _markUpdatedOfflineFilesLocked(entries);
    });
  }

  /// 检查远端指纹变化并给 L3 离线库打“远端有更新”角标，绝不自动删除旧离线文件。
  Future<void> _markUpdatedOfflineFilesLocked(
    List<FsNodesCompanion> entries,
  ) async {
    if (entries.isEmpty) return;
    final offlineRows = await (select(cachedFiles)
          ..where((t) => t.tier.equals('offline')))
        .get();
    if (offlineRows.isEmpty) return;

    final byPath = <String, FsNodesCompanion>{
      for (final e in entries) e.path.value: e,
    };

    for (final cached in offlineRows) {
      final latest = byPath[cached.remotePath];
      if (latest == null) continue;
      final newFp = latest.fingerprint.present ? latest.fingerprint.value : '';
      if (newFp.isNotEmpty && cached.fingerprint.isNotEmpty && newFp != cached.fingerprint) {
        await (update(cachedFiles)
              ..where((t) => t.remotePath.equals(cached.remotePath)))
            .write(const CachedFilesCompanion(remoteHasUpdate: Value(true)));
      }
    }
  }

  Future<int> countIndexedNodes() async {
    final row = await customSelect('SELECT COUNT(*) AS c FROM fs_nodes').getSingle();
    return row.read<int>('c');
  }

  Future<List<String>> listDistinctSubjects() async {
    final rows = await customSelect(
      "SELECT DISTINCT subject FROM fs_nodes WHERE subject != '' ORDER BY subject ASC",
    ).get();
    return rows.map((r) => r.read<String>('subject')).toList();
  }

  Future<String?> getMeta(String key) async {
    final row = await (select(syncMeta)..where((t) => t.key.equals(key)))
        .getSingleOrNull();
    return row?.value;
  }

  Future<void> setMeta(String key, String value) async {
    await into(syncMeta).insertOnConflictUpdate(
      SyncMetaCompanion.insert(
        key: key,
        value: value,
        updatedAt: DateTime.now(),
      ),
    );
  }

  // --- 阅读进度 / 最近浏览 / 收藏 ---

  Future<void> saveReadingProgress(
    String remotePath, {
    required int lastPage,
    required int totalPages,
  }) async {
    final now = DateTime.now();
    await transaction(() async {
      await into(readingProgress).insertOnConflictUpdate(
        ReadingProgressCompanion.insert(
          remotePath: remotePath,
          lastPage: Value(lastPage),
          totalPages: Value(totalPages),
          updatedAt: now,
        ),
      );
      await (update(recentItems)
            ..where((t) => t.remotePath.equals(remotePath)))
          .write(
        RecentItemsCompanion(
          lastPage: Value(lastPage),
          totalPages: Value(totalPages),
        ),
      );
    });
  }

  Future<ReadingProgressData?> getReadingProgress(String remotePath) {
    return (select(readingProgress)
          ..where((t) => t.remotePath.equals(remotePath)))
        .getSingleOrNull();
  }

  Future<void> recordRecentOpen({
    required String remotePath,
    required String name,
    required String subject,
    required int size,
    required String ext,
  }) async {
    final prev = await getReadingProgress(remotePath);
    await into(recentItems).insertOnConflictUpdate(
      RecentItemsCompanion.insert(
        remotePath: remotePath,
        name: name,
        subject: Value(subject),
        size: Value(size),
        ext: Value(ext),
        lastOpenedAt: DateTime.now(),
        lastPage: Value(prev?.lastPage ?? 1),
        totalPages: Value(prev?.totalPages ?? 0),
      ),
    );
  }

  Stream<List<RecentItem>> watchRecentItems({int limit = 100}) {
    return (select(recentItems)
          ..orderBy(<OrderingTerm Function(RecentItems)>[
            (t) => OrderingTerm.desc(t.lastOpenedAt),
          ])
          ..limit(limit))
        .watch();
  }

  Future<void> clearRecentItems() => delete(recentItems).go();

  Stream<List<Favorite>> watchFavorites() {
    return (select(favorites)
          ..orderBy(<OrderingTerm Function(Favorites)>[
            (t) => OrderingTerm.desc(t.createdAt),
          ]))
        .watch();
  }

  Stream<bool> watchIsFavorite(String remotePath) {
    return (select(favorites)..where((t) => t.remotePath.equals(remotePath)))
        .watchSingleOrNull()
        .map((row) => row != null);
  }

  Future<bool> toggleFavorite({
    required String remotePath,
    required String name,
    required bool isDir,
    required String subject,
    required int size,
  }) async {
    final existing = await (select(favorites)
          ..where((t) => t.remotePath.equals(remotePath)))
        .getSingleOrNull();
    if (existing != null) {
      await (delete(favorites)..where((t) => t.remotePath.equals(remotePath)))
          .go();
      return false;
    }
    await into(favorites).insertOnConflictUpdate(
      FavoritesCompanion.insert(
        remotePath: remotePath,
        name: name,
        isDir: Value(isDir),
        subject: Value(subject),
        size: Value(size),
        createdAt: DateTime.now(),
      ),
    );
    return true;
  }

  Stream<List<CachedFile>> watchCachedFiles() => select(cachedFiles).watch();

  Stream<List<DownloadTask>> watchDownloadTasks() {
    return (select(downloadTasks)
          ..orderBy(<OrderingTerm Function(DownloadTasks)>[
            (t) => OrderingTerm.asc(t.priority),
            (t) => OrderingTerm.desc(t.createdAt),
          ]))
        .watch();
  }
}
