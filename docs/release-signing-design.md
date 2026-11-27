# Release 签名设计（M6b，待用户批准）

> 状态：设计稿，未批准。批准前不要生成正式 keystore、不要创建正式
> Secret、不要改 `mygo.config.ts` 的版本字段。本文件只写设计，不生成
> 任何密钥文件。M6b 在 CI 里验真的是**一次性 keystore**（见 §7），与
> 正式 keystore 无关。

## 1. mygo v0.10.0 的 release 签名机制（已核对源码，非猜测）

出处：Go module cache `github.com/egoist/mygo@v0.10.0`。

- **没有 `--release` 标志。** `mygo build` 的标志只有
  `--platform/--debug/--skip-build-command/--skip-dmg/--skip-notarize/--skip-installer/--sign/-o/--upload`
  （`cmd/mygo/build.go:65-73`）。Android 构建永远跑
  `:app:assembleRelease` + `:app:bundleRelease`
  （`cmd/mygo/android.go: buildAndroid`）。
- **唯一开关是 `android.keystore` / `keyAlias`。**
  `mygo.config.ts` 的 `AndroidConfig`（`cmd/mygo/config.go:306-312`，
  TS 侧 `node_modules/mygo-cli/index.d.ts` 的 `AndroidConfig`）：
  > "The keystore of the upload key that signs release builds; its
  > passwords come from `MYGO_ANDROID_KEYSTORE_PASSWORD` and
  > `MYGO_ANDROID_KEY_PASSWORD`. Without one, builds are signed with
  > the debug key."
- **密码规则**（`cmd/mygo/android.go:499-509`）：
  配了 keystore 但 `MYGO_ANDROID_KEYSTORE_PASSWORD` 为空时构建直接报错
  `android.keystore needs its password in MYGO_ANDROID_KEYSTORE_PASSWORD`；
  `MYGO_ANDROID_KEY_PASSWORD` 为空时默认等于 keystore 密码（`config.go`
  注释 "(default: the latter the former)"，Gradle 侧同款
  `keyPassword = prop("mygoKeyPassword") ?: prop("mygoKeystorePassword")`）。
  密码经 `ORG_GRADLE_PROJECT_*` 环境变量传给 Gradle，不上命令行。
- **路径规则**（`cmd/mygo/config.go:686 Config.path`）：相对路径相对
  于工程根目录解析，绝对路径原样通过。
- **Gradle 侧**（`internal/mobile/android/app/build.gradle.kts`）：
  ```kotlin
  signingConfigs {
      create("release") {
          prop("mygoKeystore")?.let {
              storeFile = file(it)
              storePassword = prop("mygoKeystorePassword")
              keyAlias = prop("mygoKeyAlias")
              keyPassword = prop("mygoKeyPassword") ?: prop("mygoKeystorePassword")
          }
      }
  }
  buildTypes {
      release {
          signingConfig = if (prop("mygoKeystore") != null)
              signingConfigs.getByName("release")
          else signingConfigs.getByName("debug")
      }
  }
  ```
  即：配了 keystore 就用 release signingConfig，否则 debug key。现有
  CI 的所谓 "debug 构建"其实一直是 release variant + debug key 签名。
- **后果：keystore 绝不能提交进 `mygo.config.ts`。** 一旦提交，本地
  与 debug CI 构建都会改走该 keystore：无密码环境变量时直接报错，
  文件不存在时 Gradle 报错。正式 keystore 只在 CI 的 release 任务里
  临时注入（与一次性验真任务同款手法，见 §7），`mygo.config.ts` 保持
  无 keystore，debug 构建永远出 debug 签名包。

## 2. 正式 keystore 生成（批准后由协调员在可信机器上执行一次）

```sh
keytool -genkeypair \
  -keystore yszhp-release.jks \
  -storepass "<MYGO_ANDROID_KEYSTORE_PASSWORD>" \
  -keypass "<MYGO_ANDROID_KEY_PASSWORD>" \
  -alias yszhp-upload \
  -keyalg RSA -keysize 2048 -validity 9125 \
  -dname "CN=云上杂货铺, OU=yszhp, O=yszhp"
```

- 别名：`yszhp-upload`（与一次性验真的 `yszhp-throwaway` 严格区分）。
- 有效期：9125 天（25 年）。Android 要求签名密钥长期有效；25 年是
  常规选择（Google Play 要求新应用密钥有效期超过 2033 年）。
  注意：有效期只影响该密钥能签多久，不影响已发 APK 的使用。
- `-dname` 的 CN/OU/O 为提议值，用户批准时可改；DN 只出现在证书里，
  不影响安装与升级。
- 密钥口令与 keystore 口令**建议设为不同值**（两个 Secret 分开管）；
  也可以设为同一值（此时 `MYGO_ANDROID_KEY_PASSWORD` 可不设，走默认）。
- 生成环境：协调员的可信机器（不要在共享 CI 日志里跑，不要把命令
  写进任何会被提交的文件）。生成后立即做 §5 的备份，再删本地副本。

## 3. 存放：base64 进 GitHub Secret，绝不进仓库

- `base64 -w0 yszhp-release.jks` 的输出存入 Secret
  **`MYGO_ANDROID_KEYSTORE_BASE64`**（新 Secret 名，待协调员创建；
  计划 L293 只说了 "文件以 base64 存 GitHub Secret"，未定名）。
- 仓库里永远不出现 `.jks` / `.keystore` 文件；`.gitignore` 应有
  `*.jks`（由协调员在集成时确认）。
- CI 的正式 release 任务（批准后另建，不在本批内）从 Secret 还原：
  ```sh
  echo "$MYGO_ANDROID_KEYSTORE_BASE64" | base64 -d > "$RUNNER_TEMP/yszhp-release.jks"
  ```
  再用与一次性任务同款的临时注入手法把 `keystore`（该绝对路径）+
  `keyAlias: "yszhp-upload"` 写进 `mygo.config.ts`，构建，验签，
  构建后 `git checkout -- mygo.config.ts` 恢复。

## 4. `mygo.config.ts` 配置（正式发布时，CI 临时注入的值）

```ts
android: {
  versionCode: 7, // 版本字段仍由协调员管理，M6b 不动
  keystore: "<CI 内还原出的绝对路径，如 $RUNNER_TEMP/yszhp-release.jks>",
  keyAlias: "yszhp-upload",
},
```

提交进仓库的 `mygo.config.ts` 保持无 keystore（见 §1 与文件内注释）。

## 5. Secrets 清单（M6b 全部）

| Secret 名 | 内容 | 创建方 |
|---|---|---|
| `THROWAWAY_KEYSTORE_PASSWORD` | 一次性验真 keystore 的口令（storepass = keypass） | 协调员（M6b 验真用，见 §7） |
| `MYGO_ANDROID_KEYSTORE_PASSWORD` | 正式 keystore 的 storepass | 协调员（批准后，§2 生成时定） |
| `MYGO_ANDROID_KEY_PASSWORD` | 正式 keystore 的 keypass（与 storepass 不同值时才需要） | 协调员（批准后） |
| `MYGO_ANDROID_KEYSTORE_BASE64` | 正式 keystore 文件的 base64（§3） | 协调员（批准后） |
| `MIRROR_APP_KEY` | 已有（M1），构建时 `-X` 注入，与签名无关 | 已创建 |

任何密码/密钥值绝不打印、绝不进仓库、绝不写进报告（本文件亦然）。

## 6. 构建与验签命令（正式发布）

构建（与现有 debug 任务同款，只差 keystore 注入 + 两个密码环境变量；
**没有 release 标志可加**，见 §1）：

```sh
MYGO_LDFLAGS="-X yszhp-mygo-spike/internal/config.AppKey=${MIRROR_APP_KEY}" \
MYGO_ANDROID_KEYSTORE_PASSWORD="${MYGO_ANDROID_KEYSTORE_PASSWORD}" \
MYGO_ANDROID_KEY_PASSWORD="${MYGO_ANDROID_KEY_PASSWORD}" \
  ./node_modules/.bin/mygo build -platform android/arm64
./node_modules/.bin/mygo build -platform android/amd64
```

验签（写进 workflow，失败即红）：

```sh
APKSIGNER="$ANDROID_HOME/build-tools/36.0.0/apksigner"
"$APKSIGNER" verify --verbose --print-certs yszhp-0.0.7-arm64.apk
# 另核对证书 DN 与指纹是否为正式密钥（与 keytool -list 的输出比对），
# 并确认不是 debug key / 不是 yszhp-throwaway。
```

`apksigner verify` 退出码非 0 即签名损坏或未签名；`--print-certs`
输出的证书 DN/指纹是人工核对正式密钥的依据。

## 7. 一次性验真（M6b 已实现，CI 内跑通即证明管线）

`.github/workflows/android.yml` 的 `android-release-throwaway` 任务：

1. `keytool -genkeypair` 现场生成一次性 keystore（别名
   `yszhp-throwaway`，有效期 30 天，DN
   `CN=yszhp-throwaway-verification-only, OU=CI, O=yszhp`），口令走
   Secret `THROWAWAY_KEYSTORE_PASSWORD`。
2. 临时注入 `keystore`（`$RUNNER_TEMP` 绝对路径）+ `keyAlias` 进
   `mygo.config.ts`，构建 arm64（签名与架构无关，单架构即证明管线；
   debug 任务仍覆盖双架构）。
3. `apksigner verify --verbose --print-certs` + DN grep
   `CN=yszhp-throwaway-verification-only`，证明签名者是一次性密钥
   而非 debug key。
4. 构件单独上传，名 `yszhp-mygo-app-apk-release-throwaway`，与 debug
   构件绝不混淆；任务结束（无论成败）恢复 `mygo.config.ts` 并校验
   `git diff --exit-code` 为空。
5. 该任务用的密钥 30 天过期、只活在当次 runner 里，签出的 APK
   **永不发货**。

## 8. 备份方案与责任人

- **主备份**：正式 keystore 原文件 + 两个口令，加密后由**用户**本人
  保管（离线介质或密码管理器二选一，用户定；agent 不保管口令原文）。
- **第二份**：GitHub Secret `MYGO_ANDROID_KEYSTORE_BASE64`（CI 可用，
  不可作为唯一备份——删 Secret 即丢）。
- **责任人**：用户（持有备份与口令）；协调员（Secret 的创建与轮换
  执行）。**密钥一旦丢失无法找回**：Android 不提供密钥恢复，已发
  APK 无法再用同一签名升级（见 §9）。
- 备份验证：每半年（或每次轮换后）由协调员用备份文件在隔离环境
  重建一次 Secret 并跑通一次性验真任务的同款构建（用备份密钥签
  测试包并 `apksigner verify`），只验备份可用，不发测试包。

## 9. 轮换策略

- **轮换 = 换签名密钥 = 已发 APK 立即失效。** Android 只允许同签名
  升级：新密钥签的 APK 安装到装有旧密钥 APK 的手机上会被系统拒绝
  （"App not installed" / 签名冲突），旧版用户必须卸载重装才能用
  新版，应用内数据（离线库、下载记录）随卸载丢失。因此轮换是最后
  手段，只在**密钥泄露或丢失**时做，不做定期轮换。
- 轮换步骤（泄露时）：① 立即吊销旧 Secret、生成新 keystore（新别名，
  如 `yszhp-upload-2`）；② 新 Secret + 备份（§5/§8 同款）；③ 发新版
  APK（versionCode 递增）并在更新 feed 的 changelog 与应用内公告
  明确写清"须卸载旧版重装，离线数据会丢失"；④ M6c 更新通道对此无能
  为力——旧版应用内下载的新包同样会被系统拒绝安装，须用户手动卸载
  重装（feed 的 `minVersionCode` 只能催，不能绕过签名检查）。
- 与 `MIRROR_APP_KEY` 轮换的交互（计划 C-M21）：AppKey 轮换后已发
  APK 立即 403，须同步发新版 APK；若两次轮换撞期，合并为一次发版，
  一次公告写清两件事。
- 密钥泄露的应急：先轮换 AppKey（快，服务端立即生效，旧版 403 停
  用），再按上款轮换签名密钥（慢，需用户重装）。

## 10. 更新通道的衔接（M6c）

- M6c 的 feed 签名（Ed25519，`internal/updater`）与 APK 的 release
  签名是两层不同的签名：前者防 feed/APK 被掉包（验的是发布者身份），
  后者是 Android 系统强制的安装签名（验的是与已装应用同一密钥）。
  两把密钥分开管：Ed25519 密钥对由 `mygo keygen` 生成，私钥进 CI
  Secret（发布时签名），公钥进 `internal/updater.PublicKey`；keystore
  按本文件管。两把密钥的轮换互不影响，但都须走 §9 同款公告流程。
- 首个正式 release 发布时，CI 须同时产出：双架构 release APK +
  feed JSON（`version`/`versionCode`/`apkUrl`/`sha256`/`signature`/
  `changelog`）+ `apksigner verify` 日志。feed 托管见 M6c 报告提案，
  托管本身另批。
