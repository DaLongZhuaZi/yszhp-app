import 'dart:convert';

import 'package:dio/dio.dart';

import '../config/app_config.dart';
import 'jwt_auth_interceptor.dart';
import 'mirror_path.dart';
import 'rate_limiter.dart';

class OpenListException implements Exception {
  OpenListException(this.code, this.message);

  final int code;
  final String message;

  @override
  String toString() => 'OpenListException($code): $message';
}

class OpenListUserInfo {
  const OpenListUserInfo({
    required this.id,
    required this.username,
    required this.basePath,
    required this.role,
    required this.disabled,
    required this.permission,
  });

  final int id;
  final String username;
  final String basePath;
  final int role;
  final bool disabled;
  final int permission;

  bool get isGuest => username == 'guest' || id == 2 && username.isEmpty;

  factory OpenListUserInfo.fromJson(Map<String, dynamic> json) {
    return OpenListUserInfo(
      id: (json['id'] as num?)?.toInt() ?? 0,
      username: (json['username'] as String?) ?? '',
      basePath: (json['base_path'] as String?) ?? '/',
      role: (json['role'] as num?)?.toInt() ?? 0,
      disabled: (json['disabled'] as bool?) ?? false,
      permission: (json['permission'] as num?)?.toInt() ?? 0,
    );
  }
}

class OpenListFsItem {
  const OpenListFsItem({
    required this.name,
    required this.size,
    required this.isDir,
    required this.modified,
    required this.created,
    required this.sign,
    required this.thumb,
    required this.type,
    required this.hashInfoRaw,
    this.rawUrl,
    this.parentPath,
  });

  final String name;
  final int size;
  final bool isDir;
  final DateTime? modified;
  final DateTime? created;
  final String sign;
  final String thumb;
  final int type;
  final String hashInfoRaw;
  final String? rawUrl;
  final String? parentPath;

  String get fingerprint => '$size|${modified?.toUtc().toIso8601String() ?? ''}|$hashInfoRaw';

  factory OpenListFsItem.fromJson(Map<String, dynamic> json, {String? parentPath}) {
    final hashObj = json['hash_info'];
    final hashInfoStr = hashObj != null
        ? jsonEncode(hashObj)
        : (json['hashinfo']?.toString() ?? 'null');

    return OpenListFsItem(
      name: (json['name'] as String?) ?? '',
      size: (json['size'] as num?)?.toInt() ?? 0,
      isDir: (json['is_dir'] as bool?) ?? false,
      modified: _parseDateTime(json['modified']),
      created: _parseDateTime(json['created']),
      sign: (json['sign'] as String?) ?? '',
      thumb: (json['thumb'] as String?) ?? '',
      type: (json['type'] as num?)?.toInt() ?? 0,
      hashInfoRaw: hashInfoStr,
      rawUrl: json['raw_url'] as String?,
      parentPath: parentPath ?? json['parent'] as String?,
    );
  }

  static DateTime? _parseDateTime(dynamic value) {
    if (value is String && value.isNotEmpty) {
      return DateTime.tryParse(value);
    }
    return null;
  }
}

class OpenListListResult {
  const OpenListListResult({
    required this.items,
    required this.total,
    required this.readme,
    required this.header,
  });

  final List<OpenListFsItem> items;
  final int total;
  final String readme;
  final String header;
}

class OpenListPublicSettings {
  const OpenListPublicSettings({
    required this.siteTitle,
    required this.version,
    required this.searchIndex,
    required this.announcement,
    required this.kkFileViewTemplate,
  });

  final String siteTitle;
  final String version;
  final String searchIndex;
  final String announcement;
  final String? kkFileViewTemplate;

  factory OpenListPublicSettings.fromJson(Map<String, dynamic> json) {
    String? kkTemplate;
    final extPreviewsRaw = json['external_previews'];
    if (extPreviewsRaw is String && extPreviewsRaw.isNotEmpty) {
      try {
        final decoded = jsonDecode(extPreviewsRaw);
        if (decoded is Map<String, dynamic>) {
          final docEntry = decoded['docx'] ?? decoded['doc'];
          if (docEntry is Map<String, dynamic> && docEntry.values.isNotEmpty) {
            kkTemplate = docEntry.values.first.toString();
          }
        }
      } catch (_) {
        // 忽略无效预览模板 JSON，回退默认 kkFileView 基地址。
      }
    }

    return OpenListPublicSettings(
      siteTitle: (json['site_title'] as String?) ?? AppConfig.appName,
      version: (json['version'] as String?) ?? '',
      searchIndex: (json['search_index'] as String?) ?? 'none',
      announcement: (json['announcement'] as String?) ?? '',
      kkFileViewTemplate: kkTemplate,
    );
  }
}

/// 严格只读的 OpenList API 客户端。
///
/// 仅包含认证登录与只读查询接口（`/api/public/settings`、`/api/me`、
/// `/api/fs/list`、`/api/fs/get`、`/api/fs/search`），绝不发出任何写操作。
class OpenListClient {
  OpenListClient({
    required Dio apiDio,
    required Dio authDio,
    required RequestRateLimiter rateLimiter,
    String baseUrl = AppConfig.defaultOpenListBase,
  }) : _apiDio = apiDio,
       _authDio = authDio,
       _rateLimiter = rateLimiter,
       _baseUrl = trimTrailingSlash(baseUrl);

  final Dio _apiDio;
  final Dio _authDio;
  final RequestRateLimiter _rateLimiter;
  String _baseUrl;

  String get baseUrl => _baseUrl;

  void updateBaseUrl(String newBaseUrl) {
    _baseUrl = trimTrailingSlash(newBaseUrl);
  }

  /// 创建带独立 authDio 与 [JwtAuthInterceptor] 的标准客户端。
  factory OpenListClient.create({
    required RequestRateLimiter rateLimiter,
    required String? Function() tokenProvider,
    required Future<String?> Function() refreshTokenCallback,
    void Function(String reason)? onCircuitTripped,
    String baseUrl = AppConfig.defaultOpenListBase,
    HttpClientAdapter? adapter,
  }) {
    final baseOptions = BaseOptions(
      connectTimeout: const Duration(seconds: 15),
      receiveTimeout: const Duration(seconds: 25),
      sendTimeout: const Duration(seconds: 15),
      headers: const <String, dynamic>{
        'Content-Type': 'application/json',
        'Accept': 'application/json',
      },
    );

    final authDio = Dio(baseOptions);
    final retryDio = Dio(baseOptions);
    final apiDio = Dio(baseOptions);

    if (adapter != null) {
      authDio.httpClientAdapter = adapter;
      retryDio.httpClientAdapter = adapter;
      apiDio.httpClientAdapter = adapter;
    }

    final interceptor = JwtAuthInterceptor(
      tokenProvider: tokenProvider,
      refreshTokenCallback: refreshTokenCallback,
      retryDio: retryDio,
      onCircuitTripped: onCircuitTripped,
    );
    apiDio.interceptors.add(interceptor);

    return OpenListClient(
      apiDio: apiDio,
      authDio: authDio,
      rateLimiter: rateLimiter,
      baseUrl: baseUrl,
    );
  }

  JwtAuthInterceptor? get authInterceptor {
    for (final i in _apiDio.interceptors) {
      if (i is JwtAuthInterceptor) return i;
    }
    return null;
  }

  /// 使用加盐哈希摘要登录获取 JWT（不传输明文密码）。
  Future<String> loginWithHash({
    required String username,
    required String passwordHash,
  }) async {
    final resp = await _authDio.post<dynamic>(
      '$_baseUrl/api/auth/login/hash',
      data: <String, dynamic>{
        'username': username,
        'password': passwordHash,
      },
    );
    final data = _unwrapEnvelope(resp);
    if (data is Map<String, dynamic>) {
      final token = data['token']?.toString() ?? '';
      if (token.isNotEmpty) {
        return token;
      }
    }
    throw OpenListException(500, '登录响应缺少 token');
  }

  Future<OpenListPublicSettings> getPublicSettings() async {
    final resp = await _apiDio.get<dynamic>('$_baseUrl/api/public/settings');
    final data = _unwrapEnvelope(resp);
    return OpenListPublicSettings.fromJson(
      data is Map<String, dynamic> ? data : const <String, dynamic>{},
    );
  }

  Future<OpenListUserInfo> getMe() async {
    final resp = await _apiDio.get<dynamic>('$_baseUrl/api/me');
    final data = _unwrapEnvelope(resp);
    return OpenListUserInfo.fromJson(
      data is Map<String, dynamic> ? data : const <String, dynamic>{},
    );
  }

  /// 单层目录列举（受 [RequestRateLimiter] 节流，严格只读且禁止服务端强刷 `refresh: false`）。
  Future<OpenListListResult> listDirectory(
    String path, {
    int page = 1,
    int perPage = 0,
  }) async {
    final normalized = normalizeLogicalPath(path);
    final allItems = <OpenListFsItem>[];
    var currentPage = page;
    var total = 0;
    var readme = '';
    var header = '';

    while (true) {
      final resp = await _rateLimiter.schedule(
        () => _apiDio.post<dynamic>(
          '$_baseUrl/api/fs/list',
          data: <String, dynamic>{
            'path': normalized,
            'password': '',
            'page': currentPage,
            'per_page': perPage,
            'refresh': false,
          },
        ),
      );
      final data = _unwrapEnvelope(resp);
      if (data is! Map<String, dynamic>) {
        break;
      }

      total = (data['total'] as num?)?.toInt() ?? 0;
      readme = (data['readme'] as String?) ?? '';
      header = (data['header'] as String?) ?? '';

      final content = data['content'];
      if (content is! List || content.isEmpty) {
        break;
      }

      for (final raw in content) {
        if (raw is Map<String, dynamic>) {
          allItems.add(OpenListFsItem.fromJson(raw, parentPath: normalized));
        }
      }

      if (perPage == 0 || allItems.length >= total || content.isEmpty) {
        break;
      }
      currentPage += 1;
    }

    return OpenListListResult(
      items: allItems,
      total: total == 0 ? allItems.length : total,
      readme: readme,
      header: header,
    );
  }

  /// 获取单文件元信息（含签名直链刷新，仅只读读取）。
  Future<OpenListFsItem> getFileInfo(String path) async {
    final normalized = normalizeLogicalPath(path);
    final resp = await _rateLimiter.schedule(
      () => _apiDio.post<dynamic>(
        '$_baseUrl/api/fs/get',
        data: <String, dynamic>{
          'path': normalized,
          'password': '',
        },
      ),
    );
    final data = _unwrapEnvelope(resp);
    if (data is Map<String, dynamic>) {
      return OpenListFsItem.fromJson(
        data,
        parentPath: extractParentPath(normalized),
      );
    }
    throw OpenListException(404, '未找到文件元数据: $normalized');
  }

  /// 远程关键词检索（本地索引未命中或用户显式触发时兜底）。
  Future<List<OpenListFsItem>> searchRemote({
    required String keywords,
    String parent = '/',
    int scope = 0,
    int page = 1,
    int perPage = 50,
  }) async {
    final normalizedParent = normalizeLogicalPath(parent);
    final resp = await _rateLimiter.schedule(
      () => _apiDio.post<dynamic>(
        '$_baseUrl/api/fs/search',
        data: <String, dynamic>{
          'parent': normalizedParent,
          'keywords': keywords,
          'scope': scope,
          'page': page,
          'per_page': perPage,
          'password': '',
        },
      ),
    );
    final data = _unwrapEnvelope(resp);
    if (data is! Map<String, dynamic>) {
      return const <OpenListFsItem>[];
    }
    final content = data['content'];
    if (content is! List) {
      return const <OpenListFsItem>[];
    }
    return content
        .whereType<Map<String, dynamic>>()
        .map((e) => OpenListFsItem.fromJson(e))
        .toList();
  }

  dynamic _unwrapEnvelope(Response<dynamic> resp) {
    final body = resp.data;
    if (body is Map<String, dynamic>) {
      final code = (body['code'] as num?)?.toInt() ?? resp.statusCode ?? 500;
      final message = (body['message'] as String?) ?? 'unknown error';
      if (code != 200) {
        throw OpenListException(code, message);
      }
      return body['data'];
    }
    if (resp.statusCode != null && resp.statusCode! >= 200 && resp.statusCode! < 300) {
      return body;
    }
    throw OpenListException(resp.statusCode ?? 500, 'Unexpected OpenList response');
  }
}
