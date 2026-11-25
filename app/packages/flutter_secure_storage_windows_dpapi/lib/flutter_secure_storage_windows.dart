import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';
import 'dart:typed_data';

import 'package:ffi/ffi.dart';
import 'package:flutter_secure_storage_platform_interface/flutter_secure_storage_platform_interface.dart';
import 'package:path/path.dart' as p;
import 'package:path_provider/path_provider.dart';
import 'package:win32/win32.dart';

class _AsyncLock {
  Future<void> _last = Future<void>.value();

  Future<T> run<T>(Future<T> Function() fn) {
    final next = _last.then((_) => fn());
    _last = next.then<void>((_) {}, onError: (_) {});
    return next;
  }
}

/// 纯 Dart FFI Windows DPAPI 安全存储实现（去除对旧版 C++ ATL 迁移层的依赖）。
class FlutterSecureStorageWindows extends FlutterSecureStoragePlatform {
  FlutterSecureStorageWindows();

  final _lock = _AsyncLock();

  static void registerWith() {
    FlutterSecureStoragePlatform.instance = FlutterSecureStorageWindows();
  }

  Future<File> _storageFile() async {
    final supportDir = await getApplicationSupportDirectory();
    return File(p.join(supportDir.path, 'flutter_secure_storage.dat'));
  }

  Future<Map<String, String>> _loadMap() async {
    final file = await _storageFile();
    if (!await file.exists()) {
      return <String, String>{};
    }
    final encrypted = await file.readAsBytes();
    if (encrypted.isEmpty) {
      return <String, String>{};
    }

    final plainJson = using<String>((alloc) {
      final pEncrypted = alloc<Uint8>(encrypted.length);
      pEncrypted.asTypedList(encrypted.length).setAll(0, encrypted);

      final inBlob = alloc.allocate<CRYPT_INTEGER_BLOB>(
        sizeOf<CRYPT_INTEGER_BLOB>(),
      );
      inBlob.ref.cbData = encrypted.length;
      inBlob.ref.pbData = pEncrypted;

      final outBlob = alloc.allocate<CRYPT_INTEGER_BLOB>(
        sizeOf<CRYPT_INTEGER_BLOB>(),
      );
      final Win32Result(value: ok, error: err) = CryptUnprotectData(
        inBlob,
        null,
        null,
        null,
        0,
        outBlob,
      );
      if (!ok || outBlob.ref.pbData.address == NULL) {
        throw WindowsException(
          err.toHRESULT(),
          message: 'CryptUnprotectData failed',
        );
      }
      try {
        return utf8.decode(
          outBlob.ref.pbData.asTypedList(outBlob.ref.cbData),
        );
      } finally {
        LocalFree(HLOCAL(outBlob.ref.pbData.cast()));
      }
    });

    final decoded = jsonDecode(plainJson);
    if (decoded is! Map) {
      return <String, String>{};
    }
    return <String, String>{
      for (final entry in decoded.entries)
        if (entry.key is String && entry.value is String)
          entry.key as String: entry.value as String,
    };
  }

  Future<void> _saveMap(Map<String, String> data) async {
    final file = await _storageFile();
    final plainBytes = Uint8List.fromList(utf8.encode(jsonEncode(data)));

    final encryptedBytes = using<Uint8List>((alloc) {
      final pPlain = alloc<Uint8>(plainBytes.length);
      pPlain.asTypedList(plainBytes.length).setAll(0, plainBytes);

      final inBlob = alloc.allocate<CRYPT_INTEGER_BLOB>(
        sizeOf<CRYPT_INTEGER_BLOB>(),
      );
      inBlob.ref.cbData = plainBytes.length;
      inBlob.ref.pbData = pPlain;

      final outBlob = alloc.allocate<CRYPT_INTEGER_BLOB>(
        sizeOf<CRYPT_INTEGER_BLOB>(),
      );
      final Win32Result(value: ok, error: err) = CryptProtectData(
        inBlob,
        null,
        null,
        null,
        0,
        outBlob,
      );
      if (!ok || outBlob.ref.pbData.address == NULL) {
        throw WindowsException(
          err.toHRESULT(),
          message: 'CryptProtectData failed',
        );
      }
      try {
        return Uint8List.fromList(
          outBlob.ref.pbData.asTypedList(outBlob.ref.cbData),
        );
      } finally {
        LocalFree(HLOCAL(outBlob.ref.pbData.cast()));
      }
    });

    await file.parent.create(recursive: true);
    await file.writeAsBytes(encryptedBytes, flush: true);
  }

  @override
  Future<bool> containsKey({
    required String key,
    required Map<String, String> options,
  }) =>
      _lock.run(() async => (await _loadMap()).containsKey(key));

  @override
  Future<void> delete({
    required String key,
    required Map<String, String> options,
  }) =>
      _lock.run(() async {
        final map = await _loadMap();
        if (map.remove(key) != null) {
          await _saveMap(map);
        }
      });

  @override
  Future<void> deleteAll({required Map<String, String> options}) =>
      _lock.run(() async {
        final file = await _storageFile();
        if (await file.exists()) {
          await file.delete();
        }
      });

  @override
  Future<String?> read({
    required String key,
    required Map<String, String> options,
  }) =>
      _lock.run(() async => (await _loadMap())[key]);

  @override
  Future<Map<String, String>> readAll({
    required Map<String, String> options,
  }) =>
      _lock.run(_loadMap);

  @override
  Future<void> write({
    required String key,
    required String value,
    required Map<String, String> options,
  }) =>
      _lock.run(() async {
        final map = await _loadMap();
        map[key] = value;
        await _saveMap(map);
      });
}
