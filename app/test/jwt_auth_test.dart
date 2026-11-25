import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:yszhp_app/core/network/jwt_utils.dart';
import 'package:yszhp_app/core/network/openlist_client.dart';
import 'package:yszhp_app/core/network/rate_limiter.dart';
import 'package:yszhp_app/features/auth/auth_service.dart';
import 'package:yszhp_app/features/auth/auth_state.dart';

String _makeJwtWithExp(int expSeconds) {
  String enc(Map<String, dynamic> m) =>
      base64Url.encode(utf8.encode(jsonEncode(m))).replaceAll('=', '');
  return '${enc({'alg': 'HS256', 'typ': 'JWT'})}.${enc({'exp': expSeconds})}.sig';
}

void main() {
  group('JWT auth, single-flight refresh, and 2-failure circuit breaker', () {
    test('computes OpenList salted password SHA-256 and decodes exp', () {
      final h1 = hashOpenListPassword('demo-pass');
      final h2 = hashOpenListPassword('demo-pass');
      expect(h1, hasLength(64));
      expect(h1, h2);
      expect(h1, isNot('demo-pass'));

      final now = DateTime.utc(2026, 11, 26, 4, 0);
      final expiring = _makeJwtWithExp(
        now.add(const Duration(minutes: 45)).millisecondsSinceEpoch ~/ 1000,
      );
      final fresh = _makeJwtWithExp(
        now.add(const Duration(hours: 10)).millisecondsSinceEpoch ~/ 1000,
      );

      expect(isTokenExpiringSoon(expiring, now: now), isTrue);
      expect(isTokenExpiringSoon(fresh, now: now), isFalse);
      expect(isTokenExpiringSoon('', now: now), isFalse);
    });

    test('concurrent HTTP 401 and JSON code 401 trigger only ONE login refresh', () async {
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      var loginCalls = 0;
      final seenAuthHeaders = <String?>[];
      const freshToken = 'fresh.jwt.token';
      const oldToken = 'expired.jwt.token';

      server.listen((req) async {
        final bodyStr = await utf8.decodeStream(req);
        if (req.uri.path == '/api/auth/login/hash') {
          loginCalls++;
          await Future<void>.delayed(const Duration(milliseconds: 30));
          req.response
            ..statusCode = 200
            ..headers.contentType = ContentType.json
            ..write(jsonEncode({'code': 200, 'message': 'success', 'data': {'token': freshToken}}))
            ..close();
          return;
        }

        final authHeader = req.headers.value('authorization');
        seenAuthHeaders.add(authHeader);

        if (authHeader != freshToken) {
          // 混合模拟 HTTP 401 与 HTTP 200 JSON code 401
          final bodyMap = bodyStr.isNotEmpty ? jsonDecode(bodyStr) as Map<String, dynamic> : {};
          if (bodyMap['path'] == '/json401') {
            req.response
              ..statusCode = 200
              ..headers.contentType = ContentType.json
              ..write(jsonEncode({'code': 401, 'message': 'Token is expired', 'data': null}))
              ..close();
          } else {
            req.response
              ..statusCode = 401
              ..headers.contentType = ContentType.json
              ..write(jsonEncode({'code': 401, 'message': 'Token is expired'}))
              ..close();
          }
          return;
        }

        req.response
          ..statusCode = 200
          ..headers.contentType = ContentType.json
          ..write(
            jsonEncode({
              'code': 200,
              'message': 'success',
              'data': {'content': [], 'total': 0, 'readme': '', 'header': ''},
            }),
          )
          ..close();
      });

      final store = MemoryCredentialStore();
      await store.write('yszhp_jwt_token', oldToken);
      await store.write('yszhp_username', 'test_reader');
      await store.write('yszhp_password_hash', hashOpenListPassword('secret'));

      final auth = AuthService(credentialStore: store);
      final client = OpenListClient.create(
        baseUrl: 'http://127.0.0.1:${server.port}',
        rateLimiter: RequestRateLimiter(minAllowedInterval: Duration.zero, minInterval: Duration.zero),
        tokenProvider: () => auth.currentToken,
        refreshTokenCallback: auth.refreshStoredCredentials,
        onCircuitTripped: auth.handleCircuitTripped,
      );
      auth.attachClient(client);
      // 跳过冷启动主动刷新以测试并发被动队列锁
      await store.write('yszhp_jwt_token', oldToken);
      // 用一个较长 exp 绕过冷启动预刷新，但在服务端将其视为过期
      final longFakeOld = _makeJwtWithExp(
        DateTime.now().toUtc().add(const Duration(hours: 24)).millisecondsSinceEpoch ~/ 1000,
      );
      await store.write('yszhp_jwt_token', longFakeOld);
      await auth.initialize(verifyRemote: false);

      final results = await Future.wait<Object>(<Future<Object>>[
        client.listDirectory('/json401'),
        client.getMe(),
        client.getMe(),
        client.getPublicSettings(),
      ]);
      expect(results.length, 4);
      expect(loginCalls, 1);
      expect(seenAuthHeaders.where((h) => h == freshToken).length, 4);
      expect(seenAuthHeaders.every((h) => !(h ?? '').startsWith('Bearer ')), isTrue);

      auth.dispose();
      await server.close(force: true);
    });

    test('circuit breaker trips after 2 consecutive refresh failures and clears credentials', () async {
      final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
      var loginCalls = 0;

      server.listen((req) {
        if (req.uri.path == '/api/auth/login/hash') {
          loginCalls++;
          req.response
            ..statusCode = 400
            ..headers.contentType = ContentType.json
            ..write(jsonEncode({'code': 400, 'message': 'password is incorrect'}))
            ..close();
          return;
        }
        req.response
          ..statusCode = 401
          ..headers.contentType = ContentType.json
          ..write(jsonEncode({'code': 401, 'message': 'Token is expired'}))
          ..close();
      });

      final store = MemoryCredentialStore();
      final validFormatToken = _makeJwtWithExp(
        DateTime.now().toUtc().add(const Duration(hours: 24)).millisecondsSinceEpoch ~/ 1000,
      );
      await store.write('yszhp_jwt_token', validFormatToken);
      await store.write('yszhp_username', 'test_reader');
      await store.write('yszhp_password_hash', hashOpenListPassword('wrong'));

      final auth = AuthService(credentialStore: store);
      final client = OpenListClient.create(
        baseUrl: 'http://127.0.0.1:${server.port}',
        rateLimiter: RequestRateLimiter(minAllowedInterval: Duration.zero, minInterval: Duration.zero),
        tokenProvider: () => auth.currentToken,
        refreshTokenCallback: auth.refreshStoredCredentials,
        onCircuitTripped: auth.handleCircuitTripped,
      );
      auth.attachClient(client);
      await auth.initialize(verifyRemote: false);

      // 第 1 次失败
      await expectLater(client.listDirectory('/a'), throwsException);
      expect(loginCalls, 1);
      expect(auth.currentState.mode, isNot(AuthMode.circuitOpen));

      // 第 2 次失败 -> 触发熔断！
      await expectLater(client.listDirectory('/b'), throwsException);
      expect(loginCalls, 2);
      expect(auth.currentState.mode, AuthMode.circuitOpen);
      expect(await store.read('yszhp_jwt_token'), isNull);
      expect(await store.read('yszhp_password_hash'), isNull);

      // 第 3 次请求被熔断器拦住，不再打到登录接口
      await expectLater(client.listDirectory('/c'), throwsException);
      expect(loginCalls, 2);

      auth.dispose();
      await server.close(force: true);
    });
  });
}
