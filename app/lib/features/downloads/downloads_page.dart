import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/utils/format_utils.dart';
import '../reader/file_opener.dart';
import 'download_models.dart';

class DownloadsPage extends ConsumerWidget {
  const DownloadsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final tasksAsync = ref.watch(downloadTasksProvider);
    final engine = ref.read(downloadEngineProvider);

    return Scaffold(
      appBar: AppBar(
        title: const Text('下载队列'),
        actions: <Widget>[
          IconButton(
            tooltip: '全部继续',
            onPressed: () async {
              await ref.read(authServiceProvider).ensureFreshTokenBeforeBatch();
              await engine.resumeAllPaused();
            },
            icon: const Icon(Icons.play_arrow),
          ),
          IconButton(
            tooltip: '全部暂停',
            onPressed: () => engine.pauseAll(),
            icon: const Icon(Icons.pause),
          ),
          IconButton(
            tooltip: '清理已完成',
            onPressed: () => engine.clearCompleted(),
            icon: const Icon(Icons.cleaning_services_outlined),
          ),
        ],
      ),
      body: tasksAsync.when(
        loading: () => const Center(child: CircularProgressIndicator()),
        error: (e, _) => Center(child: Text('加载下载列表失败：$e')),
        data: (tasks) {
          if (tasks.isEmpty) {
            return const Center(
              child: Text('暂无下载任务。可在资料库中点击文件或目录右侧菜单加入离线下载。'),
            );
          }

          return ListView.separated(
            padding: const EdgeInsets.all(12),
            itemCount: tasks.length,
            separatorBuilder: (_, _) => const SizedBox(height: 8),
            itemBuilder: (ctx, index) => _DownloadTaskTile(task: tasks[index]),
          );
        },
      ),
    );
  }
}

class _DownloadTaskTile extends ConsumerWidget {
  const _DownloadTaskTile({required this.task});

  final DownloadTask task;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final engine = ref.read(downloadEngineProvider);
    final progress = task.expectedSize > 0
        ? (task.downloadedBytes / task.expectedSize).clamp(0.0, 1.0)
        : 0.0;
    final statusLabel = switch (task.status) {
      'running' => '下载中',
      'queued' => '排队中',
      'paused' => '已暂停',
      'completed' => '已完成',
      'failed' => '失败',
      _ => task.status,
    };

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: <Widget>[
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    task.fileName,
                    style: Theme.of(context).textTheme.titleSmall,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                const SizedBox(width: 8),
                Chip(
                  label: Text(statusLabel),
                  visualDensity: VisualDensity.compact,
                ),
              ],
            ),
            const SizedBox(height: 4),
            Text(
              '${task.remotePath}  •  节点：${task.activeMirror.isEmpty ? '待分配' : task.activeMirror}',
              style: Theme.of(context).textTheme.bodySmall,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
            ),
            const SizedBox(height: 8),
            LinearProgressIndicator(
              value: task.status == DownloadStatus.completed.name
                  ? 1.0
                  : (task.expectedSize > 0 ? progress : null),
            ),
            const SizedBox(height: 6),
            Row(
              children: <Widget>[
                Expanded(
                  child: Text(
                    '${formatBytes(task.downloadedBytes)} / ${task.expectedSize > 0 ? formatBytes(task.expectedSize) : '未知'}'
                    '${task.errorMessage != null ? '  •  ${task.errorMessage}' : ''}',
                    style: Theme.of(context).textTheme.bodySmall,
                    overflow: TextOverflow.ellipsis,
                  ),
                ),
                if (task.status == DownloadStatus.running.name ||
                    task.status == DownloadStatus.queued.name)
                  IconButton(
                    tooltip: '暂停',
                    onPressed: () => engine.pauseTask(task.id),
                    icon: const Icon(Icons.pause_circle_outline),
                  ),
                if (task.status == DownloadStatus.paused.name ||
                    task.status == DownloadStatus.failed.name)
                  IconButton(
                    tooltip: '继续 / 重试',
                    onPressed: () => engine.resumeTask(task.id),
                    icon: const Icon(Icons.play_circle_outline),
                  ),
                if (task.status == DownloadStatus.completed.name)
                  IconButton(
                    tooltip: '打开阅读',
                    onPressed: () async {
                      final node = await ref
                          .read(appDatabaseProvider)
                          .getNodeByPath(task.remotePath);
                      if (node != null && context.mounted) {
                        await FileOpener.openNode(context, ref, node);
                      }
                    },
                    icon: const Icon(Icons.open_in_new),
                  ),
                IconButton(
                  tooltip: '移除任务',
                  onPressed: () => engine.cancelTask(task.id),
                  icon: const Icon(Icons.close),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
