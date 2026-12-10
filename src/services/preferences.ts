import { Library, Mirror, System } from "../platform/bridge";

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

export const MB = 1024 * 1024;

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
