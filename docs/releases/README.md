# 客户端正式发布

公开页在 `https://lib.superterra.online:7443/#/releases`。只显示公开、稳定的 GitHub Release；草稿、预发布和 CI 测试产物不提供下载。GitHub 链接是 Release 自带的资源地址。镜像链接沿用同一标签与文件名，lib 只转发本站仓库的发布资产。

## 配置与发版

1. 维护者通过 GitHub Actions Secrets 配置已有的正式 Android 签名所需的 `ANDROID_RELEASE_KEYSTORE_B64`、`ANDROID_RELEASE_KEY_ALIAS`、`ANDROID_RELEASE_STORE_PASSWORD`。别名密码不同时配置 `ANDROID_RELEASE_KEY_PASSWORD`。在仓库变量 `ANDROID_RELEASE_SIGNER_SHA256` 中放已确认的签名证书 SHA‑256。正式密钥不进入聊天或 Git。
2. 使要发版的提交进入 Go 客户端主线 `main`。同步 `mygo.config.ts` 的版本和 Android versionCode，写入 `docs/releases/<版本>.md`，运行 `python3 scripts/release-version.py v<版本>`。
3. 推送同名稳定 tag，比如 `v0.0.13`。CI 从 tag 对应提交构建 Android ARM64/x86_64 和 Windows x64，验证 Android 应用 ID、架构、版本号及签名证书。Windows 提供带依赖的便携 ZIP 和安装程序。
4. CI 先建立草稿并上传完整文件集与 `SHA256SUMS.txt`，成功后公开 Release。发布页约几分钟内更新。下载件可用校验文件复核。已公开版本的文件应保持不可变；修复用新版本发布。
5. Release 下载页与客户端自动更新通道分别维护。需要向已安装用户推送时，按 `docs/client-updates.md` 为正式包生成签名清单，再发布到更新源。

`codex/client-release` 的分支推送只运行版本和更新记录检查。仓库默认分支仍是历史客户端，稳定发布以明确的 `main` 祖先检查为准。
