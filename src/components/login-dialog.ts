// Login dialog (M2): the source station is shut down, so login is
// unavailable. There is no login form any more and no credential is
// ever collected: showLoginDialog only shows the "主站已停服，登录
// 不可用" notice, and ensureLoggedIn never blocks navigation —
// browsing and downloading need no login. Auth.login itself refuses
// with the same message (see internal/auth).

let dialogEl: HTMLElement | null = null;
let pending: Promise<void> | null = null;

export function isAuthError(err: unknown): boolean {
  const msg = err instanceof Error ? err.message : String(err ?? "");
  return /401|unauthor|登录|认证|token|circuit|熔断/i.test(msg);
}

/**
 * Startup login gate (M2): always resolves true immediately. No
 * token is required and no dialog is shown; kept as a function so
 * main.ts does not need to change.
 */
export async function ensureLoggedIn(): Promise<boolean> {
  return true;
}

/** Show the "login unavailable" notice; resolves once it closes. */
export function showLoginDialog(reason?: string): Promise<void> {
  if (pending) return pending;
  pending = new Promise<void>((resolve) => {
    const overlay = document.createElement("div");
    overlay.className = "dialog-overlay";
    const dialog = document.createElement("div");
    dialog.className = "dialog";
    dialog.setAttribute("role", "dialog");
    dialog.setAttribute("aria-label", "登录不可用");

    const title = document.createElement("h2");
    title.textContent = "登录不可用";
    dialog.appendChild(title);

    const note = document.createElement("p");
    note.className = "muted";
    note.textContent = reason ?? "主站已停服，登录不可用";
    dialog.appendChild(note);

    const sub = document.createElement("p");
    sub.className = "muted";
    sub.textContent = "浏览目录与下载无需登录。";
    dialog.appendChild(sub);

    const close = document.createElement("button");
    close.type = "button";
    close.className = "btn";
    close.textContent = "知道了";
    close.addEventListener("click", () => dismiss());
    dialog.appendChild(close);

    const dismiss = () => {
      overlay.remove();
      dialogEl = null;
      pending = null;
      resolve();
    };

    overlay.appendChild(dialog);
    document.body.appendChild(overlay);
    dialogEl = overlay;
    close.focus();
  });
  return pending;
}
