const CACHE_PREFIX = "yszhp-web-static-";
const CACHE_NAME = CACHE_PREFIX + "v8";
const scope = new URL(self.registration.scope);
const shell = new URL("index.html", scope);

function staticAsset(url) {
  return url.origin === scope.origin && !url.search &&
    ["assets/", "brand/", "cmaps/", "standard_fonts/", "wasm/", "iccs/"]
      .some((path) => url.pathname.startsWith(scope.pathname + path));
}

async function saveShell(cache, response) {
  if (!response.ok || response.redirected ||
      !response.headers.get("Content-Type")?.includes("text/html")) {
    throw new Error("应用壳不可用");
  }
  // Vite 将首屏脚本、样式和预加载链接写入 HTML，离线壳须能加载这些文件。
  const html = await response.clone().text();
  const assets = [...new Set([...html.matchAll(/(?:src|href)="([^"]+)"/g)]
    .map(([, path]) => new URL(path, shell)).filter(staticAsset).map((url) => url.href))];
  if (!assets.length) throw new Error("应用壳缺少构建资源");
  const missing = await Promise.all(assets.map(async (url) => (await cache.match(url)) ? null : url));
  await cache.addAll(missing.filter(Boolean).map((url) => new Request(url, { cache: "reload" })));
  await cache.put(shell, response);
}

self.addEventListener("install", (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE_NAME);
    await saveShell(cache, await fetch(shell, { cache: "reload" }));
    const keys = await caches.keys();
    // 迁移旧版本时立刻接管，避免旧页签和缓存被老版本锁死。
    if (keys.some((key) => /^yszhp-web-static-v[1-7]$/.test(key))) {
      await self.skipWaiting();
    }
  })());
});

self.addEventListener("activate", (event) => {
  // 等旧标签页自然退出再激活，避免删除旧页面还没加载的路由资源。
  event.waitUntil((async () => {
    const keys = await caches.keys();
    await Promise.all(keys.filter((key) =>
      key.startsWith(CACHE_PREFIX) && key !== CACHE_NAME).map((key) => caches.delete(key)));
    await self.clients.claim();
  })());
});

async function navigate(request, cache) {
  let response;
  try {
    response = await fetch(request, { cache: "no-cache" });
    if (response.ok) {
      // 更新失败时继续保留可离线启动的上一份壳。
      await saveShell(cache, response.clone()).catch(() => undefined);
    }
    if (response.status < 500) return response;
  } catch {
    // 离线时读取最近一份完整壳。
  }
  return (await cache.match(shell)) ?? response ?? Response.error();
}

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET" || request.headers.has("Range")) return;
  const url = new URL(request.url);
  const isShellNavigation = request.mode === "navigate" && url.origin === scope.origin &&
    !url.search && (url.pathname === scope.pathname || url.pathname === shell.pathname);
  if (!isShellNavigation && !staticAsset(url)) return;

  event.respondWith((async () => {
    const cache = await caches.open(CACHE_NAME);
    if (isShellNavigation) return navigate(request, cache);
    const cached = await cache.match(request);
    if (cached) return cached;
    const response = await fetch(request);
    if (response.ok && response.status === 200 && !response.redirected) {
      await cache.put(request, response.clone()).catch(() => undefined);
    }
    return response;
  })());
});
