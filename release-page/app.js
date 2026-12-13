/**
 * 云上资料库 · 客户端发布页逻辑（零外部依赖）
 * 数据优先级：
 * 1. 同源本地镜像聚合清单：/releases/data/releases.json
 * 2. 同源 Nginx 缓存代理的 GitHub API：/release-api/releases.json
 * 3. GitHub Public Releases API 直连
 * 4. 静态内嵌历史基线（./fallback-releases.json）
 */

const REPO = "DaLongZhuaZi/yszhp-app";
const GITHUB_API = `https://api.github.com/repos/${REPO}/releases?per_page=15`;
const WEB_APP_URL = "https://sz1.superterra.online:7443/";
const MIRROR_ORIGIN = "https://sz1.superterra.online:7443";
const CERT_SHA256 =
  "96:DF:8E:59:41:25:4C:86:52:C4:FD:1A:5E:0C:7A:32:EE:DD:49:38:96:26:90:FD:DD:AF:2D:DB:65:54:6D:4C";

const state = {
  releases: [],
  history: [],
  selectedTag: "",
  sourceLabel: "正在加载",
  filterMode: "all",
  searchQuery: "",
};

const els = {
  themeToggle: document.getElementById("theme-toggle"),
  latestTagBadge: document.getElementById("latest-tag-badge"),
  latestDateBadge: document.getElementById("latest-date-badge"),
  dataSourceBadge: document.getElementById("data-source-badge"),
  recTitle: document.getElementById("rec-title"),
  recSubtitle: document.getElementById("rec-subtitle"),
  recActions: document.getElementById("rec-actions"),
  recHash: document.getElementById("rec-hash"),
  versionSelect: document.getElementById("version-select"),
  refreshBtn: document.getElementById("refresh-btn"),
  statusBanner: document.getElementById("status-banner"),
  platformGrid: document.getElementById("platform-grid"),
  changelogSearch: document.getElementById("changelog-search"),
  changelogList: document.getElementById("changelog-list"),
  toast: document.getElementById("toast"),
};

function showToast(msg) {
  els.toast.textContent = msg;
  els.toast.classList.add("show");
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => els.toast.classList.remove("show"), 2000);
}

async function copyText(text, okMsg = "已复制到剪贴板") {
  try {
    await navigator.clipboard.writeText(text);
    showToast(okMsg);
  } catch {
    showToast("复制失败，请手动选中复制");
  }
}

function initThemeToggle() {
  const modes = [
    { key: "system", label: "主题：跟随系统" },
    { key: "light", label: "主题：浅色" },
    { key: "dark", label: "主题：深色" },
  ];

  function currentMode() {
    const attr = document.documentElement.getAttribute("data-theme");
    return attr === "light" || attr === "dark" ? attr : "system";
  }

  function applyMode(mode) {
    if (mode === "system") {
      document.documentElement.removeAttribute("data-theme");
      try {
        localStorage.removeItem("yszhp_release_theme");
      } catch {}
    } else {
      document.documentElement.setAttribute("data-theme", mode);
      try {
        localStorage.setItem("yszhp_release_theme", mode);
      } catch {}
    }
    const found = modes.find((m) => m.key === mode) || modes[0];
    els.themeToggle.textContent = found.label;
  }

  applyMode(currentMode());
  els.themeToggle.addEventListener("click", () => {
    const idx = modes.findIndex((m) => m.key === currentMode());
    const next = modes[(idx + 1) % modes.length];
    applyMode(next.key);
  });
}

function formatSize(bytes) {
  if (!Number.isFinite(bytes) || bytes <= 0) return "-";
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB"];
  let val = bytes;
  let i = -1;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val.toFixed(val >= 100 ? 1 : 2)} ${units[i]}`;
}

function formatDate(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (!Number.isFinite(d.getTime())) return iso.slice(0, 10);
  return new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" }).format(d);
}

function classifyAsset(name) {
  if (/-android-arm64\.apk$/i.test(name)) {
    return {
      platform: "android",
      arch: "arm64-v8a",
      kind: "apk",
      label: "Android 安装包 (ARM64 · 手机推荐)",
      recommended: true,
      order: 10,
    };
  }
  if (/-android-amd64\.apk$/i.test(name)) {
    return {
      platform: "android",
      arch: "x86_64",
      kind: "apk",
      label: "Android 安装包 (x86_64 · 模拟器)",
      recommended: false,
      order: 20,
    };
  }
  if (/-windows-amd64-setup\.exe$/i.test(name)) {
    return {
      platform: "windows",
      arch: "x86_64",
      kind: "installer",
      label: "Windows 安装程序 (Setup x64)",
      recommended: true,
      order: 30,
    };
  }
  if (/-windows-amd64-portable\.zip$/i.test(name)) {
    return {
      platform: "windows",
      arch: "x86_64",
      kind: "portable-zip",
      label: "Windows 绿色便携包 (.zip · 含依赖)",
      recommended: true,
      order: 35,
    };
  }
  if (/-windows-amd64\.exe$/i.test(name)) {
    return {
      platform: "windows",
      arch: "x86_64",
      kind: "portable-exe",
      label: "Windows 单文件直跑版 (.exe)",
      recommended: false,
      order: 40,
    };
  }
  if (/-web-dist\.tar\.gz$/i.test(name)) {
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
    platform: "meta",
    arch: "any",
    kind: "meta",
    label: name,
    recommended: false,
    order: 99,
  };
}

function detectClientPlatform() {
  const ua = navigator.userAgent || "";
  if (/Android/i.test(ua)) return "android";
  if (/Windows/i.test(ua)) return "windows";
  return "web";
}

function resolveMirrorBase() {
  if (location.hostname === "sz1.superterra.online" || location.hostname === "lib.superterra.online") {
    return `${location.origin}/releases`;
  }
  return `${MIRROR_ORIGIN}/releases`;
}

function resolveProxyBase() {
  if (location.hostname === "sz1.superterra.online" || location.hostname === "lib.superterra.online") {
    return `${location.origin}/release-downloads`;
  }
  return `${MIRROR_ORIGIN}/release-downloads`;
}

function normalizeFromLocalMirror(payload) {
  const releases = Array.isArray(payload.releases) ? payload.releases : [];
  const history = Array.isArray(payload.history) ? payload.history : [];
  return {
    releases: releases.map((r) => ({
      tag: r.tag,
      version: r.version || String(r.tag || "").replace(/^v/, ""),
      versionCode: r.versionCode || null,
      name: r.name || `云上资料库 ${r.tag}`,
      publishedAt: r.publishedAt || r.releaseDate || "",
      changelog: r.changelog || "",
      commit: r.commit || "",
      githubReleaseUrl: r.githubReleaseUrl || `https://github.com/${REPO}/releases/tag/${r.tag}`,
      assets: (Array.isArray(r.assets) ? r.assets : [])
        .map((a) => ({
          ...classifyAsset(a.name),
          ...a,
          mirrorUrl: a.localCached
            ? `${resolveMirrorBase()}/files/${r.tag}/${encodeURIComponent(a.name)}`
            : `${resolveProxyBase()}/${r.tag}/${encodeURIComponent(a.name)}`,
          githubUrl: a.githubUrl || `https://github.com/${REPO}/releases/download/${r.tag}/${encodeURIComponent(a.name)}`,
        }))
        .sort((a, b) => a.order - b.order),
    })),
    history,
  };
}

function normalizeFromGithubApi(items) {
  const stableTag = /^v\d+\.\d+\.\d+$/;
  const releases = items
    .filter((r) => r && !r.draft && !r.prerelease && stableTag.test(r.tag_name || ""))
    .sort((a, b) => Date.parse(b.published_at || "") - Date.parse(a.published_at || ""))
    .map((r) => {
      const tag = r.tag_name;
      const assets = (Array.isArray(r.assets) ? r.assets : [])
        .filter((a) => a && a.state === "uploaded")
        .map((a) => {
          const meta = classifyAsset(a.name);
          return {
            name: a.name,
            ...meta,
            size: a.size || 0,
            sha256: a.digest ? String(a.digest).replace(/^sha256:/i, "") : "",
            mirrorUrl: `${resolveProxyBase()}/${tag}/${encodeURIComponent(a.name)}`,
            githubUrl: a.browser_download_url,
          };
        })
        .sort((a, b) => a.order - b.order);

      return {
        tag,
        version: tag.slice(1),
        versionCode: null,
        name: r.name || `云上资料库 ${tag}`,
        publishedAt: r.published_at || "",
        changelog: r.body || "",
        commit: "",
        githubReleaseUrl: r.html_url || `https://github.com/${REPO}/releases/tag/${tag}`,
        assets,
      };
    });
  return { releases, history: [] };
}

function renderMarkdownLite(mdText) {
  const container = document.createElement("div");
  container.className = "changelog-notes";
  if (!mdText) {
    const p = document.createElement("p");
    p.textContent = "暂无更新说明。";
    container.append(p);
    return container;
  }

  // 若是 release-meta 生成的结构化 Release Notes，则截取「### 本版更新记录」之后的正文
  const marker = "### 本版更新记录";
  let cleaned = mdText;
  const idx = cleaned.indexOf(marker);
  if (idx !== -1) {
    cleaned = cleaned.slice(idx + marker.length).trim();
  }

  const lines = cleaned.replace(/\r\n/g, "\n").split("\n");
  let ul = null;

  function flushList() {
    if (ul) {
      container.append(ul);
      ul = null;
    }
  }

  function appendFormattedText(target, raw) {
    const parts = raw.split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
    for (const part of parts) {
      if (!part) continue;
      if (part.startsWith("**") && part.endsWith("**")) {
        const strong = document.createElement("strong");
        strong.textContent = part.slice(2, -2);
        target.append(strong);
      } else if (part.startsWith("`") && part.endsWith("`")) {
        const code = document.createElement("code");
        code.textContent = part.slice(1, -1);
        target.append(code);
      } else {
        target.append(document.createTextNode(part));
      }
    }
  }

  for (const rawLine of lines) {
    const line = rawLine.trim();
    if (!line) {
      flushList();
      continue;
    }
    if (line.startsWith("### ")) {
      flushList();
      const h4 = document.createElement("h4");
      h4.textContent = line.slice(4);
      container.append(h4);
    } else if (line.startsWith("- ") || line.startsWith("* ")) {
      if (!ul) {
        ul = document.createElement("ul");
      }
      const li = document.createElement("li");
      appendFormattedText(li, line.slice(2));
      ul.append(li);
    } else {
      flushList();
      const p = document.createElement("p");
      appendFormattedText(p, line);
      container.append(p);
    }
  }
  flushList();
  return container;
}

function getSelectedRelease() {
  return state.releases.find((r) => r.tag === state.selectedTag) || state.releases[0] || null;
}

function renderHeroAndRecommendation() {
  const latest = state.releases[0];
  if (!latest) {
    els.latestTagBadge.textContent = "等待首次正式发布";
    els.latestDateBadge.textContent = "可先使用 Web 在线版";
    els.dataSourceBadge.textContent = state.sourceLabel;
    els.recTitle.textContent = "Web 在线版立即可用";
    els.recSubtitle.textContent = "首个 GitHub Release 尚未发布或仍在同步，当前可直接体验免安装 Web 客户端。";
    els.recActions.innerHTML = "";
    const webBtn = document.createElement("a");
    webBtn.className = "btn btn-primary";
    webBtn.href = WEB_APP_URL;
    webBtn.target = "_blank";
    webBtn.rel = "noopener";
    webBtn.textContent = "打开 Web 在线版";
    els.recActions.append(webBtn);
    els.recHash.textContent = "";
    return;
  }

  els.latestTagBadge.textContent = `最新正式版 ${latest.tag}`;
  els.latestDateBadge.textContent = formatDate(latest.publishedAt) || "已上线";
  els.dataSourceBadge.textContent = state.sourceLabel;

  const detected = detectClientPlatform();
  const installable = latest.assets.filter((a) => a.platform === detected && a.kind !== "meta");
  const primary = installable.find((a) => a.recommended) || installable[0];

  els.recActions.innerHTML = "";
  if (primary) {
    els.recTitle.textContent =
      detected === "android"
        ? `Android 版 ${latest.tag}`
        : `Windows 版 ${latest.tag}`;
    els.recSubtitle.textContent = `${primary.label} · ${formatSize(primary.size)}`;

    const mirrorBtn = document.createElement("a");
    mirrorBtn.className = "btn btn-primary";
    mirrorBtn.href = primary.mirrorUrl;
    mirrorBtn.textContent = "镜像加速下载（推荐）";

    const ghBtn = document.createElement("a");
    ghBtn.className = "btn btn-secondary";
    ghBtn.href = primary.githubUrl;
    ghBtn.target = "_blank";
    ghBtn.rel = "noopener";
    ghBtn.textContent = "GitHub 官方下载";

    els.recActions.append(mirrorBtn, ghBtn);
    els.recHash.textContent = primary.sha256 ? `SHA-256: ${primary.sha256.slice(0, 16)}…` : "";
  } else {
    els.recTitle.textContent = "Web 在线版 · 免安装即开即用";
    els.recSubtitle.textContent = `当前版本 ${latest.tag}，支持离线缓存、OPFS 书库与跨端同步`;
    const webBtn = document.createElement("a");
    webBtn.className = "btn btn-primary";
    webBtn.href = WEB_APP_URL;
    webBtn.target = "_blank";
    webBtn.rel = "noopener";
    webBtn.textContent = "立即打开 Web 客户端";
    const allBtn = document.createElement("a");
    allBtn.className = "btn btn-secondary";
    allBtn.href = "#downloads";
    allBtn.textContent = "查看 Android / Windows 安装包";
    els.recActions.append(webBtn, allBtn);
    els.recHash.textContent = `Android 签名指纹: ${CERT_SHA256.slice(0, 23)}…`;
  }
}

function renderVersionSelect() {
  els.versionSelect.innerHTML = "";
  if (!state.releases.length) {
    const opt = document.createElement("option");
    opt.value = "";
    opt.textContent = "暂无已构建发行版";
    els.versionSelect.append(opt);
    els.versionSelect.disabled = true;
    return;
  }
  els.versionSelect.disabled = false;
  for (const rel of state.releases) {
    const opt = document.createElement("option");
    opt.value = rel.tag;
    opt.textContent = `${rel.tag}${rel.versionCode ? ` (build ${rel.versionCode})` : ""} · ${formatDate(rel.publishedAt)}`;
    if (rel.tag === state.selectedTag) opt.selected = true;
    els.versionSelect.append(opt);
  }
}

function createAssetRow(asset) {
  const item = document.createElement("div");
  item.className = "asset-item";

  const head = document.createElement("div");
  head.className = "asset-head";

  const left = document.createElement("div");
  const name = document.createElement("div");
  name.className = "asset-name";
  const setup = /^yszhp-(\d+\.\d+\.\d+)-windows-amd64-setup\.exe$/i.exec(asset.name);
  const downloadName = setup ? `云上资料库-${setup[1]}-Windows-x64-安装程序.exe` : asset.name;
  name.textContent = setup ? `云上资料库 ${setup[1]} · Windows x64 安装程序` : asset.label;
  const meta = document.createElement("div");
  meta.className = "asset-meta";
  meta.textContent = `${downloadName} · ${formatSize(asset.size)}`;
  left.append(name, meta);

  head.append(left);
  if (asset.recommended) {
    const rec = document.createElement("span");
    rec.className = "badge badge-accent";
    rec.textContent = "推荐";
    head.append(rec);
  }

  const actions = document.createElement("div");
  actions.className = "asset-actions";

  const mirrorLink = document.createElement("a");
  mirrorLink.className = "btn btn-primary btn-sm";
  mirrorLink.href = asset.mirrorUrl;
  if (setup) mirrorLink.download = downloadName;
  mirrorLink.textContent = "镜像加速下载";

  const ghLink = document.createElement("a");
  ghLink.className = "btn btn-secondary btn-sm";
  ghLink.href = asset.githubUrl;
  ghLink.target = "_blank";
  ghLink.rel = "noopener";
  ghLink.textContent = "GitHub 下载";

  actions.append(mirrorLink, ghLink);
  item.append(head, actions);

  if (asset.sha256) {
    const hashRow = document.createElement("div");
    hashRow.className = "asset-hash";
    const code = document.createElement("code");
    code.textContent = `SHA-256: ${asset.sha256}`;
    code.title = asset.sha256;
    const copyBtn = document.createElement("button");
    copyBtn.type = "button";
    copyBtn.className = "mini-btn";
    copyBtn.textContent = "复制校验值";
    copyBtn.addEventListener("click", () => copyText(asset.sha256, "已复制 SHA-256 校验值"));
    hashRow.append(code, copyBtn);
    item.append(hashRow);
  }

  return item;
}

function renderPlatformGrid() {
  const rel = getSelectedRelease();
  els.platformGrid.innerHTML = "";

  if (!rel) {
    els.statusBanner.textContent = "尚未检测到已发布的 GitHub Release 产物；CI 构建完成后刷新即可显示各平台下载按钮。";
    els.statusBanner.classList.remove("hidden");
  } else {
    els.statusBanner.classList.add("hidden");
  }

  const assets = rel ? rel.assets : [];
  const checksumAsset = assets.find((a) => a.name === "SHA256SUMS.txt");

  const cards = [
    {
      key: "android",
      icon: "APK",
      title: "Android 端",
      sub: "Android 8.0+ · ARM64 / x86_64",
      items: assets.filter((a) => a.platform === "android"),
      foot: `采用固定正式证书签名（SHA-256 前缀 ${CERT_SHA256.slice(0, 11)}…），同签名可直接覆盖升级。`,
    },
    {
      key: "windows",
      icon: "WIN",
      title: "Windows 端",
      sub: "Windows 10 / 11 (x64)",
      items: assets.filter((a) => a.platform === "windows"),
      foot: "推荐使用「绿色便携包 (.zip)」，解压后运行 yszhp.exe；需系统已带 WebView2 运行时。",
    },
    {
      key: "web",
      icon: "WEB",
      title: "Web 在线版",
      sub: "全平台浏览器 · PWA 离线可用",
      items: assets.filter((a) => a.platform === "web"),
      foot: "免安装即开即用，支持 OPFS 书库与阅读器状态保持。",
      extraAction: true,
    },
  ];

  for (const card of cards) {
    const article = document.createElement("article");
    article.className = "surface platform-card";

    const head = document.createElement("div");
    head.className = "platform-card-head";
    head.innerHTML = `
      <div class="platform-title">
        <div class="platform-icon">${card.icon}</div>
        <div>
          <h3>${card.title}</h3>
          <p>${card.sub}</p>
        </div>
      </div>
    `;
    article.append(head);

    const list = document.createElement("div");
    list.className = "asset-list";

    if (card.extraAction) {
      const onlineItem = document.createElement("div");
      onlineItem.className = "asset-item";
      onlineItem.innerHTML = `
        <div class="asset-head">
          <div>
            <div class="asset-name">在线 Web 应用（免安装即开即用）</div>
            <div class="asset-meta">${WEB_APP_URL}</div>
          </div>
          <span class="badge badge-ok">推荐</span>
        </div>
      `;
      const actions = document.createElement("div");
      actions.className = "asset-actions";
      const openBtn = document.createElement("a");
      openBtn.className = "btn btn-primary btn-sm";
      openBtn.href = WEB_APP_URL;
      openBtn.target = "_blank";
      openBtn.rel = "noopener";
      openBtn.textContent = "打开 Web 主站";
      const altBtn = document.createElement("a");
      altBtn.className = "btn btn-secondary btn-sm";
      altBtn.href = "https://lib.superterra.online:7443/";
      altBtn.target = "_blank";
      altBtn.rel = "noopener";
      altBtn.textContent = "备用域名入口";
      actions.append(openBtn, altBtn);
      onlineItem.append(actions);
      list.append(onlineItem);
    }

    for (const asset of card.items) {
      list.append(createAssetRow(asset));
    }

    if (!card.items.length && !card.extraAction) {
      const empty = document.createElement("p");
      empty.className = "asset-meta";
      empty.textContent = "该版本暂未包含此平台产物。";
      list.append(empty);
    }

    article.append(list);

    const foot = document.createElement("div");
    foot.className = "platform-foot";
    foot.textContent = card.foot;
    if (checksumAsset && card.key !== "web") {
      const br = document.createElement("div");
      br.style.marginTop = "6px";
      const sumMirror = document.createElement("a");
      sumMirror.href = checksumAsset.mirrorUrl;
      sumMirror.textContent = "下载 SHA256SUMS.txt（镜像）";
      sumMirror.style.marginRight = "12px";
      const sumGh = document.createElement("a");
      sumGh.href = checksumAsset.githubUrl;
      sumGh.target = "_blank";
      sumGh.rel = "noopener";
      sumGh.textContent = "GitHub 原版";
      br.append(sumMirror, sumGh);
      foot.append(br);
    }
    article.append(foot);

    els.platformGrid.append(article);
  }
}

function renderChangelogList() {
  const releaseByTag = new Map(state.releases.map((r) => [r.tag, r]));
  const combined = [];

  for (const rel of state.releases) {
    combined.push({
      tag: rel.tag,
      version: rel.version,
      date: formatDate(rel.publishedAt),
      body: rel.changelog,
      released: true,
      releaseObj: rel,
    });
  }

  for (const h of state.history) {
    const tag = h.tag || `v${h.version}`;
    if (!releaseByTag.has(tag)) {
      combined.push({
        tag,
        version: h.version,
        date: h.date ? formatDate(h.date) : "",
        body: h.body || "",
        released: false,
        releaseObj: null,
      });
    }
  }

  const q = state.searchQuery.trim().toLowerCase();
  const filtered = combined.filter((item) => {
    if (state.filterMode === "released" && !item.released) return false;
    if (!q) return true;
    return (
      item.tag.toLowerCase().includes(q) ||
      item.version.toLowerCase().includes(q) ||
      item.body.toLowerCase().includes(q)
    );
  });

  els.changelogList.innerHTML = "";
  if (!filtered.length) {
    const empty = document.createElement("div");
    empty.className = "surface info-card";
    empty.textContent = "没有匹配筛选条件的版本记录。";
    els.changelogList.append(empty);
    return;
  }

  filtered.forEach((item, index) => {
    const details = document.createElement("details");
    details.className = "surface changelog-item";
    if (index === 0) details.open = true;

    const summary = document.createElement("summary");
    summary.className = "changelog-summary";

    const left = document.createElement("div");
    left.className = "changelog-title-group";
    const strong = document.createElement("strong");
    strong.textContent = `版本 ${item.tag}`;
    const badge = document.createElement("span");
    badge.className = item.released ? "badge badge-ok" : "badge badge-muted";
    badge.textContent = item.released ? "已发布安装包" : "历史里程碑";
    left.append(strong, badge);
    if (index === 0 && item.released) {
      const latestTag = document.createElement("span");
      latestTag.className = "badge badge-accent";
      latestTag.textContent = "最新";
      left.append(latestTag);
    }

    const right = document.createElement("span");
    right.className = "changelog-date";
    right.textContent = item.date || "历史提交";

    summary.append(left, right);
    details.append(summary);

    const body = document.createElement("div");
    body.className = "changelog-body";
    body.append(renderMarkdownLite(item.body));

    if (item.releaseObj) {
      const dlBar = document.createElement("div");
      dlBar.className = "changelog-downloads";
      for (const asset of item.releaseObj.assets.filter((a) => a.kind !== "meta")) {
        const aMirror = document.createElement("a");
        aMirror.className = "btn btn-ghost btn-sm";
        aMirror.href = asset.mirrorUrl;
        aMirror.textContent = `${asset.name}（镜像）`;
        dlBar.append(aMirror);
      }
      const ghDetail = document.createElement("a");
      ghDetail.className = "btn btn-secondary btn-sm";
      ghDetail.href = item.releaseObj.githubReleaseUrl;
      ghDetail.target = "_blank";
      ghDetail.rel = "noopener";
      ghDetail.textContent = "GitHub Release 详情";
      dlBar.append(ghDetail);
      body.append(dlBar);
    }

    details.append(body);
    els.changelogList.append(details);
  });
}

async function fetchJsonWithTimeout(url, ms = 6500) {
  const res = await fetch(url, { signal: AbortSignal.timeout(ms) });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

async function loadAllData() {
  els.refreshBtn.disabled = true;
  els.refreshBtn.textContent = "同步中…";
  try {
    let loaded = null;
    try {
      const localPayload = await fetchJsonWithTimeout("./data/releases.json", 5000);
      const norm = normalizeFromLocalMirror(localPayload);
      if (norm.releases.length || norm.history.length) {
        loaded = { ...norm, sourceLabel: "深圳镜像清单" };
      }
    } catch {}

    if (!loaded || !loaded.releases.length) {
      for (const candidate of [
        { url: "/release-api/releases.json", label: "镜像代理 API" },
        { url: GITHUB_API, label: "GitHub 实时源" },
      ]) {
        try {
          const items = await fetchJsonWithTimeout(candidate.url, 6500);
          if (Array.isArray(items)) {
            const norm = normalizeFromGithubApi(items);
            if (norm.releases.length) {
              loaded = {
                releases: norm.releases,
                history: loaded?.history || [],
                sourceLabel: candidate.label,
              };
              break;
            }
          }
        } catch {}
      }
    }

    if (!loaded || (!loaded.releases.length && !loaded.history.length)) {
      try {
        const fb = await fetchJsonWithTimeout("./fallback-releases.json", 4000);
        const norm = normalizeFromLocalMirror(fb);
        loaded = { ...norm, sourceLabel: "本地静态快照" };
      } catch {}
    }

    if (loaded) {
      state.releases = loaded.releases;
      state.history = loaded.history;
      state.sourceLabel = loaded.sourceLabel;
      if (!state.selectedTag || !state.releases.some((r) => r.tag === state.selectedTag)) {
        state.selectedTag = state.releases[0]?.tag || "";
      }
    }
  } finally {
    els.refreshBtn.disabled = false;
    els.refreshBtn.textContent = "刷新发布清单";
  }

  renderHeroAndRecommendation();
  renderVersionSelect();
  renderPlatformGrid();
  renderChangelogList();
}

function bindEvents() {
  initThemeToggle();

  document.querySelectorAll("[data-copy-target]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = document.getElementById(btn.getAttribute("data-copy-target"));
      if (target) copyText(target.textContent.trim(), "已复制签名指纹");
    });
  });

  els.versionSelect.addEventListener("change", () => {
    state.selectedTag = els.versionSelect.value;
    renderPlatformGrid();
  });

  els.refreshBtn.addEventListener("click", () => void loadAllData());

  els.changelogSearch.addEventListener("input", () => {
    state.searchQuery = els.changelogSearch.value;
    renderChangelogList();
  });

  document.querySelectorAll(".seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".seg-btn").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      state.filterMode = btn.getAttribute("data-filter") || "all";
      renderChangelogList();
    });
  });
}

bindEvents();
void loadAllData();
