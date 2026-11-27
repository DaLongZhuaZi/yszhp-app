// Login dialog: shown on first launch without a token, and whenever
// Auth reports the login must be redone (mode "circuit_open", or an API
// call failing with an auth error). Calls Auth.login; the plaintext
// password is passed straight to the binding and never stored.
import { Auth } from "../mygo";
import { showToast } from "./toast";

let dialogEl: HTMLElement | null = null;
let pending: Promise<void> | null = null;

export function isAuthError(err: unknown): boolean {
  const msg = err instanceof Error ? err.message : String(err ?? "");
  return /401|unauthor|登录|认证|token|circuit|熔断/i.test(msg);
}

/** True when the current session is authenticated. */
export async function ensureLoggedIn(): Promise<boolean> {
  try {
    const st = await Auth.status();
    if (st.mode === "authenticated") return true;
    await showLoginDialog(
      st.mode === "circuit_open" ? "登录已过期，请重新登录" : undefined,
    );
    const after = await Auth.status();
    return after.mode === "authenticated";
  } catch {
    await showLoginDialog("无法确认登录状态，请登录");
    return false;
  }
}

/** Show the login dialog; resolves once it closes (login or dismiss). */
export function showLoginDialog(reason?: string): Promise<void> {
  if (pending) return pending;
  pending = new Promise<void>((resolve) => {
    const overlay = document.createElement("div");
    overlay.className = "dialog-overlay";
    const dialog = document.createElement("div");
    dialog.className = "dialog";
    dialog.setAttribute("role", "dialog");
    dialog.setAttribute("aria-label", "登录");

    const title = document.createElement("h2");
    title.textContent = "登录云上杂货铺";
    dialog.appendChild(title);
    if (reason) {
      const note = document.createElement("p");
      note.className = "muted";
      note.textContent = reason;
      dialog.appendChild(note);
    }

    const form = document.createElement("form");
    form.className = "login-form";
    const user = document.createElement("input");
    user.type = "text";
    user.placeholder = "用户名";
    user.autocomplete = "username";
    user.required = true;
    const pass = document.createElement("input");
    pass.type = "password";
    pass.placeholder = "密码";
    pass.autocomplete = "current-password";
    pass.required = true;
    const error = document.createElement("p");
    error.className = "form-error";
    error.hidden = true;
    const submit = document.createElement("button");
    submit.type = "submit";
    submit.textContent = "登录";
    form.append(user, pass, error, submit);
    dialog.appendChild(form);

    const close = document.createElement("button");
    close.type = "button";
    close.className = "dialog-close";
    close.textContent = "×";
    close.setAttribute("aria-label", "关闭");
    close.addEventListener("click", () => dismiss());
    dialog.appendChild(close);

    const dismiss = () => {
      overlay.remove();
      dialogEl = null;
      pending = null;
      resolve();
    };

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      submit.disabled = true;
      error.hidden = true;
      try {
        const st = await Auth.login(user.value.trim(), pass.value);
        if (st.mode === "authenticated") {
          showToast(`欢迎回来，${st.username || user.value.trim()}`);
          dismiss();
        } else {
          error.textContent = st.error || "登录失败，请检查用户名和密码";
          error.hidden = false;
        }
      } catch (err) {
        error.textContent = err instanceof Error ? err.message : "登录失败，请重试";
        error.hidden = false;
      } finally {
        submit.disabled = false;
      }
    });

    overlay.appendChild(dialog);
    document.body.appendChild(overlay);
    dialogEl = overlay;
    user.focus();
  });
  return pending;
}
