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
//   mirror_node      dl/us1, default dl. Applied with
//                    Mirror.setPreferredNode: new downloads try the
//                    chosen node first, the other stays as fallback.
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
import { Auth, Library, Mirror, System } from "../mygo";
import { navigate } from "../router";
import { formatSize } from "../components/file-row";
import { showToast } from "../components/toast";

export const THEME_KEY = "theme";
export const L2_LIMIT_KEY = "l2_cache_limit_mb";
export const MIRROR_NODE_KEY = "mirror_node";

export type ThemeChoice = "system" | "light" | "dark";
export const DEFAULT_THEME: ThemeChoice = "system";

/** L2 preview-cache limit options, megabytes (plan §5 C-M19). */
export const L2_LIMIT_OPTIONS_MB = [500, 1024, 2048, 5120] as const;
export const DEFAULT_L2_LIMIT_MB = 1024;

export type MirrorNode = "dl" | "us1";
export const DEFAULT_MIRROR_NODE: MirrorNode = "dl";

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
    if (node === "dl" || node === "us1") await Mirror.setPreferredNode(node);
  } catch {
    // Keep the dl-first default.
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
    "默认 dl。切换后新下载优先走所选节点，另一节点作为备用；进行中的下载不受影响。不展示节点实时健康状态。",
  );
  let node: MirrorNode = DEFAULT_MIRROR_NODE;
  const nodeGroup = createOptionGroup<MirrorNode>(
    [
      { value: "dl", label: "dl（华为）" },
      { value: "us1", label: "us1（美国 ECS）" },
    ],
    (n) => void onNode(n),
  );
  nodeSec.body.appendChild(nodeGroup.el);
  el.appendChild(nodeSec.section);

  // ---- Account ----
  const accountSec = createSection(
    "用户",
    "登录已不可用：主站已停服，无法登录或续期。以下只显示当前真实状态，不编造 token 或到期时间。",
  );
  const accountLine = document.createElement("p");
  accountLine.className = "settings-note";
  accountLine.textContent = "未登录（主站已停服，登录不可用）";
  accountSec.body.appendChild(accountLine);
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
      const st = await Auth.status();
      if (st.mode === "authenticated" && st.username) {
        const expiry = formatExpiry(st.expiresAtUnix);
        accountLine.textContent =
          `已登录 ${st.username}` +
          (expiry ? `，JWT 到期 ${expiry}` : "，JWT 到期时间未知");
      } else {
        accountLine.textContent = "未登录（主站已停服，登录不可用）";
      }
    } catch {
      accountLine.textContent = "未登录（主站已停服，登录不可用）";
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
      node = raw === "dl" || raw === "us1" ? raw : DEFAULT_MIRROR_NODE;
    } catch {
      node = DEFAULT_MIRROR_NODE;
    }
    if (disposed) return;
    themeGroup.setActive(themeChoice);
    limitGroup.setActive(limitMB);
    nodeGroup.setActive(node);
    await refreshLimitLine();
    await loadAccount();
  }

  void load();

  return () => {
    disposed = true;
  };
}
