import { Harness } from "../platform/bridge";
import { navigate } from "../router";
import { startNotificationPolling } from "../services/notifications";
import { mountTurnstile } from "./turnstile";
import { showToast } from "./toast";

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

/** Show quick S2 login dialog; resolves once closed or signed in. */
export function showLoginDialog(reason?: string): Promise<void> {
  if (pending) return pending;
  pending = new Promise<void>((resolve) => {
    const overlay = document.createElement("div");
    overlay.className = "dialog-overlay";
    const dialog = document.createElement("div");
    dialog.className = "dialog";
    dialog.setAttribute("role", "dialog");
    dialog.setAttribute("aria-label", "账号登录");

    const title = document.createElement("h2");
    title.textContent = "账号登录";
    dialog.appendChild(title);

    const note = document.createElement("p");
    note.className = "muted";
    note.textContent = reason ?? "当前操作需要先登录云上资料库账号（浏览与下载无需登录）。";
    dialog.appendChild(note);

    const emailInput = document.createElement("input");
    emailInput.type = "email";
    emailInput.placeholder = "邮箱";
    emailInput.style.cssText = "width:100%;padding:8px;margin:8px 0;box-sizing:border-box;";
    const passInput = document.createElement("input");
    passInput.type = "password";
    passInput.placeholder = "密码";
    passInput.style.cssText = "width:100%;padding:8px;margin:0 0 8px 0;box-sizing:border-box;";

    const errLine = document.createElement("p");
    errLine.className = "muted";
    errLine.style.color = "var(--danger, #d93025)";

    const row = document.createElement("div");
    row.style.cssText = "display:flex;gap:8px;flex-wrap:wrap;margin-top:8px;";

    const loginBtn = document.createElement("button");
    loginBtn.type = "button";
    loginBtn.className = "btn";
    loginBtn.textContent = "登录";

    const fullBtn = document.createElement("button");
    fullBtn.type = "button";
    fullBtn.className = "option-btn";
    fullBtn.textContent = "注册 / 验证 / 忘记密码";

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "option-btn";
    closeBtn.textContent = "稍后再说";

    const challengeBox = document.createElement("div");
    const challenge = mountTurnstile(challengeBox, "login");
    const dismiss = () => {
      challenge.dispose();
      overlay.remove();
      pending = null;
      resolve();
    };

    loginBtn.addEventListener("click", () => {
      const token = challenge.take();
      if (!token) { errLine.textContent = "请先完成人机验证。"; return; }
      loginBtn.disabled = true;
      errLine.textContent = "";
      void Harness.login(emailInput.value.trim(), passInput.value, token)
        .then(() => {
          startNotificationPolling();
          showToast("登录成功");
          dismiss();
        })
        .catch((e: unknown) => {
          errLine.textContent = e instanceof Error ? e.message : "登录失败";
        })
        .finally(() => {
          loginBtn.disabled = false;
          if (overlay.isConnected) challenge.reset();
        });
    });

    fullBtn.addEventListener("click", () => {
      dismiss();
      navigate("#/login");
    });

    closeBtn.addEventListener("click", dismiss);

    row.append(loginBtn, fullBtn, closeBtn);
    dialog.append(emailInput, passInput, challengeBox, errLine, row);
    overlay.appendChild(dialog);
    document.body.appendChild(overlay);
    emailInput.focus();
  });
  return pending;
}
