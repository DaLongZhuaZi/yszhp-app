import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/config/app_config.dart';
import '../../core/network/mirror_path.dart';
import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/storage/storage_manager.dart';
import '../../core/utils/format_utils.dart';
import '../../core/utils/share_export_service.dart';
import '../downloads/download_models.dart';
import 'office_viewer_page.dart';
import 'pdf_reader_page.dart';

/// 统一文件打开协调器（PDF 原生阅读 + Office 四级降级闭环）。
class FileOpener {
  FileOpener._();

  static Future<void> openNode(
    BuildContext context,
    WidgetRef ref,
    FsNode node,
  ) async {
    if (node.isDir) return;

    await ref.read(appDatabaseProvider).recordRecentOpen(
          remotePath: node.path,
          name: node.name,
          subject: node.subject,
          size: node.size,
          ext: node.ext,
        );

    if (!context.mounted) return;
    final category = classifyFileCategory(node.name);

    // Level 1 (Office 主链路): 优先读取伴生 PDF 走 pdfrx 原生渲染
    if (category == FileCategory.office &&
        node.companionPdfPath != null &&
        node.companionPdfPath!.isNotEmpty) {
      final companionNode = await ref
              .read(appDatabaseProvider)
              .getNodeByPath(node.companionPdfPath!) ??
          FsNode(
            path: node.companionPdfPath!,
            parentPath: extractParentPath(node.companionPdfPath!),
            name: extractName(node.companionPdfPath!),
            size: 0,
            modified: node.modified,
            isDir: false,
            subject: node.subject,
            ext: 'pdf',
            fingerprint: '',
            hashInfo: 'null',
            companionPdfPath: null,
            pinyinFull: '',
            pinyinAbbr: '',
            cachedAt: DateTime.now(),
          );

      if (!context.mounted) return;
      final localPdf = await _resolveOrDownloadPreview(context, ref, companionNode);
      if (localPdf == null || !context.mounted) return;

      await Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => PdfReaderPage(
            args: PdfReaderArgs(
              remotePath: companionNode.path,
              localPath: localPdf,
              fileName: companionNode.name,
              subject: companionNode.subject,
              size: companionNode.size,
              originalOfficeNode: node,
            ),
          ),
        ),
      );
      return;
    }

    if (category == FileCategory.pdf) {
      final localPdf = await _resolveOrDownloadPreview(context, ref, node);
      if (localPdf == null || !context.mounted) return;

      await Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => PdfReaderPage(
            args: PdfReaderArgs(
              remotePath: node.path,
              localPath: localPdf,
              fileName: node.name,
              subject: node.subject,
              size: node.size,
            ),
          ),
        ),
      );
      return;
    }

    await Navigator.of(context).push(
      MaterialPageRoute<void>(
        builder: (_) => OfficeViewerPage(node: node),
      ),
    );
  }

  /// 伴生 PDF 排版异常逃生按钮：拉取原始 Office 文件并调用 QuickLook 或系统办公软件打开。
  static Future<void> openOriginalOfficeFile(
    BuildContext context,
    WidgetRef ref,
    FsNode officeNode,
  ) async {
    final localPath = await _resolveOrDownloadPreview(context, ref, officeNode);
    if (localPath == null || !context.mounted) return;

    final res = await ref.read(shareExportServiceProvider).openWithLocalApp(
          localPath: localPath,
          fileName: officeNode.name,
          preferQuickLook: true,
        );
    if (!context.mounted) return;
    if (res.status == ExternalOpenStatus.noAppFound) {
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('未检测到办公软件'),
          content: Text(
            res.message ?? '未找到支持打开此原文件的应用（建议安装 WPS 或 Microsoft Office）。',
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(),
              child: const Text('关闭'),
            ),
          ],
        ),
      );
    } else if (res.status != ExternalOpenStatus.opened) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('打开原文件失败：${res.message ?? ''}')),
      );
    }
  }

  static Future<String?> _resolveOrDownloadPreview(
    BuildContext context,
    WidgetRef ref,
    FsNode target,
  ) async {
    final storage = ref.read(storageManagerProvider);
    final cached = await storage.resolveCachedFile(
      target.path,
      remoteFingerprint: target.fingerprint,
    );
    if (cached != null) {
      return cached.localPath;
    }

    if (target.size > AppConfig.largeFilePromptThresholdBytes && context.mounted) {
      final confirmed = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('大文件加载提醒'),
          content: Text(
            '「${target.name}」体积为 ${formatBytes(target.size)}，将通过统一镜像下载并存入 L2 临时缓存，是否继续？',
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(false),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(ctx).pop(true),
              child: const Text('立即下载'),
            ),
          ],
        ),
      );
      if (confirmed != true) return null;
    }

    final engine = ref.read(downloadEngineProvider);
    final taskId = await engine.enqueueDownload(
      remotePath: target.path,
      fileName: target.name,
      subject: target.subject,
      expectedSize: target.size,
      tier: StorageTierConstants.preview,
      modified: target.modified?.toUtc().toIso8601String(),
      fingerprint: target.fingerprint,
      priority: DownloadPriority.urgent,
    );

    if (!context.mounted) return null;

    var dialogOpen = true;
    unawaited(
      showDialog<void>(
        context: context,
        barrierDismissible: false,
        builder: (ctx) => _PreviewDownloadDialog(
          taskId: taskId,
          fileName: target.name,
          onCancel: () {
            engine.cancelTask(taskId);
            if (dialogOpen && Navigator.of(ctx).canPop()) {
              Navigator.of(ctx).pop();
            }
          },
        ),
      ).whenComplete(() => dialogOpen = false),
    );

    try {
      final result = await engine.waitForTask(taskId);
      if (dialogOpen && context.mounted && Navigator.of(context).canPop()) {
        Navigator.of(context).pop();
      }
      if (result.status == DownloadStatus.completed.name) {
        return result.localPath;
      }
      if (context.mounted && result.status != DownloadStatus.canceled.name) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('下载失败：${result.errorMessage ?? result.status}')),
        );
      }
      return null;
    } catch (e) {
      if (dialogOpen && context.mounted && Navigator.of(context).canPop()) {
        Navigator.of(context).pop();
      }
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('下载出错：$e')),
        );
      }
      return null;
    }
  }
}

class _PreviewDownloadDialog extends ConsumerWidget {
  const _PreviewDownloadDialog({
    required this.taskId,
    required this.fileName,
    required this.onCancel,
  });

  final String taskId;
  final String fileName;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final tasks = ref.watch(downloadTasksProvider).value ?? const <DownloadTask>[];
    DownloadTask? current;
    for (final t in tasks) {
      if (t.id == taskId) {
        current = t;
        break;
      }
    }

    final downloaded = current?.downloadedBytes ?? 0;
    final total = current?.expectedSize ?? 0;
    final progress = total > 0 ? (downloaded / total).clamp(0.0, 1.0) : null;

    return AlertDialog(
      title: const Text('正在高速拉取文件'),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: <Widget>[
          Text(fileName, maxLines: 2, overflow: TextOverflow.ellipsis),
          const SizedBox(height: 12),
          LinearProgressIndicator(value: progress),
          const SizedBox(height: 8),
          Text(
            '${formatBytes(downloaded)} / ${total > 0 ? formatBytes(total) : '计算中...'}'
            '${current != null && current.activeMirror.isNotEmpty ? '\n节点：${current.activeMirror}' : ''}',
            style: Theme.of(context).textTheme.bodySmall,
          ),
        ],
      ),
      actions: <Widget>[
        TextButton(
          onPressed: onCancel,
          child: const Text('取消'),
        ),
      ],
    );
  }
}
