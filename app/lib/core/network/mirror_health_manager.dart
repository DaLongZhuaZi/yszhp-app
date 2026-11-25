import 'package:dio/dio.dart';

import '../config/app_config.dart';
import 'mirror_path.dart';

/// 单个镜像节点的健康探测状态。
class NodeHealthStatus {
  const NodeHealthStatus({
    required this.baseUrl,
    required this.label,
    required this.healthy,
    required this.checkedAt,
    this.latencyMs,
    this.statusCode,
    this.errorMessage,
  });

  final String baseUrl;
  final String label;
  final bool healthy;
  final DateTime checkedAt;
  final int? latencyMs;
  final int? statusCode;
  final String? errorMessage;
}

/// 统一文件接口健康检查与回退管理器。
///
/// 默认使用 `dl.superterra.online:7443`，当健康检查失败时严格按
/// `h1 -> us1 -> dl` 顺序回退。
class MirrorHealthManager {
  MirrorHealthManager({
    Dio? dio,
    List<String>? fallbackOrder,
    String? defaultMirror,
    Duration? cacheTtl,
    DateTime Function()? now,
  }) : _dio =
           dio ??
           Dio(
             BaseOptions(
               connectTimeout: AppConfig.healthProbeTimeout,
               receiveTimeout: AppConfig.healthProbeTimeout,
               sendTimeout: AppConfig.healthProbeTimeout,
             ),
           ),
       _fallbackOrder = fallbackOrder ?? AppConfig.fallbackMirrorOrder,
       _defaultMirror = defaultMirror ?? AppConfig.defaultMirrorBase,
       _cacheTtl = cacheTtl ?? AppConfig.healthCacheTtl,
       _now = now ?? DateTime.now;

  final Dio _dio;
  final List<String> _fallbackOrder;
  final String _defaultMirror;
  final Duration _cacheTtl;
  final DateTime Function() _now;

  final Map<String, NodeHealthStatus> _statuses = <String, NodeHealthStatus>{};
  String? _activeMirror;
  DateTime? _lastSelectedAt;

  String get currentMirror => _activeMirror ?? _defaultMirror;

  Map<String, NodeHealthStatus> get cachedStatuses =>
      Map<String, NodeHealthStatus>.unmodifiable(_statuses);

  static String labelForMirror(String baseUrl) {
    final host = Uri.tryParse(baseUrl)?.host ?? baseUrl;
    if (host.startsWith('dl.')) return '统一入口 (dl)';
    if (host.startsWith('h1.')) return '华为北京主节点 (h1)';
    if (host.startsWith('us1.')) return '美国 ECS 备用 (us1)';
    return host;
  }

  /// 探测单节点 `GET /dl-health`，仅当 HTTP 200 且响应体为 `ok` 时判定健康。
  Future<NodeHealthStatus> probeNode(String baseUrl) async {
    final normalized = trimTrailingSlash(baseUrl);
    final url = buildMirrorHealthUrl(normalized);
    final sw = Stopwatch()..start();
    try {
      final resp = await _dio.get<String>(
        url,
        options: Options(
          responseType: ResponseType.plain,
          validateStatus: (_) => true,
          receiveTimeout: AppConfig.healthProbeTimeout,
          sendTimeout: AppConfig.healthProbeTimeout,
        ),
      );
      sw.stop();
      final body = (resp.data ?? '').trim();
      final ok = resp.statusCode == 200 && body == 'ok';
      final status = NodeHealthStatus(
        baseUrl: normalized,
        label: labelForMirror(normalized),
        healthy: ok,
        checkedAt: _now(),
        latencyMs: sw.elapsedMilliseconds,
        statusCode: resp.statusCode,
        errorMessage: ok ? null : 'HTTP ${resp.statusCode}: $body',
      );
      _statuses[normalized] = status;
      return status;
    } catch (e) {
      sw.stop();
      final status = NodeHealthStatus(
        baseUrl: normalized,
        label: labelForMirror(normalized),
        healthy: false,
        checkedAt: _now(),
        latencyMs: sw.elapsedMilliseconds,
        errorMessage: e.toString(),
      );
      _statuses[normalized] = status;
      return status;
    }
  }

  /// 探测全部已知镜像节点并返回状态列表（仅做只读 GET /dl-health）。
  Future<List<NodeHealthStatus>> probeAllNodes() async {
    final uniqueNodes = <String>{
      trimTrailingSlash(_defaultMirror),
      ..._fallbackOrder.map(trimTrailingSlash),
    }.toList();

    final results = await Future.wait(uniqueNodes.map(probeNode));
    return results;
  }

  /// 选择当前可用镜像：
  /// 1) 优先探测默认入口 `dl`；
  /// 2) 失败时严格按 `h1 -> us1 -> dl` 顺序回退；
  /// 3) 缓存结果 TTL 默认 60 秒。
  Future<String> selectActiveMirror({bool forceRefresh = false}) async {
    final now = _now();
    if (!forceRefresh &&
        _activeMirror != null &&
        _lastSelectedAt != null &&
        now.difference(_lastSelectedAt!) < _cacheTtl) {
      return _activeMirror!;
    }

    final primary = trimTrailingSlash(_defaultMirror);
    final primaryStatus = await probeNode(primary);
    if (primaryStatus.healthy) {
      _activeMirror = primary;
      _lastSelectedAt = now;
      return primary;
    }

    for (final candidateRaw in _fallbackOrder) {
      final candidate = trimTrailingSlash(candidateRaw);
      if (candidate == primary) {
        continue;
      }
      final status = await probeNode(candidate);
      if (status.healthy) {
        _activeMirror = candidate;
        _lastSelectedAt = now;
        return candidate;
      }
    }

    // 所有节点探测均失败时仍按默认入口兜底，避免返回空地址。
    _activeMirror = primary;
    _lastSelectedAt = now;
    return primary;
  }

  /// 返回排除失败节点后，按 `h1 -> us1 -> dl` 排序的回退镜像链。
  List<String> getFallbackChain({String? failedMirror}) {
    final normalizedFailed = failedMirror == null ? null : trimTrailingSlash(failedMirror);
    return _fallbackOrder
        .map(trimTrailingSlash)
        .where((m) => m != normalizedFailed)
        .toList();
  }

  /// 当主下载流失败时切换并记录下一个健康或候选节点。
  void markNodeUnhealthy(String mirrorBase, {String? reason}) {
    final normalized = trimTrailingSlash(mirrorBase);
    _statuses[normalized] = NodeHealthStatus(
      baseUrl: normalized,
      label: labelForMirror(normalized),
      healthy: false,
      checkedAt: _now(),
      errorMessage: reason ?? 'Marked unhealthy after transfer error',
    );
    if (_activeMirror == normalized) {
      _lastSelectedAt = null;
    }
  }
}
