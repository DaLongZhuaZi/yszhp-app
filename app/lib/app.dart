import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'core/config/app_config.dart';
import 'core/providers/app_providers.dart';
import 'router/app_router.dart';

class YszhpApp extends ConsumerWidget {
  const YszhpApp({super.key, this.bootstrapAsync = true});

  final bool bootstrapAsync;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (bootstrapAsync) {
      ref.watch(_bootstrapProvider);
    }

    final router = ref.watch(appRouterProvider);
    final themeMode = ref.watch(themeModeProvider);

    return MaterialApp.router(
      title: AppConfig.appName,
      debugShowCheckedModeBanner: false,
      themeMode: themeMode,
      theme: ThemeData(
        useMaterial3: true,
        colorScheme: ColorScheme.fromSeed(
          seedColor: const Color(0xFF1890FF),
          brightness: Brightness.light,
        ),
      ),
      darkTheme: ThemeData(
        useMaterial3: true,
        colorScheme: ColorScheme.fromSeed(
          seedColor: const Color(0xFF1890FF),
          brightness: Brightness.dark,
        ),
      ),
      routerConfig: router,
    );
  }
}

final _bootstrapProvider = FutureProvider<void>((ref) async {
  await ref.read(storageManagerProvider).ensureInitialized();
  await ref.read(authServiceProvider).initialize();
  await ref.read(downloadEngineProvider).initialize();
  await ref.read(catalogRepositoryProvider).syncManifestIfAvailable();
});
