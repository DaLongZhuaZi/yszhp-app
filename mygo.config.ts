import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "yszhp",
  // 正式包名（2026-11-28 02:07 用户定，旧名已作废，见 docs/m1-checklist.md）。
  identifier: "com.dalongzhuazi.yszhp",
  // 版本从 0.0.1 起，严格 semver；versionCode 从 1 起，随版本递增。
  version: "0.0.3",
  android: {
    // 显式写死，不依赖 version 的隐式推导（0.0.1 本就推导出 1）。
    versionCode: 3,
    // M1 不落地签名：不配 keystore/keyAlias，沿用 debug 签名构建。
    // Release 签名方案（keystore 生成与备份）在 M6b 前另行裁决。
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
