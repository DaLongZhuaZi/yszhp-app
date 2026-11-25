import '../../core/network/openlist_client.dart';

enum AuthMode {
  guest,
  authenticated,
  circuitOpen,
}

/// 当前登录态与权限位（前端据此隐藏任何不可用的写/管理入口）。
class AuthState {
  const AuthState({
    required this.mode,
    this.username = 'guest',
    this.basePath = '/',
    this.permission = 0,
    this.tokenExpiresAt,
    this.lastError,
    this.isBusy = false,
  });

  final AuthMode mode;
  final String username;
  final String basePath;
  final int permission;
  final DateTime? tokenExpiresAt;
  final String? lastError;
  final bool isBusy;

  bool get isGuest => mode == AuthMode.guest;
  bool get isAuthenticated => mode == AuthMode.authenticated;
  bool get isCircuitOpen => mode == AuthMode.circuitOpen;

  /// 客户端强制只读，绝不暴露写操作或管理入口。
  bool get isReadOnlyUi => true;

  AuthState copyWith({
    AuthMode? mode,
    String? username,
    String? basePath,
    int? permission,
    DateTime? tokenExpiresAt,
    String? lastError,
    bool clearError = false,
    bool? isBusy,
  }) {
    return AuthState(
      mode: mode ?? this.mode,
      username: username ?? this.username,
      basePath: basePath ?? this.basePath,
      permission: permission ?? this.permission,
      tokenExpiresAt: tokenExpiresAt ?? this.tokenExpiresAt,
      lastError: clearError ? null : (lastError ?? this.lastError),
      isBusy: isBusy ?? this.isBusy,
    );
  }

  factory AuthState.fromUserInfo(OpenListUserInfo info, {DateTime? expiresAt}) {
    final isGuestUser = info.username.isEmpty || info.username == 'guest';
    return AuthState(
      mode: isGuestUser ? AuthMode.guest : AuthMode.authenticated,
      username: info.username.isEmpty ? 'guest' : info.username,
      basePath: info.basePath,
      permission: info.permission,
      tokenExpiresAt: expiresAt,
    );
  }
}
