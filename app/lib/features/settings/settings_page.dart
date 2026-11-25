import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../core/providers/app_providers.dart';
import '../../core/utils/format_utils.dart';
import '../auth/auth_state.dart';
import '../auth/login_dialog.dart';
import 'storage_management_page.dart';

class SettingsPage extends ConsumerWidget {
  const SettingsPage({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final authAsync = ref.watch(authStateProvider);
    final authState = authAsync.value ?? const AuthState(mode: AuthMode.guest);
    final themeMode = ref.watch(themeModeProvider);
    final throttleMs = ref.watch(throttleIntervalMsProvider);
    final mirrorStatuses = ref.watch(mirrorStatusesProvider);
    final syncStatus = ref.watch(catalogSyncStatusProvider).value;

    return Scaffold(
      appBar: AppBar(
        title: const Text('设置与存储'),
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: <Widget>[
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      const Icon(Icons.verified_user_outlined),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Text(
                          '账号与只读权限状态',
                          style: Theme.of(context).textTheme.titleMedium,
                        ),
                      ),
                      Chip(
                        label: Text(
                          switch (authState.mode) {
                            AuthMode.guest => '免登 Guest',
                            AuthMode.authenticated => '已登录',
                            AuthMode.circuitOpen => '已熔断',
                          },
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 8),
                  Text('当前用户：${authState.username}  |  权限位：${authState.permission}（仅只读 UI）'),
                  if (authState.tokenExpiresAt != null)
                    Text('JWT 到期：${formatDateTimeShort(authState.tokenExpiresAt)}'),
                  if (authState.lastError != null)
                    Padding(
                      padding: const EdgeInsets.only(top: 6),
                      child: Text(
                        authState.lastError!,
                        style: TextStyle(color: Theme.of(context).colorScheme.error),
                      ),
                    ),
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 10,
                    children: <Widget>[
                      FilledButton.icon(
                        onPressed: () => showLoginDialog(context, ref),
                        icon: const Icon(Icons.login),
                        label: Text(authState.isAuthenticated ? '切换账号' : '登录只读账号'),
                      ),
                      if (!authState.isGuest)
                        OutlinedButton(
                          onPressed: () =>
                              ref.read(authServiceProvider).logoutToGuest(),
                          child: const Text('切回免登 Guest'),
                        ),
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    '外观主题（深色模式）',
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                  const SizedBox(height: 10),
                  SegmentedButton<ThemeMode>(
                    segments: const <ButtonSegment<ThemeMode>>[
                      ButtonSegment<ThemeMode>(
                        value: ThemeMode.system,
                        label: Text('跟随系统'),
                        icon: Icon(Icons.brightness_auto),
                      ),
                      ButtonSegment<ThemeMode>(
                        value: ThemeMode.light,
                        label: Text('浅色'),
                        icon: Icon(Icons.light_mode),
                      ),
                      ButtonSegment<ThemeMode>(
                        value: ThemeMode.dark,
                        label: Text('深色'),
                        icon: Icon(Icons.dark_mode),
                      ),
                    ],
                    selected: <ThemeMode>{themeMode},
                    onSelectionChanged: (sel) {
                      ref
                          .read(themeModeProvider.notifier)
                          .setThemeMode(sel.first);
                    },
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: ListTile(
              leading: const Icon(Icons.sd_storage_outlined),
              title: const Text('三层存储管理与按学科清理'),
              subtitle: const Text('查看 L1/L2/L3 占用，配置 1GB 临时缓存上限与按学科释放'),
              trailing: const Icon(Icons.chevron_right),
              onTap: () {
                Navigator.of(context).push(
                  MaterialPageRoute<void>(
                    builder: (_) => const StorageManagementPage(),
                  ),
                );
              },
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Row(
                    children: <Widget>[
                      const Icon(Icons.dns_outlined),
                      const SizedBox(width: 10),
                      Expanded(
                        child: Text(
                          '统一文件接口与节点健康状态',
                          style: Theme.of(context).textTheme.titleMedium,
                        ),
                      ),
                      IconButton(
                        tooltip: '重新测速 (/dl-health)',
                        onPressed: () =>
                            ref.read(mirrorStatusesProvider.notifier).refresh(),
                        icon: const Icon(Icons.refresh),
                      ),
                    ],
                  ),
                  Text(
                    '默认入口 dl.superterra.online:7443，异常按 h1 → us1 → dl 回退；'
                    '清单模式：${syncStatus?.mode.name ?? 'openListOnDemand'}',
                    style: Theme.of(context).textTheme.bodySmall,
                  ),
                  const SizedBox(height: 8),
                  mirrorStatuses.when(
                    loading: () => const LinearProgressIndicator(),
                    error: (e, _) => Text('探测出错：$e'),
                    data: (list) => Column(
                      children: list
                          .map(
                            (n) => ListTile(
                              dense: true,
                              contentPadding: EdgeInsets.zero,
                              leading: Icon(
                                n.healthy ? Icons.check_circle : Icons.error,
                                color: n.healthy ? Colors.green : Colors.red,
                              ),
                              title: Text(n.label),
                              subtitle: Text(n.baseUrl),
                              trailing: Text(
                                n.healthy
                                    ? '${n.latencyMs ?? 0} ms'
                                    : (n.errorMessage ?? '异常'),
                                style: Theme.of(context).textTheme.bodySmall,
                              ),
                            ),
                          )
                          .toList(),
                    ),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 12),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: <Widget>[
                  Text(
                    'OpenList 只读目录节流间隔：${(throttleMs / 1000).toStringAsFixed(1)} 秒',
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                  const SizedBox(height: 4),
                  const Text('严禁爬虫式全站递归，按用户展开层级按需拉取（最低 2.0 秒）。'),
                  Slider(
                    value: throttleMs.toDouble(),
                    min: 2000,
                    max: 10000,
                    divisions: 16,
                    label: '${(throttleMs / 1000).toStringAsFixed(1)}s',
                    onChanged: (v) {
                      ref
                          .read(throttleIntervalMsProvider.notifier)
                          .setIntervalMs(v.round());
                    },
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
