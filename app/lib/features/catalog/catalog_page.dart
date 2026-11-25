import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/config/app_config.dart';
import '../../core/network/mirror_path.dart';
import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/storage/storage_manager.dart';
import '../../core/utils/format_utils.dart';
import '../downloads/download_models.dart';
import '../reader/file_opener.dart';

class CatalogPage extends ConsumerStatefulWidget {
  const CatalogPage({super.key});

  @override
  ConsumerState<CatalogPage> createState() => _CatalogPageState();
}

class _CatalogPageState extends ConsumerState<CatalogPage> {
  bool _refreshing = false;
  String? _loadError;
  String? _lastTriggeredPath;

  Future<void> _loadCurrentPath(String path, {bool force = false}) async {
    if (!mounted) return;
    setState(() {
      _refreshing = true;
      _loadError = null;
    });
    try {
      await ref
          .read(catalogRepositoryProvider)
          .refreshDirectory(path, force: force);
    } catch (e) {
      if (mounted) {
        setState(() => _loadError = '刷新目录失败：$e（如有本地缓存仍可继续浏览）');
      }
    } finally {
      if (mounted) {
        setState(() => _refreshing = false);
      }
    }
  }

  void _openDirectory(String path) {
    final normalized = normalizeLogicalPath(path);
    ref.read(selectedCatalogPathProvider.notifier).setPath(normalized);
    ref.read(selectedDetailNodeProvider.notifier).select(null);
    _lastTriggeredPath = normalized;
    _loadCurrentPath(normalized);
  }

  Future<void> _downloadSingleOffline(FsNode node) async {
    await ref.read(authServiceProvider).ensureFreshTokenBeforeBatch();
    await ref.read(downloadEngineProvider).enqueueDownload(
          remotePath: node.path,
          fileName: node.name,
          subject: node.subject,
          expectedSize: node.size,
          tier: StorageTierConstants.offline,
          modified: node.modified?.toUtc().toIso8601String(),
          fingerprint: node.fingerprint,
          priority: DownloadPriority.normal,
        );
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已加入离线队列：${node.name}')),
      );
    }
  }

  Future<void> _downloadDirectoryOffline(FsNode dirNode) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('下载整目录「${dirNode.name}」'),
        content: const Text(
          '将按节流规则逐层列举目录内资料并加入 L3 离线队列（全局并发上限 3，支持断点续传）。是否开始？',
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(ctx).pop(true),
            child: const Text('开始入队'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;

    await ref.read(authServiceProvider).ensureFreshTokenBeforeBatch();
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text('正在收集「${dirNode.name}」文件清单并加入下载队列...')),
    );
    final count = await ref.read(downloadEngineProvider).enqueueDirectory(
          ref.read(catalogRepositoryProvider),
          dirNode.path,
        );
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已将「${dirNode.name}」下 $count 份文件加入离线队列')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final currentPath = ref.watch(selectedCatalogPathProvider);
    if (_lastTriggeredPath != currentPath) {
      _lastTriggeredPath = currentPath;
      Future<void>.microtask(() => _loadCurrentPath(currentPath));
    }

    final childrenAsync = ref.watch(directoryChildrenProvider(currentPath));
    final cachedList = ref.watch(cachedFilesProvider).value ?? const <CachedFile>[];
    final cachedMap = <String, CachedFile>{
      for (final c in cachedList) c.remotePath: c,
    };
    final favs = ref.watch(favoritesProvider).value ?? const <Favorite>[];
    final favPaths = favs.map((f) => f.remotePath).toSet();
    final syncStatus = ref.watch(catalogSyncStatusProvider).value;
    final selectedDetail = ref.watch(selectedDetailNodeProvider);
    final isWide = MediaQuery.sizeOf(context).width >= AppConfig.wideLayoutBreakpoint;

    final listPane = Column(
      children: <Widget>[
        _BreadcrumbBar(
          currentPath: currentPath,
          onSelectPath: _openDirectory,
        ),
        if (_refreshing || syncStatus?.isSyncing == true)
          const LinearProgressIndicator(),
        if (_loadError != null)
          MaterialBanner(
            content: Text(_loadError!),
            actions: <Widget>[
              TextButton(
                onPressed: () => _loadCurrentPath(currentPath, force: true),
                child: const Text('重试'),
              ),
              TextButton(
                onPressed: () => setState(() => _loadError = null),
                child: const Text('忽略'),
              ),
            ],
          ),
        Expanded(
          child: childrenAsync.when(
            loading: () => const Center(child: CircularProgressIndicator()),
            error: (e, _) => Center(child: Text('读取本地缓存出错：$e')),
            data: (nodes) {
              if (nodes.isEmpty) {
                return Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: <Widget>[
                      Text(_refreshing ? '正在拉取目录内容...' : '该目录暂无缓存或文件'),
                      const SizedBox(height: 8),
                      if (!_refreshing)
                        FilledButton.tonalIcon(
                          onPressed: () => _loadCurrentPath(currentPath, force: true),
                          icon: const Icon(Icons.refresh),
                          label: const Text('重新拉取'),
                        ),
                    ],
                  ),
                );
              }

              return RefreshIndicator(
                onRefresh: () => _loadCurrentPath(currentPath, force: true),
                child: ListView.separated(
                  itemCount: nodes.length,
                  separatorBuilder: (_, _) => const Divider(height: 1),
                  itemBuilder: (ctx, index) {
                    final node = nodes[index];
                    final cached = cachedMap[node.path];
                    final isFav = favPaths.contains(node.path);
                    final isSelected = isWide && selectedDetail?.path == node.path;

                    return _CatalogNodeTile(
                      node: node,
                      cached: cached,
                      isFavorite: isFav,
                      isSelected: isSelected,
                      onTap: () {
                        if (isWide) {
                          ref.read(selectedDetailNodeProvider.notifier).select(node);
                          if (node.isDir) {
                            _openDirectory(node.path);
                          }
                        } else {
                          if (node.isDir) {
                            _openDirectory(node.path);
                          } else {
                            FileOpener.openNode(ctx, ref, node);
                          }
                        }
                      },
                      onDoubleTap: node.isDir
                          ? null
                          : () => FileOpener.openNode(ctx, ref, node),
                      onOpen: () => FileOpener.openNode(ctx, ref, node),
                      onOfflineDownload: () => node.isDir
                          ? _downloadDirectoryOffline(node)
                          : _downloadSingleOffline(node),
                      onToggleFavorite: () => ref
                          .read(appDatabaseProvider)
                          .toggleFavorite(
                            remotePath: node.path,
                            name: node.name,
                            isDir: node.isDir,
                            subject: node.subject,
                            size: node.size,
                          ),
                      onShareLink: (anchorCtx) => ref
                          .read(shareExportServiceProvider)
                          .shareResourceLink(
                            anchorCtx,
                            logicalPath: node.path,
                            displayName: node.name,
                          ),
                    );
                  },
                ),
              );
            },
          ),
        ),
      ],
    );

    return Scaffold(
      appBar: AppBar(
        leading: currentPath != '/'
            ? IconButton(
                tooltip: '返回上级目录',
                onPressed: () => _openDirectory(extractParentPath(currentPath)),
                icon: const Icon(Icons.arrow_back),
              )
            : null,
        title: Text(
          currentPath == '/' ? '云上杂货铺 · 学科资料库' : extractName(currentPath),
        ),
        actions: <Widget>[
          IconButton(
            tooltip: '检查静态清单 / 刷新',
            onPressed: () => _loadCurrentPath(currentPath, force: true),
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: isWide
          ? Row(
              children: <Widget>[
                Expanded(flex: 5, child: listPane),
                const VerticalDivider(width: 1),
                Expanded(
                  flex: 4,
                  child: _DetailInspectorPane(
                    node: selectedDetail,
                    cached: selectedDetail == null
                        ? null
                        : cachedMap[selectedDetail.path],
                    isFavorite: selectedDetail != null &&
                        favPaths.contains(selectedDetail.path),
                    onOpen: (n) => FileOpener.openNode(context, ref, n),
                    onOfflineDownload: (n) => n.isDir
                        ? _downloadDirectoryOffline(n)
                        : _downloadSingleOffline(n),
                  ),
                ),
              ],
            )
          : listPane,
    );
  }
}

class _BreadcrumbBar extends StatelessWidget {
  const _BreadcrumbBar({
    required this.currentPath,
    required this.onSelectPath,
  });

  final String currentPath;
  final void Function(String path) onSelectPath;

  @override
  Widget build(BuildContext context) {
    final segments = currentPath == '/'
        ? const <String>[]
        : currentPath.substring(1).split('/');

    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
      color: Theme.of(context).colorScheme.surfaceContainerLow,
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        child: Row(
          children: <Widget>[
            ActionChip(
              avatar: const Icon(Icons.home_outlined, size: 16),
              label: const Text('48学科根目录'),
              onPressed: () => onSelectPath('/'),
            ),
            for (var i = 0; i < segments.length; i++) ...<Widget>[
              const Padding(
                padding: EdgeInsets.symmetric(horizontal: 4),
                child: Icon(Icons.chevron_right, size: 16),
              ),
              ActionChip(
                label: Text(segments[i]),
                onPressed: () {
                  final target = '/${segments.sublist(0, i + 1).join('/')}';
                  onSelectPath(target);
                },
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _CatalogNodeTile extends StatelessWidget {
  const _CatalogNodeTile({
    required this.node,
    required this.cached,
    required this.isFavorite,
    required this.isSelected,
    required this.onTap,
    required this.onOpen,
    required this.onOfflineDownload,
    required this.onToggleFavorite,
    required this.onShareLink,
    this.onDoubleTap,
  });

  final FsNode node;
  final CachedFile? cached;
  final bool isFavorite;
  final bool isSelected;
  final VoidCallback onTap;
  final VoidCallback? onDoubleTap;
  final VoidCallback onOpen;
  final VoidCallback onOfflineDownload;
  final VoidCallback onToggleFavorite;
  final void Function(BuildContext anchorContext) onShareLink;

  @override
  Widget build(BuildContext context) {
    final category = classifyFileCategory(node.name);
    final icon = node.isDir
        ? Icons.folder
        : switch (category) {
            FileCategory.pdf => Icons.picture_as_pdf,
            FileCategory.office => Icons.description,
            FileCategory.image => Icons.image,
            FileCategory.archive => Icons.folder_zip,
            _ => Icons.insert_drive_file,
          };

    final subtitleParts = <String>[
      if (!node.isDir) formatBytes(node.size),
      if (node.modified != null) formatDateTimeShort(node.modified),
      if (cached?.tier == StorageTierConstants.offline) '已离线',
      if (cached?.tier == StorageTierConstants.preview) '已缓存',
      if (cached?.remoteHasUpdate == true) '远端有更新',
      if (node.companionPdfPath != null && node.companionPdfPath!.isNotEmpty)
        '含伴生PDF',
    ];

    return InkWell(
      onDoubleTap: onDoubleTap,
      child: ListTile(
        selected: isSelected,
        leading: Icon(
          icon,
          color: node.isDir
              ? Theme.of(context).colorScheme.primary
              : (category == FileCategory.pdf ? Colors.redAccent : null),
        ),
        title: Text(node.name),
        subtitle: Text(
          subtitleParts.isEmpty ? '点击浏览学科资料' : subtitleParts.join(' · '),
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
        ),
        onTap: onTap,
        trailing: Wrap(
          spacing: 2,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: <Widget>[
            if (isFavorite)
              const Icon(Icons.star, size: 18, color: Colors.amber),
            PopupMenuButton<String>(
              onSelected: (action) {
                switch (action) {
                  case 'open':
                    onOpen();
                  case 'offline':
                    onOfflineDownload();
                  case 'fav':
                    onToggleFavorite();
                  case 'share':
                    onShareLink(context);
                }
              },
              itemBuilder: (_) => <PopupMenuEntry<String>>[
                if (!node.isDir)
                  const PopupMenuItem<String>(
                    value: 'open',
                    child: Text('立即阅读 / 查看'),
                  ),
                PopupMenuItem<String>(
                  value: 'offline',
                  child: Text(
                    node.isDir
                        ? '下载整目录到离线库'
                        : (cached?.remoteHasUpdate == true
                            ? '更新离线版本'
                            : '下载到离线库 (L3)'),
                  ),
                ),
                PopupMenuItem<String>(
                  value: 'fav',
                  child: Text(isFavorite ? '取消收藏' : '加入收藏夹'),
                ),
                const PopupMenuItem<String>(
                  value: 'share',
                  child: Text('分享无 sign 链接'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _DetailInspectorPane extends ConsumerWidget {
  const _DetailInspectorPane({
    required this.node,
    required this.cached,
    required this.isFavorite,
    required this.onOpen,
    required this.onOfflineDownload,
  });

  final FsNode? node;
  final CachedFile? cached;
  final bool isFavorite;
  final void Function(FsNode node) onOpen;
  final void Function(FsNode node) onOfflineDownload;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (node == null) {
      return const Center(
        child: Padding(
          padding: EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: <Widget>[
              Icon(Icons.menu_book_outlined, size: 48),
              SizedBox(height: 12),
              Text('在左侧选择文件或课程目录，即可在此预览详情与快速操作'),
            ],
          ),
        ),
      );
    }

    final n = node!;
    return Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(n.name, style: Theme.of(context).textTheme.headlineSmall),
          const SizedBox(height: 8),
          Text('路径：${n.path}', style: Theme.of(context).textTheme.bodySmall),
          const SizedBox(height: 12),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: <Widget>[
              Chip(label: Text(n.subject.isEmpty ? '根目录' : n.subject)),
              if (!n.isDir) Chip(label: Text(formatBytes(n.size))),
              if (cached != null)
                Chip(
                  label: Text(
                    cached!.tier == StorageTierConstants.offline
                        ? (cached!.remoteHasUpdate ? 'L3离线 (远端有更新)' : 'L3 显式离线')
                        : 'L2 临时缓存',
                  ),
                ),
              if (n.companionPdfPath != null && n.companionPdfPath!.isNotEmpty)
                const Chip(label: Text('已有伴生 PDF')),
            ],
          ),
          const SizedBox(height: 20),
          Wrap(
            spacing: 10,
            runSpacing: 10,
            children: <Widget>[
              if (!n.isDir)
                FilledButton.icon(
                  onPressed: () => onOpen(n),
                  icon: const Icon(Icons.menu_book),
                  label: const Text('立即阅读 / 打开'),
                ),
              FilledButton.tonalIcon(
                onPressed: () => onOfflineDownload(n),
                icon: const Icon(Icons.download_for_offline),
                label: Text(
                  n.isDir
                      ? '下载整目录'
                      : (cached?.remoteHasUpdate == true ? '更新离线版' : '离线保存 (L3)'),
                ),
              ),
              OutlinedButton.icon(
                onPressed: () => ref.read(appDatabaseProvider).toggleFavorite(
                      remotePath: n.path,
                      name: n.name,
                      isDir: n.isDir,
                      subject: n.subject,
                      size: n.size,
                    ),
                icon: Icon(isFavorite ? Icons.star : Icons.star_border),
                label: Text(isFavorite ? '已收藏' : '收藏'),
              ),
              if (cached != null)
                Builder(
                  builder: (btnCtx) => OutlinedButton.icon(
                    onPressed: () => ref.read(shareExportServiceProvider).shareFileSafe(
                          btnCtx,
                          localPath: cached!.localPath,
                          originalFileName: n.name,
                        ),
                    icon: const Icon(Icons.ios_share),
                    label: const Text('发送到其他应用'),
                  ),
                ),
              Builder(
                builder: (btnCtx) => OutlinedButton.icon(
                  onPressed: () => ref.read(shareExportServiceProvider).shareResourceLink(
                        btnCtx,
                        logicalPath: n.path,
                        displayName: n.name,
                      ),
                  icon: const Icon(Icons.link),
                  label: const Text('分享链接'),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }
}
