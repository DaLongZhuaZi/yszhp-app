const CHECK_MS = 45_000;
const COUNTDOWN = 5;
const buildPattern = /^[0-9a-f]{24}$/;
const buildMeta = "yszhp-web-build";
const attemptKey = "yszhp:web-update-attempt";
export const webScrollKey = "yszhp:web-update-scroll";

function readMarker(): string | null {
  return document.querySelector<HTMLMetaElement>(`meta[name="${buildMeta}"]`)?.content ?? null;
}

function busy(): boolean {
  return document.hidden || document.querySelector("dialog[open]") !== null ||
    /^#\/(?:uploads|login)(?:$|\?)/.test(location.hash);
}

async function ready(build: string): Promise<boolean> {
  const response = await fetch("/index.html", { cache: "no-store", signal: AbortSignal.timeout(8000) });
  if (!response.ok) return false;
  const shell = new DOMParser().parseFromString(await response.text(), "text/html");
  if (shell.querySelector<HTMLMetaElement>(`meta[name="${buildMeta}"]`)?.content !== build) return false;
  const files = [...shell.querySelectorAll("script[src], link[rel='stylesheet'][href], link[rel='modulepreload'][href]")]
    .map((node) => new URL(node.getAttribute("src") ?? node.getAttribute("href") ?? "", location.origin))
    .filter((url) => url.origin === location.origin && url.pathname.startsWith("/assets/"));
  if (!files.length) return false;
  const assets = await Promise.all(files.map((url) => fetch(url, { method: "HEAD", cache: "no-store", signal: AbortSignal.timeout(8000) })));
  return assets.every((asset) => asset.ok && !asset.headers.get("Content-Type")?.includes("text/html"));
}

function performUpdate(build: string): Promise<void> {
  const dialog = document.createElement("dialog");
  dialog.className = "web-update-page";
  dialog.setAttribute("aria-labelledby", "web-update-title");
  const title = document.createElement("h1");
  title.id = "web-update-title";
  title.textContent = "正在更新云上资料库";
  const text = document.createElement("p");
  text.setAttribute("role", "status");
  const later = document.createElement("button");
  later.className = "option-btn";
  later.type = "button";
  later.textContent = "稍后更新";
  dialog.append(title, text, later);
  document.body.append(dialog);
  dialog.showModal();

  return new Promise((resolve) => {
    let seconds = COUNTDOWN;
    const paint = () => { text.textContent = `${seconds} 秒后回到当前页面。`; };
    paint();
    const done = () => { window.clearInterval(timer); dialog.remove(); resolve(); };
    const timer = window.setInterval(() => {
      if (document.hidden) return;
      if (--seconds > 0) { paint(); return; }
      window.clearInterval(timer);
      void ready(build).then((available) => {
        if (!dialog.open || !dialog.isConnected) return;
        if (!available) { done(); return; }
        try {
          sessionStorage.setItem(attemptKey, JSON.stringify({ build, at: Date.now() }));
          sessionStorage.setItem(webScrollKey, JSON.stringify({ hash: location.hash, y: scrollY }));
        } catch { /* Reload still keeps the URL. */ }
        location.reload();
      }).catch(done);
    }, 1000);
    const defer = () => {
      try { sessionStorage.setItem(attemptKey, JSON.stringify({ build, at: Date.now() })); } catch { /* optional */ }
      done();
    };
    later.onclick = defer;
    dialog.addEventListener("cancel", (event) => { event.preventDefault(); defer(); });
  });
}

export function watchWebUpdates(): void {
  const current = readMarker();
  if (!current || !buildPattern.test(current)) return;
  let checking = false;
  let last = 0;
  const check = async () => {
    if (checking || busy() || Date.now() - last < 3000) return;
    checking = true;
    last = Date.now();
    try {
      const response = await fetch("/web-version.json", { cache: "no-store", signal: AbortSignal.timeout(8000) });
      if (!response.ok) return;
      const { build } = await response.json() as { build?: string };
      if (typeof build !== "string" || build === current || !buildPattern.test(build)) return;
      try {
        const attempt = JSON.parse(sessionStorage.getItem(attemptKey) || "null");
        if (attempt?.build === build && Date.now() - Number(attempt.at) < 5 * 60_000) return;
      } catch { /* Session storage may be disabled. */ }
      if (!(await ready(build)) || busy()) return;
      await performUpdate(build);
    } catch { /* Offline, partial deployment or captive portal: keep the current app. */ }
    finally { checking = false; }
  };
  window.setTimeout(() => void check(), 4000);
  window.setInterval(() => void check(), CHECK_MS);
  document.addEventListener("visibilitychange", () => void check());
  window.addEventListener("online", () => void check());
}
