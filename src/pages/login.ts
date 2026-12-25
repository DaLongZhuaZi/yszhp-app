import { Harness } from "../platform/bridge";
import { navigate } from "../router";
import { mountTurnstile } from "../components/turnstile";
import { showToast } from "../components/toast";
import { startNotificationPolling, stopNotificationPolling } from "../services/notifications";
import "./login.css";

type Step = "login" | "register" | "verify" | "forgot" | "reset" | "account";
const titles: Record<Step, [string, string]> = {
  login: ["登录资料库", "登录后可上传资料、分享和同步收藏。"],
  register: ["创建账号", "使用能收取验证码的邮箱注册。"],
  verify: ["验证邮箱", "输入注册邮件中的 6 位验证码。"],
  forgot: ["找回密码", "输入注册时使用的邮箱。"],
  reset: ["设置新密码", "输入邮件验证码和新密码。"],
  account: ["你的账号", ""],
};

function button(label: string, style = "link"): HTMLButtonElement {
  const el = document.createElement("button");
  el.type = "button";
  el.className = "auth-" + style;
  el.textContent = label;
  return el;
}

function field(label: string, type: string, autocomplete: string, value = "") {
  const row = document.createElement("label");
  row.className = "auth-field";
  const text = document.createElement("span");
  text.textContent = label;
  const input = document.createElement("input");
  input.type = type;
  input.setAttribute("autocomplete", autocomplete);
  input.required = true;
  input.value = value;
  if (autocomplete === "one-time-code") {
    input.inputMode = "numeric";
    input.pattern = "[0-9]{6}";
    input.maxLength = 6;
    input.className = "auth-code";
  }
  if (autocomplete === "new-password") input.minLength = 8;
  row.append(text, input);
  return { row, input };
}

export function renderLoginPage(container: HTMLElement, onSignedIn?: () => void): () => void {
  let alive = true;
  let step: Step = "login";
  let revision = 0;
  let email = "";
  let username = "";
  let registrationPassword = "";
  let disposeChallenge: (() => void) | undefined;

  const shell = document.createElement("section");
  shell.className = "auth-page";
  shell.innerHTML = '<div class="auth-brand"><img src="/brand/logo.webp" alt="" width="40" height="30">云上资料库</div><div class="auth-panel"></div>';
  container.replaceChildren(shell);
  const panel = shell.querySelector<HTMLElement>(".auth-panel")!;

  const go = (next: Step, focus = true) => {
    if (next !== "verify") registrationPassword = "";
    step = next;
    render(focus);
  };
  const sessionReady = (label: string) => {
    startNotificationPolling();
    showToast(label);
    if (onSignedIn) onSignedIn();
    else navigate("#/uploads");
  };
  const render = (focus: boolean) => {
    disposeChallenge?.();
    disposeChallenge = undefined;
    const id = ++revision;
    const current = () => alive && revision === id;
    panel.replaceChildren();

    const title = document.createElement("h1");
    title.tabIndex = -1;
    title.textContent = titles[step][0];
    const detail = document.createElement("p");
    detail.className = "auth-detail";
    detail.textContent = step === "account" ? username : titles[step][1];
    panel.append(title, detail);
    if (focus) title.focus();

    const message = document.createElement("p");
    message.className = "auth-message";
    message.setAttribute("role", "status");
    const form = document.createElement("form");
    form.className = "auth-form";
    const fields = document.createElement("fieldset");
    const links = document.createElement("div");
    links.className = "auth-links";
    form.append(fields, message, links);
    panel.append(form);

    let busy = false;
    const run = async (work: () => Promise<void>) => {
      if (busy) return;
      busy = true;
      fields.disabled = true;
      for (const control of links.querySelectorAll("button")) control.disabled = true;
      message.textContent = "";
      form.setAttribute("aria-busy", "true");
      try {
        await work();
      } catch (error) {
        if (current()) message.textContent = error instanceof Error ? error.message : "请求失败，请重试。";
      } finally {
        if (current()) {
          busy = false;
          fields.disabled = false;
          for (const control of links.querySelectorAll("button")) control.disabled = false;
          form.removeAttribute("aria-busy");
        }
      }
    };
    const link = (text: string, action: () => void) => {
      const el = button(text);
      el.onclick = action;
      links.append(el);
    };
    const submit = (text: string, action: () => Promise<void>) => {
      const el = button(text, "primary");
      el.type = "submit";
      fields.append(el);
      form.onsubmit = (event) => { event.preventDefault(); void run(action); };
    };
    const challengeFor = (action: "login" | "register") => {
      const box = document.createElement("div");
      box.className = "auth-challenge";
      fields.append(box);
      const challenge = mountTurnstile(box, action);
      disposeChallenge = challenge.dispose;
      return challenge;
    };

    if (step === "account") {
      const uploads = button("前往我的上传", "primary");
      uploads.onclick = () => navigate("#/uploads");
      fields.append(uploads);
      link("退出登录", () => void run(async () => {
        await Harness.logout();
        stopNotificationPolling();
        if (current()) go("login");
      }));
      return;
    }

    const emailField = field("邮箱", "email", "email", email);
    emailField.input.placeholder = "name@example.com";
    emailField.input.addEventListener("input", () => { email = emailField.input.value.trim(); });
    fields.append(emailField.row);

    if (step === "login" || step === "register") {
      const mode = step;
      const password = field("密码", "password", mode === "register" ? "new-password" : "current-password");
      fields.append(password.row);
      if (mode === "register") {
        password.input.title = "至少 8 位，包含字母和数字";
        const hint = document.createElement("small");
        hint.textContent = "至少 8 位，包含字母和数字。";
        password.row.append(hint);
      }
      const challenge = challengeFor(mode);
      submit(mode === "login" ? "登录" : "注册并发送验证码", async () => {
        const token = challenge.take();
        if (!token) throw new Error("请先完成人机验证。");
        email = emailField.input.value.trim();
        try {
          if (mode === "login") {
            await Harness.login(email, password.input.value, token);
            if (current()) sessionReady("登录成功");
          } else {
            await Harness.register(email, password.input.value, token);
            if (!current()) return;
            registrationPassword = password.input.value;
            go("verify");
          }
        } finally {
          if (current()) challenge.reset();
        }
      });
      if (mode === "login") {
        link("创建账号", () => go("register"));
        link("忘记密码", () => go("forgot"));
        link("验证邮箱", () => go("verify"));
      } else {
        link("已有账号？返回登录", () => go("login"));
        if (!onSignedIn) {
          link("使用协议", () => navigate("#/about?doc=terms"));
          link("隐私说明", () => navigate("#/about?doc=privacy"));
        }
      }
      return;
    }

    if (step === "forgot") {
      submit("发送重置验证码", async () => {
        email = emailField.input.value.trim();
        await Harness.forgotPassword(email);
        if (current()) go("reset");
      });
      link("返回登录", () => go("login"));
      return;
    }

    const code = field("验证码", "text", "one-time-code");
    fields.append(code.row);
    if (step === "reset") {
      detail.textContent = "如该账号可以重置，验证码会发送到此邮箱。";
      emailField.input.readOnly = true;
      const password = field("新密码", "password", "new-password");
      fields.append(password.row);
      submit("重置密码", async () => {
        await Harness.resetPassword(email, code.input.value, password.input.value);
        if (!current()) return;
        showToast("密码已重置，请用新密码登录");
        go("login");
      });
      link("重新发码或更换邮箱", () => go("forgot"));
    } else {
      const autoLogin = !!registrationPassword;
      emailField.input.readOnly = autoLogin;
      const challenge = autoLogin ? challengeFor("login") : undefined;
      submit(autoLogin ? "验证并登录" : "验证邮箱", async () => {
        const token = challenge?.take();
        if (challenge && !token) throw new Error("请先完成人机验证。");
        email = emailField.input.value.trim();
        try {
          await Harness.verify(email, code.input.value);
        } catch (error) {
          if (current()) challenge?.reset();
          throw error;
        }
        if (!current()) return;
        const password = registrationPassword;
        registrationPassword = "";
        if (token && password) {
          try {
            await Harness.login(email, password, token);
            if (current()) sessionReady("邮箱已验证，登录成功");
            return;
          } catch {
            if (!current()) return;
            showToast("邮箱已验证，请在登录页重试登录");
          }
        } else showToast("邮箱已验证，请登录");
        go("login");
      });
      link("重发验证码", () => {
        if (!emailField.input.reportValidity()) return;
        void run(async () => {
          await Harness.verifyResend(emailField.input.value.trim());
          if (current()) message.textContent = "验证码已重新发送。";
        });
      });
    }
    link("返回登录", () => go("login"));
  };

  render(false);
  const initial = revision;
  void Harness.getSession().then((session) => {
    if (!alive || revision !== initial || email || session.mode !== "authenticated") return;
    username = session.username;
    go("account", false);
  }).catch(() => undefined);
  return () => {
    alive = false;
    registrationPassword = "";
    disposeChallenge?.();
  };
}
