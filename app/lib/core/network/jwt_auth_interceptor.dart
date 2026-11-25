import 'dart:async';

import 'package:dio/dio.dart';

import '../config/app_config.dart';

/// 认证熔断异常：连续刷新失败达到阈值后抛出，阻止死循环重试。
class AuthCircuitOpenException implements Exception {
  AuthCircuitOpenException(this.message);

  final String message;

  @override
  String toString() => 'AuthCircuitOpenException: $message';
}

/// OpenList 48h JWT 串行队列锁无感续期 + 2 次失败熔断拦截器。
///
/// 关键机制：
/// 1. `Authorization` 直接传 `<token>`（不加 `Bearer ` 前缀）。
/// 2. 同时拦截 HTTP 401 与 OpenList HTTP 200 JSON 业务码 `{"code": 401}`。
/// 3. 并发多个请求同时失效时通过共享 `_inFlightRefresh` + `QueuedInterceptor` 保证仅发 1 次登录。
/// 4. 连续刷新失败达到 [circuitBreakerThreshold]（默认 2 次）立即熔断并停止后续重试。
class JwtAuthInterceptor extends QueuedInterceptor {
  JwtAuthInterceptor({
    required String? Function() tokenProvider,
    required Future<String?> Function() refreshTokenCallback,
    required Dio retryDio,
    this.onCircuitTripped,
    this.circuitBreakerThreshold = AppConfig.authCircuitBreakerThreshold,
  }) : _tokenProvider = tokenProvider,
       _refreshTokenCallback = refreshTokenCallback,
       _retryDio = retryDio;

  final String? Function() _tokenProvider;
  final Future<String?> Function() _refreshTokenCallback;
  final Dio _retryDio;
  final void Function(String reason)? onCircuitTripped;
  final int circuitBreakerThreshold;

  static const String _retriedFlagKey = '_yszhp_auth_retried';
  static const String _requestTokenKey = '_yszhp_used_token';

  int _consecutiveFailures = 0;
  bool _circuitOpen = false;
  Future<String?>? _inFlightRefresh;

  int get consecutiveFailures => _consecutiveFailures;
  bool get isCircuitOpen => _circuitOpen;

  /// 用户手动更新凭据或重新登录后重置熔断状态。
  void resetCircuitBreaker() {
    _consecutiveFailures = 0;
    _circuitOpen = false;
  }

  /// 主动在冷启动或大队列前执行单飞刷新。
  Future<String?> refreshSingleFlight({String? failedToken}) async {
    if (_circuitOpen) {
      throw AuthCircuitOpenException('认证已熔断：连续 $circuitBreakerThreshold 次续期失败，请重新登录');
    }

    final current = _tokenProvider()?.trim();
    if (failedToken != null &&
        current != null &&
        current.isNotEmpty &&
        current != failedToken) {
      return current;
    }

    if (_inFlightRefresh != null) {
      return _inFlightRefresh!;
    }

    final completer = Completer<String?>();
    _inFlightRefresh = completer.future;
    try {
      final newToken = await _refreshTokenCallback();
      if (newToken == null || newToken.trim().isEmpty) {
        throw StateError('刷新接口返回空 Token');
      }
      _consecutiveFailures = 0;
      _circuitOpen = false;
      completer.complete(newToken.trim());
    } catch (e, st) {
      _consecutiveFailures += 1;
      if (_consecutiveFailures >= circuitBreakerThreshold) {
        _circuitOpen = true;
        onCircuitTripped?.call('连续 $_consecutiveFailures 次自动续期失败：$e');
      }
      completer.completeError(e, st);
    } finally {
      _inFlightRefresh = null;
    }
    return completer.future;
  }

  @override
  void onRequest(RequestOptions options, RequestInterceptorHandler handler) {
    final token = _tokenProvider()?.trim();
    if (token != null && token.isNotEmpty) {
      options.headers['Authorization'] = token;
      options.extra[_requestTokenKey] = token;
    } else {
      options.headers.remove('Authorization');
      options.extra[_requestTokenKey] = '';
    }
    handler.next(options);
  }

  @override
  Future<void> onResponse(
    Response<dynamic> response,
    ResponseInterceptorHandler handler,
  ) async {
    if (!_isBusinessUnauthorized(response) || _alreadyRetried(response.requestOptions)) {
      handler.next(response);
      return;
    }

    try {
      final newToken = await _obtainTokenForRetry(response.requestOptions);
      final replayed = await _replayRequest(response.requestOptions, newToken);
      handler.resolve(replayed);
    } catch (e) {
      handler.reject(
        DioException(
          requestOptions: response.requestOptions,
          response: response,
          type: DioExceptionType.badResponse,
          error: e,
        ),
      );
    }
  }

  @override
  Future<void> onError(
    DioException err,
    ErrorInterceptorHandler handler,
  ) async {
    final status = err.response?.statusCode;
    final isUnauthorized = status == 401 || (err.response != null && _isBusinessUnauthorized(err.response!));
    if (!isUnauthorized || _alreadyRetried(err.requestOptions)) {
      handler.next(err);
      return;
    }

    try {
      final newToken = await _obtainTokenForRetry(err.requestOptions);
      final replayed = await _replayRequest(err.requestOptions, newToken);
      handler.resolve(replayed);
    } catch (e) {
      handler.reject(
        DioException(
          requestOptions: err.requestOptions,
          response: err.response,
          type: err.type,
          error: e,
        ),
      );
    }
  }

  bool _alreadyRetried(RequestOptions options) => options.extra[_retriedFlagKey] == true;

  bool _isBusinessUnauthorized(Response<dynamic> response) {
    if (response.statusCode == 401) {
      return true;
    }
    final data = response.data;
    if (data is Map) {
      final code = data['code'];
      if (code == 401) {
        return true;
      }
    }
    return false;
  }

  Future<String> _obtainTokenForRetry(RequestOptions options) async {
    final usedToken = options.extra[_requestTokenKey]?.toString() ?? '';
    final refreshed = await refreshSingleFlight(failedToken: usedToken);
    if (refreshed == null || refreshed.isEmpty) {
      throw AuthCircuitOpenException('未能获取有效 Token');
    }
    return refreshed;
  }

  Future<Response<dynamic>> _replayRequest(
    RequestOptions original,
    String newToken,
  ) {
    final headers = Map<String, dynamic>.from(original.headers)
      ..['Authorization'] = newToken;
    final extra = Map<String, dynamic>.from(original.extra)
      ..[_retriedFlagKey] = true
      ..[_requestTokenKey] = newToken;

    final cloned = original.copyWith(
      headers: headers,
      extra: extra,
    );
    return _retryDio.fetch<dynamic>(cloned);
  }
}
