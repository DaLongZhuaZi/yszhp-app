import 'dart:async';
import 'dart:io';

import 'package:background_downloader/background_downloader.dart' as bd;
import 'package:dio/dio.dart';

import 'download_models.dart';

class TransportDownloadRequest {
  const TransportDownloadRequest({
    required this.taskId,
    required this.url,
    required this.partPath,
    required this.finalPath,
    required this.expectedSize,
    required this.cancelToken,
    required this.onProgress,
    this.etag,
    this.headers = const <String, String>{},
  });

  final String taskId;
  final String url;
  final String partPath;
  final String finalPath;
  final int expectedSize;
  final String? etag;
  final Map<String, String> headers;
  final CancelToken cancelToken;
  final void Function(int downloadedBytes, int totalBytes) onProgress;
}

class TransportDownloadResult {
  const TransportDownloadResult({
    required this.localPath,
    required this.sizeBytes,
    this.etag,
  });

  final String localPath;
  final int sizeBytes;
  final String? etag;
}

/// 可替换的下载传输层抽象（桌面端及单测走 [DioRangeDownloadTransport]，移动端可配合 [MobileBackgroundDownloadBridge]）。
abstract class DownloadTransport {
  Future<TransportDownloadResult> downloadWithRange(
    TransportDownloadRequest request,
  );
}

/// 严格实现 HTTP Range / 200 / 206 / 416 / 完整性校验 / 原子 rename 的单连接传输引擎。
class DioRangeDownloadTransport implements DownloadTransport {
  DioRangeDownloadTransport({Dio? dio})
    : _dio =
          dio ??
          Dio(
            BaseOptions(
              connectTimeout: const Duration(seconds: 15),
              receiveTimeout: const Duration(minutes: 5),
            ),
          );

  final Dio _dio;

  @override
  Future<TransportDownloadResult> downloadWithRange(
    TransportDownloadRequest request,
  ) async {
    final partFile = File(request.partPath);
    await partFile.parent.create(recursive: true);

    var offset = 0;
    if (await partFile.exists()) {
      offset = await partFile.length();
    }

    if (request.expectedSize > 0 && offset == request.expectedSize) {
      await _promotePartToFinal(partFile, request.finalPath);
      return TransportDownloadResult(
        localPath: request.finalPath,
        sizeBytes: request.expectedSize,
        etag: request.etag,
      );
    }

    if (request.expectedSize > 0 && offset > request.expectedSize) {
      await _deleteQuietly(partFile);
      offset = 0;
    }

    final reqHeaders = <String, dynamic>{...request.headers};
    if (offset > 0) {
      reqHeaders['Range'] = 'bytes=$offset-';
      if (request.etag != null && request.etag!.isNotEmpty) {
        reqHeaders['If-Range'] = request.etag!;
      }
    }

    late final Response<ResponseBody> response;
    try {
      response = await _dio.get<ResponseBody>(
        request.url,
        cancelToken: request.cancelToken,
        options: Options(
          responseType: ResponseType.stream,
          headers: reqHeaders,
          validateStatus: (_) => true,
        ),
      );
    } on DioException catch (e) {
      if (CancelToken.isCancel(e)) {
        throw const TransportCanceledException();
      }
      rethrow;
    }

    final statusCode = response.statusCode ?? 0;
    final body = response.data;
    final responseEtag = response.headers.value('etag') ?? request.etag;

    if (statusCode == 416) {
      await _drainBodyQuietly(body);
      if (request.expectedSize > 0 && offset == request.expectedSize) {
        await _promotePartToFinal(partFile, request.finalPath);
        return TransportDownloadResult(
          localPath: request.finalPath,
          sizeBytes: request.expectedSize,
          etag: responseEtag,
        );
      }
      await _deleteQuietly(partFile);
      throw const TransportHttpException(
        416,
        'Range Not Satisfiable: 已清理异常分片，将从 0 重新下载',
      );
    }

    if (statusCode != 200 && statusCode != 206) {
      await _drainBodyQuietly(body);
      throw TransportHttpException(statusCode, 'HTTP $statusCode');
    }

    if (body == null) {
      throw const TransportHttpException(500, '空响应流');
    }

    final FileMode writeMode;
    var writtenBytes = 0;
    var expectedTotal = request.expectedSize;

    if (statusCode == 206) {
      final contentRange = response.headers.value('content-range');
      final parsedRange = _parseContentRange(contentRange);
      if (parsedRange != null) {
        if (parsedRange.start != offset) {
          await _drainBodyQuietly(body);
          await _deleteQuietly(partFile);
          throw TransportHttpException(
            416,
            'Content-Range 起点不匹配: expect $offset, got ${parsedRange.start}',
          );
        }
        if (parsedRange.total != null && parsedRange.total! > 0) {
          expectedTotal = parsedRange.total!;
        }
      }
      writeMode = FileMode.append;
      writtenBytes = offset;
    } else {
      // 200 OK：必须截断清空已有 .part 文件再从字节 0 写入，严禁直接追加造成文件头尾拼接损坏！
      writeMode = FileMode.write;
      writtenBytes = 0;
      final contentLen = int.tryParse(response.headers.value('content-length') ?? '');
      if (expectedTotal <= 0 && contentLen != null && contentLen > 0) {
        expectedTotal = contentLen;
      }
    }

    IOSink? sink;
    try {
      sink = partFile.openWrite(mode: writeMode);
      await for (final chunk in body.stream) {
        if (request.cancelToken.isCancelled) {
          throw const TransportCanceledException();
        }
        sink.add(chunk);
        writtenBytes += chunk.length;
        request.onProgress(writtenBytes, expectedTotal);
      }
      await sink.flush();
      await sink.close();
      sink = null;
    } on FileSystemException catch (e) {
      await _closeSinkQuietly(sink);
      if (_isDiskFullException(e)) {
        throw TransportHttpException(
          507,
          '设备存储空间不足: ${e.message}',
          isDiskFull: true,
        );
      }
      rethrow;
    } on DioException catch (e) {
      await _closeSinkQuietly(sink);
      if (CancelToken.isCancel(e)) {
        throw const TransportCanceledException();
      }
      rethrow;
    } catch (e) {
      await _closeSinkQuietly(sink);
      if (request.cancelToken.isCancelled || e is TransportCanceledException) {
        throw const TransportCanceledException();
      }
      rethrow;
    }

    final actualSize = await partFile.length();
    if (expectedTotal > 0 && actualSize != expectedTotal) {
      throw TransportHttpException(
        500,
        '文件校验未通过（已写 $actualSize / 预期 $expectedTotal 字节）',
      );
    }

    await _promotePartToFinal(partFile, request.finalPath);
    return TransportDownloadResult(
      localPath: request.finalPath,
      sizeBytes: actualSize,
      etag: responseEtag,
    );
  }

  Future<void> _promotePartToFinal(File partFile, String finalPath) async {
    final finalFile = File(finalPath);
    await finalFile.parent.create(recursive: true);
    if (await finalFile.exists()) {
      await finalFile.delete();
    }
    await partFile.rename(finalPath);
  }

  Future<void> _drainBodyQuietly(ResponseBody? body) async {
    if (body == null) return;
    try {
      await body.stream.drain<void>();
    } catch (_) {}
  }

  Future<void> _closeSinkQuietly(IOSink? sink) async {
    if (sink == null) return;
    try {
      await sink.flush();
    } catch (_) {}
    try {
      await sink.close();
    } catch (_) {}
  }

  Future<void> _deleteQuietly(File file) async {
    try {
      if (await file.exists()) {
        await file.delete();
      }
    } catch (_) {}
  }

  static bool _isDiskFullException(FileSystemException e) {
    final code = e.osError?.errorCode;
    // Linux/macOS ENOSPC = 28; Windows ERROR_DISK_FULL = 112
    if (code == 28 || code == 112) {
      return true;
    }
    final msg = '${e.message} ${e.osError?.message ?? ''}'.toLowerCase();
    return msg.contains('no space left') ||
        msg.contains('not enough space') ||
        msg.contains('disk full');
  }

  static _ParsedContentRange? _parseContentRange(String? header) {
    if (header == null || header.isEmpty) return null;
    final match = RegExp(r'bytes\s+(\d+)-(\d+)/(\d+|\*)').firstMatch(header);
    if (match == null) return null;
    final start = int.tryParse(match.group(1)!);
    final end = int.tryParse(match.group(2)!);
    final totalStr = match.group(3)!;
    final total = totalStr == '*' ? null : int.tryParse(totalStr);
    if (start == null || end == null) return null;
    return _ParsedContentRange(start: start, end: end, total: total);
  }
}

class _ParsedContentRange {
  const _ParsedContentRange({
    required this.start,
    required this.end,
    required this.total,
  });

  final int start;
  final int end;
  final int? total;
}

/// 移动端 `background_downloader` 系统后台队列配置桥接（Android ForegroundService / iOS URLSession）。
class MobileBackgroundDownloadBridge {
  bool _configured = false;

  Future<void> configureIfSupported() async {
    if (_configured) return;
    if (!Platform.isAndroid && !Platform.isIOS) {
      return;
    }
    try {
      await bd.FileDownloader().configure(
        globalConfig: <(String, dynamic)>[
          (bd.Config.holdingQueue, (3, 3, 1)),
        ],
      );
      bd.FileDownloader().configureNotification(
        running: const bd.TaskNotification(
          '正在下载学习资料',
          '{displayName} ({progress})',
        ),
        complete: const bd.TaskNotification(
          '下载完成',
          '{displayName}',
        ),
        error: const bd.TaskNotification(
          '下载暂停或失败',
          '{displayName}',
        ),
        progressBar: true,
      );
      _configured = true;
    } catch (_) {
      // 非移动宿主或未挂载原生插件时忽略，不阻断引擎运行。
    }
  }
}
