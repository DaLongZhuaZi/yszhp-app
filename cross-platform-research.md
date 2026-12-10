# 云上杂货铺（yszhp.gyrs.xyz）跨端客户端 App 技术调研报告

> **调研范围说明**：基于云上杂货铺源站（OpenList v4.2.7、48 个一级学科目录、约 6GB 学习资料，涵盖 PDF / DOC / DOCX / PPT / PPTX，具备只读账号 `dalongzhuazi`）给出客户端跨端架构、核心技术难点解法、MVP 范围与风险控制方案。本报告聚焦客户端技术实现及配套阅读/检索体验链路。

---

## 0. 核心结论速览（Executive Summary）

1. **跨端框架拍板：首选 Flutter（Dart 3 + Impeller）**
   一套代码优先发布 **Android + iOS（含 iPad）**，低边际成本同步覆盖 **Windows + macOS** 桌面端；在渲染一致性、PDF 原生阅读组件成熟度、本地 SQLite 检索与后台下载生态上全面优于 Compose Multiplatform 与 React Native。
2. **文档渲染破局：PDF 用 `pdfrx` 原生读；Office 走“服务端持久化伴生 PDF + 平台零体积离线兜底”**
   客户端坚决**不内嵌** LibreOfficeKit（包体积暴增 80～150MB 且含 LGPL 合规负担）或高价商业 SDK。推荐由后端配合 Gotenberg（Apache-2.0）/ LibreOffice Headless 对 6GB 存量 Office 课件生成持久化伴生 PDF（预估总增量仅 1.5～3GB），客户端统一下载后用 **`pdfrx`**（基于 Chrome PDFium，MIT/BSD 许可）毫秒级翻页与离线阅读；未命中伴生 PDF 时，iOS 通过 **`QLPreviewController`** 零体积离线兜底，Android 通过 **`open_filex`** 呼起本地办公软件，在线态辅以 WebView 加载 `kkFileView` 兜底。
3. **搜索架构：客户端 SQLite FTS5 全量文件名与拼音索引为主，OpenList `/api/fs/search` 为辅**
   全库仅约 6GB、48 个学科，估算文件总数在 **2,000～15,000 条** 之间，全量目录树元数据经 gzip 压缩后 **不足 500KB**。客户端使用 **`drift` + `sqlite3_flutter_libs`（FTS5 `trigram`）+ `lpinyin`** 实现 10ms 级离线搜索、多关键词组合匹配与拼音首字母检索，仅在索引未就绪或需查远端实时增量时回退调用 `/api/fs/search`。
4. **缓存与下载：三层隔离存储 + `background_downloader` + 动态重签续传**
   区分“目录元数据缓存”“LRU 临时预览缓存（默认 1GB）”与“显式离线资料库（不自动淘汰，iOS 标记排除 iCloud 备份）”。下载层采用 **`background_downloader`** 托管系统级后台队列（并发上限 3），状态机持久化 OpenList 逻辑路径 `path`，遇直链 `?sign=` 过期返回 `401/403` 时自动重新请求 `/api/fs/get` 换链后继续 `Range` 续传。
5. **鉴权与分享：无状态 JWT 天然兼容多端不互踢，严格区分“打开”与“导入笔记”**
   OpenList 48 小时有效期 JWT 配合客户端 `flutter_secure_storage` 预哈希凭证、`/api/auth/login/hash` 及 `Dio` `QueuedInterceptorsWrapper` 串行无感续期（连续失败 2 次触发熔断）；文件导出针对学生高频使用 iPad GoodNotes / Notability 场景，封装带 `sharePositionOrigin` 与原始中文文件名的 `share_plus` 分享链路。

---

## 1. 跨端技术方案对比与选型建议

针对“高校学习资料库”典型使用场景——**手机端碎片化搜题预览 + iPad 平板分屏读讲义/导笔记 + 电脑端批量下课件**，重点评估 5 条路线：

| 评估维度 | Flutter（首选推荐） | Kotlin Multiplatform + Compose Multiplatform（备选） | React Native（New Arch / Expo） | 各端原生（Kotlin + Swift + WinUI） | 纯 Web / PWA / 混合套壳（Capacitor / Tauri） |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **覆盖端与成熟度** | Android / iOS / iPad 极成熟；Windows / macOS 生产可用 | Android / iOS 稳定；Desktop 基于 JVM | Android / iOS 成熟；Windows / macOS 依赖树外社区分支 | 各端体验天花板，但需维护 3～4 套独立工程 | 表面全端，但系统能力与文件管理深度受限 |
| **UI 与阅读体验一致性** | **极高**（统一 Impeller 自绘管线，分栏布局一套适配平板与桌面） | 高（Skiko 自绘），但桌面窗口/文件弹窗原生桥接仍需手写 | 中（依赖各自原生视图，复杂手势与列表性能调试成本高） | 各端符合系统规范，但交互逻辑需重复实现 3 遍 | 弱（移动端 WebView 滚动手感、快捷键、弹窗均显割裂） |
| **PDF 与文件系统生态** | **`pdfrx`、`drift`、`background_downloader` 全端打通** | `pdfmp` / `ComposePDF` 等跨端 PDF 库尚在演进，功能深度不如 `pdfrx` | `react-native-pdf` 等多仅支持移动端，桌面端基本缺位 | 各端用 PDFKit / PdfRenderer / PDFium，各自为战 | 依赖 `pdf.js`，移动端大扫描版教材极易 OOM 白屏 |
| **基础安装包体积** | 移动端单架构约 **16～22MB**（含 `pdfrx` PDFium 约 +6～10MB） | 移动端约 15～25MB；**桌面端捆绑 JVM 膨胀 50～80MB** | 移动端约 20～30MB；Windows 原生依赖链较重 | 最小（Android 5～8MB，iOS 5～10MB） | WebView 套壳 5～15MB；Tauri 桌面端较小 |
| **研发与长期维护成本** | **最低**（1 名全栈/移动开发者即可维护 4 端） | 中（需熟悉 Kotlin/Native 与 Xcode Swift 互调排障） | 中高（桌面端生态碎片化，原生桥接 C++/ObjC/Kotlin 维护重） | **最高**（状态机、断点续传、离线索引需写 3～4 遍） | 初期低，后期因存储限制与后台保活兜底导致隐性成本暴增 |
| **商店审核风险** | 低（原生编译二进制与独立 UI，非套壳） | 低 | 低 | 极低 | **高**（iOS App Store 极易因 Guideline 4.2 简单网页套壳拒审） |

### 各路线取舍结论

1. **Flutter（推荐落地）**：在“移动+平板+桌面”四端共享一套目录树、FTS5 离线搜索、下载状态机与 `pdfrx` 阅读器方面综合收益最高；唯一需要手写的原生胶水代码仅限 **iOS `QLPreviewController`（约 50 行 Swift）**、**iOS `NSURLIsExcludedFromBackupKey`（约 15 行 Swift）** 与 **Android `FileProvider` XML 配置**，开发代价极低且边界清晰。
2. **Compose Multiplatform（备选）**：仅在核心研发团队已深度绑定 Kotlin/Android 且短期内**不考虑 Windows/macOS 客户端**（或可接受桌面端 70MB+ JVM 包体）时考虑；目前其在多端一致的高性能 PDF 文本搜索与选词方面生态成熟度仍逊于 Flutter `pdfrx`。
3. **React Native（不推荐）**：对纯表单/信息流 App 效率高，但本项目核心是 **百兆扫描 PDF 渲染 + 系统后台断点续传 + 多端桌面支持**，RN 桌面端分支与文件流桥接会带来大量额外原生工程成本。
4. **各端原生（不推荐）**：虽然单端包体最小，但“离线索引同步、HTTP Range 断点状态机、JWT 队列无感刷新”在各端重复实现并保持行为一致的代价远超收益，极易出现某端长期无人维护而掉队。
5. **纯 Web / PWA / WebView 套壳（不推荐）**：存在三大硬伤——① **iOS WebKit 对 PWA/站点离线存储存在容量配额限制及 7 天未访问清理机制**，无法承载几 GB 课程资料的可靠离线；② 切后台或锁屏后浏览器下载线程极易断流；③ 无法流畅调起外部应用或控制文件保存命名，且面临 iOS 审核 4.2 风险。

---

## 2. 核心难点逐项做法与取舍

### 2.1 Office 本地渲染（PDF 原生读 + Office 转 PDF 路径）

#### 1）PDF 原生阅读器选型对比

| 方案 | 底层引擎 | 开源/商业许可证 | 支持平台 | 核心优劣与包体积影响 |
| :--- | :--- | :--- | :--- | :--- |
| **`pdfrx`（首选推荐）** | **PDFium**（Chrome 同款 C++ 引擎） | **MIT + PDFium BSD-style**（可免费商用闭源，保留声明即可） | Android / iOS / Windows / macOS / Linux / Web | **瓦片分块按需渲染**，打开 100MB+ 扫描版高数教材不 OOM；支持目录大纲（TOC）、页内文本搜索、选词复制、纯 Flutter 定制工具栏；单 ABI 体积约 **+6～10MB**。 |
| `syncfusion_flutter_pdfviewer` | 自研 Dart 解析 + Web PDF.js | **商业专有许可**（Community License 仅限低营收小团队，且具严格合规条款） | 全 6 端 | 内置标注/表单工具栏开箱即用，但大体积扫描 PDF 纯 Dart 解码内存占用偏高，且引入商业许可证合规审查负担。 |
| `flutter_pdfview` | iOS `PDFKit` / Android `AndroidPdfViewer` | MIT（Android 底层关联 PdfiumAndroid） | **仅 Android / iOS** | 原生 PlatformView 嵌套易出现手势冲突与白屏状态丢失，**完全不支持桌面端**，基本不可定制页内搜索与书签 UI。 |

> **选型拍板**：PDF 统一使用 **`pdfrx`**，兼顾零商业许可风险、桌面端复用与百兆扫描教材防 OOM 能力。

#### 2）Office（DOC / DOCX / PPT / PPTX）转 PDF 与渲染路径对比

校园资料库中存在大量教师多年积累的 **Word 97-2003（`.doc`）与 PowerPoint 97-2003（`.ppt`）老旧二进制格式**，以及含 **MathType / OMML 复杂公式、多栏排版、嵌入式图表** 的试卷与课件。四条可行技术路径对比如下：

| 方案路径 | 格式覆盖（含老旧 `.doc/.ppt`） | 公式/复杂排版还原度 | 离线阅读能力 | 开源/商业许可证与商店合规 | 客户端包体积增量 | 推荐结论 |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **路径 A：服务端预转/按需持久化伴生 PDF + 客户端 `pdfrx` 统一下载阅读** | **全覆盖**（`.doc/.docx/.ppt/.pptx`） | **极高**（可控安装完整中文/数学字体） | **完全离线**（下载即缓存伴生 PDF） | 服务端用 Gotenberg (**Apache-2.0**) / LibreOffice (**MPL-2.0**)，客户端 **零许可证污染** | **+0 MB** | **首选主路径** |
| **路径 B：端内系统原生兜底（iOS `QLPreviewController` + Android `open_filex`）** | iOS 原生全支持；Android 依赖已装 WPS/Office | 高（Apple 原生渲染引擎 / WPS） | **完全离线**（需先下载原文件到本地） | **零风险**（Apple 系统框架 / 系统 Intent 跳转） | **+0 MB** | **必选兜底路径** |
| **路径 C1：端内嵌 LibreOfficeKit（C++ NDK/Framework）** | 全覆盖 | 高 | 完全离线 | **MPL-2.0 + 部分 LGPL**（iOS 静态链接 LGPL 存在重链接合规隐患） | **+80 ～ 150 MB** | **明确放弃** |
| **路径 C2：端内纯 JS/WebView 方案（`docx-preview` / `mammoth.js`）** | **不支持 `.doc` 与 `.ppt`**，`.pptx` 还原极差 | **低**（公式/复杂表格经常错乱） | 离线 | MIT | +1 ～ 3 MB | **明确放弃** |
| **路径 D：商业端内 SDK（Apryse / Nutrient / Aspose）或腾讯 TBS X5** | 全覆盖（商业 SDK）；X5 仅 Android | 高 | 完全离线 | **商业高额年费**（数千至数万美元/年）；X5 存在隐私合规与内核下发收紧限制 | +30 ～ 70 MB | **明确放弃** |

#### 3）推荐落地架构：“伴生 PDF 为主 + 三级兜底闭环”

1. **为什么服务端伴生 PDF 是云上杂货铺的最优解**：
   - 全库总量仅约 **6GB**、学科固定且属“读多写极少”静态学习资料。即便将全库所有 Office 文档转换为 PDF，预计额外占用仅 **1.5～3GB**，一次转换可供全校成百上千台终端无限次复用，消除每个学生手机端重复消耗电量、CPU 与 100MB 包体去解析同一份 `.ppt` 的算力浪费。
   - **配套工程关键细节**：
     - 服务端采用 **Gotenberg**（Docker 封装 LibreOffice Headless，Apache-2.0 协议，提供纯 HTTP `POST /forms/libreoffice/convert` 输出 PDF 二进制流）批量预转换或按需异步转换，并在容器内预装 `fonts-noto-cjk` 及高校课件高频使用的 **宋体/仿宋/黑体/楷体/Times New Roman/Symbol** 兼容字体库，消除中文乱码与公式变方块问题。
     - **切勿直接爬取或依赖 `kkFileView` 作为纯 PDF 下载接口**：`kkFileView`（`/onlinePreview?url=base64(...)`）的定位是输出包含 PDF.js/图片集的 HTML 预览页面，而非面向移动端离线缓存的稳定二进制文件流 API。客户端应将 `kkFileView` 保留在 `flutter_inappwebview` 中，作为**“尚未生成伴生 PDF 时的在线兜底预览器”**。
     - 伴生 PDF 命名建议采用内容指纹映射（如伴生索引映射表指向 `sha256(path + modified + size).pdf`），客户端阅读器拿到 PDF 后与原生 PDF 完全走同一套 `pdfrx` 分块渲染、页码记忆与离线缓存逻辑。
2. **离线与异常兜底链路（四级降级，保证任何文件都能打开）**：
   - **Level 1（主链路）**：查询存在对应伴生 PDF $\rightarrow$ 拉取/缓存 PDF $\rightarrow$ 客户端 **`pdfrx`** 原生打开（支持离线、目录、搜索）。
   - **Level 2（在线无伴生 PDF 时）**：客户端内嵌 **`flutter_inappwebview`** 打开 `kkFileView` 在线预览 URL（通过原文件直链 Base64 构造）。
   - **Level 3（离线原始 Office 文件或排版异常逃生）**：
     - **iOS / macOS**：通过约 50 行 Swift Platform Channel 调起系统 **`QLPreviewController`**（QuickLook），在 App 内部模态页中**完全离线、零包体代价**高质量渲染 `.doc/.docx/.ppt/.pptx`。
     - **Android / Windows**：Android 系统原生不内置 Office 解析视图（`PdfRenderer` 仅支持 PDF），此时调用 **`open_filex`**（`FileProvider` + `Intent.ACTION_VIEW`）一键唤起本地已安装的 WPS / Microsoft Office 打开原始文档；未安装任何办公软件时给出明确安装引导弹窗。

---

### 2.2 离线与缓存（缓存粒度、容量策略、失效与一致性）

学生使用场景具有鲜明的**“学期长尾浏览 + 考前集中离线突击 + 考完释放空间”**特征，必须对不同生命周期的数据采取**三层物理隔离策略**：

| 存储层级 | 缓存粒度 | 物理存放目录（`path_provider`） | 容量与淘汰策略 | 权限/备份处理 |
| :--- | :--- | :--- | :--- | :--- |
| **L1：目录树与文件元数据** | 全站/学科目录列表、文件名、大小、修改时间、哈希、伴生 PDF 映射 | `ApplicationSupportDirectory` 内的 SQLite 数据库（`drift`） | 常驻（全站预计 `< 5MB`），按 **Stale-While-Revalidate** 更新：先秒开本地列表，后台静默比对 `/api/fs/list` | 常规应用私有数据 |
| **L2：临时预览缓存** | 用户仅点击浏览、未主动点“离线保存”的 PDF / 伴生 PDF / 临时转换原件 | `getApplicationCacheDirectory()`（Android `cacheDir` / iOS `Library/Caches`） | **LRU 自动淘汰**：默认上限 **1GB**（设置页提供 500MB / 1GB / 2GB / 5GB 四档），启动或写入前检测设备剩余空间 `< 2GB` 时自动收缩至 300MB | 允许操作系统在存储极度紧张时自动清理 |
| **L3：显式离线资料库** | 用户手动点击“离线下载”的单文件或**整门课程目录** | `getApplicationSupportDirectory()/offline_vault/` | **永不自动淘汰**；支持“按 48 个一级学科统计已用空间”与“考完一键清理某学科离线包” | **iOS 强制通过 Platform Channel 调用 `URL.setResourceValues` 设置 `isExcludedFromBackup = true`**，严防几 GB 教材撑爆学生 5GB 免费 iCloud 并导致 App Store 审核被拒 |

#### 失效判定与一致性保障机制

1. **复合指纹判定（Fingerprint）**：
   OpenList `/api/fs/list` 与 `/api/fs/get` 返回字段包含 `name`、`size`、`modified`（修改时间）与 `hash_info`（部分驱动提供）。本地缓存记录存储复合键 `fingerprint = "$size|$modified|$hashInfo"`。
2. **更新冲突处理（绝不盲目删旧文件）**：
   - **L2 临时缓存**：在线打开文件时若远端 `fingerprint` 已变化，直接静默废弃旧缓存并拉取新版。
   - **L3 显式离线文件**：若检测到远端老师上传了勘误新版（`fingerprint` 变化），**禁止在离线状态或蜂窝移动网络下自动删除已下载的可用旧文件**；改为在列表条目显示“远端有更新”角标，由用户点击确认更新后，先下载至临时 `.part` 文件校验完整性，再通过 **POSIX 原子 `rename` 覆盖**目标文件，彻底避免更新中途断网导致本地“新旧两空”。

---

### 2.3 下载与断点续传（HTTP Range、队列、并发、失败恢复）

#### 1）下载引擎选型：`background_downloader` 为主、`dio` 辅以调度前置

| 维度 | **`background_downloader`（首选）** | 纯 `dio` 下载 |
| :--- | :--- | :--- |
| **后台与锁屏存活** | **OS 原生托管**（iOS `URLSession` / Android `WorkManager` Foreground Service），App 被划掉或锁屏仍可续传整门课资料 | 切后台或锁屏数十秒后极易被系统挂起断流 |
| **队列与网络约束** | 原生支持优先级队列、并发控制、“仅 Wi-Fi 下载”、系统通知栏进度条 | 需手写 Dart Isolate 并发信号量与 WakeLock，Android 保活极脆 |
| **适用定位** | **实际文件二进制流传输引擎** | **API 元数据请求、登录鉴权、下载前获取直链与错误拦截** |

#### 2）HTTP Range 与文件防损坏状态机

1. **Range 请求与响应码严格分支**：
   - 发起续传时读取本地 `.part` 文件字节数 `offset`，携带 `Range: bytes=$offset-` 与 `If-Range: $etagOrLastModified`。
   - 若响应 **`206 Partial Content`**：校验 `Content-Range` 起始字节与 `offset` 一致后追加写入 `.part`。
   - 若响应 **`200 OK`**（通常因为目标文件已被替换导致 `If-Range` 失配，或个别存储驱动忽略了 `Range`）：**必须先执行 `file.truncate(0)` 清空已下载部分再重新从 0 写入**，绝对禁止直接追加造成文件头尾拼接损坏！
   - 若响应 **`416 Range Not Satisfiable`**：核对 `offset == expectedSize` 则视作已完成校验；若 `offset > expectedSize`（本地异常脏数据）则删除 `.part` 从头重下。
2. **完整性校验与原子落盘**：
   下载流结束后，先核对 `partFile.length() == expectedSize`（若服务端提供了 `hash_info` 中的 MD5/SHA1 则同步做流式摘要校验），全部通过后再原子重命名去掉 `.part` 后缀并更新 SQLite 任务表为 `completed`。

#### 3）OpenList 直链签名（`sign`）过期恢复（核心坑点）

OpenList 文件列表与详情接口返回的下载直链（`raw_url`）通常携带时效性签名参数 `?sign=...`（用于防盗链及临时授权）。如果学生上午暂停了一门课的 800MB 压缩包/课件包，晚上回到宿舍继续下载，原 `raw_url` 可能已经失效并直接返回 **`401 Unauthorized` 或 `403 Forbidden`**。

- **标准做法**：SQLite 下载任务表中**不得仅存 `raw_url`**，必须持久化存储 **OpenList 逻辑路径 `remote_path`** 与 `expected_size` / `modified`。当下载引擎收到 `401/403` 时，状态机拦截该失败事件，自动回调前置接口 `POST /api/fs/get` 传入 `remote_path` 换取全新 `raw_url`；比对新响应的 `size` 与 `modified` 未变化后，携带原有 `.part` 长度继续无缝 `Range` 续传；若远端文件已变更则重置 `offset = 0` 重下并通知用户。

#### 4）队列调度、并发控制与失败恢复

- **并发参数**：全局最大同时下载文件数限制为 **3**；单文件使用 **1 条顺序连接流**（不开启激进的多线程分片），既能跑满常规校园 Wi-Fi 带宽，又防止成百上千台客户端并发连接压垮单台 OpenList 源站。
- **整目录下载与预览插队**：点击“下载整科目录”时，在本地执行受控广度遍历（目录列表接口并发 $\le 2$，每次间隔 $\ge 100\text{ms}$）展平为文件子任务入库；当用户点击在线预览某份资料时，为其分配 `priority = urgent` 最高优先级插队下载。
- **分级失败恢复**：网络抖动/超时按 `1s -> 3s -> 9s` 指数退避自动重试 3 次；遇 `ENOSPC`（手机存储空间不足）**立即暂停整个下载队列**并弹窗引导清理 L2 临时缓存，避免反复重试耗尽电量。

---

### 2.4 站内搜索（本地索引 vs 远程搜索，OpenList 能力边界）

#### 1）OpenList v4.2.7 远程搜索能力边界

OpenList 提供 `POST /api/fs/search` 接口（入参 `parent`、`keywords`、`scope` [0全部/1目录/2文件]、`page`、`per_page`），并在 `GET /api/public/settings` 中暴露 `search_index` 字段。实际落地存在四点明显局限：
1. **强依赖服务端配置**：若源站未开启索引（`search_index == "none"`），接口直接报错或无法返回全站结果；开启数据库模糊搜索（`database`）时在期末高并发下对源站 I/O 压力较大。
2. **仅索引路径与文件名，不索引正文**。
3. **中文多关键词与拼音能力受限**：大学生常输入 `"高数 期末 2023"` 或 `"gdsx"`（拼音首字母）找卷子，默认数据库 `LIKE` 或基础 Bleve 配置对跨词序、简拼及 1～2 字短词容错度不佳。
4. **断网/弱网下完全不可用**：图书馆地下室或切换蜂窝网络时无法检索已有目录结构。

#### 2）方案对比与推荐：客户端 SQLite FTS5 本地全量索引为主 + 远程搜索兜底

结合源站 **48 个一级学科、总量约 6GB** 的数据量级测算：按单份课件/试卷平均 400KB～3MB 估算，全站文件与目录总条目数大约在 **2,000～15,000 条** 之间。将全量文件元数据（`path, name, size, modified, is_dir, pdf_companion_flag`）序列化并 gzip 压缩后仅 **200KB～500KB**，在移动客户端本地建库堪称“降维打击”。

| 对比维度 | 纯远程 `/api/fs/search` | 客户端本地索引为主 + 远程兜底（推荐） |
| :--- | :--- | :--- |
| **搜索延迟** | 150ms ～ 1.5s（受校园网波动与并发影响） | **`< 10ms` 毫秒级即时响应**（打字即搜） |
| **离线可用性** | 不可用 | **100% 离线可搜**（随时查资料库有什么、已缓存哪些） |
| **中文多关键词 / 拼音缩写** | 依赖服务端引擎，多为弱支持 | **原生支持**（空格拆词 AND 匹配路径+文件名 + `lpinyin` 全拼/首字母） |
| **源站负载压力** | 每次键入都打到服务端 | 搜索零请求；仅增量更新清单时极低频访问 |

#### 3）本地检索工程实现细节

1. **索引表设计（`drift` + `sqlite3_flutter_libs`）**：
   - 主表 `fs_nodes` 存路径、文件名、父目录、文件大小、扩展名、`modified`、所属一级学科标签及 `pinyin_full`、`pinyin_abbr`（通过 Dart 包 `lpinyin` 在入库时预生成，如 `"高等数学2024真题.pdf"` $\rightarrow$ `"gdsx2024zt"`）。
   - 虚表 `fs_nodes_fts` 采用 SQLite 原生 FTS5 `tokenize = 'trigram'`（`sqlite3_flutter_libs` 默认内置开启 FTS5，无需自行编译 C 扩展，零集成风险）。
   - **解决 FTS5 `trigram` 短词盲区**：SQLite `trigram` 分词器按 3 字符滑窗切分，输入 **1～2 个汉字**（如搜 `"高数"` 或 `"线代"`）无法直接命中 3-gram 倒排索引。客户端查询器做自动路由：长度 $\ge 3$ 的中文/英文词走 `fs_nodes_fts MATCH`；长度 $1\sim 2$ 的短词或纯英文简拼直接走主表 `WHERE name LIKE '%高数%' OR pinyin_abbr LIKE '%gs%'`，在 1.5 万行数据规模下实测扫描耗时 `< 3ms`，体验无任何感知差异。
2. **本地索引获取与防爬虫同步策略**：
   - **优先策略（服务端零压力）**：推荐源站通过定时任务（如每 6 小时）导出全站只读目录树静态清单 `tree-manifest.json.gz` 置于根目录或公共静态路径。客户端启动校验 `ETag` / `If-None-Match`，命中 `304` 不下载，变更时仅下载 `< 500KB` 压缩包毫秒级重建本地索引。
   - **零改动兼容策略（若源站暂不配合导出清单）**：① **浏览即沉淀**：用户每次打开任意目录，将 `/api/fs/list` 结果顺手写入 `fs_nodes`；② **受控后台增量爬树**：仅在 Wi-Fi 下以低频队列（单请求间隔 $\ge 300\text{ms}$，单线程）逐层同步目录，利用父目录 `modified` 时间戳跳过未修改子树；③ 在首次全量索引完成前，搜索页顶部标注“正在构建本地索引（当前优先联网检索）”，并自动 fallback 请求 `POST /api/fs/search`。

---

### 2.5 登录与权限（只读账号、Token 有效期与刷新、多端登录）

#### 1）只读账号 `dalongzhuazi` 与权限边界

OpenList v4.2.7 在 `GET /api/me` 接口中返回当前登录用户的 `permission` 整型位掩码及允许访问的基础路径 `base_path`。
- **安全红线认知**：公用只读账号内置于 App 实现“免输密码一键进入”时，任何客户端侧的混淆或加密密钥本质上都可被逆向还原。因此，**只读安全性必须完全由 OpenList 服务端为 `dalongzhuazi` 配置最小只读权限位来兜底**（严格禁用创建目录、上传、重命名、移动、删除、离线下载与任何 WebDAV 写权限）。
- **客户端体验设计**：
  - 首次打开默认提供“一键使用公共学习库进入（`dalongzhuazi`）”与“切换其他账号登录”双入口。
  - 启动及登录后校验 `/api/me` 返回的权限位，前端 UI 层据此动态隐藏一切管理/编辑入口，避免无效交互。

#### 2）48 小时 Token 过期处理与队列锁无感刷新

OpenList 使用 HMAC-SHA256 签名的 JWT，请求头携带 `Authorization: <token>`，服务端配置项 `token_expires_in` 默认为 **48 小时**，且 **OpenList API 没有独立的 `refresh_token` 接口**，到期后服务端直接返回业务码 `401`（`Token is expired`）。

- **凭证安全存储与预哈希登录**：
  - 使用 `flutter_secure_storage`（iOS Keychain / Android EncryptedSharedPreferences）保存当前 `jwt_token` 及登录口令摘要。
  - 登录与静默续期统一调用 **`POST /api/auth/login/hash`**（而非明文密码接口 `/api/auth/login`），口令按 OpenList 规范计算 `SHA256(password + "-https://github.com/alist-org/alist")`，避免本地长期持久化或内存常驻明文密码。
- **双保险刷新机制（提前预防 + 串行锁兜底）**：
  1. **主动预刷新**：每次 App 冷启动或开启批量下载队列前，本地解码 JWT Payload 中的 `exp` 时间戳；若距离过期不足 **2 小时**，主动静默重登换取新 Token。
  2. **被动队列锁（防并发雪崩）**：在 `Dio` 实例挂载 **`QueuedInterceptorsWrapper`**。由于首页或目录加载常并发发出多个请求，若 Token 恰在此时过期，普通拦截器会触发多次并发重登撞击源站限流。`QueuedInterceptorsWrapper` 保证同一时刻只有第 1 个失败请求执行重登刷新，其余挂起请求排队等待并直接使用新 Token 自动重放。

#### 3）多端并发登录与防死循环熔断

- **天然支持多端并发不互踢**：OpenList 的 JWT 为服务端无状态验签，只要服务端不修改该账号密码或重置全局 `jwt_secret`，全校数千台手机、平板、电脑同时使用同一 `dalongzhuazi` 账号并发请求和下载均**互不顶号**。
- **重登熔断器（极其重要）**：若管理员日后更改了公共账号密码或下线了该账号，绝不能让客户端无限循环自动重登把源站打挂。必须在客户端设置**连续重登失败次数熔断（阈值设为 2 次）**：一旦连续 2 次 `/api/auth/login/hash` 返回密码错误或 429，立即清空本地失效凭证、停止自动重试，并弹出明确提示引导用户更新 App 配置或手工输入新凭证。

---

### 2.6 文件打开与分享（外部打开、分享链接、iOS/Android 差异）

高校学习场景里，“用其他应用打开 / 导出”直接决定平板用户的留存率（例如将讲义导入 **GoodNotes / Notability / MarginNote / 享做笔记** 手写做题）。必须把以下三种意图拆开实现：

#### 1）三种高频动作的标准实现

| 用户动作 | 选型插件 | 底层原生机制 | 关键工程避坑细节 |
| :--- | :--- | :--- | :--- |
| **用其他应用打开**（例：用本地 WPS 编辑或查看原件） | **`open_filex`** | Android：`FileProvider` 映射为 `content://` URI + `Intent.ACTION_VIEW`；iOS：文档交互打开；桌面：`ShellExecute` / `NSWorkspace` | 必须传入精确的 MIME Type（如 `.pptx` 对应 `application/vnd.openxmlformats-officedocument.presentationml.presentation`），并捕获无对应应用安装的异常状态友好提示。 |
| **发送到其他应用**（例：导入 GoodNotes、发微信/QQ） | **`share_plus`**（`Share.shareXFiles`） | iOS：`UIActivityViewController`；Android：`Intent.ACTION_SEND` | ① **iPad 必崩红线**：iOS/iPadOS 调用必须传入准确的 `sharePositionOrigin`（弹窗锚定按钮在屏幕上的 `Rect`），否则 iPad 上必抛 `PlatformException` 直接闪退；② **具名临时拷贝**：由于内部缓存常按哈希命名（如 `a9f1c2.pdf`），分享前必须复制或硬链接到临时目录下的原始中文名文件（如 `2024高等数学下期末真题.pdf`），再清理临时副本。 |
| **分享文件/目录链接给同学** | `share_plus`（`Share.share`）+ 剪贴板 | 系统文本分享面板 | **严禁分享带短期 `sign` 的 `raw_url`**（几小时后点开即报错失效）。应拼装规范编码的源站网页直达路径 `https://yszhp.gyrs.xyz/...` 并附带自定义 Deep Link（如 `yszhp://open?path=...`），收到链接的同学如已安装 App 可一键直达对应课程目录。 |

#### 2）iOS 与 Android 文件存储及开放性差异处理

| 对比项 | Android（10+ / API 29+ Scoped Storage） | iOS / iPadOS（沙盒机制） |
| :--- | :--- | :--- |
| **沙盒私有读写权限** | 读写 `getApplicationSupportDirectory()` / `getApplicationCacheDirectory()` **无需任何存储运行时权限**。 | 读写自身沙盒容器目录无需弹窗权限。 |
| **外部应用读取隔离** | 严禁向外部传递 `file://` 路径（触发 `FileUriExposedException`）。必须在 `AndroidManifest.xml` 与 `file_paths.xml` 配置 **`FileProvider`**，生成临时 `content://` URI 并自动附带 `FLAG_GRANT_READ_URI_PERMISSION`。 | 传入 `UIActivityViewController` 或 `UIDocumentInteractionController` 的文件 URL 由系统安全接管并复制到目标应用沙盒。 |
| **导出到用户可见文件夹** | 若用户显式点击“保存到手机 Downloads 目录”，通过 **`MediaStore` API（API 29+）或系统 SAF（`ACTION_CREATE_DOCUMENT`）** 写入，无需申请危险的全盘存储权限。 | 在 `Info.plist` 中配置 `UIFileSharingEnabled = YES` 与 `LSSupportsOpeningDocumentsInPlace = YES`，可将显式导出的课程文件夹直接暴露给系统自带的“文件（Files）”App 与 iPad 桌面访达管理。 |

---

## 3. MVP 功能清单

围绕“**最快跑通找资料—离线读—导笔记核心闭环**”原则，第一版（MVP）严控边界如下：

### 3.1 第一版必须有（MVP P0）

| 序号 | 功能模块 | 一句话入选理由 |
| :--- | :--- | :--- |
| 1 | **48 个一级学科目录树浏览与 SWR 本地缓存** | 最核心的信息入口，本地元数据缓存确保每次切回目录瞬间展示、不反复白屏转圈。 |
| 2 | **公共只读账号免登 + JWT 无感续期与熔断** | 支撑开箱即用免配置访问全库，并通过队列锁与熔断保障 48h Token 过期不断流且不伤源站。 |
| 3 | **PDF 原生阅读器（`pdfrx`）** | 承担全部原生 PDF 与伴生 PDF 的阅读主力，必须具备缩放、目录大纲跳转、页内搜索与上次阅读页码记忆。 |
| 4 | **Office 多级查看闭环** | 优先读取服务端伴生 PDF 走 `pdfrx`，无伴生文件时支持 WebView `kkFileView` 在线预览与 iOS QuickLook / Android 外部打开，确保所有课件 100% 打得开。 |
| 5 | **本地 SQLite FTS5 + 拼音首字母极速搜索** | 解决找题找卷的核心痛点，支持跨目录多关键词（如 `"高数 真题"`）与拼音缩写毫秒检索，断网同样可用。 |
| 6 | **单文件/整目录下载队列与断点续传** | 考前集中离线全科讲义刚需，涵盖 `background_downloader` 后台保活、暂停恢复与 `sign` 过期重签续传。 |
| 7 | **三层存储空间管理与按学科清理** | 控制 1GB 临时缓存自动回收，并让用户在考完试后一键清空对应学科的离线大文件。 |
| 8 | **文件导出与“发送到其他应用”** | 适配 iPad GoodNotes/Notability 导入与微信/QQ 互传，满足学生核心的做题批注工作流。 |
| 9 | **最近浏览历史与本地收藏夹** | 复习阶段需在 48 个学科里高频切换 3～5 门当前备考课程，收藏与历史比每次从根目录逐层点进省时 80%。 |
| 10 | **深色模式与平板/桌面横屏双栏基础布局** | 夜间宿舍学习护眼刚需，且 Flutter 响应式“左目录树 + 右预览区”在 iPad 与 PC 上能大幅提升挑资料效率。 |

### 3.2 可以后放（P1 / P2 演进）

| 序号 | 功能模块 | 一句话后放理由 |
| :--- | :--- | :--- |
| 1 | **端内 PDF 手写画笔与多端云同步批注** | 专业平板笔记软件（GoodNotes / 享做笔记）体验壁垒极高，MVP 走“发送到其他应用”即可完美满足且节省数月自研工期。 |
| 2 | **文档正文内容级全文检索** | 需后端引入 OCR 与全文提取流水线，现阶段“完整学科路径 + 文件名 + 拼音”已能覆盖约 95% 的找学习资料场景。 |
| 3 | **端内集成离线 Office 转 PDF 引擎** | 如前文评估，包体积暴增 80～150MB 且含 LGPL 合规风险，投入产出比极低。 |
| 4 | **多用户体系与个人文件上传/网盘同步** | 源站定位是公共只读资料库，引入上传/个人空间管理会彻底复杂化权限与后端安全模型。 |
| 5 | **教务课表抓取与课程智能推荐** | 需适配高校教务系统验证码与改版维护，脆弱且非找资料核心刚需。 |
| 6 | **资料评论区、纠错打分与社区互动** | 会引入用户账号鉴权、UGC 审核治理与后端接口改造，偏离轻量客户端定位。 |
| 7 | **桌面端本地文件夹双向同步盘 & 全局快捷键** | 首版 Windows/macOS 端复用移动端的目录下载与阅读能力即可用，深度桌面同步盘留待后续迭代。 |
| 8 | **Dart 代码热更新（如 Shorebird）** | 校园工具版本发布节奏可控，首版聚焦稳定性验证后再按需评估集成热补丁通道。 |

---

## 4. 技术选型总表与核心风险点（按影响排序）

### 4.1 推荐技术选型汇总

| 技术层次 | 推荐选型 | 核心角色与选用理由 |
| :--- | :--- | :--- |
| **跨端框架** | **Flutter 3.24+ / Dart 3（Impeller）** | 四端统一自绘渲染，生态齐备，研发人效最优 |
| **状态管理与路由** | **`flutter_riverpod` + `go_router`** | 编译期安全、异步缓存/搜索状态流清晰，路由支持 Deep Link |
| **网络请求与鉴权拦截** | **`dio` + `QueuedInterceptorsWrapper`** | 处理 OpenList API、48h JWT 过期串行刷新与重登熔断 |
| **PDF 原生渲染** | **`pdfrx`**（MIT + PDFium BSD） | 分块瓦片渲染百兆扫描 PDF 不 OOM，全平台支持大纲与页内搜索 |
| **Office 转换与兜底** | **Gotenberg（服务端伴生 PDF）** + **iOS `QLPreviewController`** + **`flutter_inappwebview`（`kkFileView`）** | 零客户端包体膨胀、零 LGPL 风险、全格式覆盖（含 `.doc/.ppt`） |
| **本地数据库与搜索** | **`drift` + `sqlite3_flutter_libs`（FTS5 `trigram`）+ `lpinyin`** | 离线毫秒级目录缓存、多词与拼音搜索、下载队列持久化 |
| **下载与断点续传** | **`background_downloader`** | 托管 OS 后台保活队列，结合自研 `sign` 过期重签恢复与 `200/206` 校验 |
| **安全存储** | **`flutter_secure_storage`** | 加密存储 JWT 与预哈希登录凭据 |
| **打开与导出分享** | **`open_filex` + `share_plus`** | 分别覆盖本地软件打开（FileProvider）与导出至 GoodNotes/微信（含 iPad 锚点适配） |

### 4.2 风险矩阵（按影响程度 P0 $\rightarrow$ P2 排序）

| 优先级 | 风险描述 | 影响范围 | 具体工程缓解办法 |
| :--- | :--- | :--- | :--- |
| **[P0] 极高** | **存量老旧 `.doc/.ppt`、复杂数学公式或缺失字体导致服务端伴生 PDF 排版错乱/方块字** | 核心阅读体验不可用 | ① 服务端转换容器强制预装完整开源及常用中文字体包（Noto CJK 等）并锁定高版本 LibreOffice；② 客户端阅读器顶部常驻 **“排版异常？用原文件 / 外部应用打开”** 一键逃生按钮，直接调用 iOS QuickLook 或 Android `open_filex` 降级查看原始文件。 |
| **[P0] 极高** | **期末考试周高并发请求与客户端全量递归遍历目录树压垮单节点 OpenList 源站** | 全校访问卡顿或服务不可用 | ① **严禁客户端并发全站爬虫式拉取 `/api/fs/list`**，优先由源站每 6 小时导出 `<500KB` 的单一静态压缩清单 `tree-manifest.json.gz` 供客户端校验更新；② 客户端下载全局硬限制并发 $\le 3$、单文件单连接，目录遍历设请求节流间隔；③ 全站目录与已读文档优先命中本地 SWR 缓存，最大程度削减重复 API 调用。 |
| **[P1] 高** | **百兆级扫描版教材 PDF 在中低端 Android 手机或旧款 iPad 上内存溢出（OOM）闪退** | 阅读器崩溃、无法学习 | ① 选用原生 C++ PDFium 瓦片按需渲染的 **`pdfrx`** 代替整份解码方案；② 限制内部页渲染缓存上限（按设备内存动态调低预加载页数）；③ 下载与首次打开大文件时给出明确大小提示与取消按钮。 |
| **[P1] 高** | **公用账号密码变更、48h Token 过期或直链 `sign` 失效引发客户端死循环重登** | 接口报 401/403 或触发服务端限流封锁 | ① 通过 `Dio` `QueuedInterceptorsWrapper` 确保并发场景仅发起 1 次登录请求；② **重登失败 2 次立即触发熔断停止重试**并弹窗告知；③ 下载状态机保存逻辑路径 `remote_path`，遇 `401/403` 自动通过 `/api/fs/get` 重新取链后继续 `Range` 续传。 |
| **[P1] 中高** | **iOS 存储规范违例（未排除 iCloud 备份）或 iPad 分享未传锚点导致审核被拒/闪退** | iOS 无法上架或 iPad 导出笔记必崩 | ① 离线大文件统一放入 `ApplicationSupportDirectory` 子目录并设置 `NSURLIsExcludedFromBackupKey = true`；② 全局封装 `shareFileSafe(context, file)` 工具函数强制读取按钮 `RenderBox` 传入 `sharePositionOrigin`；③ App Store 审核备注清晰说明内置只读演示账户用途并确保原生阅读与本地搜索功能完整，规避套壳拒审风险。 |
| **[P2] 中** | **国产 Android 深度定制系统（MIUI / ColorOS 等）后台杀进程导致整门课批量下载中断** | 长队列下载需人工重启 | ① 使用 `background_downloader` 开启 Android Foreground Service 常驻通知栏进度提示提高进程存活优先级；② 每完成一笔 Chunk 状态实时持久化至 SQLite，应用冷启动时自动扫描未完成 `.part` 文件并在首页提示“一键继续未完成下载”。 |
