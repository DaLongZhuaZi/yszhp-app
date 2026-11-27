// Greeter and events are generated from the Go code by `mygo generate`.
import { Greeter, Mirror, Smoke, events } from "./mygo";
import { fetch } from "@mygo-plugins/fetch";
import * as pdfjsLib from "pdfjs-dist";
import workerUrl from "pdfjs-dist/build/pdf.worker.min.mjs?url";

pdfjsLib.GlobalWorkerOptions.workerSrc = workerUrl;

const $ = <T extends HTMLElement>(selector: string) => document.querySelector<T>(selector)!;

const set = (id: string, text: string) => {
  $(id).textContent = text;
};

$("#greet").addEventListener("submit", async (e) => {
  e.preventDefault();
  $("#greeting").textContent = await Greeter.greet($<HTMLInputElement>("#name").value);
});

const info = await Greeter.info();
$("#info").textContent = `${info.os}/${info.arch} · ${info.goVersion}`;

$("#smoke").addEventListener("click", async () => {
  $("#smoke-result").textContent = "downloading…";
  const r = await Mirror.downloadSmoke();
  $("#smoke-result").textContent = r.ok
    ? `OK: HTTP ${r.status}, ${r.bytes} bytes (want ${r.want})`
    : `FAIL: ${r.error}, HTTP ${r.status}, ${r.bytes} bytes (want ${r.want})`;
});

events.tick.on((time) => {
  $("#clock").textContent = new Date(time).toLocaleTimeString();
});

// ---- M0.5 plugin smoke checks ----

const SMOKE_URL = encodeURI(
  "https://dl.superterra.online:7443/dl/中文类/复习资料/语言学概论知识梳理(期末重点).pdf",
);
const SMOKE_WANT = 380042;

async function runFetch(): Promise<boolean> {
  set("#fetch-result", "running…");
  if (!(await Smoke.appKeySet())) {
    set("#fetch-result", "FAIL: no app key injected (local build has no -X main.appKey)");
    return false;
  }
  const key = await Smoke.appKey();
  const res = await fetch(SMOKE_URL, { headers: { "X-App-Key": key } });
  if (!res.body) {
    set("#fetch-result", `FAIL: HTTP ${res.status}, empty body`);
    return false;
  }
  const reader = res.body.getReader();
  let bytes = 0;
  let chunks = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    bytes += value?.length ?? 0;
    chunks++;
    set("#fetch-result", `progress: ${bytes} / ${SMOKE_WANT} bytes (${chunks} chunks)`);
  }
  const ok = res.status === 200 && bytes === SMOKE_WANT;
  set(
    "#fetch-result",
    ok
      ? `PASS: HTTP 200, ${bytes} bytes (want ${SMOKE_WANT}), ${chunks} progress chunks`
      : `FAIL: HTTP ${res.status}, ${bytes} bytes (want ${SMOKE_WANT}), ${chunks} chunks`,
  );
  return ok;
}

async function runSQLite(): Promise<boolean> {
  set("#sqlite-result", "running…");
  const r = await Smoke.sqLiteSmoke();
  if (r.error) {
    set("#sqlite-result", `FAIL: ${r.error}`);
    return false;
  }
  const fts = Object.entries(r.trigramRows)
    .map(([q, n]) => `${q}:${n}`)
    .join(" ");
  const like = Object.entries(r.likeRows)
    .map(([q, n]) => `${q}:${n}`)
    .join(" ");
  const routed = Object.entries(r.routed)
    .map(([q, v]) => `${q}->${v}`)
    .join(" ");
  const ok = r.fts5 && (r.likeRows["gs"] ?? 0) >= 1 && (r.likeRows["高数"] ?? 0) >= 1;
  set(
    "#sqlite-result",
    `${ok ? "PASS" : "FAIL"}: sqlite ${r.version}, fts5=${r.fts5} | MATCH {${fts}} | LIKE {${like}} | routed {${routed}}`,
  );
  return ok;
}

async function runPrefs(): Promise<boolean> {
  set("#prefs-result", "running…");
  const r = await Smoke.preferencesSmoke();
  const ok = r.roundTrip && r.keysSeen && r.deleted && !r.error;
  set(
    "#prefs-result",
    ok
      ? "PASS: set/get round-trip, Keys() saw it, delete removed it"
      : `FAIL: roundTrip=${r.roundTrip} keysSeen=${r.keysSeen} deleted=${r.deleted} err=${r.error}`,
  );
  return ok;
}

async function runPdf(): Promise<boolean> {
  set("#pdf-result", "running…");
  const prep = await Smoke.pdfPrepare();
  if (!prep.ok) {
    set("#pdf-result", `FAIL: prepare: ${prep.error}`);
    return false;
  }
  try {
    const pdf = await pdfjsLib.getDocument({ url: prep.url, rangeChunkSize: 65536 }).promise;
    const page = await pdf.getPage(1);
    const viewport = page.getViewport({ scale: 1 });
    const canvas = $<HTMLCanvasElement>("#pdf-canvas");
    canvas.width = Math.floor(viewport.width);
    canvas.height = Math.floor(viewport.height);
    await page.render({ canvasContext: canvas.getContext("2d")!, viewport, canvas }).promise;
    const ranges = await Smoke.pdfRangeRequests();
    set(
      "#pdf-result",
      `PASS: ${pdf.numPages} pages, page 1 rendered to canvas, ${ranges} Range requests to yszhp-files://`,
    );
    return true;
  } catch (e) {
    set("#pdf-result", `FAIL: pdf.js: ${e instanceof Error ? e.message : String(e)}`);
    return false;
  }
}

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

async function runBackground(): Promise<boolean> {
  set("#bg-result", "running…");
  await Smoke.backgroundSchedule();
  for (let i = 0; i < 45; i++) {
    const s = await Smoke.backgroundStatus();
    if (s.ran) {
      set("#bg-result", `PASS: scheduled ok, WorkManager fired at ${s.lastRun}`);
      return true;
    }
    if (s.schedErr) {
      set("#bg-result", `FAIL: schedule: ${s.schedErr}`);
      return false;
    }
    if (i === 5 && s.scheduled) {
      set("#bg-result", "scheduled ok, waiting for WorkManager to fire (up to ~90s)…");
    }
    await sleep(2000);
  }
  const s = await Smoke.backgroundStatus();
  set(
    "#bg-result",
    s.scheduled
      ? `PARTIAL: Schedule ok but WorkManager did not fire within 90s (system decides timing; lastRun=${s.lastRun || "none"})`
      : `FAIL: schedule: ${s.schedErr}`,
  );
  return s.scheduled;
}

async function runWatch(): Promise<boolean> {
  set("#watch-result", "running…");
  const r = await Smoke.watchSmoke();
  const ok = r.seen && !r.error;
  set(
    "#watch-result",
    ok
      ? `PASS: event ${r.op} ${r.path} arrived`
      : `FAIL: ${r.error || "no event"}`,
  );
  return ok;
}

async function runUpdater(): Promise<boolean> {
  set("#updater-result", "running…");
  await Smoke.updaterSmoke();
  for (let i = 0; i < 15; i++) {
    const s = await Smoke.updaterStatus();
    if (s.done) {
      const ok = s.enabled && s.version === "0.2.0" && !s.error;
      set(
        "#updater-result",
        ok
          ? "PASS: mock feed offered 0.2.0 over running 0.1.0 (check only, nothing installed)"
          : `FAIL: enabled=${s.enabled} version=${s.version || "-"} err=${s.error}`,
      );
      return ok;
    }
    await sleep(1000);
  }
  set("#updater-result", "FAIL: check did not finish within 15s");
  return false;
}

const checks: Array<[string, () => Promise<boolean>]> = [
  ["Fetch", runFetch],
  ["SQLite", runSQLite],
  ["Preferences", runPrefs],
  ["pdf.js", runPdf],
  ["Background", runBackground],
  ["Watch", runWatch],
  ["Updater", runUpdater],
];

for (const [name, fn] of checks) {
  $(`#run-${name.toLowerCase().replace(".", "")}`).addEventListener("click", () => void fn());
}

$("#run-all").addEventListener("click", async () => {
  const results: string[] = [];
  for (const [name, fn] of checks) {
    try {
      results.push(`${name}:${(await fn()) ? "PASS" : "FAIL"}`);
    } catch (e) {
      results.push(`${name}:ERROR ${e instanceof Error ? e.message : String(e)}`);
    }
  }
  set("#m05-summary", `M0.5: ${results.join(" ")}`);
});
