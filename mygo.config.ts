import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "yszhp-mygo-spike",
  identifier: "com.example.yszhpmygospike",
  version: "0.1.0",
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // M0.5 smoke only: mock update feed (see mock-feed/README.md). The
  // updater smoke uses mygo.Updater.SetSource with the embedded manifest,
  // so this URL is never fetched by the smoke; it only enables updates in
  // the build (public key baked via -ldflags by `mygo build`).
  updates: {
    publicKey: "vO+A4LbUcyvJCRfebgAhQ0gkEygmjZIo63zEzRkYrJQ=",
    url: "https://raw.githubusercontent.com/DaLongZhuaZi/yszhp-app/mygo-spike/mock-feed",
  },
  // Phones: `mygo dev -platform ios` and `-platform android` run the app on a
  // simulator, an emulator or a device (`mygo devices` lists them, and
  // `mygo doctor` tells what is missing). What devices and stores need:
  // ios: { team: "ABCDE12345", infoPlist: { NSCameraUsageDescription: "Scan receipts." } },
  // android: { keystore: "upload.jks", keyAlias: "upload", permissions: ["CAMERA"] },
});
