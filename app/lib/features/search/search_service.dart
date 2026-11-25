import 'package:drift/drift.dart';

import '../../core/network/mirror_path.dart';
import '../../core/network/openlist_client.dart';
import '../../core/storage/app_database.dart';
import '../../core/storage/storage_manager.dart';
import '../../core/utils/format_utils.dart';
import '../../core/utils/pinyin_utils.dart';

class SearchResultItem {
  const SearchResultItem({
    required this.node,
    required this.isOffline,
    required this.isPreviewCached,
    required this.source,
  });

  final FsNode node;
  final bool isOffline;
  final bool isPreviewCached;
  final String source; // 'local' | 'remote'
}

/// 本地 SQLite FTS5 (`trigram`) + 短词/拼音 `LIKE` 混合检索引擎，并支持 OpenList `/api/fs/search` 兜底。
class SearchService {
  SearchService({
    required AppDatabase database,
    required OpenListClient openListClient,
  }) : _db = database,
       _client = openListClient;

  final AppDatabase _db;
  final OpenListClient _client;

  /// 本地毫秒级检索：
  /// - 长度 >= 3 的词条走 `fs_nodes_fts MATCH`（`trigram` 倒排索引）；
  /// - 长度 1~2 的短词（如 `"高数"`、`"gs"`）自动路由 `LIKE` 匹配名称、路径及拼音字段；
  /// - 多关键词按空格拆词做 `AND` 组合匹配。
  Future<List<SearchResultItem>> searchLocal(
    String rawQuery, {
    String? subjectFilter,
    bool onlyOffline = false,
    int limit = 100,
  }) async {
    final tokens = rawQuery
        .trim()
        .split(RegExp(r'\s+'))
        .where((t) => t.isNotEmpty)
        .toList();

    if (tokens.isEmpty &&
        (subjectFilter == null || subjectFilter.isEmpty) &&
        !onlyOffline) {
      return const <SearchResultItem>[];
    }

    final whereClauses = <String>[];
    final variables = <Variable<Object>>[];

    if (subjectFilter != null && subjectFilter.isNotEmpty) {
      whereClauses.add('n.subject = ?');
      variables.add(Variable.withString(subjectFilter));
    }

    if (onlyOffline) {
      whereClauses.add("cf.tier = 'offline'");
    }

    for (final token in tokens) {
      final lower = token.toLowerCase();
      final runeCount = lower.runes.length;
      if (runeCount >= 3) {
        final escapedFts = _escapeFtsLiteral(lower);
        whereClauses.add(
          'n.path IN (SELECT path FROM fs_nodes_fts WHERE fs_nodes_fts MATCH ?)',
        );
        variables.add(Variable.withString(escapedFts));
      } else {
        final likePattern = '%${_escapeLikePattern(lower)}%';
        whereClauses.add(
          "(LOWER(n.name) LIKE ? ESCAPE '\\' "
          "OR LOWER(n.path) LIKE ? ESCAPE '\\' "
          "OR n.pinyin_abbr LIKE ? ESCAPE '\\' "
          "OR n.pinyin_full LIKE ? ESCAPE '\\')",
        );
        variables.addAll(<Variable<Object>>[
          Variable.withString(likePattern),
          Variable.withString(likePattern),
          Variable.withString(likePattern),
          Variable.withString(likePattern),
        ]);
      }
    }

    final whereSql = whereClauses.isEmpty
        ? ''
        : 'WHERE ${whereClauses.join(' AND ')}';

    final sql = '''
SELECT
  n.*,
  cf.tier AS cache_tier
FROM fs_nodes n
LEFT JOIN cached_files cf ON cf.remote_path = n.path
$whereSql
ORDER BY n.is_dir ASC, LENGTH(n.path) ASC, n.name ASC
LIMIT ?
''';

    variables.add(Variable.withInt(limit));

    final rows = await _db
        .customSelect(
          sql,
          variables: variables,
          readsFrom: <TableInfo<Table, Object?>>{_db.fsNodes, _db.cachedFiles},
        )
        .get();

    return rows.map((row) {
      final node = _db.fsNodes.map(row.data);
      final tier = row.readNullable<String>('cache_tier');
      return SearchResultItem(
        node: node,
        isOffline: tier == StorageTierConstants.offline,
        isPreviewCached: tier == StorageTierConstants.preview,
        source: 'local',
      );
    }).toList();
  }

  /// 远程 OpenList 搜索兜底，并把命中条目顺手写入本地索引。
  Future<List<SearchResultItem>> searchRemote(
    String rawQuery, {
    String parent = '/',
    int page = 1,
    int perPage = 50,
  }) async {
    final trimmed = rawQuery.trim();
    if (trimmed.isEmpty) {
      return const <SearchResultItem>[];
    }

    final remoteItems = await _client.searchRemote(
      keywords: trimmed,
      parent: parent,
      page: page,
      perPage: perPage,
    );

    final companions = <FsNodesCompanion>[];
    final paths = <String>[];
    for (final item in remoteItems) {
      if (item.name.isEmpty) continue;
      final itemParent = (item.parentPath != null && item.parentPath!.isNotEmpty)
          ? normalizeLogicalPath(item.parentPath!)
          : normalizeLogicalPath(parent);
      final fullPath = joinLogicalPath(itemParent, item.name);
      final subject = extractSubject(fullPath);
      final keys = buildPinyinKeys('$subject ${item.name}');
      final fp = StorageManager.computeFingerprint(
        size: item.size,
        modified: item.modified,
        hashInfo: item.hashInfoRaw,
      );

      paths.add(fullPath);
      companions.add(
        FsNodesCompanion.insert(
          path: fullPath,
          parentPath: itemParent,
          name: item.name,
          size: Value(item.size),
          modified: Value(item.modified),
          isDir: Value(item.isDir),
          subject: Value(subject),
          ext: Value(item.isDir ? '' : extractExtension(item.name)),
          fingerprint: Value(fp),
          hashInfo: Value(item.hashInfoRaw),
          pinyinFull: Value(keys.full),
          pinyinAbbr: Value(keys.abbr),
          cachedAt: DateTime.now(),
        ),
      );
    }

    if (companions.isNotEmpty) {
      await _db.upsertFsNodesWithFts(companions);
    }

    final cachedRows = await _db.select(_db.cachedFiles).get();
    final cacheByPath = <String, String>{
      for (final c in cachedRows) c.remotePath: c.tier,
    };

    final results = <SearchResultItem>[];
    for (final path in paths) {
      final node = await _db.getNodeByPath(path);
      if (node == null) continue;
      final tier = cacheByPath[path];
      results.add(
        SearchResultItem(
          node: node,
          isOffline: tier == StorageTierConstants.offline,
          isPreviewCached: tier == StorageTierConstants.preview,
          source: 'remote',
        ),
      );
    }
    return results;
  }

  static String _escapeFtsLiteral(String term) {
    final doubled = term.replaceAll('"', '""');
    return '"$doubled"';
  }

  static String _escapeLikePattern(String term) {
    return term
        .replaceAll(r'\', r'\\')
        .replaceAll('%', r'\%')
        .replaceAll('_', r'\_');
  }
}
