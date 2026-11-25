import 'dart:io';

import 'package:flutter/services.dart';

/// 平台原生能力桥接（iOS `NSURLIsExcludedFromBackupKey` 与 `QLPreviewController`）。
class NativePlatformBridge {
  const NativePlatformBridge();

  static const MethodChannel _channel = MethodChannel('xyz.gyrs.yszhp/native_bridge');

  /// 在 iOS 上标记离线资料库目录排除 iCloud 备份，防止挤占免费 iCloud 空间导致拒审。
  Future<bool> excludeFromBackup(String directoryPath) async {
    if (!Platform.isIOS) {
      return false;
    }
    try {
      final result = await _channel.invokeMethod<bool>(
        'excludeFromBackup',
        <String, dynamic>{'path': directoryPath},
      );
      return result ?? false;
    } on MissingPluginException {
      return false;
    } catch (_) {
      return false;
    }
  }

  /// 在 iOS/macOS 上使用系统 QuickLook 模态打开本地 Office/文档文件。
  Future<bool> openQuickLook(String filePath) async {
    if (!Platform.isIOS && !Platform.isMacOS) {
      return false;
    }
    try {
      final result = await _channel.invokeMethod<bool>(
        'openQuickLook',
        <String, dynamic>{'path': filePath},
      );
      return result ?? false;
    } on MissingPluginException {
      return false;
    } catch (_) {
      return false;
    }
  }
}
