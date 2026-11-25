import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/config/app_config.dart';
import '../../core/providers/app_providers.dart';
import '../../core/storage/storage_manager.dart';
import '../../core/utils/format_utils.dart';

class StorageManagementPage extends ConsumerStatefulWidget {
  const StorageManagementPage({super.key});

  @override
  ConsumerState<StorageManagementPage> createState() =>
      _StorageManagementPageState();
}

class _StorageManagementPageState extends ConsumerState<StorageManagementPage> {
  StorageOverview? _overview;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    Future<void>.microtask(_reload);
  }

  Future<void> _reload() async {
    setState(() => _loading = true);
    final data = await ref.read(storageManagerProvider).getStorageOverview();
    if (mounted) {
      setState(() {
        _overview = data;
        _loading = false;
      });
    }
  }

  Future<void> _clearL2() async {
    await ref.read(storageManagerProvider).clearAllL2PreviewCache();
    await _reload();
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        const SnackBar(content: Text('已清空 L2 临时预览缓存')),
      );
    }
  }

  Future<void> _clearSubject(SubjectStorageUsage usage) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('清理「${usage.subject}」离线资料'),
        content: Text(
          '将删除该学科下 ${usage.fileCount} 份已下载的显式离线文件（共释放 ${formatBytes(usage.totalBytes)}），不影响远端目录与收藏夹。是否继续？',
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(ctx).pop(true),
            child: const Text('确认清理'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;
    final freed = await ref
        .read(storageManagerProvider)
        .clearSubjectOfflineFiles(usage.subject);
    await _reload();
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已清理「${usage.subject}」，释放 ${formatBytes(freed)}')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final l2CapMb = ref.watch(l2CacheCapMbProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('三层存储管理'),
        actions: <Widget>[
          IconButton(
            tooltip: '刷新统计',
            onPressed: _reload,
            icon: const Icon(Icons.refresh),
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : RefreshIndicator(
              onRefresh: _reload,
              child: ListView(
                padding: const EdgeInsets.all(16),
                children: <Widget>[
                  Card(
                    child: ListTile(
                      leading: const Icon(Icons.storage),
                      title: const Text('L1：目录元数据与 FTS5 索引库'),
                      subtitle: const Text('ApplicationSupport/db（常驻离线秒开与毫秒检索）'),
                      trailing: Text(
                        formatBytes(_overview?.l1MetadataBytes ?? 0),
                        style: Theme.of(context).textTheme.titleMedium,
                      ),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Row(
                            children: <Widget>[
                              const Icon(Icons.cached),
                              const SizedBox(width: 10),
                              Expanded(
                                child: Text(
                                  'L2：临时预览缓存 (${_overview?.l2PreviewCount ?? 0} 个文件)',
                                  style: Theme.of(context).textTheme.titleMedium,
                                ),
                              ),
                              Text(
                                formatBytes(_overview?.l2PreviewBytes ?? 0),
                                style: Theme.of(context).textTheme.titleMedium,
                              ),
                            ],
                          ),
                          const SizedBox(height: 6),
                          const Text('按 LRU 自动淘汰，低剩余空间自动收缩至 300MB。'),
                          const SizedBox(height: 12),
                          Wrap(
                            spacing: 8,
                            runSpacing: 8,
                            children: AppConfig.l2CacheLimitOptionsMb.map((mb) {
                              final label = mb >= 1024 ? '${mb ~/ 1024} GB' : '$mb MB';
                              return ChoiceChip(
                                label: Text(label),
                                selected: l2CapMb == mb,
                                onSelected: (_) async {
                                  await ref
                                      .read(l2CacheCapMbProvider.notifier)
                                      .setCapMb(mb);
                                  await _reload();
                                },
                              );
                            }).toList(),
                          ),
                          const SizedBox(height: 12),
                          Align(
                            alignment: Alignment.centerRight,
                            child: OutlinedButton.icon(
                              onPressed: _clearL2,
                              icon: const Icon(Icons.delete_outline),
                              label: const Text('清空 L2 临时缓存'),
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(16),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: <Widget>[
                          Row(
                            children: <Widget>[
                              const Icon(Icons.folder_special),
                              const SizedBox(width: 10),
                              Expanded(
                                child: Text(
                                  'L3：显式离线资料库 (${_overview?.l3OfflineCount ?? 0} 个文件)',
                                  style: Theme.of(context).textTheme.titleMedium,
                                ),
                              ),
                              Text(
                                formatBytes(_overview?.l3OfflineBytes ?? 0),
                                style: Theme.of(context).textTheme.titleMedium,
                              ),
                            ],
                          ),
                          const SizedBox(height: 6),
                          const Text(
                            '永不自动淘汰（iOS 已设置排除 iCloud 备份）；支持考完按学科一键释放空间。',
                          ),
                          const Divider(height: 24),
                          if (_overview == null ||
                              _overview!.subjectUsages.isEmpty)
                            const Padding(
                              padding: EdgeInsets.symmetric(vertical: 12),
                              child: Text('暂无按学科保存的显式离线文件'),
                            )
                          else
                            ..._overview!.subjectUsages.map(
                              (u) => ListTile(
                                contentPadding: EdgeInsets.zero,
                                title: Text(u.subject),
                                subtitle: Text(
                                  '${u.fileCount} 份资料 · ${formatBytes(u.totalBytes)}',
                                ),
                                trailing: TextButton.icon(
                                  onPressed: () => _clearSubject(u),
                                  icon: const Icon(Icons.cleaning_services_outlined),
                                  label: const Text('清理该学科'),
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
    );
  }
}
