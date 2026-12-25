// 只传递一次性人机验证结果。邮箱、密码和会话数据留在父页面。
const origins = new Set(["https://sz1.superterra.online:7443", "https://lib.superterra.online:7443", "http://mygo.localhost",
  "https://mygo.localhost", "mygo://localhost", "null"]);
let target = null;
let widget = null;
function notify(type, token) {
  if (target) parent.postMessage({ type, token }, target);
}
window.addEventListener("message", (event) => {
  if (event.source !== parent || !origins.has(event.origin) || !event.data) return;
  if (event.data.type === "yszhp-turnstile-reset" && widget !== null) {
    window.turnstile.reset(widget);
    return;
  }
  if (event.data.type !== "yszhp-turnstile-start" || target) return;
  const { sitekey, action, theme } = event.data;
  if (typeof sitekey !== "string" || !/^[A-Za-z0-9_-]{1,128}$/.test(sitekey) ||
      (action !== "register" && action !== "login")) return;
  // 原生自定义 scheme 可能是 opaque origin。父页面仍会校验本页的 HTTPS 来源和窗口。
  target = event.origin === "null" ? "*" : event.origin;
  const palette = theme === "light" || theme === "dark" ? theme : "auto";
  if (palette !== "auto") document.documentElement.style.colorScheme = palette;
  const content = document.getElementById("verification");
  new ResizeObserver(() => {
    parent.postMessage({
      type: "yszhp-turnstile-resize",
      height: Math.ceil(content.getBoundingClientRect().height),
    }, target);
  }).observe(content);
  const script = document.createElement("script");
  script.src = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";
  script.onload = () => {
    try {
      widget = window.turnstile.render("#challenge", {
        sitekey, action, theme: palette, size: "flexible",
        callback: (token) => {
          document.getElementById("challenge-status").textContent = "";
          notify("yszhp-turnstile-token", token);
        },
        "expired-callback": () => notify("yszhp-turnstile-expired"),
        "error-callback": (code) => {
          document.getElementById("challenge-status").textContent = `验证加载失败（${code}）`;
          notify("yszhp-turnstile-error");
          return true;
        },
      });
    } catch {
      fail();
    }
  };
  function fail() {
    document.getElementById("challenge-status").textContent = "无法加载验证组件，请重试。";
    notify("yszhp-turnstile-error");
  }
  const timeout = setTimeout(fail, 12000);
  const render = script.onload;
  script.onload = () => { clearTimeout(timeout); render(); };
  script.onerror = () => { clearTimeout(timeout); fail(); };
  document.head.appendChild(script);
});
