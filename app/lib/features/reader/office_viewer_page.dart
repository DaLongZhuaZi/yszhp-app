import 'dart:async';
import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';
import 'package:webview_flutter/webview_flutter.dart';

import '../../core/network/mirror_path.dart';
import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/storage/storage_manager.dart';
import '../../core/utils/format_utils.dart';
import '../../core/utils/share_export_service.dart';
import '../downloads/download_models.dart';

/// 四级文档查看兜底页：
/// - Level 1: 若存在服务端伴生 PDF，引导优先用 `pdfrx` 原生打开；
/// - Level 2: 在线 `kkFileView`（Android/iOS/macOS 内嵌 WebView，Windows/Linux 调用系统浏览器）；
/// - Level 3: 下载原文件 -> iOS/macOS `QLPreviewController` / Android&Windows `open_filex`；
/// - Level 4: 导出/发送到其他应用、分享无 sign 链接。
class OfficeViewerPage extends ConsumerStatefulWidget {
  const OfficeViewerPage({
    super.key,
    required this.node,
    this.initialLocalPath,
  });

  final FsNode node;
  final String? initialLocalPath;

  @override
  ConsumerState<OfficeViewerPage> createState() => _OfficeViewerPageState();
}

class _OfficeViewerPageState extends ConsumerState<OfficeViewerPage> {
  String? _localPath;
  bool _downloading = false;
  double _progress = 0;
  String? _statusMessage;
  bool _showOnlinePreview = false;
  String? _kkPreviewUrl;
  WebViewController? _webController;

  bool get _supportsEmbeddedWebView =>
      Platform.isAndroid || Platform.isIOS || Platform.isMacOS;

  @override
  void initState() {
    super.initState();
    _localPath = widget.initialLocalPath;
    Future<void>.microtask(_checkExistingCache);
  }

  Future<void> _checkExistingCache() async {
    final storage = ref.read(storageManagerProvider);
    final cached = await storage.resolveCachedFile(
      widget.node.path,
      remoteFingerprint: widget.node.fingerprint,
    );
    if (cached != null && mounted) {
      setState(() => _localPath = cached.localPath);
    }
  }

  Future<String?> _ensureDownloaded({
    String tier = StorageTierConstants.preview,
  }) async {
    final storage = ref.read(storageManagerProvider);
    final cached = await storage.resolveCachedFile(
      widget.node.path,
      remoteFingerprint: widget.node.fingerprint,
    );
    if (cached != null &&
        (tier == StorageTierConstants.preview ||
            cached.tier == StorageTierConstants.offline)) {
      if (mounted) setState(() => _localPath = cached.localPath);
      return cached.localPath;
    }

    if (widget.node.size > 50 * 1024 * 1024 && mounted) {
      final proceed = await showDialog<bool>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('较大文件下载确认'),
          content: Text(
            '文件「${widget.node.name}」体积为 ${formatBytes(widget.node.size)}，是否立即下载到本地？',
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(false),
              child: const Text('取消'),
            ),
            FilledButton(
              onPressed: () => Navigator.of(ctx).pop(true),
              child: const Text('继续下载'),
            ),
          ],
        ),
      );
      if (proceed != true) return null;
    }

    setState(() {
      _downloading = true;
      _progress = 0;
      _statusMessage = '正在从镜像节点下载原文件...';
    });

    final engine = ref.read(downloadEngineProvider);
    final taskId = await engine.enqueueDownload(
      remotePath: widget.node.path,
      fileName: widget.node.name,
      subject: widget.node.subject,
      expectedSize: widget.node.size,
      tier: tier,
      modified: widget.node.modified?.toUtc().toIso8601String(),
      fingerprint: widget.node.fingerprint,
      priority: DownloadPriority.urgent,
    );

    final sub = ref.read(appDatabaseProvider).watchDownloadTasks().listen((list) {
      for (final t in list) {
        if (t.id == taskId && mounted) {
          final p = t.expectedSize > 0
              ? (t.downloadedBytes / t.expectedSize).clamp(0.0, 1.0)
              : 0.0;
          setState(() => _progress = p);
        }
      }
    });

    try {
      final result = await engine.waitForTask(taskId);
      if (!mounted) return null;
      if (result.status == DownloadStatus.completed.name) {
        setState(() {
          _downloading = false;
          _localPath = result.localPath;
          _statusMessage = '文件已缓存到本地：${formatBytes(result.downloadedBytes)}';
        });
        return result.localPath;
      }
      setState(() {
        _downloading = false;
        _statusMessage = '下载未完成（${result.status}）：${result.errorMessage ?? ''}';
      });
      return null;
    } finally {
      await sub.cancel();
    }
  }

  Future<void> _openLocally() async {
    final path = await _ensureDownloaded();
    if (path == null || !mounted) return;
    final exporter = ref.read(shareExportServiceProvider);
    final res = await exporter.openWithLocalApp(
      localPath: path,
      fileName: widget.node.name,
      preferQuickLook: true,
    );
    if (!mounted) return;
    if (res.status == ExternalOpenStatus.noAppFound) {
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('未检测到办公软件'),
          content: Text(
            res.message ??
                '当前设备未安装支持该格式的本地办公软件（建议安装 WPS Office 或 Microsoft Office）。您也可以选择「在线 kkFileView 预览」或「发送到其他应用」。',
          ),
          actions: <Widget>[
            TextButton(
              onPressed: () => Navigator.of(ctx).pop(),
              child: const Text('知道了'),
            ),
          ],
        ),
      );
    } else if (res.status == ExternalOpenStatus.failed) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('打开失败：${res.message ?? ''}')),
      );
    }
  }

  Future<void> _openOnlineKkFileView() async {
    // kkFileView 由服务端直接拉取文件，带不了 App 鉴权头：
    // 在线预览走源站签名直链，不走镜像。
    final client = ref.read(openListClientProvider);
    String? sourceUrl;
    try {
      final info = await client.getFileInfo(widget.node.path);
      sourceUrl = info.rawUrl;
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('获取预览链接失败：$e')),
        );
      }
      return;
    }
    if (sourceUrl == null || sourceUrl.isEmpty) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('该文件暂无可预览的在线链接')),
        );
      }
      return;
    }
    final kkUrl = buildKkFileViewUrl(sourceUrl);

    if (!mounted) return;
    if (_supportsEmbeddedWebView) {
      final controller = WebViewController()
        ..setJavaScriptMode(JavaScriptMode.unrestricted)
        ..loadRequest(Uri.parse(kkUrl));
      setState(() {
        _kkPreviewUrl = kkUrl;
        _webController = controller;
        _showOnlinePreview = true;
      });
    } else {
      setState(() => _kkPreviewUrl = kkUrl);
      final uri = Uri.parse(kkUrl);
      final launched = await launchUrl(uri, mode: LaunchMode.externalApplication);
      if (!launched && mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(content: Text('无法唤起浏览器，请手动访问：$kkUrl')),
        );
      }
    }
  }

  Future<void> _saveToOfflineVault() async {
    final path = await _ensureDownloaded(tier: StorageTierConstants.offline);
    if (path != null && mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text('已保存至显式离线库：${widget.node.name}')),
      );
    }
  }

  Future<void> _shareFile(BuildContext anchorContext) async {
    final path = await _ensureDownloaded();
    if (path == null) return;
    await ref.read(shareExportServiceProvider).shareFileSafe(
          anchorContext.mounted ? anchorContext : null,
          localPath: path,
          originalFileName: widget.node.name,
        );
  }

  @override
  Widget build(BuildContext context) {
    final isFav = ref.watch(isFavoriteProvider(widget.node.path)).value ?? false;
    final category = classifyFileCategory(widget.node.name);
    final isOffice = category == FileCategory.office;

    return Scaffold(
      appBar: AppBar(
        title: Text(widget.node.name, overflow: TextOverflow.ellipsis),
        actions: <Widget>[
          IconButton(
            tooltip: isFav ? '取消收藏' : '收藏',
            onPressed: () {
              ref.read(appDatabaseProvider).toggleFavorite(
                    remotePath: widget.node.path,
                    name: widget.node.name,
                    isDir: widget.node.isDir,
                    subject: widget.node.subject,
                    size: widget.node.size,
                  );
            },
            icon: Icon(isFav ? Icons.star : Icons.star_border),
          ),
          Builder(
            builder: (btnCtx) => IconButton(
              tooltip: '分享无 sign 链接',
              onPressed: () {
                ref.read(shareExportServiceProvider).shareResourceLink(
                      btnCtx,
                      logicalPath: widget.node.path,
                      displayName: widget.node.name,
                    );
              },
              icon: const Icon(Icons.link),
            ),
          ),
        ],
      ),
      body: Column(
        children: <Widget>[
          Card(
            margin: const EdgeInsets.all(16),
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      Icon(
                        isOffice ? Icons.description : Icons.insert_drive_file,
                        size: 36,
                        color: Theme.of(context).colorScheme.primary,
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: <Widget>[
                            Text(
                              widget.node.name,
                              style: Theme.of(context).textTheme.titleMedium,
                            ),
                            const SizedBox(height: 4),
                            Text(
                              '学科：${widget.node.subject.isEmpty ? '根目录' : widget.node.subject}  •  '
                              '大小：${formatBytes(widget.node.size)}  •  '
                              '更新：${formatDateTimeShort(widget.node.modified)}',
                              style: Theme.of(context).textTheme.bodySmall,
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                  if (_downloading) ...<Widget>[
                    const SizedBox(height: 12),
                    LinearProgressIndicator(value: _progress > 0 ? _progress : null),
                    const SizedBox(height: 6),
                    Text(_statusMessage ?? '下载中...'),
                  ] else if (_statusMessage != null) ...<Widget>[
                    const SizedBox(height: 8),
                    Text(
                      _statusMessage!,
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ],
                  const SizedBox(height: 16),
                  Wrap(
                    spacing: 10,
                    runSpacing: 10,
                    children: <Widget>[
                      FilledButton.icon(
                        onPressed: _downloading ? null : _openLocally,
                        icon: const Icon(Icons.open_in_new),
                        label: Text(
                          Platform.isIOS || Platform.isMacOS
                              ? '系统 QuickLook / 本地打开'
                              : '用外部应用打开',
                        ),
                      ),
                      if (isOffice)
                        FilledButton.tonalIcon(
                          onPressed: _openOnlineKkFileView,
                          icon: const Icon(Icons.public),
                          label: Text(
                            _supportsEmbeddedWebView
                                ? '在线 kkFileView 预览'
                                : '浏览器打开 kkFileView 预览',
                          ),
                        ),
                      OutlinedButton.icon(
                        onPressed: _downloading ? null : _saveToOfflineVault,
                        icon: const Icon(Icons.download_for_offline),
                        label: const Text('离线保存 (L3)'),
                      ),
                      Builder(
                        builder: (btnCtx) => OutlinedButton.icon(
                          onPressed: _downloading ? null : () => _shareFile(btnCtx),
                          icon: const Icon(Icons.ios_share),
                          label: const Text('发送到其他应用'),
                        ),
                      ),
                    ],
                  ),
                  if (_localPath != null) ...<Widget>[
                    const SizedBox(height: 8),
                    Text(
                      '本地路径：$_localPath',
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ],
                  if (!_supportsEmbeddedWebView && _kkPreviewUrl != null) ...<Widget>[
                    const SizedBox(height: 8),
                    SelectableText(
                      'kkFileView 预览地址：$_kkPreviewUrl',
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ],
                ],
              ),
            ),
          ),
          if (_showOnlinePreview && _webController != null)
            Expanded(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(12),
                  child: WebViewWidget(controller: _webController!),
                ),
              ),
            ),
        ],
      ),
    );
  }
}
