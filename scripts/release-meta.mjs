#!/usr/bin/env node
/**
 * Release 元数据校验与清单生成脚本（零外部依赖）。
 *
 * 子命令：
 * 1. check    — 校验 tag、mygo.config.ts 版本号与 CHANGELOG.md 条目一致
 * 2. manifest — 汇总构建产物，产出 SHA256SUMS.txt、release-manifest.json 与 RELEASE_NOTES.md
 */

import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import { pathToFileURL } from "node:url";

export const ANDROID_SIGNING_CERT_SHA256 =
  "96:DF:8E:59:41:25:4C:86:52:C4:FD:1A:5E:0C:7A:32:EE:DD:49:38:96:26:90:FD:DD:AF:2D:DB:65:54:6D:4C";

export const DEFAULT_REPO = "DaLongZhuaZi/yszhp-app";
export const DEFAULT_MIRROR_BASE = "https://sz1.superterra.online:7443/releases";

export function parseArgs(argv) {
  const [command, ...rest] = argv;
  const opts = {};
  for (let i = 0; i < rest.length; i++) {
    const token = rest[i];
    if (!token.startsWith("--")) {
      throw new Error(`Unexpected positional argument: ${token}`);
    }
    const key = token.slice(2);
    const next = rest[i + 1];
    if (!next || next.startsWith("--")) {
      opts[key] = "true";
    } else {
      opts[key] = next;
      i++;
    }
  }
  return { command, opts };
}

export function parseMygoConfig(configText) {
  const versionMatch = configText.match(/\bversion:\s*"([^"]+)"/);
  const versionCodeMatch = configText.match(/\bversionCode:\s*(\d+)/);
  if (!versionMatch) {
    throw new Error("mygo.config.ts: version field not found");
  }
  if (!versionCodeMatch) {
    throw new Error("mygo.config.ts: android.versionCode field not found");
  }
  const version = versionMatch[1].trim();
  const versionCode = Number.parseInt(versionCodeMatch[1], 10);
  if (!/^\d+\.\d+\.\d+$/.test(version)) {
    throw new Error(`mygo.config.ts: version "${version}" is not strict semver x.y.z`);
  }
  if (!Number.isInteger(versionCode) || versionCode <= 0) {
    throw new Error(`mygo.config.ts: invalid versionCode "${versionCodeMatch[1]}"`);
  }
  return { version, versionCode };
}

export function normalizeTag(rawTag, fallbackVersion) {
  const value = (rawTag || "").trim();
  if (!value) {
    return `v${fallbackVersion}`;
  }
  if (!/^v\d+\.\d+\.\d+$/.test(value)) {
    throw new Error(`Release tag "${value}" must match vX.Y.Z (e.g. v0.0.10)`);
  }
  return value;
}

export function extractChangelogSection(changelogText, version) {
  const lines = changelogText.replace(/\r\n/g, "\n").split("\n");
  const escapedVersion = version.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const headerRe = new RegExp(`^##\\s+\\[?v?${escapedVersion}\\]?(?:\\s+-\\s+.*)?$`);

  let startIdx = -1;
  let releaseDate = "";
  for (let i = 0; i < lines.length; i++) {
    if (headerRe.test(lines[i].trim())) {
      startIdx = i + 1;
      const dateMatch = lines[i].match(/\s-\s(\d{4}-\d{2}-\d{2})\s*$/);
      if (dateMatch) {
        releaseDate = dateMatch[1];
      }
      break;
    }
  }

  if (startIdx === -1) {
    throw new Error(`CHANGELOG.md: section for version "${version}" not found`);
  }

  let endIdx = lines.length;
  for (let i = startIdx; i < lines.length; i++) {
    if (/^##\s+/.test(lines[i])) {
      endIdx = i;
      break;
    }
  }

  const body = lines.slice(startIdx, endIdx).join("\n").trim();
  if (!body) {
    throw new Error(`CHANGELOG.md: section for version "${version}" is empty`);
  }

  return { releaseDate, body };
}

export function extractAllChangelogs(changelogText) {
  const lines = changelogText.replace(/\r\n/g, "\n").split("\n");
  const entries = [];
  let current = null;

  for (const line of lines) {
    const match = line.trim().match(/^##\s+\[?v?(\d+\.\d+\.\d+)\]?(?:\s+-\s+(\d{4}-\d{2}-\d{2}))?\s*$/);
    if (match) {
      if (current) {
        current.body = current.lines.join("\n").trim();
        delete current.lines;
        entries.push(current);
      }
      current = {
        version: match[1],
        tag: `v${match[1]}`,
        date: match[2] || "",
        lines: [],
      };
      continue;
    }
    if (current) {
      current.lines.push(line);
    }
  }

  if (current) {
    current.body = current.lines.join("\n").trim();
    delete current.lines;
    entries.push(current);
  }

  return entries;
}

export function classifyAsset(fileName) {
  if (/^yszhp-.*-android-arm64\.apk$/i.test(fileName) || /-android-arm64-.*\.apk$/i.test(fileName)) {
    return {
      platform: "android",
      arch: "arm64-v8a",
      kind: "apk",
      label: "Android 安装包 (ARM64 · 主流手机推荐)",
      recommended: true,
      order: 10,
    };
  }
  if (/^yszhp-.*-android-amd64\.apk$/i.test(fileName) || /-android-amd64-.*\.apk$/i.test(fileName)) {
    return {
      platform: "android",
      arch: "x86_64",
      kind: "apk",
      label: "Android 安装包 (x86_64 · 模拟器/平板)",
      recommended: false,
      order: 20,
    };
  }
  if (/^yszhp-.*-windows-amd64-setup\.exe$/i.test(fileName) || /-windows-setup-amd64-.*\.exe$/i.test(fileName)) {
    return {
      platform: "windows",
      arch: "x86_64",
      kind: "installer",
      label: "Windows 安装程序 (NSIS x64)",
      recommended: true,
      order: 30,
    };
  }
  if (/^yszhp-.*-windows-amd64-portable\.zip$/i.test(fileName) || /-windows-amd64-.*\.zip$/i.test(fileName)) {
    return {
      platform: "windows",
      arch: "x86_64",
      kind: "portable-zip",
      label: "Windows 绿色便携压缩包 (x64)",
      recommended: true,
      order: 35,
    };
  }
  if (/^yszhp-.*-windows-amd64\.exe$/i.test(fileName) || /-windows-amd64-.*\.exe$/i.test(fileName)) {
    return {
      platform: "windows",
      arch: "x86_64",
      kind: "portable-exe",
      label: "Windows 单文件直跑版 (x64)",
      recommended: false,
      order: 40,
    };
  }
  if (/^yszhp-.*-web-dist\.tar\.gz$/i.test(fileName) || /-web-dist-.*\.tar\.gz$/i.test(fileName)) {
    return {
      platform: "web",
      arch: "any",
      kind: "web-bundle",
      label: "Web 静态发行包 (dist-web)",
      recommended: false,
      order: 50,
    };
  }
  return {
    platform: "other",
    arch: "any",
    kind: "asset",
    label: fileName,
    recommended: false,
    order: 99,
  };
}

export function formatBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB"];
  let value = bytes;
  let unitIdx = -1;
  while (value >= 1024 && unitIdx < units.length - 1) {
    value /= 1024;
    unitIdx++;
  }
  return `${value.toFixed(value >= 100 ? 1 : 2)} ${units[unitIdx]}`;
}

export function sha256File(filePath) {
  const hash = crypto.createHash("sha256");
  const buf = fs.readFileSync(filePath);
  hash.update(buf);
  return {
    sha256: hash.digest("hex"),
    size: buf.byteLength,
  };
}

export function buildReleaseNotes({
  tag,
  version,
  versionCode,
  releaseDate,
  publishedAt,
  commit,
  repo,
  mirrorBase,
  changelogBody,
  assets,
}) {
  const cleanMirrorBase = mirrorBase.replace(/\/+$/, "");
  const downloadPageUrl = `${cleanMirrorBase}/`;
  const githubReleaseUrl = `https://github.com/${repo}/releases/tag/${tag}`;

  const assetRows = assets
    .map((asset) => {
      const mirrorLink = `[镜像加速](${asset.mirrorUrl})`;
      const githubLink = `[GitHub](${asset.githubUrl})`;
      return `| \`${asset.name}\` | ${asset.label} | ${formatBytes(asset.size)} | ${mirrorLink} / ${githubLink} | \`${asset.sha256}\` |`;
    })
    .join("\n");

  return [
    `## 云上资料库 \`${tag}\` 正式发行`,
    "",
    "| 项目 | 值 |",
    "| :--- | :--- |",
    `| 版本号 (SemVer) | \`${version}\` |`,
    `| Android versionCode | \`${versionCode}\` |`,
    `| 发布日期 | ${releaseDate || publishedAt.slice(0, 10)} |`,
    `| 构建 Commit | \`${commit || "unknown"}\` |`,
    `| Android 正式签名指纹 (SHA-256) | \`${ANDROID_SIGNING_CERT_SHA256}\` |`,
    "",
    "### 下载渠道与镜像加速",
    "",
    `- **国内镜像加速发布页（推荐 · 腾讯深圳高速直连，支持断点续传）**：${downloadPageUrl}`,
    `- **GitHub 官方 Release 页面**：${githubReleaseUrl}`,
    "- **Web 在线版（免安装即开即用）**：https://sz1.superterra.online:7443/",
    "",
    "### 安装包与校验信息",
    "",
    "| 文件名 | 适用平台 | 大小 | 下载方式 | SHA-256 校验值 |",
    "| :--- | :--- | :--- | :--- | :--- |",
    assetRows || "| （暂无构建产物） | - | - | - | - |",
    "",
    "> 提示：从官方渠道或镜像下载后，可核对上方 `SHA-256` 校验值与 Android 签名证书指纹，确认安装包完整未被篡改。",
    "",
    "### 本版更新记录",
    "",
    changelogBody,
    "",
  ].join("\n");
}

function writeGithubOutputs(outputFile, outputs) {
  if (!outputFile) return;
  const chunks = [];
  for (const [key, value] of Object.entries(outputs)) {
    const text = String(value);
    if (text.includes("\n")) {
      const delimiter = `EOF_${crypto.randomBytes(6).toString("hex")}`;
      chunks.push(`${key}<<${delimiter}\n${text}\n${delimiter}\n`);
    } else {
      chunks.push(`${key}=${text}\n`);
    }
  }
  fs.appendFileSync(outputFile, chunks.join(""), "utf8");
}

function runCheck(opts) {
  const rootDir = path.resolve(opts["root-dir"] || process.cwd());
  const configText = fs.readFileSync(path.join(rootDir, "mygo.config.ts"), "utf8");
  const changelogText = fs.readFileSync(path.join(rootDir, "CHANGELOG.md"), "utf8");

  const { version, versionCode } = parseMygoConfig(configText);
  const tag = normalizeTag(opts.tag, version);
  const tagVersion = tag.slice(1);

  if (tagVersion !== version) {
    throw new Error(
      `Tag version "${tagVersion}" (${tag}) does not match mygo.config.ts version "${version}"`,
    );
  }

  const { releaseDate, body } = extractChangelogSection(changelogText, version);

  const summary = {
    tag,
    version,
    versionCode,
    releaseDate,
    changelogLength: body.length,
  };

  if (opts["github-output"]) {
    writeGithubOutputs(opts["github-output"], {
      tag,
      version,
      version_code: String(versionCode),
      release_date: releaseDate,
      changelog: body,
    });
  }

  console.log(JSON.stringify(summary, null, 2));
}

function runManifest(opts) {
  const rootDir = path.resolve(opts["root-dir"] || process.cwd());
  const assetsDir = path.resolve(opts["assets-dir"] || ".");
  const outDir = path.resolve(opts["out-dir"] || assetsDir);
  const repo = opts.repo || DEFAULT_REPO;
  const mirrorBase = (opts["mirror-base"] || DEFAULT_MIRROR_BASE).replace(/\/+$/, "");
  const commit = (opts.commit || "").trim();
  const publishedAt = (opts["published-at"] || new Date().toISOString()).trim();

  const configText = fs.readFileSync(path.join(rootDir, "mygo.config.ts"), "utf8");
  const changelogText = fs.readFileSync(path.join(rootDir, "CHANGELOG.md"), "utf8");
  const { version, versionCode } = parseMygoConfig(configText);
  const tag = normalizeTag(opts.tag, version);
  if (tag.slice(1) !== version) {
    throw new Error(`Tag "${tag}" mismatches mygo.config.ts version "${version}"`);
  }

  const { releaseDate, body } = extractChangelogSection(changelogText, version);
  const allChangelogs = extractAllChangelogs(changelogText);

  fs.mkdirSync(outDir, { recursive: true });

  const excludedNames = new Set([
    "SHA256SUMS.txt",
    "release-manifest.json",
    "RELEASE_NOTES.md",
  ]);

  const rawFiles = fs
    .readdirSync(assetsDir, { withFileTypes: true })
    .filter((entry) => entry.isFile() && !excludedNames.has(entry.name))
    .map((entry) => entry.name);

  const assets = rawFiles
    .map((name) => {
      const fullPath = path.join(assetsDir, name);
      const { sha256, size } = sha256File(fullPath);
      const meta = classifyAsset(name);
      return {
        name,
        platform: meta.platform,
        arch: meta.arch,
        kind: meta.kind,
        label: meta.label,
        recommended: meta.recommended,
        order: meta.order,
        size,
        sizeHuman: formatBytes(size),
        sha256,
        githubUrl: `https://github.com/${repo}/releases/download/${tag}/${encodeURIComponent(name)}`,
        mirrorUrl: `${mirrorBase}/files/${tag}/${encodeURIComponent(name)}`,
      };
    })
    .sort((a, b) => a.order - b.order || a.name.localeCompare(b.name));

  const shaLines = assets.map((a) => `${a.sha256}  ${a.name}`).join("\n") + (assets.length ? "\n" : "");
  fs.writeFileSync(path.join(outDir, "SHA256SUMS.txt"), shaLines, "utf8");

  const manifest = {
    schemaVersion: 1,
    appName: "云上资料库",
    identifier: "com.dalongzhuazi.yszhp",
    repo,
    tag,
    version,
    versionCode,
    releaseDate: releaseDate || publishedAt.slice(0, 10),
    publishedAt,
    commit,
    androidSigningCertSha256: ANDROID_SIGNING_CERT_SHA256,
    githubReleaseUrl: `https://github.com/${repo}/releases/tag/${tag}`,
    mirrorReleasePageUrl: `${mirrorBase}/`,
    changelog: body,
    history: allChangelogs,
    assets: assets.map(({ order, ...rest }) => rest),
  };

  fs.writeFileSync(
    path.join(outDir, "release-manifest.json"),
    JSON.stringify(manifest, null, 2) + "\n",
    "utf8",
  );

  const notes = buildReleaseNotes({
    tag,
    version,
    versionCode,
    releaseDate,
    publishedAt,
    commit,
    repo,
    mirrorBase,
    changelogBody: body,
    assets,
  });

  fs.writeFileSync(path.join(outDir, "RELEASE_NOTES.md"), notes, "utf8");

  console.log(
    JSON.stringify(
      {
        tag,
        version,
        versionCode,
        assetsCount: assets.length,
        files: ["SHA256SUMS.txt", "release-manifest.json", "RELEASE_NOTES.md"],
      },
      null,
      2,
    ),
  );
}

function runFallback(opts) {
  const rootDir = path.resolve(opts["root-dir"] || process.cwd());
  const outPath = path.resolve(opts.out || path.join(rootDir, "release-page", "fallback-releases.json"));
  const changelogText = fs.readFileSync(path.join(rootDir, "CHANGELOG.md"), "utf8");
  const history = extractAllChangelogs(changelogText);
  fs.mkdirSync(path.dirname(outPath), { recursive: true });
  fs.writeFileSync(
    outPath,
    JSON.stringify({ releases: [], history }, null, 2) + "\n",
    "utf8",
  );
  console.log(`Wrote ${history.length} changelog entries to ${outPath}`);
}

const isEntry = process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href;

if (isEntry) {
  try {
    const { command, opts } = parseArgs(process.argv.slice(2));
    if (command === "check") {
      runCheck(opts);
    } else if (command === "manifest") {
      runManifest(opts);
    } else if (command === "fallback") {
      runFallback(opts);
    } else {
      throw new Error(`Unknown command "${command}". Expected "check", "manifest" or "fallback".`);
    }
  } catch (err) {
    console.error(`[release-meta] ERROR: ${err instanceof Error ? err.message : String(err)}`);
    process.exit(1);
  }
}
