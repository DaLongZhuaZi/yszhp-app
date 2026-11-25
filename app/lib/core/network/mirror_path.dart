import 'dart:convert';

import '../config/app_config.dart';

/// 规范化 OpenList 逻辑路径并拒绝目录穿越。
String normalizeLogicalPath(String rawPath) {
  final trimmed = rawPath.trim();
  if (trimmed.isEmpty || trimmed == '/') {
    return '/';
  }

  final rawSegments = trimmed.split('/');
  final segments = <String>[];
  for (final seg in rawSegments) {
    if (seg.isEmpty) {
      continue;
    }
    if (seg == '.' || seg == '..') {
      throw ArgumentError.value(rawPath, 'rawPath', 'Path traversal is not allowed');
    }
    segments.add(seg);
  }

  if (segments.isEmpty) {
    return '/';
  }
  return '/${segments.join('/')}';
}

/// 拼接子路径。
String joinLogicalPath(String parentPath, String childName) {
  final cleanChild = childName.trim();
  if (cleanChild.isEmpty || cleanChild.contains('/') || cleanChild == '.' || cleanChild == '..') {
    throw ArgumentError.value(childName, 'childName', 'Invalid child segment');
  }
  final normalizedParent = normalizeLogicalPath(parentPath);
  if (normalizedParent == '/') {
    return '/$cleanChild';
  }
  return '$normalizedParent/$cleanChild';
}

/// 提取一级学科目录名；根目录返回空字符串。
String extractSubject(String logicalPath) {
  final normalized = normalizeLogicalPath(logicalPath);
  if (normalized == '/') {
    return '';
  }
  return normalized.substring(1).split('/').first;
}

/// 提取父目录路径；根目录的父目录仍为 `/`。
String extractParentPath(String logicalPath) {
  final normalized = normalizeLogicalPath(logicalPath);
  if (normalized == '/') {
    return '/';
  }
  final idx = normalized.lastIndexOf('/');
  if (idx <= 0) {
    return '/';
  }
  return normalized.substring(0, idx);
}

/// 提取文件名或末级目录名。
String extractName(String logicalPath) {
  final normalized = normalizeLogicalPath(logicalPath);
  if (normalized == '/') {
    return '/';
  }
  final idx = normalized.lastIndexOf('/');
  return normalized.substring(idx + 1);
}

/// 去除基地址末尾斜杠。
String trimTrailingSlash(String baseUrl) {
  var result = baseUrl.trim();
  while (result.endsWith('/')) {
    result = result.substring(0, result.length - 1);
  }
  return result;
}

/// 对路径分段进行逐段 URL 编码（保留 `/`）。
String encodeLogicalPathSegments(String logicalPath) {
  final normalized = normalizeLogicalPath(logicalPath);
  if (normalized == '/') {
    return '';
  }
  final segments = normalized.substring(1).split('/');
  return segments.map(Uri.encodeComponent).join('/');
}

/// 构造统一镜像下载 URL：`<mirrorBase>/dl/<encoded_path>`。
String buildMirrorDownloadUrl(String mirrorBase, String logicalPath) {
  final cleanBase = trimTrailingSlash(mirrorBase);
  final encoded = encodeLogicalPathSegments(logicalPath);
  if (encoded.isEmpty) {
    return '$cleanBase/dl/';
  }
  return '$cleanBase/dl/$encoded';
}

/// 构造静态目录清单 URL：`<mirrorBase>/dl/tree-manifest.json.gz`。
String buildTreeManifestUrl(String mirrorBase) {
  final cleanBase = trimTrailingSlash(mirrorBase);
  return '$cleanBase/dl/tree-manifest.json.gz';
}

/// 构造节点健康检查 URL：`<mirrorBase>/dl-health`。
String buildMirrorHealthUrl(String mirrorBase) {
  final cleanBase = trimTrailingSlash(mirrorBase);
  return '$cleanBase/dl-health';
}

/// 构造 kkFileView 在线预览 URL（`$eb_url = Uri.encodeComponent(base64(fileUrl))`）。
String buildKkFileViewUrl(
  String fileUrl, {
  String kkFileViewBase = AppConfig.defaultKkFileViewBase,
}) {
  final cleanBase = trimTrailingSlash(kkFileViewBase);
  final b64 = base64Encode(utf8.encode(fileUrl));
  final ebUrl = Uri.encodeComponent(b64);
  return '$cleanBase/onlinePreview?url=$ebUrl';
}

/// 构造用于同学间分享的源站网页链接（严禁包含短期 sign 参数）。
String buildShareWebUrl(
  String logicalPath, {
  String openListBase = AppConfig.defaultOpenListBase,
}) {
  final cleanBase = trimTrailingSlash(openListBase);
  final encoded = encodeLogicalPathSegments(logicalPath);
  if (encoded.isEmpty) {
    return '$cleanBase/';
  }
  return '$cleanBase/$encoded';
}

/// 构造自定义 Deep Link：`yszhp://open?path=<logical_path>`。
String buildDeepLinkUrl(String logicalPath) {
  final normalized = normalizeLogicalPath(logicalPath);
  return Uri(
    scheme: AppConfig.deepLinkScheme,
    host: 'open',
    queryParameters: <String, String>{'path': normalized},
  ).toString();
}

/// 移除 URL 中可能携带的临时签名查询参数。
String stripSignFromUrl(String rawUrl) {
  final uri = Uri.parse(rawUrl);
  if (uri.queryParameters.isEmpty) {
    return rawUrl;
  }
  final filtered = Map<String, String>.from(uri.queryParameters)
    ..remove('sign')
    ..remove('openlist_ts');
  if (filtered.isEmpty) {
    return Uri(
      scheme: uri.scheme,
      userInfo: uri.userInfo,
      host: uri.host,
      port: uri.hasPort ? uri.port : null,
      path: uri.path,
      fragment: uri.hasFragment ? uri.fragment : null,
    ).toString();
  }
  return uri.replace(queryParameters: filtered).toString();
}
