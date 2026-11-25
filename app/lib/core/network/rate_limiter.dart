import 'dart:async';

/// 串行请求节流器：确保相邻两次 OpenList 元数据 API 调用至少间隔 [minInterval]。
class RequestRateLimiter {
  RequestRateLimiter({
    Duration minInterval = const Duration(milliseconds: 2000),
    Duration minAllowedInterval = const Duration(milliseconds: 2000),
    DateTime Function()? now,
    Future<void> Function(Duration)? delay,
  }) : _minAllowedInterval = minAllowedInterval,
       _minInterval = minInterval < minAllowedInterval ? minAllowedInterval : minInterval,
       _now = now ?? DateTime.now,
       _delay = delay ?? Future<void>.delayed;

  final Duration _minAllowedInterval;
  Duration _minInterval;
  final DateTime Function() _now;
  final Future<void> Function(Duration) _delay;

  Future<void> _queue = Future<void>.value();
  DateTime? _lastExecutedAt;

  Duration get minInterval => _minInterval;

  /// 更新节流间隔，低于 [minAllowedInterval] 时自动钳位。
  void updateMinInterval(Duration interval) {
    _minInterval = interval < _minAllowedInterval ? _minAllowedInterval : interval;
  }

  /// 在节流队列中排队执行只读 API 调用。
  Future<T> schedule<T>(Future<T> Function() action) {
    final completer = Completer<T>();

    _queue = _queue.then((_) async {
      try {
        if (_lastExecutedAt != null && _minInterval > Duration.zero) {
          final elapsed = _now().difference(_lastExecutedAt!);
          if (elapsed < _minInterval) {
            await _delay(_minInterval - elapsed);
          }
        }
        _lastExecutedAt = _now();
        final result = await action();
        if (!completer.isCompleted) {
          completer.complete(result);
        }
      } catch (e, st) {
        if (!completer.isCompleted) {
          completer.completeError(e, st);
        }
      }
    });

    return completer.future;
  }
}
