# 云上杂货铺跨端客户端 App (`yszhp_app`)

「云上杂货铺」（西南科技大学学习资料库 `yszhp.gyrs.xyz`）的 Flutter 跨端客户端，一套代码覆盖 **Windows / macOS / Android / iOS（含 iPad）**。

## 1. 核心特性（MVP）

- **统一文件接口与节点回退**：下载与预览统一走 `https://dl.superterra.online:7443/dl/<路径>`（7443 端口支持 `HTTP Range` 断点续传）；启动及异常时探测 `/dl-health`，失败按 **`h1 → us1 → dl`** 顺序自动回退。
- **双模式目录清单 + SWR 本地缓存**：优先探测静态压缩清单 `tree-manifest.json.gz`（支持 `ETag / 304`），返回 404 时无缝降级为 OpenList 只读 `/api/fs/list` 按需逐层列举（可配节流间隔 ≥ 2.0s，严禁爬虫式全站递归）。
- **毫秒级本地检索**：基于 `drift` + `sqlite3` 原生 **FTS5 (`trigram`)** + 汉语拼音全拼/首字母（`pinyin`）混合检索；对 1～2 字短词自动路由 `LIKE` 解决 trigram 短词盲区，并支持 OpenList `/api/fs/search` 联网兜底。
- **PDF 原生阅读器 (`pdfrx`)**：瓦片分块按需渲染，支持手势/按钮缩放、目录大纲抽屉、页内文本搜索与高亮、页码跳转与阅读进度记忆。
- **Office 四级查看闭环**：
  1. 优先读取伴生 PDF 走 `pdfrx` 原生渲染（顶部常驻「排版异常？用原文件 / 外部应用打开」逃生条）；
  2. 在线 `kkFileView` 预览（Android/iOS/macOS 内嵌 `webview_flutter`，Windows/Linux 调起系统浏览器）；
  3. 离线原文件打开（iOS/macOS 调起原生 `QLPreviewController`，Android/Windows 经 `open_filex` 唤起 WPS/Office）；
  4. 「发送到其他应用」（`share_plus` 具名临时拷贝保留原始中文文件名 + iPad `sharePositionOrigin` 锚点适配）与分享无 `sign` 网页/Deep Link。
- **下载队列与三层存储隔离**：全局并发 ≤ 3、单文件单连接、`200` 强制 `truncate(0)` / `206` 追加 / `416` 自愈 / 原子 `rename`、直链 `401/403` 重签续传、`ENOSPC` 队列保护；L1 元数据 / L2 LRU 1GB 临时缓存 / L3 显式离线库（iOS 标记 `NSURLIsExcludedFromBackupKey`）并支持按学科一键清理。
- **只读安全与鉴权熔断**：默认免登 Guest 只读模式，或由用户输入只读账号；口令经 OpenList SHA-256 规范加盐哈希后存 `flutter_secure_storage`，`Dio QueuedInterceptor` + 单飞锁无感续期 48h JWT，连续失败 2 次自动熔断清空凭证。

---

## 2. 如何运行

### 环境要求
- Flutter SDK `3.47.7`（Dart `3.13.5`）
- Windows 桌面构建：Visual Studio 2022 + Desktop development with C++ + Windows 10/11 SDK
- Android / iOS：对应平台工具链与 SDK License（`flutter doctor` 检查）

### 常用命令

```bash
cd app
flutter pub get
dart run build_runner build --delete-conflicting-outputs

# 运行静态检查与单元测试
flutter analyze
flutter test

# 构建 / 运行 Windows 桌面端
flutter build windows --debug
flutter run -d windows

# 仅在需要联网冒烟验证时（严格只读 GET/POST list）
flutter test test/live_smoke_test.dart --dart-define=RUN_LIVE_SMOKE=true
```

---

## 3. 账号与安全配置说明

- 仓库与代码中**不包含任何真实账号、密码或 Token**。
- App 启动默认使用 **Guest 免登只读模式** 浏览公开目录与从统一镜像下载资料；如管理员分配了只读账号（如公共只读账号），可在 **「设置 → 账号与只读权限状态 → 登录只读账号」** 中输入。
- 登录凭据仅在客户端计算 `SHA256(password + "-https://github.com/alist-org/alist")` 后存入系统安全存储（Android EncryptedSharedPreferences / iOS Keychain / Windows Credential Locker）。
- 所有 OpenList 接口均严格为只读调用，客户端 UI 层隐藏所有上传、创建、重命名与删除入口。

---

## 4. 目录结构

```text
app/
├── lib/
│   ├── core/
│   │   ├── config/app_config.dart          # 入口域名、回退顺序、并发与缓存默认值
│   │   ├── network/                        # 路径编解码、健康检查、节流器、JWT 队列锁与只读 OpenList 客户端
│   │   ├── providers/app_providers.dart    # Riverpod 3 全局依赖注入与持久化设置
│   │   ├── storage/                        # Drift SQLite FTS5 数据库、三层存储、iOS MethodChannel 桥接
│   │   └── utils/                          # 拼音键生成、MIME/字节格式化、安全分享与外部打开
│   ├── features/
│   │   ├── auth/                           # 登录状态、安全存储服务、登录弹窗
│   │   ├── catalog/                        # tree-manifest + OpenList SWR 清单源与双栏目录浏览 UI
│   │   ├── downloads/                      # HTTP Range 单连接传输器、并发队列引擎与下载管理页
│   │   ├── library/                        # 收藏夹与最近浏览页
│   │   ├── reader/                         # pdfrx 原生阅读器、四级 Office 查看页与统一打开协调器
│   │   ├── search/                         # 本地 FTS5+拼音混合检索与搜索页
│   │   └── settings/                       # 设置页与三层存储/按学科清理面板
│   ├── router/                             # GoRouter 路由表（含 yszhp://open Deep Link）与响应式外壳
│   ├── app.dart / main.dart                # 主题（浅色/深色/系统）与启动引导
├── android/ / ios/ / macos/ / windows/     # FileProvider、QuickLook/Backup 排除、网络权限与窗口标题配置
└── test/                                   # 单元测试、Widget 冒烟测试与可选真连冒烟测试
```

---

## 5. 选型替代与版本锁定说明

严格遵循调研报告选型精神，针对本机编译环境与上游包生命周期做了以下 3 处等价替代与 1 处版本锁定：

1. **`sqlite3: ^3.9.2` 替代 `sqlite3_flutter_libs`**
   - 原因：`sqlite3_flutter_libs` 最新版已标为 `0.6.0+eol`（官方提示弃用并迁移至 `sqlite3` 3.x Native Assets 方案），`sqlite3 3.9.2` 通过 Flutter Native Assets 自动编译/绑定带 FTS5（含 `trigram` 分词器）的 SQLite 原生库。
2. **`pinyin: ^3.3.0` 替代 `lpinyin`**
   - 原因：`lpinyin 2.0.3` 的 SDK 约束为 `<3.0.0`，无法在 Dart `3.13.5` 下解析；`pinyin 3.3.0` 为同一 `PinyinHelper` 接口风格的 Dart 3 兼容库，支持全拼与首字母生成。
3. **`webview_flutter: ^4.14.1` + `url_launcher: ^6.3.3` 替代 `flutter_inappwebview`**
   - 原因：`flutter_inappwebview_windows` 编译时依赖本机 `nuget.exe` 下载 Microsoft WebView2 SDK，本机未预装 `nuget`。采用官方 `webview_flutter` 负责 Android/iOS/macOS 内嵌 `kkFileView` 预览，Windows/Linux 桌面端通过 `url_launcher` 一键调起系统浏览器预览 `kkFileView`。
4. **`pdfrx` 锁定为 `3.0.0`**
   - 原因：`pdfrx 3.0.1` 及以上版本要求 Dart `^3.14.0`，当前环境 Flutter `3.47.7` 内置 Dart 为 `3.13.5`，故锁定在 Dart 3.13 兼容的 `3.0.0` 版本。
5. **Windows `flutter_secure_storage_windows` 纯 Dart FFI DPAPI 覆写（`packages/flutter_secure_storage_windows_dpapi`）**
   - 原因：官方 `flutter_secure_storage_windows 4.2.2` 的主存储已经是纯 Dart FFI Windows DPAPI（`CryptProtectData` / `CryptUnprotectData`），仅为了兼容旧版 v8 凭据迁移才附带了一个强依赖 `<atlstr.h>` 的 C++ 插件壳；若本机 VS 2022 BuildTools 未装 ATL 组件会编译失败。通过 `dependency_overrides` 指向内置纯 Dart DPAPI 实现（去掉 `pluginClass`，仅保留 `dartPluginClass`），在保留 Windows DPAPI 系统级加密的同时完全消除 C++ ATL 依赖；Android / iOS / macOS / Linux / Web 仍使用官方原生加密实现。

---

## 6. 已知限制

- 静态清单 `https://dl.superterra.online:7443/dl/tree-manifest.json.gz` 尚未在服务端生成（当前返回 `404`），客户端已实测自动回退至 OpenList `/api/fs/list` 按需加载并沉淀进本地 FTS5 索引。
- 源站 `yszhp.gyrs.xyz` 对未知账号或匿名请求可能返回异常的 `write: true` 字段；客户端严格忽略该字段且不包含任何写 API，仅做只读浏览。
- iOS / macOS 原生代码（`QLPreviewController`、`isExcludedFromBackup`、`Info.plist`、`entitlements`）及 Android APK 构建需在具备对应签名与完整接受 Android SDK License 的环境上进一步真机验证。
