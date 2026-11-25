import 'package:drift/drift.dart';
import 'package:drift/native.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:yszhp_app/app.dart';
import 'package:yszhp_app/core/config/app_config.dart';
import 'package:yszhp_app/core/network/mirror_health_manager.dart';
import 'package:yszhp_app/core/providers/app_providers.dart';
import 'package:yszhp_app/core/storage/app_database.dart';
import 'package:yszhp_app/features/catalog/catalog_source.dart';

class _FakeCatalogSource implements CatalogSource {
  @override
  Future<List<CatalogNodeInput>> fetchDirectory(String path) async {
    if (path != '/') return const <CatalogNodeInput>[];
    return <CatalogNodeInput>[
      const CatalogNodeInput(
        path: '/中文类',
        parentPath: '/',
        name: '中文类',
        size: 0,
        modified: null,
        isDir: true,
        subject: '中文类',
        ext: '',
        fingerprint: '',
        hashInfo: 'null',
      ),
      const CatalogNodeInput(
        path: '/高等数学',
        parentPath: '/',
        name: '高等数学',
        size: 0,
        modified: null,
        isDir: true,
        subject: '高等数学',
        ext: '',
        fingerprint: '',
        hashInfo: 'null',
      ),
    ];
  }

  @override
  Future<ManifestFetchResult> tryLoadManifest({
    required String mirrorBase,
    String? ifNoneMatch,
  }) async {
    return const ManifestFetchResult(status: ManifestLoadStatus.notFound);
  }
}

class _FakeMirrorHealthManager extends MirrorHealthManager {
  @override
  Future<List<NodeHealthStatus>> probeAllNodes() async {
    return <NodeHealthStatus>[
      NodeHealthStatus(
        baseUrl: AppConfig.defaultMirrorBase,
        label: '统一入口 (dl)',
        healthy: true,
        checkedAt: DateTime.now(),
        latencyMs: 12,
        statusCode: 200,
      ),
    ];
  }

  @override
  Future<String> selectActiveMirror({bool forceRefresh = false}) async {
    return AppConfig.defaultMirrorBase;
  }
}

void main() {
  testWidgets('YszhpApp mounts navigation shell and switches dark mode', (
    tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    final prefs = await SharedPreferences.getInstance();
    final db = AppDatabase(
      DatabaseConnection(
        NativeDatabase.memory(),
        closeStreamsSynchronously: true,
      ),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          sharedPreferencesProvider.overrideWithValue(prefs),
          appDatabaseProvider.overrideWithValue(db),
          catalogSourceProvider.overrideWithValue(_FakeCatalogSource()),
          mirrorHealthManagerProvider.overrideWithValue(_FakeMirrorHealthManager()),
        ],
        child: const YszhpApp(bootstrapAsync: false),
      ),
    );
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 50));
    }

    expect(find.text('资料库'), findsWidgets);
    expect(find.text('搜索'), findsWidgets);
    expect(find.text('下载'), findsWidgets);
    expect(find.text('收藏'), findsWidgets);
    expect(find.text('设置'), findsWidgets);
    expect(find.text('中文类'), findsOneWidget);
    expect(find.text('高等数学'), findsOneWidget);

    await tester.tap(find.text('设置').last);
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 50));
    }
    expect(find.text('外观主题（深色模式）'), findsOneWidget);

    await tester.tap(find.text('深色'));
    for (var i = 0; i < 5; i++) {
      await tester.pump(const Duration(milliseconds: 50));
    }
    expect(prefs.getString('yszhp_theme_mode'), ThemeMode.dark.name);

    await tester.pumpWidget(const SizedBox());
    await tester.pump(const Duration(milliseconds: 10));
    await db.close();
  });
}
