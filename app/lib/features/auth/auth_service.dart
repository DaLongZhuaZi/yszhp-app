import 'dart:async';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

import '../../core/network/jwt_utils.dart';
import '../../core/network/openlist_client.dart';
import 'auth_state.dart';

/// 凭据安全存储抽象（仅存 JWT 与密码 SHA-256 摘要，绝不存储明文密码）。
abstract class SecureCredentialStore {
  Future<String?> read(String key);
  Future<void> write(String key, String value);
  Future<void> delete(String key);
}

class FlutterSecureCredentialStore implements SecureCredentialStore {
  FlutterSecureCredentialStore([FlutterSecureStorage? storage])
    : _storage =
          storage ??
          const FlutterSecureStorage(
            aOptions: AndroidOptions(),
          );

  final FlutterSecureStorage _storage;

  @override
  Future<void> delete(String key) => _storage.delete(key: key);

  @override
  Future<String?> read(String key) => _storage.read(key: key);

  @override
  Future<void> write(String key, String value) =>
      _storage.write(key: key, value: value);
}

class MemoryCredentialStore implements SecureCredentialStore {
  final Map<String, String> _values = <String, String>{};

  @override
  Future<void> delete(String key) async => _values.remove(key);

  @override
  Future<String?> read(String key) async => _values[key];

  @override
  Future<void> write(String key, String value) async => _values[key] = value;
}

/// 认证与 JWT 无感续期服务。
///
/// 不在代码里硬编码任何真实账号密码：
/// - 启动默认支持免登 Guest 只读访问；
/// - 用户可在登录窗输入公共只读账号或其他账号，密码前端立即哈希后持久化。
class AuthService {
  AuthService({
    required SecureCredentialStore credentialStore,
    DateTime Function()? now,
  }) : _store = credentialStore,
       _now = now ?? DateTime.now;

  static const String _keyJwtToken = 'yszhp_jwt_token';
  static const String _keyUsername = 'yszhp_username';
  static const String _keyPasswordHash = 'yszhp_password_hash';
  static const String _keyOpenListBase = 'yszhp_openlist_base';

  final SecureCredentialStore _store;
  final DateTime Function() _now;

  String? _cachedToken;
  String? _cachedUsername;
  String? _cachedPasswordHash;
  OpenListClient? _client;

  final StreamController<AuthState> _stateController =
      StreamController<AuthState>.broadcast();
  AuthState _state = const AuthState(mode: AuthMode.guest);

  AuthState get currentState => _state;
  Stream<AuthState> get stateStream => _stateController.stream;
  String? get currentToken => _cachedToken;

  void attachClient(OpenListClient client) {
    _client = client;
  }

  void _emit(AuthState next) {
    _state = next;
    if (!_stateController.isClosed) {
      _stateController.add(next);
    }
  }

  /// 冷启动恢复本地安全存储，并在必要时预刷新即将过期的 JWT（< 2 小时）。
  Future<void> initialize({bool verifyRemote = true}) async {
    try {
      _cachedToken = await _store.read(_keyJwtToken);
      _cachedUsername = await _store.read(_keyUsername);
      _cachedPasswordHash = await _store.read(_keyPasswordHash);
      final savedBase = await _store.read(_keyOpenListBase);
      if (savedBase != null && savedBase.isNotEmpty) {
        _client?.updateBaseUrl(savedBase);
      }
    } catch (_) {
      // 测试环境或受限沙盒读取失败时回退免登态。
      _cachedToken = null;
      _cachedUsername = null;
      _cachedPasswordHash = null;
    }

    final token = _cachedToken;
    if (token != null && token.isNotEmpty) {
      if (isTokenExpiringSoon(token, now: _now())) {
        try {
          await refreshStoredCredentials();
        } catch (_) {
          // 若续期触发熔断，已在回调里处理；否则保留本地状态待后续交互触发。
        }
      } else {
        _emit(
          AuthState(
            mode: AuthMode.authenticated,
            username: _cachedUsername ?? 'user',
            tokenExpiresAt: decodeJwtExpiry(token),
          ),
        );
      }
    } else {
      _emit(const AuthState(mode: AuthMode.guest, username: 'guest'));
    }

    if (verifyRemote) {
      await verifyRemotePermissionsQuietly();
    }
  }

  /// 校验 `/api/me` 权限位；网络异常时保持离线可用。
  Future<void> verifyRemotePermissionsQuietly() async {
    final client = _client;
    if (client == null) return;
    try {
      final info = await client.getMe();
      _emit(
        AuthState.fromUserInfo(
          info,
          expiresAt: _cachedToken == null ? null : decodeJwtExpiry(_cachedToken!),
        ),
      );
    } catch (_) {
      // 离线或弱网时静默忽略，允许继续浏览本地 SWR 缓存。
    }
  }

  /// 在启动批量下载或长队列任务前检查 JWT 剩余有效期（< 2h 提前静默续期）。
  Future<void> ensureFreshTokenBeforeBatch() async {
    final token = _cachedToken;
    if (token == null || token.isEmpty) {
      return;
    }
    if (isTokenExpiringSoon(token, now: _now())) {
      await refreshStoredCredentials();
    }
  }

  /// 使用用户输入的明文密码（立即计算 SHA-256，不落盘明文）登录。
  Future<AuthState> login({
    required String username,
    required String plainPassword,
  }) async {
    final client = _client;
    if (client == null) {
      throw StateError('OpenListClient 尚未绑定到 AuthService');
    }

    final cleanUser = username.trim();
    if (cleanUser.isEmpty || plainPassword.isEmpty) {
      throw ArgumentError('用户名和密码不能为空');
    }

    _emit(_state.copyWith(isBusy: true, clearError: true));
    try {
      final passwordHash = hashOpenListPassword(plainPassword);
      final token = await client.loginWithHash(
        username: cleanUser,
        passwordHash: passwordHash,
      );

      _cachedToken = token;
      _cachedUsername = cleanUser;
      _cachedPasswordHash = passwordHash;
      await _store.write(_keyJwtToken, token);
      await _store.write(_keyUsername, cleanUser);
      await _store.write(_keyPasswordHash, passwordHash);

      client.authInterceptor?.resetCircuitBreaker();

      var nextState = AuthState(
        mode: AuthMode.authenticated,
        username: cleanUser,
        tokenExpiresAt: decodeJwtExpiry(token),
      );
      try {
        final me = await client.getMe();
        nextState = AuthState.fromUserInfo(
          me,
          expiresAt: decodeJwtExpiry(token),
        );
      } catch (_) {
        // 已拿到有效 JWT，/api/me 失败不阻塞登录。
      }
      _emit(nextState);
      return nextState;
    } catch (e) {
      final errState = _state.copyWith(
        isBusy: false,
        lastError: '登录失败：$e',
      );
      _emit(errState);
      rethrow;
    }
  }

  /// 供 `JwtAuthInterceptor` 单飞调用的无感续期方法。
  Future<String?> refreshStoredCredentials() async {
    final client = _client;
    if (client == null) {
      throw StateError('OpenListClient 尚未绑定到 AuthService');
    }

    final user = _cachedUsername;
    final hash = _cachedPasswordHash;
    if (user == null || user.isEmpty || hash == null || hash.isEmpty) {
      throw StateError('当前为免登 Guest 模式，无可用持久化凭据');
    }

    final token = await client.loginWithHash(
      username: user,
      passwordHash: hash,
    );
    _cachedToken = token;
    await _store.write(_keyJwtToken, token);
    _emit(
      _state.copyWith(
        mode: AuthMode.authenticated,
        username: user,
        tokenExpiresAt: decodeJwtExpiry(token),
        clearError: true,
        isBusy: false,
      ),
    );
    return token;
  }

  /// 当连续 2 次重登失败时由拦截器触发熔断：立即清空失效凭据并提示用户。
  Future<void> handleCircuitTripped(String reason) async {
    await clearCredentials();
    _emit(
      AuthState(
        mode: AuthMode.circuitOpen,
        username: 'guest',
        lastError: reason,
      ),
    );
  }

  /// 退出登录并清除所有本地安全存储凭据，切回免登只读 Guest 模式。
  Future<void> logoutToGuest() async {
    await clearCredentials();
    _client?.authInterceptor?.resetCircuitBreaker();
    _emit(const AuthState(mode: AuthMode.guest, username: 'guest'));
    await verifyRemotePermissionsQuietly();
  }

  Future<void> clearCredentials() async {
    _cachedToken = null;
    _cachedUsername = null;
    _cachedPasswordHash = null;
    await _store.delete(_keyJwtToken);
    await _store.delete(_keyUsername);
    await _store.delete(_keyPasswordHash);
  }

  Future<void> saveServerBaseUrl(String url) async {
    await _store.write(_keyOpenListBase, url);
    _client?.updateBaseUrl(url);
  }

  void dispose() {
    _stateController.close();
  }
}
