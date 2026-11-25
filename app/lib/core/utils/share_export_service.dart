import 'dart:io';

import 'package:flutter/widgets.dart';
import 'package:open_filex/open_filex.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';
import 'package:share_plus/share_plus.dart';

import '../network/mirror_path.dart';
import '../storage/native_bridge.dart';
import 'format_utils.dart';

enum ExternalOpenStatus {
  opened,
  noAppFound,
  fileMissing,
  failed,
}

class ExternalOpenResult {
  const ExternalOpenResult(this.status, [this.message]);

  final ExternalOpenStatus status;
  final String? message;
}

/// 统一处理「外部应用打开」「QuickLook」「发送到其他应用（保留原始中文名+iPad锚点）」与「无 sign 链接分享」。
class ShareExportService {
  ShareExportService({
    NativePlatformBridge nativeBridge = const NativePlatformBridge(),
  }) : _nativeBridge = nativeBridge;

  final NativePlatformBridge _nativeBridge;

  /// 计算用于 iPad `UIActivityViewController` 锚点的安全矩形。
  static Rect computeShareOrigin(BuildContext? context) {
    if (context != null && context.mounted) {
      final renderObject = context.findRenderObject();
      if (renderObject is RenderBox && renderObject.hasSize) {
        final offset = renderObject.localToGlobal(Offset.zero);
        if (renderObject.size.width > 0 && renderObject.size.height > 0) {
          return offset & renderObject.size;
        }
      }
    }
    return const Rect.fromLTWH(0, 0, 1, 1);
  }

  /// 在 iOS/macOS 上优先尝试 QuickLook；失败或非 Apple 端调用 `open_filex`。
  Future<ExternalOpenResult> openWithLocalApp({
    required String localPath,
    required String fileName,
    bool preferQuickLook = false,
  }) async {
    final file = File(localPath);
    if (!await file.exists()) {
      return const ExternalOpenResult(
        ExternalOpenStatus.fileMissing,
        '本地缓存文件不存在',
      );
    }

    if (preferQuickLook && (Platform.isIOS || Platform.isMacOS)) {
      final openedQl = await _nativeBridge.openQuickLook(localPath);
      if (openedQl) {
        return const ExternalOpenResult(ExternalOpenStatus.opened);
      }
    }

    final mime = mimeTypeForFileName(fileName);
    final res = await OpenFilex.open(localPath, type: mime);
    switch (res.type) {
      case ResultType.done:
        return const ExternalOpenResult(ExternalOpenStatus.opened);
      case ResultType.noAppToOpen:
        return ExternalOpenResult(
          ExternalOpenStatus.noAppFound,
          '未检测到可打开此格式的应用（建议安装 WPS 或 Microsoft Office）：${res.message}',
        );
      case ResultType.fileNotFound:
        return ExternalOpenResult(ExternalOpenStatus.fileMissing, res.message);
      case ResultType.permissionDenied:
      case ResultType.error:
        return ExternalOpenResult(ExternalOpenStatus.failed, res.message);
    }
  }

  /// 具名临时拷贝后分享文件（用于 GoodNotes / Notability / 微信 / QQ 导入，含 iPad 锚点）。
  Future<ShareResult> shareFileSafe(
    BuildContext? context, {
    required String localPath,
    required String originalFileName,
  }) async {
    final originRect = computeShareOrigin(context);
    final sourceFile = File(localPath);
    if (!await sourceFile.exists()) {
      throw FileSystemException('要分享的本地文件不存在', localPath);
    }

    final tempDir = await getTemporaryDirectory();
    final stagingDir = Directory(p.join(tempDir.path, 'share_staging'));
    await stagingDir.create(recursive: true);

    // 清理超过 24 小时的旧暂存副本，防止临时空间膨胀
    final cutoff = DateTime.now().subtract(const Duration(hours: 24));
    await for (final entity in stagingDir.list()) {
      if (entity is File) {
        try {
          final stat = await entity.stat();
          if (stat.modified.isBefore(cutoff)) {
            await entity.delete();
          }
        } catch (_) {}
      }
    }

    final cleanName = sanitizeFileName(originalFileName);
    final stagedPath = p.join(stagingDir.path, cleanName);
    await sourceFile.copy(stagedPath);

    return SharePlus.instance.share(
      ShareParams(
        files: <XFile>[
          XFile(
            stagedPath,
            name: cleanName,
            mimeType: mimeTypeForFileName(cleanName),
          ),
        ],
        sharePositionOrigin: originRect,
      ),
    );
  }

  /// 分享无短期 sign 的网页链接 + Deep Link。
  Future<ShareResult> shareResourceLink(
    BuildContext? context, {
    required String logicalPath,
    required String displayName,
  }) {
    final webUrl = stripSignFromUrl(buildShareWebUrl(logicalPath));
    final deepLink = buildDeepLinkUrl(logicalPath);
    final originRect = computeShareOrigin(context);
    return SharePlus.instance.share(
      ShareParams(
        text: '$displayName\n网页查看：$webUrl\nApp直达：$deepLink',
        subject: displayName,
        sharePositionOrigin: originRect,
      ),
    );
  }
}
