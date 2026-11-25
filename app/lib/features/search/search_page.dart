import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/utils/format_utils.dart';
import '../reader/file_opener.dart';
import 'search_service.dart';

class SearchPage extends ConsumerStatefulWidget {
  const SearchPage({super.key});

  @override
  ConsumerState<SearchPage> createState() => _SearchPageState();
}

class _SearchPageState extends ConsumerState<SearchPage> {
  final _queryController = TextEditingController();
  Timer? _debounce;
  String? _subjectFilter;
  bool _onlyOffline = false;
  bool _useRemote = false;
  bool _searching = false;
  int? _elapsedMs;
  String? _errorMessage;
  List<SearchResultItem> _results = const <SearchResultItem>[];
  List<String> _subjects = const <String>[];

  @override
  void initState() {
    super.initState();
    Future<void>.microtask(_loadSubjects);
  }

  @override
  void dispose() {
    _debounce?.cancel();
    _queryController.dispose();
    super.dispose();
  }

  Future<void> _loadSubjects() async {
    final list = await ref.read(appDatabaseProvider).listDistinctSubjects();
    if (mounted) setState(() => _subjects = list);
  }

  void _onQueryChanged(String _) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 120), _runSearch);
  }

  Future<void> _runSearch() async {
    final query = _queryController.text.trim();
    if (!_useRemote &&
        query.isEmpty &&
        (_subjectFilter == null || _subjectFilter!.isEmpty) &&
        !_onlyOffline) {
      setState(() {
        _results = const <SearchResultItem>[];
        _elapsedMs = null;
        _errorMessage = null;
      });
      return;
    }
    if (_useRemote && query.isEmpty) {
      setState(() {
        _results = const <SearchResultItem>[];
        _errorMessage = null;
      });
      return;
    }

    setState(() {
      _searching = true;
      _errorMessage = null;
    });

    final sw = Stopwatch()..start();
    try {
      final service = ref.read(searchServiceProvider);
      final items = _useRemote
          ? await service.searchRemote(
              query,
              parent: (_subjectFilter != null && _subjectFilter!.isNotEmpty)
                  ? '/$_subjectFilter'
                  : '/',
            )
          : await service.searchLocal(
              query,
              subjectFilter: _subjectFilter,
              onlyOffline: _onlyOffline,
            );
      sw.stop();
      if (!mounted) return;
      setState(() {
        _results = items;
        _elapsedMs = sw.elapsedMilliseconds;
        _searching = false;
      });
      await _loadSubjects();
    } catch (e) {
      sw.stop();
      if (!mounted) return;
      setState(() {
        _searching = false;
        _errorMessage = '检索出错：$e';
      });
    }
  }

  Future<void> _syncManifest() async {
    await ref.read(catalogRepositoryProvider).syncManifestIfAvailable(force: true);
    await _loadSubjects();
    await _runSearch();
  }

  @override
  Widget build(BuildContext context) {
    final syncStatus = ref.watch(catalogSyncStatusProvider).value;
    final indexedCount = syncStatus?.indexedCount ?? 0;

    return Scaffold(
      appBar: AppBar(
        title: const Text('搜索资料'),
        actions: <Widget>[
          TextButton.icon(
            onPressed: syncStatus?.isSyncing == true ? null : _syncManifest,
            icon: const Icon(Icons.sync),
            label: Text('索引($indexedCount)'),
          ),
        ],
      ),
      body: Column(
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
            child: TextField(
              controller: _queryController,
              decoration: InputDecoration(
                prefixIcon: const Icon(Icons.search),
                hintText: '输入关键词、空格多词或拼音首字母（如：高数 真题 / gdsx）',
                border: const OutlineInputBorder(),
                suffixIcon: _queryController.text.isNotEmpty
                    ? IconButton(
                        onPressed: () {
                          _queryController.clear();
                          _runSearch();
                        },
                        icon: const Icon(Icons.clear),
                      )
                    : null,
              ),
              onChanged: _onQueryChanged,
              onSubmitted: (_) => _runSearch(),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            child: Wrap(
              spacing: 12,
              runSpacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: <Widget>[
                DropdownButton<String?>(
                  value: _subjectFilter,
                  hint: const Text('全部学科'),
                  items: <DropdownMenuItem<String?>>[
                    const DropdownMenuItem<String?>(
                      value: null,
                      child: Text('全部学科'),
                    ),
                    ..._subjects.map(
                      (s) => DropdownMenuItem<String?>(value: s, child: Text(s)),
                    ),
                  ],
                  onChanged: (val) {
                    setState(() => _subjectFilter = val);
                    _runSearch();
                  },
                ),
                FilterChip(
                  label: const Text('仅看已离线'),
                  selected: _onlyOffline,
                  onSelected: _useRemote
                      ? null
                      : (v) {
                          setState(() => _onlyOffline = v);
                          _runSearch();
                        },
                ),
                FilterChip(
                  label: const Text('联网兜底 (OpenList)'),
                  selected: _useRemote,
                  onSelected: (v) {
                    setState(() => _useRemote = v);
                    _runSearch();
                  },
                ),
                if (_elapsedMs != null)
                  Text(
                    '耗时 ${_elapsedMs}ms · 共 ${_results.length} 条',
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
              ],
            ),
          ),
          if (indexedCount == 0 && !_useRemote)
            Container(
              width: double.infinity,
              margin: const EdgeInsets.fromLTRB(16, 8, 16, 0),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.secondaryContainer,
                borderRadius: BorderRadius.circular(8),
              ),
              child: const Text(
                '本地索引暂为空（浏览过的学科目录会自动沉淀进本地 FTS5 索引；也可切换“联网兜底”直接检索源站）。',
              ),
            ),
          if (_searching) const LinearProgressIndicator(),
          if (_errorMessage != null)
            Padding(
              padding: const EdgeInsets.all(12),
              child: Text(
                _errorMessage!,
                style: TextStyle(color: Theme.of(context).colorScheme.error),
              ),
            ),
          Expanded(
            child: _results.isEmpty
                ? Center(
                    child: Text(
                      _queryController.text.trim().isEmpty &&
                              _subjectFilter == null &&
                              !_onlyOffline
                          ? '输入关键字立即开始搜索'
                          : '未找到匹配资料',
                    ),
                  )
                : ListView.separated(
                    itemCount: _results.length,
                    separatorBuilder: (_, _) => const Divider(height: 1),
                    itemBuilder: (ctx, index) {
                      final item = _results[index];
                      final node = item.node;
                      return ListTile(
                        leading: Icon(
                          node.isDir
                              ? Icons.folder
                              : classifyFileCategory(node.name) == FileCategory.pdf
                                  ? Icons.picture_as_pdf
                                  : Icons.description,
                        ),
                        title: Text(node.name),
                        subtitle: Text(
                          '${node.path}  •  ${node.isDir ? '目录' : formatBytes(node.size)}',
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                        ),
                        trailing: Wrap(
                          spacing: 6,
                          children: <Widget>[
                            if (item.isOffline)
                              const Chip(label: Text('已离线'))
                            else if (item.isPreviewCached)
                              const Chip(label: Text('已缓存')),
                            if (!node.isDir)
                              IconButton(
                                tooltip: '离线下载',
                                icon: const Icon(Icons.download_outlined),
                                onPressed: () => _enqueueOffline(node),
                              ),
                          ],
                        ),
                        onTap: () {
                          if (node.isDir) {
                            ref.read(selectedCatalogPathProvider.notifier).setPath(node.path);
                            context.go('/catalog');
                          } else {
                            FileOpener.openNode(ctx, ref, node);
                          }
                        },
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }

  Future<void> _enqueueOffline(FsNode node) async {
    await ref.read(authServiceProvider).ensureFreshTokenBeforeBatch();
    await ref.read(downloadEngineProvider).enqueueDownload(
          remotePath: node.path,
          fileName: node.name,
          subject: node.subject,
          expectedSize: node.size,
          tier: 'offline',
          modified: node.modified?.toUtc().toIso8601String(),
          fingerprint: node.fingerprint,
        );
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已加入离线队列：${node.name}')),
      );
    }
  }
}
