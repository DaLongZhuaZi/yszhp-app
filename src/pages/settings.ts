// Settings page (M5, plan §5 settings_page, C-M19 key table).
//
// Three settings, all persisted in the Preferences plugin through the
// System binding (internal/system/preferences.go) and re-applied at
// startup by main.ts (applySavedSettings below), so they survive a
// restart. The JWT token is never here: it lives in the native
// Keystore (M1.x securestore) and this page only ever shows the auth
// snapshot from Auth.status().
//
//   theme            system/light/dark, default system. Applies by
//                    setting (or removing) html[data-theme]; style.css
//                    overrides the prefers-color-scheme palette when
//                    the attribute is present, and the media query
//                    rules when it is absent (= system).
//   l2_cache_limit_mb  [500, 1024, 2048, 5120], default 1024. Applied
//                    with Library.setLimitBytes; shrinking runs one
//                    EnforceLimit pass immediately. Preview-tier files
//                    are produced by M5's companion PDF downloads
//                    (Mirror.DownloadPreview); offline (L3) rows are
//                    never evicted by it.
//   mirror_node      dl/h1/us1, default dl. Applied with
//                    Mirror.setPreferredNode: new downloads try the
//                    chosen node first, the rest follow the
//                    authoritative chain dl → h1 → us1 → sz1 (h1
//                    shares dl's box and stays glued right after dl
//                    when another node is preferred; sz1 is slowest
//                    and last). Only dl/h1/us1 are offered as
//                    preferences; sz1 is never a first choice.
//                    Running downloads are unaffected. No live health
//                    numbers exist behind this choice, so none are
//                    shown. The index fetch (internal/index) has its
//                    own dl-first order and is not reordered here.
//
// Account section: login is unavailable (M2, source station shut
// down), so a guest snapshot is shown as "未登录（主站已停服，登录不
// 可用）" with no invented token or expiry; an authenticated snapshot
// (a pre-shutdown token still in the Keystore) shows its real
// username and expiry instead.
import { Auth, Harness, Library, Mirror, System } from "../platform/bridge";
import { navigate } from "../router";
import { formatSize } from "../components/file-row";
import { showToast } from "../components/toast";
import { stopNotificationPolling } from "../services/notifications";
import {
  checkForUpdate,
  downloadUpdate,
  getStatus,
  onUpdateProgress,
  shareDownloadedApk,
  type UpdateInfo,
} from "../services/updater";

export const THEME_KEY = "theme";
export const L2_LIMIT_KEY = "l2_cache_limit_mb";
export const MIRROR_NODE_KEY = "mirror_node";

export type ThemeChoice = "system" | "light" | "dark";
export const DEFAULT_THEME: ThemeChoice = "system";

/** L2 preview-cache limit options, megabytes (plan §5 C-M19). */
export const L2_LIMIT_OPTIONS_MB = [500, 1024, 2048, 5120] as const;
export const DEFAULT_L2_LIMIT_MB = 1024;

export type MirrorNode = "gateway" | "dl" | "h1" | "us1";
export const DEFAULT_MIRROR_NODE: MirrorNode = "gateway";

const MB = 1024 * 1024;

/** Parse a stored l2_cache_limit_mb value; null when unset/invalid. */
export function parseLimitMB(raw: string): number | null {
  if (!raw) return null;
  const mb = Number(raw);
  if (!Number.isInteger(mb)) return null;
  return (L2_LIMIT_OPTIONS_MB as readonly number[]).includes(mb) ? mb : null;
}

/**
 * Apply a theme choice to the document. Unknown values fall back to
 * "system" (attribute removed, the OS media query rules). Returns the
 * effective choice.
 */
export function applyTheme(theme: string): ThemeChoice {
  const choice: ThemeChoice =
    theme === "light" || theme === "dark" ? theme : "system";
  if (choice === "system") {
    delete document.documentElement.dataset.theme;
  } else {
    document.documentElement.dataset.theme = choice;
  }
  return choice;
}

/**
 * Re-apply the three stored settings to the running services. Called
 * once at startup (main.ts) and again when the settings page mounts:
 * the mount re-apply corrects a startup race where a launch-time
 * apply read a stale value while the user was already changing it.
 * Every step is best-effort — a failure leaves the built-in default
 * (system theme, 1024 MB limit, dl-first nodes) in place.
 */
export async function applySavedSettings(): Promise<void> {
  try {
    applyTheme(await System.getSetting(THEME_KEY));
  } catch {
    applyTheme(DEFAULT_THEME);
  }
  try {
    const mb = parseLimitMB(await System.getSetting(L2_LIMIT_KEY));
    if (mb !== null) await Library.setLimitBytes(mb * MB);
  } catch {
    // Keep the running default; the page shows the stored value.
  }
  try {
    const node = await System.getSetting(MIRROR_NODE_KEY);
    if (node === "gateway" || node === "dl" || node === "h1" || node === "us1") await Mirror.setPreferredNode(node);
  } catch {
    // Keep the gateway-first default.
  }
}

function limitLabel(mb: number): string {
  return mb >= 1024 ? `${mb / 1024} GB` : `${mb} MB`;
}

interface OptionSpec<T extends string | number> {
  value: T;
  label: string;
}

function createOptionGroup<T extends string | number>(
  options: readonly OptionSpec<T>[],
  onSelect: (value: T) => void,
): { el: HTMLElement; setActive: (value: T) => void } {
  const el = document.createElement("div");
  el.className = "option-group";
  const buttons = new Map<T, HTMLButtonElement>();
  for (const opt of options) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "option-btn";
    btn.textContent = opt.label;
    btn.addEventListener("click", () => onSelect(opt.value));
    buttons.set(opt.value, btn);
    el.appendChild(btn);
  }
  return {
    el,
    setActive(value: T) {
      for (const [v, btn] of buttons) {
        btn.classList.toggle("active", v === value);
      }
    },
  };
}

function createSection(title: string, desc: string): {
  section: HTMLElement;
  body: HTMLElement;
} {
  const section = document.createElement("section");
  section.className = "settings-section";
  const h = document.createElement("h2");
  h.textContent = title;
  const p = document.createElement("p");
  p.className = "settings-desc";
  p.textContent = desc;
  const body = document.createElement("div");
  section.append(h, p, body);
  return { section, body };
}

function formatExpiry(unixSeconds: number): string {
  if (!unixSeconds) return "";
  const d = new Date(unixSeconds * 1000);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString(undefined, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });
}

export function renderSettingsPage(page: HTMLElement): () => void {
  let disposed = false;
  page.innerHTML = "";
  const el = document.createElement("div");
  el.className = "settings-page";
  const h = document.createElement("h1");
  h.className = "settings-title";
  h.textContent = "设置";
  el.appendChild(h);

  // ---- Theme ----
  const themeSec = createSection(
    "外观",
    "默认跟随系统。切换后立即生效，重启后保持上次选择。",
  );
  let themeChoice: ThemeChoice = DEFAULT_THEME;
  const themeGroup = createOptionGroup<ThemeChoice>(
    [
      { value: "system", label: "跟随系统" },
      { value: "light", label: "浅色" },
      { value: "dark", label: "深色" },
    ],
    (choice) => void onTheme(choice),
  );
  themeSec.body.appendChild(themeGroup.el);
  el.appendChild(themeSec.section);

  // ---- L2 cache limit ----
  const limitSec = createSection(
    "预览缓存上限",
    `默认 ${limitLabel(DEFAULT_L2_LIMIT_MB)}。切换后立即生效；调小上限会立刻按最久未用清理预览缓存。` +
      "伴生 PDF 预览等临时文件计入预览缓存（M5 起）；离线文件永不因此被清理。",
  );
  let limitMB = DEFAULT_L2_LIMIT_MB;
  const limitGroup = createOptionGroup<number>(
    L2_LIMIT_OPTIONS_MB.map((mb) => ({ value: mb, label: limitLabel(mb) })),
    (mb) => void onLimit(mb),
  );
  const limitLine = document.createElement("p");
  limitLine.className = "settings-note";
  limitLine.textContent = "当前生效上限：读取中…";
  limitSec.body.append(limitGroup.el, limitLine);
  el.appendChild(limitSec.section);

  // ---- Storage management (M5; sub-page, no tab) ----
  const storageSec = createSection(
    "存储管理",
    "查看三层存储占用、清理预览缓存、管理下载队列。",
  );
  const storageBtn = document.createElement("button");
  storageBtn.type = "button";
  storageBtn.className = "option-btn";
  storageBtn.textContent = "打开存储管理";
  storageBtn.addEventListener("click", () => navigate("#/storage"));
  storageSec.body.appendChild(storageBtn);
  el.appendChild(storageSec.section);

  // ---- Mirror node ----
  const nodeSec = createSection(
    "镜像节点",
    "默认 dl。切换后新下载优先走所选节点，其余节点按 dl → h1 → us1 → sz1 顺序备用（h1 与 dl 同机；sz1 最慢、排最后）；进行中的下载不受影响。不展示节点实时健康状态。",
  );
  let node: MirrorNode = DEFAULT_MIRROR_NODE;
  const nodeGroup = createOptionGroup<MirrorNode>(
    [
      { value: "gateway", label: "统一入口（默认）" },
      { value: "dl", label: "dl（华为）" },
      { value: "h1", label: "h1（华为）" },
      { value: "us1", label: "us1（美国 ECS）" },
    ],
    (n) => void onNode(n),
  );
  nodeSec.body.appendChild(nodeGroup.el);
  el.appendChild(nodeSec.section);

  // ---- App update (M6c) ----
  // Check + download + verify only. mygo v0.10.0 has no API that fires
  // the Android package installer, so installation is a user-confirmed
  // sideload: the verified APK lands in the app's external files dir
  // and the page shows the exact path plus the tap-to-install steps.
  // The system installer then checks the APK's release signature
  // against the installed app (same keystore key = update allowed).
  const updateSec = createSection(
    "应用更新",
    "从镜像 feed 检查新版本。下载前校验大小、SHA-256 与 Ed25519 签名，任一不通过都不留文件；安装需你手动点安装包确认。",
  );
  const updateLine = document.createElement("p");
  updateLine.className = "settings-note";
  updateLine.textContent = "当前版本：读取中…";
  const updateChangelog = document.createElement("p");
  updateChangelog.className = "settings-note";
  updateChangelog.textContent = "";
  const updateCheckBtn = document.createElement("button");
  updateCheckBtn.type = "button";
  updateCheckBtn.className = "option-btn";
  updateCheckBtn.textContent = "检查更新";
  const updateDownloadBtn = document.createElement("button");
  updateDownloadBtn.type = "button";
  updateDownloadBtn.className = "option-btn";
  updateDownloadBtn.textContent = "下载更新";
  updateDownloadBtn.disabled = true;
  const updateShareBtn = document.createElement("button");
  updateShareBtn.type = "button";
  updateShareBtn.className = "option-btn";
  updateShareBtn.textContent = "分享安装包";
  updateShareBtn.disabled = true;
  const updateProgress = document.createElement("p");
  updateProgress.className = "settings-note";
  updateProgress.textContent = "";
  updateSec.body.append(
    updateLine,
    updateChangelog,
    updateCheckBtn,
    updateDownloadBtn,
    updateShareBtn,
    updateProgress,
  );
  el.appendChild(updateSec.section);

  let pendingUpdate: UpdateInfo | null = null;
  let downloadedApkPath = "";

  async function refreshUpdateLine(): Promise<void> {
    try {
      const st = await getStatus();
      updateLine.textContent =
        `当前版本：${st.currentVersion}（versionCode ${st.currentVersionCode}）` +
        (st.lastCheckAt ? `，上次检查：${st.lastCheckAt}` : "，尚未检查过更新");
      if (st.downloadedPath) {
        downloadedApkPath = st.downloadedPath;
        updateShareBtn.disabled = false;
        updateProgress.textContent = `已下载并校验通过：${st.downloadedPath}。用文件管理器打开该文件并点击安装；首次安装需在系统设置中允许安装未知应用。`;
      }
    } catch {
      updateLine.textContent = "当前版本：未知（更新服务不可用）";
    }
  }

  async function onCheckUpdate(): Promise<void> {
    updateCheckBtn.disabled = true;
    updateLine.textContent = "正在检查更新…";
    try {
      const info = await checkForUpdate();
      pendingUpdate = info;
      if (info === null) {
        updateLine.textContent = "已是最新版本。";
        updateChangelog.textContent = "";
        updateDownloadBtn.disabled = true;
      } else {
        updateLine.textContent =
          `发现新版本 ${info.version}（versionCode ${info.versionCode}），当前 ${info.currentVersion}` +
          (info.force ? "。该版本为强制更新，旧版将停止工作，请尽快更新。" : "。");
        updateChangelog.textContent = info.changelog
          ? `更新内容：${info.changelog}`
          : "";
        updateDownloadBtn.disabled = false;
      }
    } catch {
      updateLine.textContent = "检查更新失败：网络或 feed 不可用，稍后再试。";
      showToast("检查更新失败");
    } finally {
      updateCheckBtn.disabled = false;
    }
  }

  async function onDownloadUpdate(): Promise<void> {
    if (pendingUpdate === null) return;
    updateDownloadBtn.disabled = true;
    updateCheckBtn.disabled = true;
    updateProgress.textContent = "正在下载…";
    const off = onUpdateProgress((p) => {
      updateProgress.textContent =
        p.totalBytes > 0
          ? `正在下载… ${formatSize(p.downloadedBytes)} / ${formatSize(p.totalBytes)}`
          : `正在下载… ${formatSize(p.downloadedBytes)}`;
    });
    try {
      const path = await downloadUpdate();
      downloadedApkPath = path;
      pendingUpdate = null;
      updateDownloadBtn.disabled = true;
      updateShareBtn.disabled = false;
      updateProgress.textContent =
        `已下载并校验通过：${path}。用文件管理器打开该文件并点击安装；` +
        "安装时系统会核对签名（与已装应用同一签名才能升级，签名不同会被拒绝）。";
      showToast("更新包已下载并校验通过");
    } catch (e) {
      updateProgress.textContent =
        "下载失败：安装包未通过校验或网络中断，未留下任何文件。稍后再试。";
      showToast(`下载更新失败：${e instanceof Error ? e.message : "未知错误"}`);
      updateDownloadBtn.disabled = false;
    } finally {
      off();
      updateCheckBtn.disabled = false;
    }
  }

  async function onShareApk(): Promise<void> {
    if (!downloadedApkPath) return;
    try {
      await shareDownloadedApk(downloadedApkPath);
    } catch {
      showToast("分享失败：请用文件管理器直接打开安装包文件");
    }
  }

  updateCheckBtn.addEventListener("click", () => void onCheckUpdate());
  updateDownloadBtn.addEventListener("click", () => void onDownloadUpdate());
  updateShareBtn.addEventListener("click", () => void onShareApk());

  // ---- Account ----
  const accountSec = createSection(
    "用户",
    "分站账号用于上传资料、分享链接、举报内容与云端收藏同步；浏览与下载免登录即可使用。",
  );
  const accountLine = document.createElement("p");
  accountLine.className = "settings-note";
  accountLine.textContent = "未登录";
  const accountBtns = document.createElement("div");
  accountBtns.style.cssText = "display:flex;gap:8px;flex-wrap:wrap;margin-top:8px;";
  const accountLoginBtn = document.createElement("button");
  accountLoginBtn.type = "button";
  accountLoginBtn.className = "option-btn";
  accountLoginBtn.textContent = "登录 / 注册";
  accountLoginBtn.addEventListener("click", () => navigate("#/login"));
  const accountUploadsBtn = document.createElement("button");
  accountUploadsBtn.type = "button";
  accountUploadsBtn.className = "option-btn";
  accountUploadsBtn.textContent = "我的上传";
  accountUploadsBtn.addEventListener("click", () => navigate("#/uploads"));
  const accountLogoutBtn = document.createElement("button");
  accountLogoutBtn.type = "button";
  accountLogoutBtn.className = "option-btn";
  accountLogoutBtn.textContent = "退出登录";
  accountLogoutBtn.style.display = "none";
  accountLogoutBtn.addEventListener("click", () => {
    void Harness.logout()
      .then(() => {
        stopNotificationPolling();
        showToast("已退出登录");
        return loadAccount();
      })
      .catch(() => showToast("退出失败"));
  });
  accountBtns.append(accountLoginBtn, accountUploadsBtn, accountLogoutBtn);
  accountSec.body.append(accountLine, accountBtns);
  el.appendChild(accountSec.section);

  // ---- Crawler warning (plan §5 settings_page) ----
  const warnSec = createSection(
    "使用提示",
    "严禁爬虫式全站递归下载。本应用仅按需拉取你点开的单个文件，不会整站抓取。",
  );
  el.appendChild(warnSec.section);

  page.appendChild(el);

  async function refreshLimitLine(): Promise<void> {
    try {
      const info = await Library.getStorageInfo();
      limitLine.textContent = `当前生效上限：${formatSize(info.limitBytes)}`;
    } catch {
      limitLine.textContent = "当前生效上限：未知";
    }
  }

  async function onTheme(choice: ThemeChoice): Promise<void> {
    themeChoice = choice;
    applyTheme(choice);
    themeGroup.setActive(choice);
    try {
      await System.setSetting(THEME_KEY, choice);
    } catch {
      showToast("主题保存失败，已恢复上次选择");
      await load();
    }
  }

  async function onLimit(mb: number): Promise<void> {
    limitMB = mb;
    limitGroup.setActive(mb);
    try {
      await System.setSetting(L2_LIMIT_KEY, String(mb));
      const freed = await Library.setLimitBytes(mb * MB);
      showToast(
        freed > 0
          ? `缓存上限已设为 ${limitLabel(mb)}，已清理 ${formatSize(freed)}`
          : `缓存上限已设为 ${limitLabel(mb)}`,
      );
      await refreshLimitLine();
    } catch {
      showToast("缓存上限保存失败，已保持原值");
      await load();
    }
  }

  async function onNode(n: MirrorNode): Promise<void> {
    node = n;
    nodeGroup.setActive(n);
    try {
      await System.setSetting(MIRROR_NODE_KEY, n);
      await Mirror.setPreferredNode(n);
      showToast(`镜像节点已设为 ${n}，新下载优先走该节点`);
    } catch {
      showToast("节点保存失败，已保持原值");
      await load();
    }
  }

  async function loadAccount(): Promise<void> {
    try {
      const st = await Harness.getSession().catch(() => Auth.status());
      if (st.mode === "authenticated" && st.username) {
        const expiry = formatExpiry(st.expiresAtUnix);
        accountLine.textContent =
          `已登录 ${st.username}` +
          (expiry ? `，凭证到期 ${expiry}` : "");
        accountLoginBtn.style.display = "none";
        accountLogoutBtn.style.display = "";
      } else {
        accountLine.textContent = "当前为访客状态（未登录）";
        accountLoginBtn.style.display = "";
        accountLogoutBtn.style.display = "none";
      }
    } catch {
      accountLine.textContent = "当前为访客状态（未登录）";
      accountLoginBtn.style.display = "";
      accountLogoutBtn.style.display = "none";
    }
  }

  async function load(): Promise<void> {
    await applySavedSettings();
    if (disposed) return;
    try {
      themeChoice = applyTheme(await System.getSetting(THEME_KEY));
    } catch {
      themeChoice = applyTheme(DEFAULT_THEME);
    }
    try {
      limitMB = parseLimitMB(await System.getSetting(L2_LIMIT_KEY)) ?? DEFAULT_L2_LIMIT_MB;
    } catch {
      limitMB = DEFAULT_L2_LIMIT_MB;
    }
    try {
      const raw = await System.getSetting(MIRROR_NODE_KEY);
      node = raw === "gateway" || raw === "dl" || raw === "h1" || raw === "us1" ? raw : DEFAULT_MIRROR_NODE;
    } catch {
      node = DEFAULT_MIRROR_NODE;
    }
    if (disposed) return;
    themeGroup.setActive(themeChoice);
    limitGroup.setActive(limitMB);
    nodeGroup.setActive(node);
    await refreshLimitLine();
    await loadAccount();
    await refreshUpdateLine();
  }

  void load();

  return () => {
    disposed = true;
  };
}
