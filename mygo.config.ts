import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "云上资料库",
  slug: "yszhp",
  icon: "resources/icon.png",
  windows: { displayName: "云上资料库", installDirName: "yszhp", installerInclude: "scripts/windows-brand.nsh" },
  // 正式包名（2026-11-28 02:07 用户定，旧名已作废，见 docs/m1-checklist.md）。
  identifier: "com.dalongzhuazi.yszhp",
  // 版本从 0.0.1 起，严格 semver；versionCode 从 1 起，随版本递增。
  version: "0.0.14",
  android: {
    // 显式写死，不依赖 version 的隐式推导（0.0.1 本就推导出 1）。
    versionCode: 14,
    adaptiveIcon: { foreground: "resources/icon-adaptive-foreground.png", background: "#EEF6FF" },
    // M6b 决定：keystore/keyAlias 故意不提交进仓库配置。mygo v0.10.0 里
    // 这两个字段就是 release 签名的唯一开关（没有 --release 这类标志；
    // 见 cmd/mygo/android.go: buildAndroid 永远跑 :app:assembleRelease，
    // keystore 一配就用 release signingConfig，否则用 debug key）——
    // 一旦配上，debug 构建也会改走该 keystore：没有密码环境变量时构建
    // 直接报错（android.go: "android.keystore needs its password in
    // MYGO_ANDROID_KEYSTORE_PASSWORD"），keystore 文件不存在时 Gradle
    // 报错。所以正式 keystore 只由 CI 的 release 任务临时注入（见
    // .github/workflows/android.yml 的 android-release-throwaway 任务，
    // 验真用一次性 keystore；正式 keystore 设计见
    // docs/release-signing-design.md），本地与 debug CI 构建永远保持
    // debug 签名。
  },
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // Phones: `mygo dev -platform ios` and `-platform android` run the app on a
  // simulator, an emulator or a device (`mygo devices` lists them, and
  // `mygo doctor` tells what is missing). What devices and stores need:
  // ios: { team: "ABCDE12345", infoPlist: { NSCameraUsageDescription: "Scan receipts." } },
});
