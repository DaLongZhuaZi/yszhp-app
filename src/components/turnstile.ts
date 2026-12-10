const CHALLENGE_URL = "https://sz1.superterra.online:7443/auth-challenge.html";
const CHALLENGE_ORIGIN = new URL(CHALLENGE_URL).origin;

export function mountTurnstile(container: HTMLElement, action: "login" | "register") {
  const key = import.meta.env.VITE_TURNSTILE_SITE_KEY?.trim();
  const status = document.createElement("p");
  status.className = "muted";
  status.setAttribute("role", "status");
  container.appendChild(status);
  if (!key) {
    status.textContent = "登录验证尚未配置。访客仍可浏览和下载。";
    return { take: () => "", reset() {}, dispose() {} };
  }
  let token = "";
  status.textContent = "请完成人机验证。";
  const frame = document.createElement("iframe");
  frame.src = CHALLENGE_URL;
  frame.title = "人机验证";
  frame.style.cssText = "display:block;width:100%;height:65px;border:0;background:transparent";
  const receive = (event: MessageEvent) => {
    if (event.origin !== CHALLENGE_ORIGIN || event.source !== frame.contentWindow || !event.data) return;
    if (event.data.type === "yszhp-turnstile-resize") {
      const height = event.data.height;
      if (Number.isInteger(height) && height >= 0 && height <= 400) {
        frame.style.height = `${Math.max(65, height)}px`;
      }
      return;
    }
    token = event.data.type === "yszhp-turnstile-token" && typeof event.data.token === "string" &&
      event.data.token.length <= 2048 ? event.data.token : "";
    status.textContent = token ? "人机验证通过。" : "验证失效或加载失败，请重试。";
  };
  const start = () => frame.contentWindow?.postMessage({ type: "yszhp-turnstile-start", sitekey: key, action, theme: document.documentElement.dataset.theme }, CHALLENGE_ORIGIN);
  window.addEventListener("message", receive);
  frame.addEventListener("load", start);
  const retry = document.createElement("button");
  retry.className = "option-btn";
  retry.type = "button";
  retry.textContent = "重新加载人机验证";
  retry.onclick = () => { token = ""; frame.src = CHALLENGE_URL; status.textContent = "正在加载验证…"; };
  container.append(frame, retry);
  return {
    take() { const value = token; token = ""; return value; },
    reset() {
      token = "";
      status.textContent = "请完成人机验证。";
      frame.contentWindow?.postMessage({ type: "yszhp-turnstile-reset" }, CHALLENGE_ORIGIN);
    },
    dispose() { window.removeEventListener("message", receive); frame.removeEventListener("load", start); },
  };
}
