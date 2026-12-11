import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { runInNewContext } from "node:vm";

const origin = "https://example.test";
const code = readFileSync(new URL("../public/sw.js", import.meta.url), "utf8");

function fixture() {
  const events = new Map(), stores = new Map();
  let online = true, version = 1;
  const network = async (req) => {
    if (!online) throw new Error("offline");
    const url = new URL(req.url ?? req);
    if (url.pathname.startsWith("/assets/")) return new Response(url.pathname);
    return new Response(`<script src="/assets/entry-${version}.js"></script>`, {
      headers: { "Content-Type": "text/html" },
    });
  };
  const caches = {
    async open(name) {
      const cache = stores.get(name) ?? new Map();
      stores.set(name, cache);
      const key = (req) => String(req.url ?? req);
      return {
        async match(req) { return cache.get(key(req))?.clone(); },
        async put(req, response) { cache.set(key(req), response.clone()); },
        async addAll(requests) {
          const responses = await Promise.all(requests.map(network));
          requests.forEach((req, i) => cache.set(key(req), responses[i]));
        },
      };
    },
    async keys() { return [...stores.keys()]; },
    async delete(name) { return stores.delete(name); },
  };
  let skipWaitingCalls = 0;
  runInNewContext(code, {
    URL, Request, Response, caches, fetch: network,
    self: {
      registration: { scope: origin + "/" },
      clients: { async claim() {} },
      async skipWaiting() { skipWaitingCalls++; },
      addEventListener(name, handler) { events.set(name, handler); },
    },
  });
  return {
    stores, caches,
    get skipWaitingCalls() { return skipWaitingCalls; },
    setOnline(value) { online = value; },
    release(value) { version = value; },
    lifecycle(name) {
      let promise;
      events.get(name)({ waitUntil(value) { promise = value; } });
      return promise;
    },
    request(path, mode = "navigate", headers = {}) {
      let promise;
      events.get("fetch")({
        request: { url: new URL(path, origin).href, method: "GET", mode, headers: new Headers(headers) },
        respondWith(value) { promise = value; },
      });
      return promise;
    },
  };
}

test("离线壳可启动，联网导航换版后保留完整首屏资源", async () => {
  const sw = fixture();
  await sw.lifecycle("install");
  sw.setOnline(false);
  assert.match(await (await sw.request("/")).text(), /entry-1/);
  assert.equal(await (await sw.request("/assets/entry-1.js", "cors")).text(), "/assets/entry-1.js");
  sw.setOnline(true);
  sw.release(2);
  assert.match(await (await sw.request("/")).text(), /entry-2/);
  sw.setOnline(false);
  assert.match(await (await sw.request("/index.html")).text(), /entry-2/);
  assert.equal(await (await sw.request("/assets/entry-2.js", "cors")).text(), "/assets/entry-2.js");
});

test("只清理本应用旧缓存，API、下载、索引和 Range 不拦截", async () => {
  const sw = fixture();
  await sw.caches.open("unrelated");
  await sw.caches.open("yszhp-web-static-v1");
  await sw.lifecycle("install");
  assert.equal(sw.skipWaitingCalls, 1);
  await sw.lifecycle("activate");
  assert.deepEqual([...sw.stores.keys()].sort(), ["unrelated", "yszhp-web-static-v2"]);
  for (const path of ["/api/v1/files", "/dl/a.pdf?token=x", "/index.json", "https://other.test/assets/a.js"]) {
    assert.equal(sw.request(path), undefined);
  }
  assert.equal(sw.request("/assets/a.js", "cors", { Range: "bytes=0-10" }), undefined);
});
