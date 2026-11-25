enum DownloadStatus {
  queued,
  running,
  paused,
  completed,
  failed,
  canceled,
}

enum DownloadPriority {
  urgent(0),
  normal(1);

  const DownloadPriority(this.value);
  final int value;
}

class TransportHttpException implements Exception {
  const TransportHttpException(
    this.statusCode,
    this.message, {
    this.isDiskFull = false,
  });

  final int statusCode;
  final String message;
  final bool isDiskFull;

  @override
  String toString() => 'TransportHttpException($statusCode): $message';
}

class TransportCanceledException implements Exception {
  const TransportCanceledException();
}
