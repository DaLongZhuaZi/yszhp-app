const CACHE_NAME = "yszhp-web-static-v2";

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE_NAME).then((cache) => cache.addAll(["./", "./index.html"]).catch(() => undefined)),
  );
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) =>
        Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k))),
      ),
  );
  self.clients.claim();
});

self.addEventListener("fetch", (event) => {
  const req = event.request;
  if (req.method !== "GET") return;
  const url = new URL(req.url);
  // Never intercept API calls, /dl/ downloads, or cross-origin requests.
  if (url.origin !== self.location.origin) return;
  if (url.pathname.startsWith("/api/") || url.pathname.startsWith("/dl/") || url.pathname === "/index.json") {
    return;
  }
  if (url.pathname === "/auth-challenge.html" || url.pathname === "/auth-challenge.js") return;
  if (req.mode === "navigate") {
    event.respondWith(fetch(req).catch(async () => {
      return (await caches.match("./index.html")) ?? Response.error();
    }));
    return;
  }
  event.respondWith(
    caches.match(req).then((cached) => {
      if (cached) return cached;
      return fetch(req).then((resp) => {
        if (resp.ok) {
          const copy = resp.clone();
          void caches.open(CACHE_NAME).then((cache) => cache.put(req, copy));
        }
        return resp;
      });
    }),
  );
});
