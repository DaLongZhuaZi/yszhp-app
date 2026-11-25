import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:pdfrx/pdfrx.dart';

import '../../core/providers/app_providers.dart';
import '../../core/storage/app_database.dart';
import '../../core/utils/share_export_service.dart';
import 'file_opener.dart';

class PdfReaderArgs {
  const PdfReaderArgs({
    required this.remotePath,
    required this.localPath,
    required this.fileName,
    required this.subject,
    required this.size,
    this.originalOfficeNode,
  });

  final String remotePath;
  final String localPath;
  final String fileName;
  final String subject;
  final int size;
  final FsNode? originalOfficeNode;
}

class PdfReaderPage extends ConsumerStatefulWidget {
  const PdfReaderPage({super.key, required this.args});

  final PdfReaderArgs args;

  @override
  ConsumerState<PdfReaderPage> createState() => _PdfReaderPageState();
}

class _PdfReaderPageState extends ConsumerState<PdfReaderPage> {
  final _scaffoldKey = GlobalKey<ScaffoldState>();
  final _controller = PdfViewerController();
  late final PdfTextSearcher _searcher;
  final _searchInputController = TextEditingController();

  Timer? _progressDebounce;
  bool _loadingProgress = true;
  int _initialPage = 1;
  int _currentPage = 1;
  int _totalPages = 0;
  bool _showSearchBar = false;
  List<PdfOutlineNode> _outline = const <PdfOutlineNode>[];

  @override
  void initState() {
    super.initState();
    _searcher = PdfTextSearcher(_controller)..addListener(_onSearchChanged);
    Future<void>.microtask(_loadInitialProgress);
  }

  void _onSearchChanged() {
    if (mounted) setState(() {});
  }

  Future<void> _loadInitialProgress() async {
    final prog = await ref
        .read(appDatabaseProvider)
        .getReadingProgress(widget.args.remotePath);
    if (!mounted) return;
    setState(() {
      _initialPage = (prog != null && prog.lastPage >= 1) ? prog.lastPage : 1;
      _currentPage = _initialPage;
      _totalPages = prog?.totalPages ?? 0;
      _loadingProgress = false;
    });
  }

  @override
  void dispose() {
    _progressDebounce?.cancel();
    _saveProgressNow();
    _searcher.removeListener(_onSearchChanged);
    _searcher.dispose();
    _searchInputController.dispose();
    super.dispose();
  }

  void _saveProgressNow() {
    if (_totalPages <= 0) return;
    unawaited(
      ref.read(appDatabaseProvider).saveReadingProgress(
            widget.args.remotePath,
            lastPage: _currentPage,
            totalPages: _totalPages,
          ),
    );
  }

  void _onPageChanged(int? pageNumber) {
    if (pageNumber == null || !mounted) return;
    setState(() => _currentPage = pageNumber);
    _progressDebounce?.cancel();
    _progressDebounce = Timer(const Duration(milliseconds: 500), _saveProgressNow);
  }

  Future<void> _onViewerReady(
    PdfDocument document,
    PdfViewerController controller,
  ) async {
    final outline = await document.loadOutline();
    if (!mounted) return;
    setState(() {
      _totalPages = document.pages.length;
      _currentPage = controller.pageNumber ?? _initialPage;
      _outline = outline;
    });
    _saveProgressNow();
  }

  Future<void> _promptJumpToPage() async {
    if (_totalPages <= 0) return;
    final ctrl = TextEditingController(text: '$_currentPage');
    final page = await showDialog<int>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text('跳转页码 (1 ~ $_totalPages)'),
        content: TextField(
          controller: ctrl,
          keyboardType: TextInputType.number,
          autofocus: true,
          decoration: const InputDecoration(
            border: OutlineInputBorder(),
            labelText: '目标页码',
          ),
          onSubmitted: (_) {
            final parsed = int.tryParse(ctrl.text.trim());
            Navigator.of(ctx).pop(parsed);
          },
        ),
        actions: <Widget>[
          TextButton(
            onPressed: () => Navigator.of(ctx).pop(),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () {
              final parsed = int.tryParse(ctrl.text.trim());
              Navigator.of(ctx).pop(parsed);
            },
            child: const Text('跳转'),
          ),
        ],
      ),
    );
    if (page != null && page >= 1 && page <= _totalPages) {
      await _controller.goToPage(pageNumber: page);
    }
  }

  Future<void> _saveToOfflineVault() async {
    final storage = ref.read(storageManagerProvider);
    final promoted = await storage.promotePreviewToOffline(
      remotePath: widget.args.remotePath,
      fileName: widget.args.fileName,
      subject: widget.args.subject,
    );
    if (mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text(
            promoted != null
                ? '已保存至显式离线库 (L3)：${widget.args.fileName}'
                : '未能定位本地文件，请稍后重试',
          ),
        ),
      );
    }
  }

  Future<void> _sharePdf(BuildContext anchorContext) async {
    await ref.read(shareExportServiceProvider).shareFileSafe(
          anchorContext.mounted ? anchorContext : null,
          localPath: widget.args.localPath,
          originalFileName: widget.args.fileName,
        );
  }

  Future<void> _openExternally() async {
    final res = await ref.read(shareExportServiceProvider).openWithLocalApp(
          localPath: widget.args.localPath,
          fileName: widget.args.fileName,
        );
    if (mounted && res.status != ExternalOpenStatus.opened) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(content: Text(res.message ?? '外部打开失败')),
      );
    }
  }

  @override
  Widget build(BuildContext context) {
    final isFav =
        ref.watch(isFavoriteProvider(widget.args.remotePath)).value ?? false;
    final officeNode = widget.args.originalOfficeNode;

    return Scaffold(
      key: _scaffoldKey,
      appBar: AppBar(
        title: Text(widget.args.fileName, overflow: TextOverflow.ellipsis),
        actions: <Widget>[
          if (_totalPages > 0)
            TextButton(
              onPressed: _promptJumpToPage,
              child: Text('$_currentPage / $_totalPages'),
            ),
          IconButton(
            tooltip: '页内搜索',
            onPressed: () {
              setState(() => _showSearchBar = !_showSearchBar);
              if (!_showSearchBar) _searcher.resetTextSearch();
            },
            icon: const Icon(Icons.search),
          ),
          IconButton(
            tooltip: '目录大纲',
            onPressed: () => _scaffoldKey.currentState?.openEndDrawer(),
            icon: const Icon(Icons.toc),
          ),
          IconButton(
            tooltip: '放大',
            onPressed: () {
              if (_controller.isReady) _controller.zoomUp();
            },
            icon: const Icon(Icons.zoom_in),
          ),
          IconButton(
            tooltip: '缩小',
            onPressed: () {
              if (_controller.isReady) _controller.zoomDown();
            },
            icon: const Icon(Icons.zoom_out),
          ),
          PopupMenuButton<String>(
            onSelected: (action) {
              switch (action) {
                case 'fav':
                  ref.read(appDatabaseProvider).toggleFavorite(
                        remotePath: widget.args.remotePath,
                        name: widget.args.fileName,
                        isDir: false,
                        subject: widget.args.subject,
                        size: widget.args.size,
                      );
                case 'offline':
                  _saveToOfflineVault();
                case 'open_ext':
                  _openExternally();
                case 'share_link':
                  ref.read(shareExportServiceProvider).shareResourceLink(
                        context,
                        logicalPath: widget.args.remotePath,
                        displayName: widget.args.fileName,
                      );
              }
            },
            itemBuilder: (_) => <PopupMenuEntry<String>>[
              PopupMenuItem<String>(
                value: 'fav',
                child: Text(isFav ? '取消收藏' : '加入收藏夹'),
              ),
              const PopupMenuItem<String>(
                value: 'offline',
                child: Text('转存到离线库 (L3)'),
              ),
              const PopupMenuItem<String>(
                value: 'open_ext',
                child: Text('用其他应用打开'),
              ),
              const PopupMenuItem<String>(
                value: 'share_link',
                child: Text('分享无 sign 链接'),
              ),
            ],
          ),
          Builder(
            builder: (btnCtx) => IconButton(
              tooltip: '发送到其他应用',
              onPressed: () => _sharePdf(btnCtx),
              icon: const Icon(Icons.ios_share),
            ),
          ),
        ],
      ),
      endDrawer: Drawer(
        child: SafeArea(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: <Widget>[
              Padding(
                padding: const EdgeInsets.all(16),
                child: Text(
                  '文档大纲目录',
                  style: Theme.of(context).textTheme.titleMedium,
                ),
              ),
              const Divider(height: 1),
              Expanded(
                child: _outline.isEmpty
                    ? const Center(child: Text('该 PDF 未包含目录书签'))
                    : ListView(
                        children: _outline
                            .map(
                              (node) => _OutlineTile(
                                node: node,
                                depth: 0,
                                onTapDest: (dest) async {
                                  Navigator.of(context).pop();
                                  await _controller.goToDest(dest);
                                },
                              ),
                            )
                            .toList(),
                      ),
              ),
            ],
          ),
        ),
      ),
      body: Column(
        children: <Widget>[
          if (officeNode != null)
            MaterialBanner(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
              content: const Text('当前正在查看 Office 伴生 PDF。排版异常？'),
              actions: <Widget>[
                TextButton.icon(
                  onPressed: () =>
                      FileOpener.openOriginalOfficeFile(context, ref, officeNode),
                  icon: const Icon(Icons.open_in_new),
                  label: const Text('用原文件 / 外部应用打开'),
                ),
              ],
            ),
          if (_showSearchBar)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              child: Row(
                children: <Widget>[
                  Expanded(
                    child: TextField(
                      controller: _searchInputController,
                      decoration: const InputDecoration(
                        hintText: '搜索当前 PDF 内文...',
                        isDense: true,
                        border: OutlineInputBorder(),
                      ),
                      onSubmitted: (q) => _searcher.startTextSearch(
                        q,
                        searchImmediately: true,
                      ),
                      onChanged: (q) => _searcher.startTextSearch(q),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Text(
                    _searcher.matches.isEmpty
                        ? '0/0'
                        : '${(_searcher.currentIndex ?? 0) + 1}/${_searcher.matches.length}',
                  ),
                  IconButton(
                    tooltip: '上一个匹配',
                    onPressed: _searcher.hasMatches
                        ? () => _searcher.goToPrevMatch()
                        : null,
                    icon: const Icon(Icons.keyboard_arrow_up),
                  ),
                  IconButton(
                    tooltip: '下一个匹配',
                    onPressed: _searcher.hasMatches
                        ? () => _searcher.goToNextMatch()
                        : null,
                    icon: const Icon(Icons.keyboard_arrow_down),
                  ),
                  IconButton(
                    tooltip: '关闭搜索',
                    onPressed: () {
                      setState(() => _showSearchBar = false);
                      _searcher.resetTextSearch();
                    },
                    icon: const Icon(Icons.close),
                  ),
                ],
              ),
            ),
          Expanded(
            child: _loadingProgress
                ? const Center(child: CircularProgressIndicator())
                : PdfViewer.file(
                    widget.args.localPath,
                    controller: _controller,
                    initialPageNumber: _initialPage,
                    params: PdfViewerParams(
                      backgroundColor:
                          Theme.of(context).colorScheme.surfaceContainerHighest,
                      pagePaintCallbacks: <PdfViewerPagePaintCallback>[
                        _searcher.pageTextMatchPaintCallback,
                      ],
                      onPageChanged: _onPageChanged,
                      onViewerReady: _onViewerReady,
                      viewerOverlayBuilder: (ctx, size, handleLinkTap) =>
                          <Widget>[
                        PdfViewerScrollThumb(
                          controller: _controller,
                          orientation: ScrollbarOrientation.right,
                        ),
                      ],
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}

class _OutlineTile extends StatelessWidget {
  const _OutlineTile({
    required this.node,
    required this.depth,
    required this.onTapDest,
  });

  final PdfOutlineNode node;
  final int depth;
  final void Function(PdfDest? dest) onTapDest;

  @override
  Widget build(BuildContext context) {
    if (node.children.isEmpty) {
      return ListTile(
        contentPadding: EdgeInsets.only(left: 16.0 + depth * 14.0, right: 16),
        title: Text(node.title),
        onTap: node.dest == null ? null : () => onTapDest(node.dest),
      );
    }
    return ExpansionTile(
      tilePadding: EdgeInsets.only(left: 16.0 + depth * 14.0, right: 16),
      title: InkWell(
        onTap: node.dest == null ? null : () => onTapDest(node.dest),
        child: Text(node.title),
      ),
      children: node.children
          .map(
            (c) => _OutlineTile(
              node: c,
              depth: depth + 1,
              onTapDest: onTapDest,
            ),
          )
          .toList(),
    );
  }
}
