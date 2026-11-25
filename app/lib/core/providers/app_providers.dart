import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../features/auth/auth_service.dart';
import '../../features/auth/auth_state.dart';
import '../../features/catalog/catalog_repository.dart';
import '../../features/catalog/catalog_source.dart';
import '../../features/downloads/download_engine.dart';
import '../../features/search/search_service.dart';
import '../config/app_config.dart';
import '../network/mirror_health_manager.dart';
import '../network/openlist_client.dart';
import '../network/rate_limiter.dart';
import '../storage/app_database.dart';
import '../storage/native_bridge.dart';
import '../storage/storage_manager.dart';
import '../utils/share_export_service.dart';

final sharedPreferencesProvider = Provider<SharedPreferences>((ref) {
  throw UnimplementedError('sharedPreferencesProvider must be overridden in main');
});

final nativeBridgeProvider = Provider<NativePlatformBridge>((ref) {
  return const NativePlatformBridge();
});

final appDatabaseProvider = Provider<AppDatabase>((ref) {
  final db = AppDatabase();
  ref.onDispose(db.close);
  return db;
});

final storageManagerProvider = Provider<StorageManager>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final capMb = prefs.getInt('yszhp_l2_cap_mb') ?? AppConfig.defaultL2CacheLimitMb;
  return StorageManager(
    database: ref.watch(appDatabaseProvider),
    nativeBridge: ref.watch(nativeBridgeProvider),
    l2CapBytes: capMb * 1024 * 1024,
  );
});

final mirrorHealthManagerProvider = Provider<MirrorHealthManager>((ref) {
  return MirrorHealthManager();
});

final rateLimiterProvider = Provider<RequestRateLimiter>((ref) {
  final prefs = ref.watch(sharedPreferencesProvider);
  final ms = (prefs.getInt('yszhp_throttle_ms') ?? AppConfig.defaultThrottleMs)
      .clamp(AppConfig.minThrottleMs, 10000);
  return RequestRateLimiter(minInterval: Duration(milliseconds: ms));
});

final authServiceProvider = Provider<AuthService>((ref) {
  final service = AuthService(credentialStore: FlutterSecureCredentialStore());
  ref.onDispose(service.dispose);
  return service;
});

final openListClientProvider = Provider<OpenListClient>((ref) {
  final auth = ref.watch(authServiceProvider);
  final client = OpenListClient.create(
    rateLimiter: ref.watch(rateLimiterProvider),
    tokenProvider: () => auth.currentToken,
    refreshTokenCallback: auth.refreshStoredCredentials,
    onCircuitTripped: auth.handleCircuitTripped,
  );
  auth.attachClient(client);
  return client;
});

final catalogSourceProvider = Provider<CatalogSource>((ref) {
  return CompositeCatalogSource(
    openListClient: ref.watch(openListClientProvider),
  );
});

final catalogRepositoryProvider = Provider<CatalogRepository>((ref) {
  final repo = CatalogRepository(
    database: ref.watch(appDatabaseProvider),
    source: ref.watch(catalogSourceProvider),
    healthManager: ref.watch(mirrorHealthManagerProvider),
  );
  ref.onDispose(repo.dispose);
  return repo;
});

final searchServiceProvider = Provider<SearchService>((ref) {
  return SearchService(
    database: ref.watch(appDatabaseProvider),
    openListClient: ref.watch(openListClientProvider),
  );
});

final downloadEngineProvider = Provider<DownloadEngine>((ref) {
  final client = ref.watch(openListClientProvider);
  final engine = DownloadEngine(
    database: ref.watch(appDatabaseProvider),
    storageManager: ref.watch(storageManagerProvider),
    healthManager: ref.watch(mirrorHealthManagerProvider),
    signedUrlRefresher: client.getFileInfo,
  );
  ref.onDispose(engine.dispose);
  return engine;
});

final shareExportServiceProvider = Provider<ShareExportService>((ref) {
  return ShareExportService(nativeBridge: ref.watch(nativeBridgeProvider));
});

// --- 持久化设置 Notifiers ---

class ThemeModeNotifier extends Notifier<ThemeMode> {
  static const String _prefKey = 'yszhp_theme_mode';

  @override
  ThemeMode build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    final raw = prefs.getString(_prefKey);
    return switch (raw) {
      'light' => ThemeMode.light,
      'dark' => ThemeMode.dark,
      _ => ThemeMode.system,
    };
  }

  Future<void> setThemeMode(ThemeMode mode) async {
    state = mode;
    final prefs = ref.read(sharedPreferencesProvider);
    await prefs.setString(_prefKey, mode.name);
  }
}

final themeModeProvider = NotifierProvider<ThemeModeNotifier, ThemeMode>(
  ThemeModeNotifier.new,
);

class ThrottleIntervalNotifier extends Notifier<int> {
  static const String _prefKey = 'yszhp_throttle_ms';

  @override
  int build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return (prefs.getInt(_prefKey) ?? AppConfig.defaultThrottleMs)
        .clamp(AppConfig.minThrottleMs, 10000);
  }

  Future<void> setIntervalMs(int ms) async {
    final clamped = ms.clamp(AppConfig.minThrottleMs, 10000);
    state = clamped;
    ref.read(rateLimiterProvider).updateMinInterval(
          Duration(milliseconds: clamped),
        );
    await ref.read(sharedPreferencesProvider).setInt(_prefKey, clamped);
  }
}

final throttleIntervalMsProvider =
    NotifierProvider<ThrottleIntervalNotifier, int>(
  ThrottleIntervalNotifier.new,
);

class L2CacheCapNotifier extends Notifier<int> {
  static const String _prefKey = 'yszhp_l2_cap_mb';

  @override
  int build() {
    final prefs = ref.watch(sharedPreferencesProvider);
    return prefs.getInt(_prefKey) ?? AppConfig.defaultL2CacheLimitMb;
  }

  Future<void> setCapMb(int mb) async {
    state = mb;
    final storage = ref.read(storageManagerProvider);
    storage.updateL2CapMb(mb);
    await storage.evictL2IfNeeded();
    await ref.read(sharedPreferencesProvider).setInt(_prefKey, mb);
  }
}

final l2CacheCapMbProvider = NotifierProvider<L2CacheCapNotifier, int>(
  L2CacheCapNotifier.new,
);

class SelectedCatalogPathNotifier extends Notifier<String> {
  @override
  String build() => '/';

  void setPath(String path) => state = path;
}

final selectedCatalogPathProvider =
    NotifierProvider<SelectedCatalogPathNotifier, String>(
  SelectedCatalogPathNotifier.new,
);

class SelectedDetailNodeNotifier extends Notifier<FsNode?> {
  @override
  FsNode? build() => null;

  void select(FsNode? node) => state = node;
}

final selectedDetailNodeProvider =
    NotifierProvider<SelectedDetailNodeNotifier, FsNode?>(
  SelectedDetailNodeNotifier.new,
);

class ResumableBannerDismissedNotifier extends Notifier<bool> {
  @override
  bool build() => false;

  void dismiss() => state = true;
}

final resumableBannerDismissedProvider =
    NotifierProvider<ResumableBannerDismissedNotifier, bool>(
  ResumableBannerDismissedNotifier.new,
);

class MirrorStatusesNotifier extends Notifier<AsyncValue<List<NodeHealthStatus>>> {
  @override
  AsyncValue<List<NodeHealthStatus>> build() {
    Future<void>.microtask(refresh);
    return const AsyncValue<List<NodeHealthStatus>>.loading();
  }

  Future<void> refresh() async {
    state = const AsyncValue<List<NodeHealthStatus>>.loading();
    try {
      final results = await ref.read(mirrorHealthManagerProvider).probeAllNodes();
      state = AsyncValue<List<NodeHealthStatus>>.data(results);
    } catch (e, st) {
      state = AsyncValue<List<NodeHealthStatus>>.error(e, st);
    }
  }
}

final mirrorStatusesProvider =
    NotifierProvider<MirrorStatusesNotifier, AsyncValue<List<NodeHealthStatus>>>(
  MirrorStatusesNotifier.new,
);

// --- Stream Providers ---

final authStateProvider = StreamProvider<AuthState>((ref) async* {
  final auth = ref.watch(authServiceProvider);
  yield auth.currentState;
  yield* auth.stateStream;
});

final catalogSyncStatusProvider = StreamProvider<CatalogSyncStatus>((ref) async* {
  final repo = ref.watch(catalogRepositoryProvider);
  yield repo.currentStatus;
  yield* repo.statusStream;
});

final downloadTasksProvider = StreamProvider<List<DownloadTask>>((ref) {
  return ref.watch(appDatabaseProvider).watchDownloadTasks();
});

final cachedFilesProvider = StreamProvider<List<CachedFile>>((ref) {
  return ref.watch(appDatabaseProvider).watchCachedFiles();
});

final favoritesProvider = StreamProvider<List<Favorite>>((ref) {
  return ref.watch(appDatabaseProvider).watchFavorites();
});

final recentItemsProvider = StreamProvider<List<RecentItem>>((ref) {
  return ref.watch(appDatabaseProvider).watchRecentItems();
});

final diskFullAlertProvider = StreamProvider<String>((ref) {
  return ref.watch(downloadEngineProvider).diskFullEvents;
});

final directoryChildrenProvider =
    StreamProvider.family<List<FsNode>, String>((ref, path) {
  return ref.watch(catalogRepositoryProvider).watchDirectory(path);
});

final isFavoriteProvider = StreamProvider.family<bool, String>((ref, path) {
  return ref.watch(appDatabaseProvider).watchIsFavorite(path);
});
