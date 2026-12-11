import { formatSize } from "../components/file-row";
import "./releases.css";

const repo = "https://github.com/DaLongZhuaZi/yszhp-app";
const mirror = "https://lib.superterra.online:7443";
const githubAPI = "https://api.github.com/repos/DaLongZhuaZi/yszhp-app/releases?per_page=12";
const stableTag = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;

interface Asset {
  name: string;
  size: number;
  browser_download_url: string;
  state: string;
}

interface Release {
  tag_name: string;
  name?: string;
  body?: string;
  published_at: string;
  draft: boolean;
  prerelease: boolean;
  assets: Asset[];
}

function link(label: string, url: string, primary = false): HTMLAnchorElement {
  const anchor = document.createElement("a");
  anchor.className = primary ? "release-link release-link-primary" : "release-link";
  anchor.href = url;
  anchor.textContent = label;
  anchor.target = "_blank";
  anchor.rel = "noopener";
  return anchor;
}

function downloads(release: Release) {
  const version = release.tag_name.slice(1);
  const specs = [
    ["Android", "ARM64", `yszhp-${version}-android-arm64.apk`],
    ["Android", "x86_64", `yszhp-${version}-android-amd64.apk`],
    ["Windows", "x64 安装程序", `yszhp-${version}-windows-amd64-setup.exe`],
    ["Windows", "x64 便携包", `yszhp-${version}-windows-amd64-portable.zip`],
  ] as const;
  const getAsset = (name: string) => release.assets.find((a) => a.name === name && a.state === "uploaded" &&
    a.browser_download_url === `${repo}/releases/download/${release.tag_name}/${name}`);
  return {
    files: specs.flatMap(([platform, label, name]) => {
      const file = getAsset(name);
      return file ? [{ platform, label, file }] : [];
    }),
    checksum: getAsset("SHA256SUMS.txt"),
  };
}

function formatDate(iso: string): string {
  const date = new Date(iso);
  return Number.isFinite(date.getTime()) ? new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" }).format(date) : "";
}

export function renderReleasesPage(container: HTMLElement): () => void {
  const abort = new AbortController();
  const page = document.createElement("main");
  page.className = "releases-page";
  const hero = document.createElement("header");
  hero.className = "release-hero";
  hero.innerHTML = `<img src="/brand/logo.webp" alt="" width="104" height="80">
    <div><p>云上资料库</p><h1>客户端下载</h1></div>`;
  const content = document.createElement("section");
  content.className = "release-content";
  page.append(hero, content);
  container.replaceChildren(page);

  function showStatus(message: string) {
    const text = document.createElement("p");
    text.className = "release-status";
    text.setAttribute("role", "status");
    text.textContent = message;
    content.replaceChildren(text, link("查看 GitHub 发布记录", repo + "/releases"));
  }

  function render(releases: Release[]) {
    const latest = releases[0];
    if (!latest) {
      showStatus("暂无正式版本。正式发布后，安卓和 Windows 的安装包会在这里出现。");
      return;
    }
    content.replaceChildren();
    const header = document.createElement("div");
    header.className = "release-latest-head";
    const title = document.createElement("h2");
    title.textContent = `最新版本 ${latest.tag_name}`;
    const published = document.createElement("p");
    published.textContent = formatDate(latest.published_at);
    header.append(title, published);
    content.append(header);
    const { files, checksum } = downloads(latest);
    const grid = document.createElement("div");
    grid.className = "release-platforms";
    for (const platform of ["Android", "Windows"]) {
      const panel = document.createElement("section");
      panel.className = "surface release-platform";
      const heading = document.createElement("h3");
      heading.textContent = platform;
      panel.append(heading);
      for (const { label, file } of files.filter((item) => item.platform === platform)) {
        const row = document.createElement("div");
        row.className = "release-package";
        const name = document.createElement("p");
        name.textContent = `${label} · ${formatSize(file.size)}`;
        const actions = document.createElement("div");
        actions.className = "release-actions";
        const accelerated = `${mirror}/release-downloads/${latest.tag_name}/${file.name}`;
        actions.append(link("镜像下载", accelerated, true), link("GitHub 下载", file.browser_download_url));
        row.append(name, actions);
        panel.append(row);
      }
      if (!files.some((item) => item.platform === platform)) {
        const missing = document.createElement("p");
        missing.textContent = "该平台暂无安装包。";
        panel.append(missing);
      }
      grid.append(panel);
    }
    content.append(grid);
    if (checksum) content.append(link("SHA-256 校验文件", checksum.browser_download_url));

    const h = document.createElement("h2");
    h.className = "release-history-title";
    h.textContent = "更新记录";
    content.append(h);
    for (const release of releases) {
      const entry = document.createElement("details");
      entry.className = "surface release-history";
      entry.open = release === latest;
      const summary = document.createElement("summary");
      summary.textContent = [release.name || release.tag_name, formatDate(release.published_at)].filter(Boolean).join(" · ");
      const notes = document.createElement("p");
      notes.className = "release-notes";
      const body = release.body?.split("\n构建提交：")[0]?.trim() || "";
      notes.textContent = body.replace(/^#{1,6}\s+/gm, "") || "暂无更新说明。";
      entry.append(summary, notes, link("GitHub 版本详情", `${repo}/releases/tag/${release.tag_name}`));
      content.append(entry);
    }
  }

  async function load() {
    showStatus("正在读取发布记录…");
    const urls = location.origin === mirror ? ["/release-api/releases.json", githubAPI] : [githubAPI];
    for (const url of urls) {
      try {
        const signal = AbortSignal.any([abort.signal, AbortSignal.timeout(8000)]);
        const response = await fetch(url, { signal });
        if (!response.ok) continue;
        const data: unknown = await response.json();
        if (!Array.isArray(data)) continue;
        if (abort.signal.aborted) return;
        render((data as Release[])
          .filter((item) => item && !item.draft && !item.prerelease && stableTag.test(item.tag_name)
            && Array.isArray(item.assets) && Number.isFinite(Date.parse(item.published_at)))
          .sort((a, b) => Date.parse(b.published_at) - Date.parse(a.published_at)));
        return;
      } catch {
        if (abort.signal.aborted) return;
      }
    }
    showStatus("暂时无法读取发布记录。");
    const retry = document.createElement("button");
    retry.type = "button";
    retry.className = "option-btn";
    retry.textContent = "重试";
    retry.onclick = () => void load();
    content.prepend(retry);
  }

  void load();
  return () => abort.abort();
}
