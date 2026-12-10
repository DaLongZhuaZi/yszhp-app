// PDF reader page: lightweight custom pdf.js viewer (no viewer.html).
//
// Local files are fed to pdf.js over the yszhp-files:// scheme
// (Go reader.RegisterFileScheme + mygo.FileServer, Range-capable),
// so pdf.js keeps its default progressive loading — no
// disableAutoFetch / disableStream overrides. CMaps and standard
// fonts are bundled in dist/ (scripts/copy-pdfjs-assets.mjs), never
// a CDN. The worker is built as a JavaScript asset for browser MIME checks.
//
// Pattern follows src/pages/library.ts: render function returns a
// cleanup, `alive` guards async work, errors go through showToast.
//
// Wiring (coordinator): route `#/pdf?remote=...` -> this page;
// library.ts openDownloaded / downloads.ts row click navigate here
// instead of openFile. See the M4 worker report for exact lines.
import * as pdfjsLib from "pdfjs-dist/legacy/build/pdf.mjs";
import workerUrl from "pdfjs-dist/legacy/build/pdf.worker.mjs?worker&url";
import { getBackTarget, navigate } from "../router";
import { formatSize } from "../components/file-row";
import { showToast } from "../components/toast";
import {
  getReadingProgress,
  recordRecentOpen,
  saveReadingProgress,
} from "../services/library";
import { downloadFile, getTask, onDownloadProgress } from "../services/download";
import { preparePdf, type PreparedFile } from "../services/reader";
import { isWebRuntime } from "../platform/bridge";
import { originalFileButton } from "../components/original-file";
import "./pdf-reader.css";

pdfjsLib.GlobalWorkerOptions.workerSrc = workerUrl;

type PDFDoc = pdfjsLib.PDFDocumentProxy;
type PDFPage = pdfjsLib.PDFPageProxy;

interface OutlineEntry {
  title: string;
  dest: string | Array<unknown> | null;
  items: OutlineEntry[];
}

interface SearchHit {
  page: number;
  snippet: string;
}

const SEARCH_DEBOUNCE_MS = 500;
const SAVE_DEBOUNCE_MS = 500;
const DOWNLOAD_POLL_MS = 500;

function baseName(remotePath: string): string {
  const i = remotePath.lastIndexOf("/");
  return i >= 0 ? remotePath.slice(i + 1) : remotePath;
}

function subjectOf(remotePath: string): string {
  const segs = remotePath.split("/").filter(Boolean);
  return segs.length > 1 ? (segs[0] ?? "") : "";
}

function clampPage(n: number, total: number): number {
  if (total <= 0) return 1;
  return Math.max(1, Math.min(total, Math.floor(n) || 1));
}

export function renderPdfReaderPage(container: HTMLElement, remotePath: string, originalPath = remotePath): () => void {
  let alive = true;
  let seq = 0;
  let doc: PDFDoc | null = null;
  let loadingTask: pdfjsLib.PDFDocumentLoadingTask | null = null;
  let totalPages = 0;
  let currentPage = 1;
  let zoomMode: "width" | "page" = "width";
  let zoomFactor = 1;
  let activeQuery = "";
  let firstPaintMs: number | null = null;
  const loadStartedAt = performance.now();

  container.innerHTML = "";
  const root = document.createElement("div");
  root.className = "search-page";
  container.appendChild(root);

  // ---- header ----
  const header = document.createElement("div");
  header.className = "reader-heading surface";
  const backBtn = document.createElement("button");
  backBtn.type = "button";
  backBtn.className = "link-btn";
  backBtn.textContent = "‹ 返回";
  backBtn.addEventListener("click", () => navigate(getBackTarget("#/library")));
  const title = document.createElement("h1");
  title.textContent = baseName(remotePath);
  title.title = remotePath;
  header.append(backBtn, title);
  if (isWebRuntime()) header.append(originalFileButton(originalPath, baseName(originalPath)));
  root.appendChild(header);

  // ---- toolbar ----
  const toolbar = document.createElement("div");
  toolbar.className = "reader-toolbar surface";
  const mkBtn = (label: string): HTMLButtonElement => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "btn";
    b.style.cssText = "padding:4px 10px;";
    b.textContent = label;
    toolbar.appendChild(b);
    return b;
  };
  const prevBtn = mkBtn("上一页");
  const nextBtn = mkBtn("下一页");
  const pageInput = document.createElement("input");
  pageInput.type = "number";
  pageInput.min = "1";
  pageInput.value = "1";
  pageInput.style.cssText = "width:56px;padding:4px 6px;";
  pageInput.setAttribute("aria-label", "页码");
  const pageTotal = document.createElement("span");
  pageTotal.className = "muted";
  pageTotal.textContent = "/ 0";
  toolbar.append(pageInput, pageTotal);
  const fitWidthBtn = mkBtn("适合宽度");
  const zoomOutBtn = mkBtn("−");
  const zoomInBtn = mkBtn("+");
  const fitPageBtn = mkBtn("适合页面");
  const outlineBtn = mkBtn("大纲");
  const searchToggleBtn = mkBtn("搜索");
  root.appendChild(toolbar);

  // ---- status line ----
  const status = document.createElement("div");
  status.className = "muted";
  status.style.cssText = "margin-bottom:8px;font-size:13px;min-height:18px;";
  status.textContent = "正在准备…";
  root.appendChild(status);

  // ---- search panel (hidden until toggled) ----
  const searchPanel = document.createElement("div");
  searchPanel.style.cssText = "display:none;margin-bottom:8px;";
  const searchRow = document.createElement("div");
  searchRow.style.cssText = "display:flex;gap:6px;";
  const searchInput = document.createElement("input");
  searchInput.setAttribute("aria-label", "页内搜索");
  searchInput.type = "search";
  searchInput.placeholder = "在全文中搜索…";
  searchInput.style.cssText = "flex:1;padding:6px 8px;";
  const searchBtn = document.createElement("button");
  searchBtn.type = "button";
  searchBtn.className = "btn";
  searchBtn.textContent = "搜索";
  const cancelSearchBtn = document.createElement("button");
  cancelSearchBtn.type = "button";
  cancelSearchBtn.className = "option-btn";
  cancelSearchBtn.textContent = "取消";
  cancelSearchBtn.style.display = "none";
  searchRow.append(searchInput, searchBtn, cancelSearchBtn);
  const searchStatus = document.createElement("div");
  searchStatus.className = "muted";
  searchStatus.style.cssText = "font-size:13px;margin-top:4px;";
  const searchResults = document.createElement("div");
  searchResults.style.cssText = "max-height:180px;overflow-y:auto;margin-top:4px;";
  searchPanel.append(searchRow, searchStatus, searchResults);
  root.appendChild(searchPanel);

  // ---- main area: outline aside + viewer ----
  const main = document.createElement("div");
  main.className = "reader-body";
  const outlineAside = document.createElement("div");
  outlineAside.className = "reader-outline surface";
  outlineAside.style.display = "none";
  const outlineTitle = document.createElement("div");
  outlineTitle.className = "muted";
  outlineTitle.style.cssText = "font-size:13px;margin-bottom:6px;";
  outlineTitle.textContent = "大纲";
  const outlineList = document.createElement("div");
  outlineAside.append(outlineTitle, outlineList);
  const viewer = document.createElement("div");
  viewer.className = "reader-viewport";
  const holder = document.createElement("div");
  holder.style.cssText = "position:relative;margin:0 auto;";
  const canvas = document.createElement("canvas");
  canvas.style.cssText = "display:block;";
  const textLayerDiv = document.createElement("div");
  textLayerDiv.className = "pdf-text-layer";
  holder.append(canvas, textLayerDiv);
  viewer.appendChild(holder);
  main.append(outlineAside, viewer);
  root.appendChild(main);

  // ---- centered state area (loading / error / not-downloaded) ----
  const stateArea = document.createElement("div");
  root.appendChild(stateArea);

  // ---- progress save (debounced + flush on hide/unload) ----
  let saveTimer: number | null = null;
  let pendingPage: number | null = null;
  const flushSave = (): void => {
    if (saveTimer !== null) {
      window.clearTimeout(saveTimer);
      saveTimer = null;
    }
    if (pendingPage !== null && totalPages > 0) {
      const p = pendingPage;
      pendingPage = null;
      void saveReadingProgress(remotePath, p, totalPages).catch(() => undefined);
    }
  };
  const scheduleSave = (page: number): void => {
    pendingPage = page;
    if (saveTimer !== null) window.clearTimeout(saveTimer);
    saveTimer = window.setTimeout(() => {
      saveTimer = null;
      flushSave();
    }, SAVE_DEBOUNCE_MS);
  };
  const onVisibility = (): void => {
    if (document.hidden) flushSave();
  };
  document.addEventListener("visibilitychange", onVisibility);
  window.addEventListener("pagehide", flushSave);

  const setStatus = (text: string): void => {
    if (alive) status.textContent = text;
  };

  const showState = (kind: "loading" | "error" | "not-downloaded", message: string, sizeText?: string): void => {
    stateArea.innerHTML = "";
    main.style.display = kind === "loading" || kind === "error" || kind === "not-downloaded" ? "none" : "";
    toolbar.style.display = kind === "loading" || kind === "error" || kind === "not-downloaded" ? "none" : "";
    searchPanel.style.display = "none";
    const el = document.createElement("div");
    el.className = "centered-state";
    const p = document.createElement("p");
    p.className = "muted";
    p.textContent = message;
    el.appendChild(p);
    if (sizeText) {
      const s = document.createElement("p");
      s.className = "muted";
      s.textContent = sizeText;
      el.appendChild(s);
    }
    stateArea.appendChild(el);
  };

  // ---- rendering ----
  const renderedState: { page: PDFPage | null } = { page: null };
  const cleanupRenderedPage = (keep?: PDFPage): void => {
    const prev = renderedState.page as PDFPage | null;
    if (prev && prev !== keep) {
      try {
        prev.cleanup();
      } catch {
        // Ignore cleanup errors.
      }
      renderedState.page = null;
    }
  };
  let renderTask: pdfjsLib.RenderTask | null = null;
  let textLayer: pdfjsLib.TextLayer | null = null;
  let resizeObserver: ResizeObserver | null = null;
  let resizeTimer: number | null = null;

  const highlightQuery = (query: string): void => {
    const q = query.toLowerCase();
    for (const span of textLayerDiv.querySelectorAll("span")) {
      span.toggleAttribute("data-search-match", q !== "" && (span.textContent ?? "").toLowerCase().includes(q));
    }
  };

  const renderPage = async (pageNum: number): Promise<void> => {
    if (!doc || !alive) return;
    const mySeq = ++seq;
    const page: PDFPage = await doc.getPage(pageNum);
    if (!alive || mySeq !== seq) return;
    renderTask?.cancel();
    textLayer?.cancel();
    cleanupRenderedPage();
    renderTask = null;
    textLayer = null;
    cleanupRenderedPage(page);
    renderedState.page = page;
    const base = page.getViewport({ scale: 1 });
    const wrapW = Math.max(200, viewer.clientWidth - 4);
    const wrapH = Math.max(200, viewer.clientHeight - 4);
    const fitScale = zoomMode === "width" ? wrapW / base.width : Math.min(wrapW / base.width, wrapH / base.height);
    const scale = fitScale * zoomFactor;
    const viewport = page.getViewport({ scale });
    // Keep backing-store dimensions within common mobile WebView limits.
    const dpr = Math.min(window.devicePixelRatio || 1, 4096 / viewport.width,
      4096 / viewport.height, Math.sqrt(12_000_000 / (viewport.width * viewport.height)));
    canvas.width = Math.max(1, Math.floor(viewport.width * dpr));
    canvas.height = Math.max(1, Math.floor(viewport.height * dpr));
    canvas.style.width = `${viewport.width}px`;
    canvas.style.height = `${viewport.height}px`;
    holder.style.width = `${viewport.width}px`;
    holder.style.height = `${viewport.height}px`;
    textLayerDiv.style.setProperty("--total-scale-factor", String(viewport.scale * viewport.userUnit));
    textLayerDiv.style.width = `${viewport.width}px`;
    textLayerDiv.style.height = `${viewport.height}px`;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      setStatus("浏览器不支持 Canvas 渲染");
      return;
    }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const task = page.render({ canvas, canvasContext: ctx, viewport });
    renderTask = task;
    try {
      await task.promise;
    } catch (err) {
      if (err instanceof Error && err.name === "RenderingCancelledException") return;
      throw err;
    }
    if (!alive || mySeq !== seq) return;
    // Text layer (selectable text + search highlight). Built from the
    // same page; a failure here must not blank the rendered canvas.
    try {
      textLayerDiv.innerHTML = "";
      const textContent = await page.getTextContent();
      if (!alive || mySeq !== seq) return;
      const layer = new pdfjsLib.TextLayer({
        textContentSource: textContent,
        container: textLayerDiv,
        viewport,
      });
      textLayer = layer;
      await layer.render();
      if (!alive || mySeq !== seq) return;
      highlightQuery(activeQuery);
    } catch {
      // Text layer is best-effort: canvas rendering already succeeded.
      if (alive) textLayerDiv.innerHTML = "";
    }
    if (firstPaintMs === null) {
      firstPaintMs = performance.now() - loadStartedAt;
    }
    setStatus(
      `第 ${pageNum}/${totalPages} 页` +
        (firstPaintMs !== null ? ` · 首屏 ${(firstPaintMs / 1000).toFixed(1)} 秒` : ""),
    );
  };

  const paintPage = (pageNum: number): void => {
    void renderPage(pageNum).catch((err: unknown) => {
      if (!alive) return;
      setStatus("无法渲染此页。你可以下载原文件后用其他应用打开。");
      showToast(err instanceof Error ? `渲染失败：${err.message}` : "渲染失败");
    });
  };

  const goTo = (pageNum: number): void => {
    const target = clampPage(pageNum, totalPages);
    if (totalPages === 0) return;
    currentPage = target;
    pageInput.value = String(target);
    prevBtn.disabled = target <= 1;
    nextBtn.disabled = target >= totalPages;
    scheduleSave(target);
    paintPage(target);
  };

  prevBtn.addEventListener("click", () => goTo(currentPage - 1));
  nextBtn.addEventListener("click", () => goTo(currentPage + 1));
  pageInput.addEventListener("change", () => {
    goTo(Number.parseInt(pageInput.value, 10));
  });
  fitWidthBtn.addEventListener("click", () => {
    zoomMode = "width";
    zoomFactor = 1;
    paintPage(currentPage);
  });
  fitPageBtn.addEventListener("click", () => {
    zoomMode = "page";
    zoomFactor = 1;
    paintPage(currentPage);
  });
  zoomInBtn.addEventListener("click", () => {
    zoomFactor = Math.min(8, zoomFactor * 1.25);
    paintPage(currentPage);
  });
  zoomOutBtn.addEventListener("click", () => {
    zoomFactor = Math.max(0.25, zoomFactor / 1.25);
    paintPage(currentPage);
  });
  outlineBtn.addEventListener("click", () => {
    outlineAside.style.display = outlineAside.style.display === "none" ? "" : "none";
  });
  searchToggleBtn.addEventListener("click", () => {
    const show = searchPanel.style.display === "none";
    searchPanel.style.display = show ? "" : "none";
    if (show) searchInput.focus();
    else {
      activeQuery = "";
      paintPage(currentPage);
    }
  });

  // ---- outline ----
  const jumpToDest = async (dest: string | Array<unknown> | null): Promise<void> => {
    if (!doc || dest === null) return;
    try {
      let arr: Array<unknown> | null = null;
      if (typeof dest === "string") {
        const d = await doc.getDestination(dest);
        if (d !== null) arr = d as Array<unknown>;
      } else {
        arr = dest;
      }
      if (!arr || arr.length === 0) return;
      const ref = arr[0];
      if (ref === null || ref === undefined) return;
      const idx = await doc.getPageIndex(
        ref as Parameters<PDFDoc["getPageIndex"]>[0],
      );
      goTo(idx + 1);
    } catch {
      if (alive) showToast("无法跳转到该大纲条目");
    }
  };

  const loadOutline = async (): Promise<void> => {
    if (!doc) return;
    try {
      const outline = (await doc.getOutline()) as unknown as OutlineEntry[] | null;
      if (!alive || !outline || outline.length === 0) {
        if (alive) outlineTitle.textContent = "大纲（本文档没有大纲）";
        return;
      }
      outlineList.innerHTML = "";
      const build = (items: OutlineEntry[], depth: number, parent: HTMLElement): void => {
        for (const item of items) {
          const b = document.createElement("button");
          b.type = "button";
          b.className = "link-btn";
          b.style.cssText = `display:block;text-align:left;padding:3px 0 3px ${depth * 14}px;white-space:normal;`;
          b.textContent = item.title;
          b.addEventListener("click", () => {
            void jumpToDest(item.dest);
          });
          parent.appendChild(b);
          if (item.items.length > 0) build(item.items, depth + 1, parent);
        }
      };
      build(outline, 0, outlineList);
    } catch {
      if (alive) outlineTitle.textContent = "大纲（读取失败）";
    }
  };

  // ---- text search (page-by-page getTextContent scan) ----
  let searchSeq = 0;
  let searching = false;
  const setSearchingUI = (on: boolean): void => {
    searching = on;
    searchBtn.disabled = on;
    cancelSearchBtn.style.display = on ? "" : "none";
  };
  cancelSearchBtn.addEventListener("click", () => {
    if (!searching) return;
    searchSeq++;
    setSearchingUI(false);
    searchStatus.textContent = "已取消搜索（保留已命中结果）";
  });
  const runSearch = async (query: string): Promise<void> => {
    if (!doc) return;
    const mySearch = ++searchSeq;
    const q = query.toLowerCase();
    const hits: SearchHit[] = [];
    searchResults.innerHTML = "";
    setSearchingUI(true);
    searchStatus.textContent = "正在搜索…";
    for (let p = 1; p <= totalPages; p++) {
      if (!alive || mySearch !== searchSeq) {
        if (alive && mySearch === searchSeq) setSearchingUI(false);
        return;
      }
      try {
        const page = await doc.getPage(p);
        const tc = await page.getTextContent();
        page.cleanup();
        const text = tc.items.map((it) => (it as { str?: string }).str ?? "").join("");
        const idx = text.toLowerCase().indexOf(q);
        if (idx >= 0) {
          hits.push({
            page: p,
            snippet: text.slice(Math.max(0, idx - 20), idx + q.length + 20),
          });
        }
      } catch {
        // One unreadable page must not abort the whole search.
      }
      if (p % 1 === 0) {
        searchStatus.textContent = `正在搜索…第 ${p}/${totalPages} 页，已找到 ${hits.length} 处`;
        // Yield so the UI stays responsive on long documents.
        await new Promise((r) => requestAnimationFrame(r));
      }
    }
    if (!alive || mySearch !== searchSeq) return;
    setSearchingUI(false);
    activeQuery = query;
    if (hits.length === 0) {
      searchStatus.textContent = `没有找到「${query}」`;
      return;
    }
    searchStatus.textContent = `找到 ${hits.length} 处（点击跳转，高亮只标当前页）`;
    for (const hit of hits) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "link-btn";
      b.style.cssText = "display:block;text-align:left;padding:4px 0;white-space:normal;";
      b.textContent = `第 ${hit.page} 页：${hit.snippet}`;
      b.addEventListener("click", () => goTo(hit.page));
      searchResults.appendChild(b);
    }
    // Re-render the current page so the highlight applies to it.
    paintPage(currentPage);
  };
  searchBtn.addEventListener("click", () => {
    const q = searchInput.value.trim();
    if (q === "") {
      showToast("请输入要搜索的词");
      return;
    }
    void runSearch(q);
  });
  searchInput.addEventListener("keydown", (e) => {
    if (e.key === "Enter") searchBtn.click();
  });

  // ---- download flow (not-downloaded state) ----
  let downloadUnsub: (() => void) | null = null;
  const startDownload = (prepared: PreparedFile): void => {
    showState("loading", "正在开始下载…");
    void downloadFile(remotePath)
      .then((taskId) => {
        if (!alive) return;
        showState("loading", "正在下载… 0%");
        const bar = document.createElement("div");
        bar.style.cssText = "height:6px;border-radius:3px;background:var(--hover);overflow:hidden;margin:8px auto;max-width:320px;";
        const fill = document.createElement("div");
        fill.style.cssText = "height:100%;background:var(--accent);border-radius:3px;width:0%;";
        bar.appendChild(fill);
        stateArea.appendChild(bar);
        downloadUnsub = onDownloadProgress((p) => {
          if (!alive || p.taskId !== taskId) return;
          if (p.expectedSize > 0) {
            const pct = Math.floor(Math.min(1, p.downloadedBytes / p.expectedSize) * 100);
            fill.style.width = `${pct}%`;
            setStatus(`正在下载… ${pct}%（${formatSize(p.downloadedBytes)} / ${formatSize(p.expectedSize)}）`);
          }
        });
        const poll = window.setInterval(() => {
          if (!alive) {
            window.clearInterval(poll);
            return;
          }
          void getTask(taskId)
            .then((t) => {
              if (!alive) return;
              if (t.status === "completed") {
                window.clearInterval(poll);
                downloadUnsub?.();
                downloadUnsub = null;
                void load();
              } else if (t.status === "failed" || t.status === "canceled") {
                window.clearInterval(poll);
                downloadUnsub?.();
                downloadUnsub = null;
                showNotDownloaded(prepared, `下载失败：${t.errorMessage || t.status}`);
              }
            })
            .catch(() => {
              // Poll miss: the progress event still moves the bar; the
              // next poll retries. A failed task surfaces via its
              // status on a later poll, never strands the UI.
            });
        }, DOWNLOAD_POLL_MS);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        showToast(err instanceof Error ? err.message : "下载失败");
        showNotDownloaded(prepared, "下载开始失败，请重试");
      });
  };

  const showNotDownloaded = (prepared: PreparedFile, note?: string): void => {
    setStatus("");
    showState(
      "not-downloaded",
      note ?? "该文件尚未下载",
      prepared.sizeBytes > 0 ? `文件大小 ${formatSize(prepared.sizeBytes)}` : undefined,
    );
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn";
    btn.textContent = "下载后阅读";
    btn.addEventListener("click", () => startDownload(prepared));
    stateArea.appendChild(btn);
    const back = document.createElement("button");
    back.type = "button";
    back.className = "link-btn";
    back.style.cssText = "margin-left:8px;";
    back.textContent = "返回离线库";
    back.addEventListener("click", () => navigate("#/library"));
    stateArea.appendChild(back);
  };

  // ---- load ----
  const load = async (): Promise<void> => {
    setStatus("正在准备…");
    showState("loading", "正在准备…");
    let prepared: PreparedFile;
    try {
      prepared = await preparePdf(remotePath);
    } catch (err) {
      if (!alive) return;
      setStatus("");
      showState("error", `无法读取离线库记录：${err instanceof Error ? err.message : "未知错误"}`);
      return;
    }
    if (!alive) return;
    if (!prepared.downloaded) {
      showNotDownloaded(prepared);
      return;
    }
    setStatus(
      prepared.sizeBytes > 0
        ? `正在加载…（${formatSize(prepared.sizeBytes)}）`
        : "正在加载…",
    );
    showState("loading", "正在加载 PDF…", prepared.sizeBytes > 0 ? formatSize(prepared.sizeBytes) : undefined);
    let loadingTaskLocal: pdfjsLib.PDFDocumentLoadingTask | null = null;
    try {
      const resources = {
        cMapUrl: "/cmaps/",
        cMapPacked: true,
        standardFontDataUrl: "/standard_fonts/",
        wasmUrl: "/wasm/",
        iccUrl: "/iccs/",
      };
      loadingTaskLocal = pdfjsLib.getDocument({ ...resources, url: prepared.fileUrl });
      loadingTask = loadingTaskLocal;
      try {
        doc = await loadingTaskLocal.promise;
      } catch (error) {
        // Some WebViews cannot fetch a local Blob from inside the worker.
        // Keep retry memory bounded and preserve original-file access.
        if (!alive || !prepared.fileUrl.startsWith("blob:") || prepared.sizeBytes > 64 * 1024 * 1024 ||
            !(error instanceof Error) || !/fetch|network|load/i.test(error.message) || /worker/i.test(error.message)) throw error;
        await loadingTaskLocal.destroy();
        const response = await fetch(prepared.fileUrl);
        if (!response.ok || !alive) throw error;
        const data = new Uint8Array(await response.arrayBuffer());
        if (!alive) return;
        loadingTaskLocal = pdfjsLib.getDocument({ ...resources, data });
        loadingTask = loadingTaskLocal;
        doc = await loadingTaskLocal.promise;
      }
    } catch (err) {
      if (!alive) return;
      let message: string;
      if (err instanceof pdfjsLib.PasswordException) {
        message = "该 PDF 需要密码才能打开，暂不支持输入密码查看";
      } else if (err instanceof pdfjsLib.InvalidPDFException) {
        message = "PDF 文件已损坏或不是有效的 PDF";
      } else if (err instanceof Error && /worker/i.test(err.message)) {
        message = "PDF 渲染组件（worker）加载失败，请重启应用再试";
      } else if (err instanceof Error && /fetch|network|load/i.test(err.message)) {
        message = "文件读取失败：可能已被移出离线库，请重新下载";
      } else {
        message = `打开失败：${err instanceof Error ? err.message : "未知错误"}`;
      }
      setStatus("");
      showState("error", message);
      const retry = document.createElement("button");
      retry.type = "button";
      retry.className = "btn";
      retry.textContent = "重新下载";
      retry.addEventListener("click", () => startDownload(prepared));
      stateArea.appendChild(retry);
      const back = document.createElement("button");
      back.type = "button";
      back.className = "link-btn";
      back.style.cssText = "margin-left:8px;";
      back.textContent = "返回离线库";
      back.addEventListener("click", () => navigate("#/library"));
      stateArea.appendChild(back);
      return;
    }
    if (!alive) return;
    totalPages = doc.numPages;
    pageTotal.textContent = `/ ${totalPages}`;
    main.style.display = "";
    toolbar.style.display = "";
    stateArea.innerHTML = "";
    // Resume where the user left off; a first open starts at page 1.
    const progress = await getReadingProgress(remotePath);
    if (!alive) return;
    const startPage = clampPage(progress?.lastPage ?? 1, totalPages);
    // A successful open is a recent item (same as the library page).
    void recordRecentOpen(remotePath, baseName(remotePath), subjectOf(remotePath), prepared.sizeBytes, "pdf").catch(
      () => undefined,
    );
    void loadOutline();
    // Re-render on container resize for fit-width / fit-page modes.
    if (typeof ResizeObserver !== "undefined") {
      resizeObserver = new ResizeObserver(() => {
        if (resizeTimer !== null) window.clearTimeout(resizeTimer);
        resizeTimer = window.setTimeout(() => {
          if (alive && doc) paintPage(currentPage);
        }, 150);
      });
      resizeObserver.observe(viewer);
    }
    goTo(startPage);
  };

  void load();

  return () => {
    alive = false;
    searchSeq++;
    seq++;
    flushSave();
    document.removeEventListener("visibilitychange", onVisibility);
    window.removeEventListener("pagehide", flushSave);
    if (saveTimer !== null) window.clearTimeout(saveTimer);
    if (resizeTimer !== null) window.clearTimeout(resizeTimer);
    resizeObserver?.disconnect();
    downloadUnsub?.();
    renderTask?.cancel();
    textLayer?.cancel();
    cleanupRenderedPage();
    // v6: the worker is torn down via the loading task, not the doc
    // proxy (PDFDocumentProxy has no destroy() in this version).
    if (loadingTask) {
      void loadingTask.destroy().catch(() => undefined);
      loadingTask = null;
    }
    doc = null;
  };
}
