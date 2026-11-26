/// 全局应用配置常量与默认值。
class AppConfig {
  AppConfig._();

  static const String appName = '云上杂货铺';
  static const String deepLinkScheme = 'yszhp';

  /// 统一文件接口默认入口（7443 端口）。
  static const String defaultMirrorBase = 'https://dl.superterra.online:7443';

  /// 分站 /dl/ 直接下载鉴权：请求头名与密钥。
  /// 密钥由构建时 --dart-define=MIRROR_APP_KEY=... 注入，不进源码；
  /// 为空时不发该请求头（审计模式下可下载，强制验签后会 403）。
  static const String mirrorAppKeyHeader = 'X-App-Key';
  static const String mirrorAppKey = String.fromEnvironment(
    'MIRROR_APP_KEY',
    defaultValue: '',
  );

  /// 分站 /dl/ 请求统一附带的鉴权头（密钥为空时为空表）。
  static Map<String, String> get mirrorAuthHeaders =>
      mirrorAppKey.isEmpty
          ? const <String, String>{}
          : <String, String>{mirrorAppKeyHeader: mirrorAppKey};

  /// 镜像健康检查失败时的回退顺序（h1 -> us1 -> dl）。
  static const List<String> fallbackMirrorOrder = <String>[
    'https://h1.superterra.online:7443',
    'https://us1.superterra.online:7443',
    'https://dl.superterra.online:7443',
  ];

  /// 用于展示与测速的镜像节点列表。
  static const List<String> allMirrorNodes = <String>[
    'https://dl.superterra.online:7443',
    'https://h1.superterra.online:7443',
    'https://us1.superterra.online:7443',
  ];

  /// OpenList 源站只读 API 基地址。
  static const String defaultOpenListBase = 'https://yszhp.gyrs.xyz';

  /// kkFileView 在线预览服务基地址。
  static const String defaultKkFileViewBase = 'https://kkfile.gyrs.xyz';

  /// 全局最大同时下载文件数（单文件单连接）。
  static const int maxConcurrentDownloads = 3;

  /// OpenList API 最小请求节流间隔（>= 2s）。
  static const int minThrottleMs = 2000;
  static const int defaultThrottleMs = 2000;

  /// L2 临时预览缓存容量档位（MB）及默认值（1GB）。
  static const List<int> l2CacheLimitOptionsMb = <int>[500, 1024, 2048, 5120];
  static const int defaultL2CacheLimitMb = 1024;
  static const int lowDiskThresholdBytes = 2 * 1024 * 1024 * 1024;
  static const int lowDiskL2CapBytes = 300 * 1024 * 1024;

  /// JWT 到期前主动续期窗口与连续失败熔断阈值。
  static const Duration jwtPreRefreshWindow = Duration(hours: 2);
  static const int authCircuitBreakerThreshold = 2;

  /// 大文件打开前体积提示阈值（50MB）。
  static const int largeFilePromptThresholdBytes = 50 * 1024 * 1024;

  /// 下载抖动指数退避间隔（1s -> 3s -> 9s）。
  static const List<Duration> downloadRetryDelays = <Duration>[
    Duration(seconds: 1),
    Duration(seconds: 3),
    Duration(seconds: 9),
  ];

  /// 镜像健康检查缓存时间与超时。
  static const Duration healthCacheTtl = Duration(seconds: 60);
  static const Duration healthProbeTimeout = Duration(seconds: 5);

  /// 桌面端双栏布局断点。
  static const double wideLayoutBreakpoint = 840.0;
}
