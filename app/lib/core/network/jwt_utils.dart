import 'dart:convert';

import 'package:crypto/crypto.dart';

import '../config/app_config.dart';

/// OpenList `/api/auth/login/hash` 固定加盐后缀。
const String _openListPasswordSalt = '-https://github.com/alist-org/alist';

/// 按 OpenList 规范计算密码 SHA-256 摘要，避免明文密码在本地持久化或网络传输。
String hashOpenListPassword(String plainPassword) {
  final bytes = utf8.encode('$plainPassword$_openListPasswordSalt');
  return sha256.convert(bytes).toString();
}

/// 解析 JWT Payload 中的 `exp`（UTC 时间）。无法解析时返回 null。
DateTime? decodeJwtExpiry(String token) {
  final trimmed = token.trim();
  if (trimmed.isEmpty) {
    return null;
  }
  final parts = trimmed.split('.');
  if (parts.length != 3) {
    return null;
  }
  try {
    final normalized = base64Url.normalize(parts[1]);
    final jsonStr = utf8.decode(base64Url.decode(normalized));
    final decoded = jsonDecode(jsonStr);
    if (decoded is! Map<String, dynamic>) {
      return null;
    }
    final exp = decoded['exp'];
    if (exp is! num) {
      return null;
    }
    return DateTime.fromMillisecondsSinceEpoch((exp * 1000).round(), isUtc: true);
  } catch (_) {
    return null;
  }
}

/// 判断 JWT 是否已过期或将在 [threshold] 内过期。
/// 空 Token 返回 false（表示处于免登 Guest 状态）；畸形非空 Token 返回 true 触发校验刷新。
bool isTokenExpiringSoon(
  String token, {
  Duration threshold = AppConfig.jwtPreRefreshWindow,
  DateTime? now,
}) {
  if (token.trim().isEmpty) {
    return false;
  }
  final expiry = decodeJwtExpiry(token);
  if (expiry == null) {
    return true;
  }
  final current = (now ?? DateTime.now()).toUtc();
  return !expiry.isAfter(current.add(threshold));
}
