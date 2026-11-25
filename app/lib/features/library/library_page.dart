import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../core/network/mirror_path.dart';
import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/utils/format_utils.dart';
import '../reader/file_opener.dart';

class LibraryPage extends ConsumerWidget {
  const LibraryPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return DefaultTabController(
      length: 2,
      child: Scaffold(
        appBar: AppBar(
          title: const Text('收藏与最近'),
          bottom: const TabBar(
            tabs: <Tab>[
              Tab(icon: Icon(Icons.star_outline), text: '我的收藏'),
              Tab(icon: Icon(Icons.history), text: '最近浏览'),
            ],
          ),
        ),
        body: const TabBarView(
          children: <Widget>[
            _FavoritesTab(),
            _RecentTab(),
          ],
        ),
      ),
    );
  }
}

class _FavoritesTab extends ConsumerWidget {
  const _FavoritesTab();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final favsAsync = ref.watch(favoritesProvider);
    return favsAsync.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (e, _) => Center(child: Text('加载收藏失败：$e')),
      data: (items) {
        if (items.isEmpty) {
          return const Center(
            child: Text('暂无收藏。可在资料库中收藏常用学科目录或备考讲义。'),
          );
        }
        return ListView.separated(
          itemCount: items.length,
          separatorBuilder: (_, _) => const Divider(height: 1),
          itemBuilder: (ctx, index) {
            final fav = items[index];
            return ListTile(
              leading: Icon(fav.isDir ? Icons.folder : Icons.insert_drive_file),
              title: Text(fav.name),
              subtitle: Text(
                '${fav.subject.isEmpty ? '根目录' : fav.subject}  •  ${fav.remotePath}',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
              trailing: IconButton(
                tooltip: '取消收藏',
                icon: const Icon(Icons.star),
                onPressed: () {
                  ref.read(appDatabaseProvider).toggleFavorite(
                        remotePath: fav.remotePath,
                        name: fav.name,
                        isDir: fav.isDir,
                        subject: fav.subject,
                        size: fav.size,
                      );
                },
              ),
              onTap: () async {
                if (fav.isDir) {
                  ref.read(selectedCatalogPathProvider.notifier).setPath(fav.remotePath);
                  if (ctx.mounted) ctx.go('/catalog');
                } else {
                  final node = await ref
                          .read(appDatabaseProvider)
                          .getNodeByPath(fav.remotePath) ??
                      _syntheticNode(
                        remotePath: fav.remotePath,
                        name: fav.name,
                        subject: fav.subject,
                        size: fav.size,
                      );
                  if (ctx.mounted) {
                    await FileOpener.openNode(ctx, ref, node);
                  }
                }
              },
            );
          },
        );
      },
    );
  }
}

class _RecentTab extends ConsumerWidget {
  const _RecentTab();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final recentAsync = ref.watch(recentItemsProvider);
    return recentAsync.when(
      loading: () => const Center(child: CircularProgressIndicator()),
      error: (e, _) => Center(child: Text('加载最近浏览失败：$e')),
      data: (items) {
        if (items.isEmpty) {
          return const Center(child: Text('暂无最近浏览记录'));
        }
        return Column(
          children: <Widget>[
            Align(
              alignment: Alignment.centerRight,
              child: Padding(
                padding: const EdgeInsets.only(right: 12, top: 4),
                child: TextButton.icon(
                  onPressed: () =>
                      ref.read(appDatabaseProvider).clearRecentItems(),
                  icon: const Icon(Icons.delete_sweep_outlined),
                  label: const Text('清空历史'),
                ),
              ),
            ),
            Expanded(
              child: ListView.separated(
                itemCount: items.length,
                separatorBuilder: (_, _) => const Divider(height: 1),
                itemBuilder: (ctx, index) {
                  final item = items[index];
                  final pageText = item.totalPages > 0
                      ? '上次读到第 ${item.lastPage}/${item.totalPages} 页'
                      : '打开于 ${formatDateTimeShort(item.lastOpenedAt)}';
                  return ListTile(
                    leading: Icon(
                      item.ext == 'pdf'
                          ? Icons.picture_as_pdf
                          : Icons.description,
                    ),
                    title: Text(item.name),
                    subtitle: Text(
                      '${item.subject.isEmpty ? '根目录' : item.subject}  •  $pageText',
                    ),
                    trailing: const Icon(Icons.chevron_right),
                    onTap: () async {
                      final node = await ref
                              .read(appDatabaseProvider)
                              .getNodeByPath(item.remotePath) ??
                          _syntheticNode(
                            remotePath: item.remotePath,
                            name: item.name,
                            subject: item.subject,
                            size: item.size,
                          );
                      if (ctx.mounted) {
                        await FileOpener.openNode(ctx, ref, node);
                      }
                    },
                  );
                },
              ),
            ),
          ],
        );
      },
    );
  }
}

FsNode _syntheticNode({
  required String remotePath,
  required String name,
  required String subject,
  required int size,
}) {
  return FsNode(
    path: remotePath,
    parentPath: extractParentPath(remotePath),
    name: name,
    size: size,
    modified: null,
    isDir: false,
    subject: subject,
    ext: extractExtension(name),
    fingerprint: '',
    hashInfo: 'null',
    companionPdfPath: null,
    pinyinFull: '',
    pinyinAbbr: '',
    cachedAt: DateTime.now(),
  );
}
