import test from "node:test";
import assert from "node:assert/strict";
import { WebAPIClient, type FetchLike } from "./apiclient";
import { WebDB } from "./db";
import { WebServices } from "./services";
import { ERR_NEEDS_LOGIN, ERR_NO_COMPANION_PDF, MAX_REFRESH_AGE_MS, WebHarness, type FileLike } from "./harness";

function jsonResp(status: number, body: unknown, headers: Record<string, string> = {}): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });
}

function makeFakeFile(name: string, data: Uint8Array): FileLike {
  return {
    name,
    size: data.byteLength,
    slice(start = 0, end = data.byteLength) {
      const copy = new Uint8Array(data.slice(start, end));
      return {
        arrayBuffer: async () => copy.buffer,
      };
    },
    arrayBuffer: async () => new Uint8Array(data).buffer,
  };
}

test("WebHarness index fetch terminates on gateway 404 and falls back on 5xx", async () => {
  const sampleDoc = {
    format: "yszhp-mirror-index",
    version: 3,
    generated_at: "2026-12-10T01:30:00Z",
    count: 2,
    total_bytes: 1024,
    entries: [
      {
        path: "高数/讲义.docx",
        name: "讲义.docx",
        parent: "高数",
        subject: "高数",
        ext: "docx",
        size: 1024,
        mtime: 1796800000,
        is_dir: false,
        file_id: 21,
        source: "community",
        companion: { has: true, sha256: "a".repeat(64), public_path: "/dl/community/_preview/21/1.pdf" },
      },
      {
        path: "高数/无预览.pptx",
        name: "无预览.pptx",
        parent: "高数",
        subject: "高数",
        ext: "pptx",
        size: 512,
        mtime: 1796800001,
        is_dir: false,
        file_id: 22,
        source: "community",
        companion: { has: false },
      },
    ],
  };

  let directHits = 0;
  const fetch404: FetchLike = async (url) => {
    if (url.includes("gw.test")) return jsonResp(404, { error: "not_found" });
    directHits++;
    return jsonResp(200, sampleDoc);
  };
  const h404 = new WebHarness({
    fetchImpl: fetch404,
    gatewayIndexUrl: "https://gw.test/index.json",
    indexUrls: ["https://gw.test/index.json", "https://dl.test/index.json"],
  });
  await assert.rejects(() => h404.getFileList(true), /HTTP 404/);
  assert.equal(directHits, 0);

  let gwHits = 0;
  const fetch502: FetchLike = async (url) => {
    if (url.includes("gw.test")) {
      gwHits++;
      return jsonResp(502, { error: "bad_gateway" });
    }
    directHits++;
    return jsonResp(200, sampleDoc);
  };
  const db = new WebDB();
  assert.equal(await db.hasNodes(), false);
  const h502 = new WebHarness({
    db,
    fetchImpl: fetch502,
    gatewayIndexUrl: "https://gw.test/index.json",
    indexUrls: ["https://gw.test/index.json", "https://dl.test/index.json"],
  });
  const list = await h502.getFileList(true);
  assert.equal(gwHits, 1);
  assert.equal(directHits, 1);
  assert.equal(list.length, 2);
  const node21 = list.find((node) => node.fileId === 21);
  const node22 = list.find((node) => node.fileId === 22);
  assert.equal(Boolean(node21), true);
  assert.equal(Boolean(node22), true);
  assert.equal(node21!.companionHas, true);
  assert.equal(node22!.companionHas, false);
  assert.equal(await db.hasNodes(), true);
  const children = await db.listChildren(node21!.parentPath);
  assert.equal(children.items.some((node) => node.fileId === 21), true);
  assert.equal((await db.listChildren("/不存在")).total, 0);
});

test("WebHarness S2 auth 90-day ceiling, preview gating, and chunked upload retry", async () => {
  let clockMs = Date.UTC(2026, 11, 10, 2, 0, 0);
  let chunk0Attempt = 0;
  let refreshCount = 0;
  let previewTokenHits = 0;
  let pollCount = 0;
  const receivedChunks = new Map<number, number>();

  const fetchMock: FetchLike = async (url, init) => {
    const method = (init?.method ?? "GET").toUpperCase();
    if (method === "POST" && url.endsWith("/auth/login")) {
      return jsonResp(200, { token: "tok-1", expires_in: 7200, refresh_token: "ref-1" });
    }
    if (method === "POST" && url.endsWith("/auth/refresh")) {
      refreshCount++;
      return jsonResp(200, { token: `tok-${refreshCount + 1}`, expires_in: 7200, refresh_token: "ref-2" });
    }
    if (method === "POST" && url.endsWith("/tokens/preview")) {
      previewTokenHits++;
      return jsonResp(201, { url: "https://api.superterra.online:7443/dl/community/_preview/21/1.pdf?token=pt", token: "pt", expires_at: 1800000000 });
    }
    if (method === "POST" && url.endsWith("/uploads")) {
      return jsonResp(201, { upload_id: "up-web-1", chunk_size: 1024 });
    }
    if (method === "PUT" && url.includes("/uploads/up-web-1/chunks/")) {
      const idx = Number(url.split("/").pop());
      if (idx === 0) {
        chunk0Attempt++;
        if (chunk0Attempt === 1) return jsonResp(401, { error: "unauthorized", message: "expired" });
        if (chunk0Attempt === 2) return jsonResp(429, { error: "rate_limited", message: "wait" }, { "Retry-After": "1" });
      }
      const len = (init?.body as ArrayBuffer)?.byteLength ?? 0;
      receivedChunks.set(idx, len);
      return jsonResp(200, { received: receivedChunks.size });
    }
    if (method === "POST" && url.endsWith("/uploads/up-web-1/complete")) {
      const parsed = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
      assert.equal("companion_upload_id" in parsed, false);
      return jsonResp(201, { file_id: 99, status: "pending" });
    }
    if (method === "GET" && url.includes("/uploads/mine")) {
      pollCount++;
      const status = pollCount >= 2 ? "rejected" : "pending";
      return jsonResp(200, {
        items: [{ file_id: 99, title: "slides.pptx", status, reject_reason: status === "rejected" ? "无实质内容" : "", created_at: 1700000000 }],
        total: 1,
        page: 1,
        page_size: 50,
      });
    }
    if (method === "POST" && url.endsWith("/files/21/share")) {
      return jsonResp(201, { url: "https://api.superterra.online:7443/dl/a?token=s", token: "s", expires_at: 1800000000 });
    }
    if (method === "POST" && url.endsWith("/files/21/report")) {
      return jsonResp(201, { report_id: 3 });
    }
    return jsonResp(404, { error: "not_found" });
  };

  const db = new WebDB();
  await db.replaceNodes([
    {
      path: "/高数/有预览.pptx", parentPath: "/高数", name: "有预览.pptx", size: 100, isDir: false,
      subject: "高数", ext: "pptx", fingerprint: "", hashInfo: "", pinyinFull: "", pinyinAbbr: "",
      cachedAt: "", fileId: 21, source: "community", companionHas: true, companionPublicPath: "/dl/community/_preview/21/1.pdf",
    },
    {
      path: "/高数/无预览.docx", parentPath: "/高数", name: "无预览.docx", size: 100, isDir: false,
      subject: "高数", ext: "docx", fingerprint: "", hashInfo: "", pinyinFull: "", pinyinAbbr: "",
      cachedAt: "", fileId: 22, source: "community", companionHas: false,
    },
  ]);

  const api = new WebAPIClient({ baseUrl: "https://api.test/api/v1", appKey: "k", fetchImpl: fetchMock });
  const h = new WebHarness({
    api,
    db,
    fetchImpl: fetchMock,
    now: () => clockMs,
    sleep: async () => undefined,
  });

  await h.login("u@test.com", "Pass1234", "fixture-turnstile");
  // Preview gating: file 22 without companion must throw without sending request.
  await assert.rejects(() => h.previewFile(22), new RegExp(ERR_NO_COMPANION_PDF));
  assert.equal(previewTokenHits, 0);

  const prev = await h.previewFile(21);
  assert.equal(prev.token, "pt");
  assert.equal(previewTokenHits, 1);

  const sh = await h.shareFile(21, 60);
  assert.equal(sh.token, "s");
  const rp = await h.reportFile(21, "广告");
  assert.equal(rp.report_id, 3);

  const fakePayload = new Uint8Array(2500).fill(65);
  const upRes = await h.uploadFile(makeFakeFile("slides.pptx", fakePayload), { pollIntervalMs: 1, pollTimeoutSeconds: 5 });
  assert.equal(upRes.fileId, 99);
  assert.equal(upRes.status, "rejected");
  assert.equal(upRes.rejectReason, "无实质内容");
  assert.equal(refreshCount, 1);
  assert.equal(receivedChunks.size, 3);

  // Exceed 90-day ceiling forces re-login.
  clockMs += MAX_REFRESH_AGE_MS + 1000;
  await assert.rejects(() => h.getMyUploads(1, 20), new RegExp(ERR_NEEDS_LOGIN));
});

test("索引遇到鉴权错误或限流时不访问备用节点", async () => {
  for (const status of [401, 403, 429]) {
    let requests = 0;
    const harness = new WebHarness({
      indexUrls: ["https://gw.test/index.json", "https://dl.test/index.json"],
      gatewayIndexUrl: "https://gw.test/index.json",
      fetchImpl: async () => {
        requests++;
        return jsonResp(status, {}, { "Retry-After": "30" });
      },
    });
    await assert.rejects(() => harness.getFileList(true),
      status === 429 ? /30 秒后.*429/ : new RegExp("HTTP " + status));
    assert.equal(requests, 1);
  }
});

test("下载网关优先，故障切换后遇到 403 停止", async () => {
  const originalFetch = globalThis.fetch;
  const urls: string[] = [];
  globalThis.fetch = async (input) => {
    urls.push(String(input));
    return jsonResp(urls.length === 1 ? 502 : 403, {});
  };
  try {
    const services = new WebServices(new WebHarness());
    const mirror = services.mirrorBinding();
    await mirror.setPreferredNode("us1");
    const id = await mirror.download("课程/样本.pdf");
    for (let i = 0; i < 20; i++) {
      if ((await mirror.getTask(id)).status === "failed") break;
      await new Promise((resolve) => setTimeout(resolve, 5));
    }
    const task = await mirror.getTask(id);
    assert.equal(task.status, "failed");
    assert.equal(task.errorMessage.includes("HTTP 403"), true);
    assert.equal(urls.length, 2);
    assert.equal(new URL(urls[0]!).hostname, "api.superterra.online");
    assert.equal(new URL(urls[1]!).hostname, "us1.superterra.online");
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test("目录每页最多 40 条且不混入同级目录的数据", async () => {
  const db = new WebDB();
  const harness = new WebHarness({ db });
  const sample = {
    path: "/课程/样本", parentPath: "/课程", name: "样本", isDir: false,
  } as Awaited<ReturnType<typeof harness.getFileList>>[number];
  await db.replaceNodes([
    ...Array.from({ length: 85 }, (_, i) => ({
      ...sample, path: "/课程/" + i, name: String(i).padStart(3, "0"),
    })).reverse(),
    { ...sample, path: "/课程/目录", name: "目录", isDir: true },
    { ...sample, path: "/其他/文件", parentPath: "/其他" },
  ]);
  const service = new WebServices(harness).catalogBinding();
  const first = await service.listDirectory("/课程", 1, 40);
  const second = await service.listDirectory("/课程", 2, 40);
  const third = await service.listDirectory("/课程", 3, 40);
  assert.equal(first.total, 86);
  assert.equal(first.items.length, 40);
  assert.equal(first.items[0]?.isDir, true);
  assert.equal(second.items[0]?.name, "039");
  assert.equal(third.items.length, 6);
  assert.equal((await service.listDirectory("/课程", 4, 40)).items.length, 0);
});

test("目录条件刷新命中 304 时不重写条目，坏快照保留原版本", async () => {
  const db = new WebDB();
  const url = "https://gw.test/index.json";
  let calls = 0;
  const good = {
    format: "yszhp-mirror-index", version: 3, generated_at: "2026-12-10T01:30:00Z",
    count: 1, total_bytes: 4, entries: [{
      path: "课程/样本.pdf", parent: "课程", subject: "课程",
      name: "样本.pdf", ext: "pdf", size: 4, mtime: 1796800000, is_dir: false,
    }],
  };
  const harness = new WebHarness({ db, indexUrls: [url], gatewayIndexUrl: url,
    fetchImpl: async (_url, init) => {
      calls++;
      if (calls === 1) return jsonResp(200, good, { ETag: '"v3"' });
      assert.equal(new Headers(init?.headers).get("If-None-Match"), '"v3"');
      if (calls === 2) return new Response(null, { status: 304 });
      return jsonResp(200, { ...good, version: 4, count: 2, entries: [...good.entries, ...good.entries] });
    },
  });
  await harness.refreshIndex();
  const first = await db.get("fs_nodes", "/课程/样本.pdf");
  await Promise.all([harness.refreshIndex(), harness.refreshIndex()]);
  assert.equal(calls, 2);
  assert.equal(await db.get("fs_nodes", "/课程/样本.pdf"), first);
  await assert.rejects(() => harness.refreshIndex(), /重复路径/);
  assert.equal((await db.get<{value: string}>("sync_meta", "index_version"))?.value, "3");
  assert.equal((await db.get<{value: string}>("sync_meta", "index_etag"))?.value, '"v3"');
  assert.equal((await db.listChildren("/课程")).total, 1);
});

test("共享缓存中迟到的旧索引不能覆盖新版本", async () => {
  const db = new WebDB();
  const url = "https://gw.test/index.json";
  const snapshot = (version: number) => jsonResp(200, {
    format: "yszhp-mirror-index", version, generated_at: "2026-12-10T01:30:00Z",
    count: 1, total_bytes: 4,
    entries: [{ path: `课程/版本${version}.pdf`, parent: "课程", subject: "课程",
      name: `版本${version}.pdf`, ext: "pdf", size: 4, mtime: 1796800000, is_dir: false }],
  }, { ETag: `"v${version}"` });
  let finishOld!: (response: Response) => void;
  let started!: () => void;
  const startedOld = new Promise<void>((resolve) => { started = resolve; });
  const oldResponse = new Promise<Response>((resolve) => { finishOld = resolve; });
  const old = new WebHarness({ db, indexUrls: [url], fetchImpl: async () => {
    started();
    return oldResponse;
  } });
  const recent = new WebHarness({ db, indexUrls: [url], fetchImpl: async () => snapshot(5) });
  // Node 也提供 Web Locks，这里刻意验证无锁浏览器的退化路径。
  const locksDescriptor = Object.getOwnPropertyDescriptor(navigator, "locks");
  Object.defineProperty(navigator, "locks", { configurable: true, value: undefined });
  try {
    const pending = old.refreshIndex();
    await startedOld;
    await recent.refreshIndex();
    finishOld(snapshot(4));
    await pending;
    const state = await db.readIndexState();
    assert.equal(state.version, "5");
    assert.equal(state.etag, '"v5"');
    assert.equal((await db.listChildren("/课程")).items[0]?.path, "/课程/版本5.pdf");
  } finally {
    if (locksDescriptor) Object.defineProperty(navigator, "locks", locksDescriptor);
    else Reflect.deleteProperty(navigator, "locks");
  }
});

test("本地搜索保留拼音、多词匹配、排序与离线筛选", async () => {
  const db = new WebDB();
  const harness = new WebHarness({ db });
  const base = { subject: "数学", parentPath: "/", isDir: false, size: 4,
    pinyinFull: "gaodengshuxue", pinyinAbbr: "gdsx" };
  const nodes = [
    { ...base, path: "/数学/讲义.pdf", name: "高等数学讲义" },
    { ...base, path: "/数学", name: "高等数学", isDir: true },
    { ...base, path: "/物理", name: "高等数学参考", subject: "物理" },
  ] as Awaited<ReturnType<typeof harness.getFileList>>;
  await db.replaceNodes(nodes);
  await db.put("cached_files", { remotePath: "/数学/讲义.pdf", tier: "offline" });
  const search = new WebServices(harness).searchBinding();
  assert.equal((await search.searchLocal("gdsx 高等", "数学", false, 1))[0]?.path, "/数学");
  const offline = await search.searchLocal("gaodeng", "", true, 100);
  assert.equal(offline.length, 1);
  assert.equal(offline[0]?.path, "/数学/讲义.pdf");
  await db.replaceNodes(nodes.slice(2));
  assert.equal((await search.searchLocal("gdsx 高等", "数学", false, 100)).length, 0);
});

test("中断后从已落盘的一 MiB 携带 If-Range 恢复下载", async () => {
  const originalFetch = globalThis.fetch;
  const first = new Uint8Array(1024 * 1024).fill(7);
  const tail = new Uint8Array([8, 9]);
  let initial = true;
  let resumeRange = "";
  let resumeValidator = "";
  globalThis.fetch = async (input, init) => {
    if (!String(input).includes("api.superterra.online")) throw new Error("备用节点断网");
    if (initial) {
      initial = false;
      let reads = 0;
      return new Response(new ReadableStream({
        pull(controller) {
          if (reads++ === 0) controller.enqueue(first);
          else controller.error(new Error("网络中断"));
        },
      }), { headers: { ETag: '"fixture"', "Content-Length": String(first.length + tail.length) } });
    }
    const headers = new Headers(init?.headers);
    resumeRange = headers.get("Range") ?? "";
    resumeValidator = headers.get("If-Range") ?? "";
    return new Response(tail, { status: 206, headers: {
      ETag: '"fixture"', "Content-Range": `bytes ${first.length}-${first.length + 1}/${first.length + 2}`,
    } });
  };
  try {
    const services = new WebServices(new WebHarness());
    const mirror = services.mirrorBinding();
    const id = await mirror.download("课程/续传.pdf");
    const waitStatus = async (status: string) => {
      for (let i = 0; i < 60; i++) {
        if ((await mirror.getTask(id)).status === status) return;
        await new Promise((resolve) => setTimeout(resolve, 5));
      }
      assert.equal((await mirror.getTask(id)).status, status);
    };
    await waitStatus("failed");
    assert.equal((await services.opfs.exists("课程/续传.pdf.part")).size, first.length);
    await mirror.resume(id);
    await waitStatus("completed");
    assert.equal(resumeRange, `bytes=${first.length}-`);
    assert.equal(resumeValidator, '"fixture"');
    const file = await services.opfs.readFile("课程/续传.pdf");
    assert.equal(file?.length, first.length + tail.length);
    assert.equal(file?.[first.length - 1], 7);
    assert.equal(file?.[first.length], 8);
    assert.equal((await services.opfs.exists("课程/续传.pdf.part")).exists, false);
  } finally {
    globalThis.fetch = originalFetch;
  }
});


test("WebOPFS getBlobUrl 优先零拷贝读取文件句柄", async () => {
  const { WebOPFS } = await import("./opfs");
  const opfs = new WebOPFS();
  let arrayBufferCalled = false;
  const fakeFile = new Blob([new Uint8Array([1, 2, 3])], { type: "application/pdf" });
  Object.defineProperty(fakeFile, "arrayBuffer", {
    value: async () => {
      arrayBufferCalled = true;
      return new ArrayBuffer(3);
    },
  });
  const storageDesc = Object.getOwnPropertyDescriptor(navigator, "storage");
  const origCreate = URL.createObjectURL;
  Object.defineProperty(navigator, "storage", {
    configurable: true,
    value: {
      getDirectory: async () => ({
        getDirectoryHandle: async () => ({
          getFileHandle: async () => ({
            getFile: async () => fakeFile,
          }),
        }),
      }),
    },
  });
  let createdBlobType = "";
  URL.createObjectURL = (blob: Blob) => {
    createdBlobType = blob.type;
    return "blob:zero-copy-ok";
  };
  try {
    const url = await opfs.getBlobUrl("课程/讲义.pdf", "application/pdf");
    assert.equal(url, "blob:zero-copy-ok");
    assert.equal(createdBlobType, "application/pdf");
    assert.equal(arrayBufferCalled, false);
  } finally {
    URL.createObjectURL = origCreate;
    if (storageDesc) Object.defineProperty(navigator, "storage", storageDesc);
    else Reflect.deleteProperty(navigator, "storage");
  }
});

test("fixed Web host uses same-origin API and keeps older host behavior", async () => {
  const descriptor = Object.getOwnPropertyDescriptor(globalThis, "location");
  const requests: string[] = [];
  const fetchImpl: FetchLike = async (url) => {
    requests.push(url);
    return jsonResp(200, {});
  };
  try {
    for (const origin of ["https://lib.superterra.online:7443", "https://sz1.superterra.online:7443"]) {
      Object.defineProperty(globalThis, "location", { value: { origin }, configurable: true });
      await new WebAPIClient({ fetchImpl }).forgotPassword("test@example.invalid");
    }
  } finally {
    if (descriptor) Object.defineProperty(globalThis, "location", descriptor);
    else Reflect.deleteProperty(globalThis, "location");
  }
  assert.equal(requests.join("|"), [
    "https://lib.superterra.online:7443/api/v1/auth/forgot-password",
    "https://api.superterra.online:7443/api/v1/auth/forgot-password",
  ].join("|"));
});
