import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../core/config/app_config.dart';
import '../core/providers/app_providers.dart';
import '../features/auth/auth_state.dart';
import '../features/auth/login_dialog.dart';
import '../features/downloads/download_models.dart';
import '../features/settings/storage_management_page.dart';

class ResponsiveShell extends ConsumerWidget {
  const ResponsiveShell({super.key, required this.navigationShell});

  final StatefulNavigationShell navigationShell;

  static const List<NavigationDestination> _destinations =
      <NavigationDestination>[
    NavigationDestination(
      icon: Icon(Icons.folder_outlined),
      selectedIcon: Icon(Icons.folder),
      label: '资料库',
    ),
    NavigationDestination(
      icon: Icon(Icons.search_outlined),
      selectedIcon: Icon(Icons.search),
      label: '搜索',
    ),
    NavigationDestination(
      icon: Icon(Icons.download_outlined),
      selectedIcon: Icon(Icons.download),
      label: '下载',
    ),
    NavigationDestination(
      icon: Icon(Icons.star_outline),
      selectedIcon: Icon(Icons.star),
      label: '收藏',
    ),
    NavigationDestination(
      icon: Icon(Icons.settings_outlined),
      selectedIcon: Icon(Icons.settings),
      label: '设置',
    ),
  ];

  void _onSelectTab(int index) {
    navigationShell.goBranch(
      index,
      initialLocation: index == navigationShell.currentIndex,
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isWide =
        MediaQuery.sizeOf(context).width >= AppConfig.wideLayoutBreakpoint;
    final authState = ref.watch(authStateProvider).value;
    final tasks = ref.watch(downloadTasksProvider).value ?? const [];
    final pausedCount = tasks
        .where((t) => t.status == DownloadStatus.paused.name)
        .length;
    final bannerDismissed = ref.watch(resumableBannerDismissedProvider);
    final diskFullMessage = ref.watch(diskFullAlertProvider).value;

    final globalBanners = Column(
      mainAxisSize: MainAxisSize.min,
      children: <Widget>[
        if (authState?.mode == AuthMode.circuitOpen)
          MaterialBanner(
            backgroundColor: Theme.of(context).colorScheme.errorContainer,
            content: Text(
              '账号续期连续失败已熔断：${authState?.lastError ?? '请重新输入凭据或切回免登模式'}',
            ),
            actions: <Widget>[
              TextButton(
                onPressed: () => showLoginDialog(context, ref),
                child: const Text('重新登录'),
              ),
              TextButton(
                onPressed: () =>
                    ref.read(authServiceProvider).logoutToGuest(),
                child: const Text('切回 Guest'),
              ),
            ],
          ),
        if (diskFullMessage != null && diskFullMessage.isNotEmpty)
          MaterialBanner(
            backgroundColor: Theme.of(context).colorScheme.errorContainer,
            content: Text('磁盘空间不足，已自动暂停下载队列（$diskFullMessage）'),
            actions: <Widget>[
              TextButton(
                onPressed: () {
                  Navigator.of(context).push(
                    MaterialPageRoute<void>(
                      builder: (_) => const StorageManagementPage(),
                    ),
                  );
                },
                child: const Text('清理 L2 缓存'),
              ),
            ],
          ),
        if (pausedCount > 0 && !bannerDismissed)
          MaterialBanner(
            content: Text('检测到 $pausedCount 个未完成的断点续传任务，可一键恢复下载。'),
            actions: <Widget>[
              TextButton(
                onPressed: () async {
                  await ref
                      .read(authServiceProvider)
                      .ensureFreshTokenBeforeBatch();
                  await ref.read(downloadEngineProvider).resumeAllPaused();
                  ref.read(resumableBannerDismissedProvider.notifier).dismiss();
                },
                child: const Text('一键继续'),
              ),
              TextButton(
                onPressed: () => ref
                    .read(resumableBannerDismissedProvider.notifier)
                    .dismiss(),
                child: const Text('稍后'),
              ),
            ],
          ),
      ],
    );

    final bodyWithBanners = Column(
      children: <Widget>[
        globalBanners,
        Expanded(child: navigationShell),
      ],
    );

    if (isWide) {
      return Scaffold(
        body: Row(
          children: <Widget>[
            NavigationRail(
              selectedIndex: navigationShell.currentIndex,
              onDestinationSelected: _onSelectTab,
              labelType: NavigationRailLabelType.all,
              destinations: _destinations
                  .map(
                    (d) => NavigationRailDestination(
                      icon: d.icon,
                      selectedIcon: d.selectedIcon,
                      label: Text(d.label),
                    ),
                  )
                  .toList(),
            ),
            const VerticalDivider(width: 1),
            Expanded(child: bodyWithBanners),
          ],
        ),
      );
    }

    return Scaffold(
      body: bodyWithBanners,
      bottomNavigationBar: NavigationBar(
        selectedIndex: navigationShell.currentIndex,
        onDestinationSelected: _onSelectTab,
        destinations: _destinations,
      ),
    );
  }
}
