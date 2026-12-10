import { Harness } from "../platform/bridge";
import { navigate } from "../router";
import { mountTurnstile } from "../components/turnstile";
import { showToast } from "../components/toast";
import { startNotificationPolling, stopNotificationPolling } from "../services/notifications";

type Mode = "login" | "register" | "verify" | "forgot";

export function renderLoginPage(container: HTMLElement): () => void {
  let alive = true;
  let mode: Mode = "login";
  container.innerHTML = "";

  const wrap = document.createElement("div");
  wrap.className = "search-page";

  const h = document.createElement("h2");
  h.textContent = "账号登录与注册";
  wrap.appendChild(h);

  const sub = document.createElement("p");
  sub.className = "muted";
  sub.textContent = "浏览与下载可免登录使用；上传、分享、举报与云端收藏需登录分站账号。";
  wrap.appendChild(sub);

  const sessionBox = document.createElement("div");
  sessionBox.style.cssText =
    "border:1px solid var(--hairline);background:var(--card);border-radius:8px;padding:12px 14px;margin:12px 0;";
  wrap.appendChild(sessionBox);

  const tabBar = document.createElement("div");
  tabBar.className = "option-group";
  tabBar.style.margin = "12px 0";
  const formCard = document.createElement("div");
  formCard.style.cssText =
    "border:1px solid var(--hairline);background:var(--card);border-radius:8px;padding:14px;";
  wrap.append(tabBar, formCard);
  container.appendChild(wrap);

  let savedEmail = "";
  let disposeChallenge: (() => void) | undefined;
  let forgotEmail = "";

  const refreshSession = async (): Promise<void> => {
    try {
      const st = await Harness.getSession();
      if (!alive) return;
      sessionBox.innerHTML = "";
      if (st.mode === "authenticated") {
        const line = document.createElement("p");
        line.textContent = `当前已登录：${st.username}`;
        const actions = document.createElement("div");
        actions.style.cssText = "display:flex;gap:8px;margin-top:8px;";
        const upBtn = document.createElement("button");
        upBtn.type = "button";
        upBtn.className = "btn";
        upBtn.textContent = "前往我的上传";
        upBtn.addEventListener("click", () => navigate("#/uploads"));
        const outBtn = document.createElement("button");
        outBtn.type = "button";
        outBtn.className = "option-btn";
        outBtn.textContent = "退出登录";
        outBtn.addEventListener("click", () => {
          void Harness.logout()
            .then(() => {
              stopNotificationPolling();
              showToast("已退出登录");
              void refreshSession();
            })
            .catch((e: unknown) => showToast(e instanceof Error ? e.message : "退出失败"));
        });
        actions.append(upBtn, outBtn);
        sessionBox.append(line, actions);
      } else {
        const line = document.createElement("p");
        line.className = "muted";
        line.textContent = "当前为访客状态（未登录）";
        sessionBox.appendChild(line);
      }
    } catch {
      sessionBox.textContent = "会话状态不可用";
    }
  };

  const makeInput = (labelText: string, type: string, placeholder: string, value = ""): { wrap: HTMLElement; input: HTMLInputElement } => {
    const row = document.createElement("div");
    row.style.marginBottom = "10px";
    const lbl = document.createElement("label");
    lbl.style.cssText = "display:block;font-size:13px;margin-bottom:4px;";
    lbl.textContent = labelText;
    const inp = document.createElement("input");
    inp.type = type;
    inp.placeholder = placeholder;
    inp.value = value;
    inp.style.cssText = "width:100%;padding:8px 10px;border:1px solid var(--hairline);border-radius:6px;background:var(--bg);color:var(--fg);box-sizing:border-box;";
    row.append(lbl, inp);
    return { wrap: row, input: inp };
  };

  const renderForm = (): void => {
    disposeChallenge?.();
    disposeChallenge = undefined;
    const activeMode = mode;
    tabBar.innerHTML = "";
    for (const [m, label] of [
      ["login", "登录"],
      ["register", "注册账号"],
      ["verify", "邮箱验证"],
      ["forgot", "忘记密码"],
    ] as const) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `option-btn${mode === m ? " active" : ""}`;
      b.textContent = label;
      b.addEventListener("click", () => {
        mode = m;
        renderForm();
      });
      tabBar.appendChild(b);
    }

    formCard.innerHTML = "";
    const msg = document.createElement("p");
    msg.className = "muted";
    msg.style.marginTop = "8px";

    if (mode === "login") {
      const email = makeInput("邮箱", "email", "name@example.com", savedEmail);
      const pass = makeInput("密码", "password", "至少 8 位且包含字母和数字");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "btn";
      btn.textContent = "登录";
      const challengeBox = document.createElement("div");
      const challenge = mountTurnstile(challengeBox, mode);
      disposeChallenge = challenge.dispose;
      btn.addEventListener("click", () => {
        const token = challenge.take();
        if (!token) { msg.textContent = "请先完成人机验证。"; return; }
        savedEmail = email.input.value.trim();
        btn.disabled = true;
        msg.textContent = "正在登录…";
        void Harness.login(savedEmail, pass.input.value, token)
          .then(() => {
            if (!alive) return;
            startNotificationPolling();
            showToast("登录成功");
            navigate("#/uploads");
          })
          .catch((e: unknown) => {
            if (!alive) return;
            msg.textContent = e instanceof Error ? e.message : "登录失败";
          })
          .finally(() => {
            if (alive && mode === activeMode) { btn.disabled = false; challenge.reset(); }
          });
      });
      formCard.append(email.wrap, pass.wrap, challengeBox, btn, msg);
    } else if (mode === "register") {
      const email = makeInput("注册邮箱", "email", "name@example.com", savedEmail);
      const pass = makeInput("设置密码", "password", "至少 8 位且包含字母和数字");
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "btn";
      btn.textContent = "注册并发送验证码";
      const challengeBox = document.createElement("div");
      const challenge = mountTurnstile(challengeBox, mode);
      disposeChallenge = challenge.dispose;
      btn.addEventListener("click", () => {
        const token = challenge.take();
        if (!token) { msg.textContent = "请先完成人机验证。"; return; }
        savedEmail = email.input.value.trim();
        btn.disabled = true;
        msg.textContent = "正在提交注册…";
        void Harness.register(savedEmail, pass.input.value, token)
          .then((res) => {
            if (!alive) return;
            if (res?.email_verification_required) {
              showToast("注册成功，请查收邮箱验证码");
              mode = "verify";
              renderForm();
            } else {
              showToast("注册成功，请登录");
              mode = "login";
              renderForm();
            }
          })
          .catch((e: unknown) => {
            if (!alive) return;
            msg.textContent = e instanceof Error ? e.message : "注册失败";
          })
          .finally(() => {
            if (alive && mode === activeMode) { btn.disabled = false; challenge.reset(); }
          });
      });
      formCard.append(email.wrap, pass.wrap, challengeBox, btn, msg);
    } else if (mode === "forgot") {
      const email = makeInput("账号邮箱", "email", "name@example.com", savedEmail);
      const code = makeInput("6 位验证码", "text", "输入收到的验证码");
      code.input.inputMode = "numeric";
      code.input.autocomplete = "one-time-code";
      code.input.maxLength = 6;
      const pass = makeInput("新密码", "password", "至少 8 位且包含字母和数字");
      pass.input.autocomplete = "new-password";
      const send = document.createElement("button");
      send.className = "option-btn";
      send.type = "button";
      send.textContent = "发送验证码";
      const reset = document.createElement("button");
      reset.className = "btn";
      reset.type = "button";
      reset.textContent = "重置密码";
      reset.disabled = !forgotEmail || forgotEmail !== email.input.value.trim();
      email.input.addEventListener("input", () => {
        reset.disabled = !forgotEmail || forgotEmail !== email.input.value.trim();
      });
      send.addEventListener("click", async () => {
        const target = email.input.value.trim();
        send.disabled = true;
        try {
          await Harness.forgotPassword(target);
          if (!alive || mode !== activeMode) return;
          forgotEmail = target;
          msg.textContent = "如该账号可以重置，验证码将发送至邮箱。";
          reset.disabled = target !== email.input.value.trim();
        } catch (err) {
          if (alive && mode === activeMode) msg.textContent = err instanceof Error ? err.message : "发送失败";
        } finally { send.disabled = false; }
      });
      reset.addEventListener("click", async () => {
        const target = email.input.value.trim();
        if (target !== forgotEmail || !/^\d{6}$/.test(code.input.value.trim())) {
          msg.textContent = "请先发送并填写 6 位验证码。";
          return;
        }
        reset.disabled = true;
        try {
          await Harness.resetPassword(target, code.input.value.trim(), pass.input.value);
          if (!alive || mode !== activeMode) return;
          savedEmail = target;
          forgotEmail = "";
          showToast("密码已重置，请用新密码登录");
          mode = "login";
          renderForm();
        } catch (err) {
          if (alive && mode === activeMode) msg.textContent = err instanceof Error ? err.message : "重置失败";
        } finally { reset.disabled = email.input.value.trim() !== forgotEmail; }
      });
      formCard.append(email.wrap, send, code.wrap, pass.wrap, reset, msg);
    } else {
      const email = makeInput("验证邮箱", "email", "name@example.com", savedEmail);
      const code = makeInput("6 位验证码", "text", "输入收到的验证码");
      const actions = document.createElement("div");
      actions.style.cssText = "display:flex;gap:8px;";
      const verifyBtn = document.createElement("button");
      verifyBtn.type = "button";
      verifyBtn.className = "btn";
      verifyBtn.textContent = "验证邮箱";
      const resendBtn = document.createElement("button");
      resendBtn.type = "button";
      resendBtn.className = "option-btn";
      resendBtn.textContent = "重发验证码";

      verifyBtn.addEventListener("click", () => {
        savedEmail = email.input.value.trim();
        verifyBtn.disabled = true;
        msg.textContent = "正在验证…";
        void Harness.verify(savedEmail, code.input.value.trim())
          .then(() => {
            if (!alive) return;
            showToast("邮箱验证成功，请登录");
            mode = "login";
            renderForm();
          })
          .catch((e: unknown) => {
            if (!alive) return;
            msg.textContent = e instanceof Error ? e.message : "验证失败";
          })
          .finally(() => {
            if (alive) verifyBtn.disabled = false;
          });
      });
      resendBtn.addEventListener("click", () => {
        savedEmail = email.input.value.trim();
        resendBtn.disabled = true;
        void Harness.verifyResend(savedEmail)
          .then(() => {
            if (alive) showToast("验证码已重新发送");
          })
          .catch((e: unknown) => {
            if (alive) msg.textContent = e instanceof Error ? e.message : "重发失败";
          })
          .finally(() => {
            if (alive) resendBtn.disabled = false;
          });
      });
      actions.append(verifyBtn, resendBtn);
      formCard.append(email.wrap, code.wrap, actions, msg);
    }
  };

  renderForm();
  void refreshSession();

  return () => {
    alive = false;
    disposeChallenge?.();
  };
}
