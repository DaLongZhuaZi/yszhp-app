import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../core/network/mirror_path.dart';
import '../core/providers/app_providers.dart';
import '../features/catalog/catalog_page.dart';
import '../features/downloads/downloads_page.dart';
import '../features/library/library_page.dart';
import '../features/search/search_page.dart';
import '../features/settings/settings_page.dart';
import 'responsive_shell.dart';

final appRouterProvider = Provider<GoRouter>((ref) {
  return GoRouter(
    initialLocation: '/catalog',
    redirect: (context, state) {
      final uri = state.uri;
      if (uri.scheme == 'yszhp' && uri.host == 'open') {
        final target = uri.queryParameters['path'];
        if (target != null && target.isNotEmpty) {
          try {
            final normalized = normalizeLogicalPath(target);
            ref.read(selectedCatalogPathProvider.notifier).setPath(
                  extractParentPath(normalized) == '/'
                      ? normalized
                      : extractParentPath(normalized),
                );
          } catch (_) {}
        }
        return '/catalog';
      }
      return null;
    },
    routes: <RouteBase>[
      StatefulShellRoute.indexedStack(
        builder: (context, state, navigationShell) {
          return ResponsiveShell(navigationShell: navigationShell);
        },
        branches: <StatefulShellBranch>[
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: '/catalog',
                builder: (_, _) => const CatalogPage(),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: '/search',
                builder: (_, _) => const SearchPage(),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: '/downloads',
                builder: (_, _) => const DownloadsPage(),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: '/library',
                builder: (_, _) => const LibraryPage(),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: <RouteBase>[
              GoRoute(
                path: '/settings',
                builder: (_, _) => const SettingsPage(),
              ),
            ],
          ),
        ],
      ),
    ],
  );
});
