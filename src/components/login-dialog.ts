import { Harness } from "../platform/bridge";
import { startNotificationPolling } from "../services/notifications";

let pending: Promise<void> | null = null;

export function isAuthError(err: unknown): boolean {
  const msg = err instanceof Error ? err.message : String(err ?? "");
  return /401|unauthor|登录|认证|token|circuit|熔断/i.test(msg);
}

/**
 * Startup session check: refreshes token in background if already signed in
 * (never blocks guest browsing).
 */
export async function ensureLoggedIn(): Promise<boolean> {
  try {
    const st = await Harness.getSession();
    if (st.mode === "authenticated") {
      startNotificationPolling();
      return true;
    }
  } catch {
    // Ignore on startup.
  }
  return false;
}

/** Show the shared account flow without leaving the current operation. */
export function showLoginDialog(reason?: string): Promise<void> {
  if (pending) return pending;
  pending = new Promise<void>((resolve) => {
    const dialog = document.createElement("dialog");
    dialog.className = "auth-modal";
    dialog.setAttribute("aria-label", "资料库账号");
    const header = document.createElement("header");
    const note = document.createElement("p");
    note.textContent = reason ?? "登录后可继续当前操作。";
    const close = document.createElement("button");
    close.type = "button";
    close.className = "option-btn";
    close.textContent = "关闭";
    close.onclick = () => dialog.close();
    header.append(note, close);
    const content = document.createElement("div");
    content.textContent = "正在加载账号页面…";
    dialog.append(header, content);
    let dispose: (() => void) | undefined;
    dialog.addEventListener("close", () => {
      dispose?.();
      dialog.remove();
      pending = null;
      resolve();
    }, { once: true });
    document.body.append(dialog);
    dialog.showModal();
    void import("../pages/login").then(({ renderLoginPage }) => {
      if (dialog.open) dispose = renderLoginPage(content, () => dialog.close());
    }).catch(() => {
      if (dialog.open) content.textContent = "账号页面加载失败，请关闭后重试。";
    });
  });
  return pending;
}
