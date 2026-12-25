import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import {
  parseMygoConfig,
  normalizeTag,
  extractChangelogSection,
  extractAllChangelogs,
  classifyAsset,
  buildReleaseNotes,
} from "./release-meta.mjs";

test("parseMygoConfig reads real repository mygo.config.ts", () => {
  const text = fs.readFileSync(path.resolve("mygo.config.ts"), "utf8");
  const parsed = parseMygoConfig(text);
  assert.match(parsed.version, /^\d+\.\d+\.\d+$/);
  assert.ok(parsed.versionCode >= 10);
});

test("normalizeTag validates strict vX.Y.Z format", () => {
  assert.equal(normalizeTag("", "0.0.10"), "v0.0.10");
  assert.equal(normalizeTag("v0.0.10", "0.0.9"), "v0.0.10");
  assert.throws(() => normalizeTag("0.0.10", "0.0.10"));
  assert.throws(() => normalizeTag("v0.0.10-rc1", "0.0.10"));
});

test("extractChangelogSection finds current version section from CHANGELOG.md", () => {
  const config = parseMygoConfig(fs.readFileSync(path.resolve("mygo.config.ts"), "utf8"));
  const changelog = fs.readFileSync(path.resolve("CHANGELOG.md"), "utf8");
  const section = extractChangelogSection(changelog, config.version);
  assert.ok(section.body.length > 20);
  assert.match(section.releaseDate, /^\d{4}-\d{2}-\d{2}$/);
  const history = extractAllChangelogs(changelog);
  assert.ok(history.length >= 10);
  assert.equal(history[0].version, config.version);
});

test("classifyAsset identifies android, windows and web artifacts", () => {
  assert.deepEqual(
    {
      platform: classifyAsset("yszhp-0.0.10-android-arm64.apk").platform,
      recommended: classifyAsset("yszhp-0.0.10-android-arm64.apk").recommended,
    },
    { platform: "android", recommended: true },
  );
  assert.equal(classifyAsset("yszhp-0.0.10-windows-amd64-portable.zip").kind, "portable-zip");
  assert.equal(classifyAsset("yszhp-0.0.10-windows-amd64-setup.exe").kind, "installer");
  assert.equal(classifyAsset("yszhp-0.0.10-windows-amd64.exe").kind, "portable-exe");
  assert.equal(classifyAsset("yszhp-0.0.10-web-dist.tar.gz").platform, "web");
});

test("buildReleaseNotes renders mirror links, github links and sha256", () => {
  const notes = buildReleaseNotes({
    tag: "v0.0.10",
    version: "0.0.10",
    versionCode: 10,
    releaseDate: "2026-12-11",
    publishedAt: "2026-12-11T12:00:00Z",
    commit: "abcdef1",
    repo: "DaLongZhuaZi/yszhp-app",
    mirrorBase: "https://sz1.superterra.online:7443/releases",
    changelogBody: "- 优化体验",
    assets: [
      {
        name: "yszhp-android-arm64-v0.0.10.apk",
        label: "Android ARM64",
        size: 12345678,
        sha256: "deadbeef",
        githubUrl: "https://github.com/DaLongZhuaZi/yszhp-app/releases/download/v0.0.10/yszhp-android-arm64-v0.0.10.apk",
        mirrorUrl: "https://sz1.superterra.online:7443/releases/downloads/v0.0.10/yszhp-android-arm64-v0.0.10.apk",
      },
    ],
  });
  assert.match(notes, /https:\/\/sz1\.superterra\.online:7443\/releases\//);
  assert.match(notes, /deadbeef/);
  assert.match(notes, /v0\.0\.10/);
  assert.ok(os.tmpdir());
});
