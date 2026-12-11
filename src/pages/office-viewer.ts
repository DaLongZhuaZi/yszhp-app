import { originalFileButton } from "../components/original-file";
import { isWebRuntime } from "../platform/bridge";
import { pageHeader } from "../components/page-header";
// Office viewer page: the M4 four-level chain (plan §5, Flutter
// office_viewer_page.dart), in the same order as Flutter:
//
//   L1 companion PDF -> pdf.js reader route (#/pdf?remote=...)
//   L2 online kkFileView -> UNAVAILABLE, with the reason shown
//   L3 download original -> open with a local office app
//   L4 send the file to another app
//
// L2 is unavailable by design, not by omission (see the package doc in
// internal/office/office.go): kkFileView's server fetches the file URL
// itself and cannot send the app's mirror auth (X-App-Key / main-site
// Referer), so mirror /dl/ answers 403; the source signed link died
// with the source station. The page therefore shows an explicit
// unavailable card — never a dead button, never a fake preview.
// buildKkFileViewUrl below keeps the URL construction (same formula as
// Go BuildKkFileViewURL) for the day a node-side preview grant makes a
// fetchable URL exist again; it is not called today because there is
// no URL to feed it.
//
// Office.Resolve comes from the generated binding (main.go binds the
// Office service; `mygo generate` regenerates src/mygo.ts). The page
// calls Office.resolve(remotePath) directly; a rejection (or the
// 5s timeout below) degrades gracefully: companion state shows
// "unknown", L1 is muted, L3/L4 still work from the existing Catalog
// + Library bindings. Resolve returns {node, localPath,
// companionLocalPath} — see internal/office.Resolution.
//
// DEPENDENCIES (wired by the M4 coordinator):
//   - the #/pdf route (worker A pdf.js page): L1 navigates to
//     #/pdf?remote=<companion path>; router.ts/main.ts wire it.
//   - Tiers (M5): L1 companion PDFs download via Mirror.DownloadPreview
//     into the preview tier (L2, LRU-evictable); L3/L4 original-file
//     downloads use Mirror.Download into the offline tier (L3).
//
// SHARE SEMANTICS (mygo v0.10.0, verified in the module source):
// Library.OpenFile is mygo.Share, i.e. the Android ACTION_SEND
// chooser. It resolves once the chooser SHOWS — not when the file
// actually opens — and Android's createChooser never throws for "no
// app can handle this", so Go cannot distinguish "no office app
// installed" from "open failed". L3 therefore uses one combined
// message for both cases, and L3/L4 intentionally share the same
// chooser call (mygo has no "open with default app" API on phones:
// shell DefaultApp/PreviewItem return ErrUnsupported). The user picks
// WPS / Microsoft Office / any target in the chooser.
import { Catalog, Harness, Office, type FsItem } from "../platform/bridge";
import { catalogUrl, getBackTarget, navigate, pdfUrl } from "../router";
import { formatSize } from "../components/file-row";
import { showToast } from "../components/toast";
import { downloadFile, downloadPreviewFile, getTask, onDownloadProgress } from "../services/download";
import { getCachedFile, openFile, recordRecentOpen } from "../services/library";

import { extOf, isOfficeDocument } from "../services/office-type";

// buildKkFileViewUrl mirrors Go office.BuildKkFileViewURL exactly:
// {base}/onlinePreview?url={base64(utf8(fileUrl)) then URL-encoded}.
// Kept for the future enable condition (a node-side preview grant
// producing a URL kkFileView's server may fetch); NOT called today —
// L2 is unavailable and there is no fetchable file URL. base64 here is
// standard with padding (btoa); encodeURIComponent and Dart's
// Uri.encodeComponent agree on every base64-alphabet character.
export function buildKkFileViewUrl(
  fileUrl: string,
  base = "https://kkfile.gyrs.xyz",
): string {
  const cleanBase = base.trim().replace(/\/+$/, "") || "https://kkfile.gyrs.xyz";
  const bytes = new TextEncoder().encode(fileUrl);
  let binary = "";
  for (const b of bytes) binary += String.fromCharCode(b);
  return `${cleanBase}/onlinePreview?url=${encodeURIComponent(btoa(binary))}`;
}

const LARGE_FILE_BYTES = 50 * 1024 * 1024;

// Flutter office_viewer_page.dart _openLocally, no-app dialog. The
// kkFileView option in Flutter's text is deliberately NOT repeated
// here: L2 is unavailable in the mygo build, so offering it would be
// a dead option. One message covers both failure kinds because
// mygo.Share cannot distinguish them (see the file header).
const OPEN_FAILED_MESSAGE =
  "未能打开文件：当前设备可能未安装支持该格式的本地办公软件（建议安装 WPS Office 或 Microsoft Office），也可以选择下方的「发送到其他应用」。";

function parentOf(remotePath: string): string {
  const i = remotePath.lastIndexOf("/");
  return i <= 0 ? "/" : remotePath.slice(0, i);
}

function baseName(remotePath: string): string {
  const i = remotePath.lastIndexOf("/");
  return i >= 0 ? remotePath.slice(i + 1) : remotePath;
}

function subjectOf(remotePath: string): string {
  const segs = remotePath.split("/").filter(Boolean);
  return segs.length > 1 ? (segs[0] ?? "") : "";
}

function withTimeout<T>(p: Promise<T>, ms: number): Promise<T> {
  let timer = 0;
  const timeout = new Promise<T>((_, reject) => {
    timer = window.setTimeout(() => reject(new Error("Office.Resolve 超时")), ms);
  });
  return Promise.race([p, timeout]).finally(() => window.clearTimeout(timer));
}

export function renderOfficeViewerPage(
  container: HTMLElement,
  remotePath: string,
): () => void {
  let alive = true;
  let busy = false;
  container.innerHTML = "";

  const page = document.createElement("div");
  page.className = "search-page";

  const topBack = document.createElement("button");
  topBack.type = "button";
  topBack.className = "link-btn";
  topBack.textContent = "‹ 返回";
  topBack.addEventListener("click", () => navigate(getBackTarget(catalogUrl(parentOf(remotePath)))));
  page.append(topBack);
  const heading = pageHeader(baseName(remotePath), remotePath);
  page.append(heading);
  if (isWebRuntime()) {
    const original = document.createElement("div");
    original.className = "document-original";
    const hint = document.createElement("p");
    hint.className = "muted";
    hint.textContent = "下载后可用你选的应用打开。";
    original.append(originalFileButton(remotePath, baseName(remotePath)), hint);
    page.append(original);
  }
  const sub = heading.querySelector("p")!;

  const status = document.createElement("p");
  status.className = "muted";
  status.setAttribute("aria-live", "polite");
  status.textContent = "正在加载…";
  page.appendChild(status);

  const barWrap = document.createElement("div");
  barWrap.style.cssText = "display:none;height:6px;background:var(--hover);border-radius:3px;overflow:hidden;margin:8px 0;";
  const bar = document.createElement("div");
  bar.style.cssText = "height:100%;width:0%;background:var(--accent);transition:width 200ms;";
  barWrap.appendChild(bar);
  page.appendChild(barWrap);

  const setProgress = (pct: number | null, text: string): void => {
    if (!alive) return;
    status.textContent = text;
    if (pct === null) {
      barWrap.style.display = "none";
    } else {
      barWrap.style.display = "";
      bar.style.width = `${Math.max(0, Math.min(100, pct))}%`;
    }
  };

  const sections = document.createElement("div");
  if (isWebRuntime()) page.insertBefore(sections, page.querySelector(".document-original"));
  else page.appendChild(sections);
  container.appendChild(page);

  const makeSection = (title: string): HTMLElement => {
    const box = document.createElement("div");
    box.className = "surface storage-section";
    const h = document.createElement("h2");
    h.textContent = title;
    box.appendChild(h);
    sections.appendChild(box);
    return box;
  };

  const mutedLine = (box: HTMLElement, text: string): void => {
    const p = document.createElement("p");
    p.className = "muted";
    p.style.margin = "4px 0";
    p.textContent = text;
    box.appendChild(p);
  };

  const actionButton = (box: HTMLElement, label: string, onClick: () => void): HTMLButtonElement => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "btn";
    b.textContent = label;
    b.addEventListener("click", onClick);
    box.appendChild(b);
    return b;
  };

  const setBusy = (v: boolean): void => {
    busy = v;
    for (const b of sections.querySelectorAll<HTMLButtonElement>("button")) {
      b.disabled = v;
    }
  };

  // Wait for a Mirror task to finish: 1s getTask poll (authoritative,
  // same as the downloads page) + the progress event for the live bar.
  // Resolves to the finished file's local path, or null when the task
  // failed / was canceled / was paused / the page went away.
  const waitForTask = (taskId: string): Promise<string | null> => {
    return new Promise((resolve) => {
      let lastSeq = -1;
      const unsub = onDownloadProgress((p) => {
        if (p.taskId !== taskId || p.seq <= lastSeq) return;
        lastSeq = p.seq;
        if (!alive) return;
        const pct = p.expectedSize > 0 ? Math.round((p.downloadedBytes / p.expectedSize) * 100) : 0;
        setProgress(pct, `正在下载… ${pct}%`);
      });
      const finish = (result: string | null): void => {
        window.clearInterval(timer);
        unsub();
        resolve(result);
      };
      const check = (): void => {
        void getTask(taskId)
          .then((t) => {
            if (!alive) {
              finish(null);
              return;
            }
            if (t.status === "completed") {
              finish(t.localPath || null);
            } else if (t.status === "failed" || t.status === "canceled") {
              showToast(t.errorMessage || "下载未完成");
              finish(null);
            } else if (t.status === "paused") {
              showToast("下载已暂停，请到下载页继续");
              finish(null);
            }
          })
          .catch(() => {
            // Transient read failure: keep polling.
          });
      };
      const timer = window.setInterval(() => {
        if (alive) check();
        else finish(null);
      }, 1000);
      check();
    });
  };

  // Download targetPath unless it is already cached in the requested
  // tier. >50MB asks first, with Flutter's wording (office_viewer_page.dart:
  // "文件「${name}」体积为 ${formatBytes(size)}，是否立即下载到本地？").
  // tier "preview" (M5) is for transient render artifacts (the L1
  // companion PDF): they register in the L2 preview cache, never in the
  // offline library. tier "offline" is the default for files the user
  // asked to keep (L3/L4). A cached row of the other tier is NOT a hit:
  // a preview copy must not stand in for an offline download, and an
  // offline copy must not be silently returned for a preview request.
  const ensureDownloaded = async (
    targetPath: string,
    size: number,
    name: string,
    knownLocalPath?: string,
    tier: "offline" | "preview" = "offline",
  ): Promise<string | null> => {
    if (knownLocalPath) return knownLocalPath;
    try {
      const hit = await getCachedFile(targetPath);
      if (hit.tier === tier) return hit.localPath;
    } catch {
      // No cached row (or lookup failed): fall through to download; the
      // enqueue below surfaces the error.
    }
    if (size > LARGE_FILE_BYTES) {
      const ok = window.confirm(
        `文件「${name}」体积为 ${formatSize(size)}，是否立即下载到本地？`,
      );
      if (!ok) return null;
    }
    let taskId: string;
    try {
      taskId =
        tier === "preview"
          ? await downloadPreviewFile(targetPath)
          : await downloadFile(targetPath);
    } catch (err) {
      if (alive) showToast(err instanceof Error ? err.message : "下载失败");
      return null;
    }
    setProgress(0, "正在下载… 0%");
    const local = await waitForTask(taskId);
    if (local) setProgress(null, "下载完成");
    return local;
  };

  const load = (): void => {
    setProgress(null, "正在加载…");
    sections.innerHTML = "";
    const parent = parentOf(remotePath);
    const name = baseName(remotePath);
    void Catalog.listDirectory(parent, 1, 0)
      .then(async (res) => {
        if (!alive) return;
        const item: FsItem | undefined = res.items.find((it) => it.name === name);
        if (!item) {
          renderError("文件不存在：本地索引里找不到该文件");
          return;
        }
        if (item.isDir) {
          renderError("这是一个目录，不是 Office 文档");
          return;
        }
        if (!isOfficeDocument(item.name)) {
          renderError("该文件不是 Office 文档，Office 页不适用");
          return;
        }
        const byName = new Map(res.items.map((it) => [it.name, it]));

        // Office.Resolve is the only source of companionPdfPath (the
        // Catalog FsItem shape does not carry it). Until it is wired
        // the call rejects and companion stays unknown — L1 renders
        // muted, L3/L4 still work.
        let companion: string | null | undefined;
        let companionHas = Boolean(item.companionHas);
        let fileId = item.fileId ?? 0;
        let companionLocal = "";
        let localKnown = "";
        try {
          const r = await withTimeout(Office.resolve(remotePath), isWebRuntime() ? 25000 : 5000);
          if (!alive) return;
          companion = r.node.companionPdfPath ?? null;
          if (r.node.companionHas !== undefined) companionHas = Boolean(r.node.companionHas);
          if (r.node.fileId > 0) fileId = r.node.fileId;
          companionLocal = r.companionLocalPath || "";
          localKnown = r.localPath || "";
        } catch {
          companion = item.companionPublicPath ?? undefined;
        }
        if (!alive) return;

        sub.textContent = `${formatSize(item.size)} · ${subjectOf(remotePath)} · ${remotePath}`;
        renderSections(item, byName, companion, companionHas, fileId, companionLocal, localKnown);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        renderError(err instanceof Error ? err.message : "加载失败");
      });
  };

  const renderError = (message: string): void => {
    sections.innerHTML = "";
    setProgress(null, message);
    const el = document.createElement("div");
    el.className = "centered-state";
    const p = document.createElement("p");
    p.className = "muted";
    p.textContent = message;
    const back = document.createElement("button");
    back.type = "button";
    back.className = "btn";
    back.textContent = "返回上一页";
    back.addEventListener("click", () => navigate(getBackTarget(catalogUrl(parentOf(remotePath)))));
    const retry = document.createElement("button");
    retry.type = "button";
    retry.className = "btn";
    retry.textContent = "重试";
    retry.style.marginLeft = "8px";
    retry.addEventListener("click", load);
    el.append(p, back, retry);
    sections.appendChild(el);
  };

  const renderSections = (
    item: FsItem,
    byName: Map<string, FsItem>,
    companion: string | null | undefined,
    companionHas: boolean,
    fileId: number,
    companionLocal: string,
    localKnown: string,
  ): void => {
    sections.innerHTML = "";
    setProgress(null, localKnown ? "本地已有副本" : "");
    const subject = subjectOf(remotePath);
    const ext = extOf(item.name);
    const recordOpen = (): void => {
      void recordRecentOpen(remotePath, item.name, subject, item.size, ext).catch(() => undefined);
    };

    if (isWebRuntime()) {
      const preview = makeSection("在线阅读");
      preview.classList.add("office-preview-hero");
      if (!companion) {
        mutedLine(preview, companion === undefined ? "暂时无法检查预览。可以重试或下载原文件。" : "暂无在线预览。你仍可以下载原文件。");
        if (companion === undefined) actionButton(preview, "重试", load);
        return;
      }
      mutedLine(preview, "直接在资料库阅读，原始文件仍可下载。");
      const open = actionButton(preview, "预览", () => {
        if (busy) return;
        setBusy(true);
        open.textContent = "正在准备预览…";
        const name = baseName(companion);
        void ensureDownloaded(companion, byName.get(name)?.size ?? 0, name, companionLocal || undefined, "preview")
          .then((local) => {
            if (!alive) return;
            if (local) {
              recordOpen();
              navigate(pdfUrl(companion, remotePath));
            } else {
              open.textContent = "重试预览";
              setProgress(null, "暂时无法打开。你也可以下载原文件。");
            }
          })
          .finally(() => { if (alive) setBusy(false); });
      });
      return;
    }

    // ---- L1: companion PDF ----
    const l1 = makeSection("① 伴生 PDF 预览");
    if (companion) {
      const compName = baseName(companion);
      const generated = companion.startsWith("/dl/community/_preview/");
      mutedLine(l1, generated ? "服务端已生成伴生 PDF。" : `同目录有伴生 PDF：${compName}`);
      const compSize = byName.get(compName)?.size ?? 0;
      actionButton(l1, "用 PDF 预览打开", () => {
        if (busy) return;
        setBusy(true);
        void ensureDownloaded(companion, compSize, compName, companionLocal || undefined, "preview")
          .then((local) => {
            if (!alive) return;
            if (local) navigate(pdfUrl(companion, remotePath));
          })
          .finally(() => {
            if (alive) setBusy(false);
          });
      });
      mutedLine(l1, "在资料库 PDF 阅读器中打开。");
    } else if (companion === null) {
      mutedLine(l1, "同目录没有同名伴生 PDF（无 <文件名>.pdf / <去后缀名>.pdf），此级不可用。");
    } else {
      mutedLine(l1, "暂时无法核对伴生 PDF 状态，请重试。");
    }

    // ---- L2: kkFileView online preview (companion PDF capability) ----
    const l2 = makeSection("② 在线 kkFileView 预览");
    if (companionHas && fileId > 0) {
      mutedLine(l2, "服务端已生成伴生 PDF，可申请临时预览凭证并在 kkFileView 打开。");
      const l2Status = document.createElement("p");
      l2Status.className = "muted";
      actionButton(l2, "获取预览并打开 kkFileView", () => {
        if (busy) return;
        setBusy(true);
        l2Status.textContent = "正在请求预览凭证…";
        void Harness.previewFile(fileId)
          .then((res) => {
            if (!alive || !res) return;
            const kkUrl = buildKkFileViewUrl(res.url);
            l2Status.textContent = `预览有效期至 ${new Date(res.expiresAt * 1000).toLocaleString()}`;
            window.open(kkUrl, "_blank", "noopener,noreferrer");
          })
          .catch((err: unknown) => {
            if (!alive) return;
            const msg = err instanceof Error ? err.message : "预览凭证获取失败";
            l2Status.textContent = msg;
            showToast(msg);
          })
          .finally(() => {
            if (alive) setBusy(false);
          });
      });
      l2.appendChild(l2Status);
    } else {
      mutedLine(l2, companion === undefined ? "暂时无法核对在线预览状态。" : "暂无在线预览，可下载原文件并用你选的应用查看。");
    }

    // ---- L3: download + open locally ----
    const l3 = makeSection("③ 下载原文件并用本地办公软件打开");
    mutedLine(l3, "大于 50MB 下载前会先确认；打开后在系统列表里选择 WPS / Microsoft Office 等应用。");
    actionButton(l3, "下载并用本地办公软件打开", () => {
      if (busy) return;
      setBusy(true);
      void ensureDownloaded(remotePath, item.size, item.name, localKnown || undefined)
        .then(async (local) => {
          if (!alive || !local) return;
          try {
            await openFile(local);
            if (!alive) return;
            showToast("已唤起系统打开方式，请在列表中选择 WPS / Microsoft Office 等应用");
            recordOpen();
          } catch {
            if (!alive) return;
            setProgress(null, OPEN_FAILED_MESSAGE);
            showToast(OPEN_FAILED_MESSAGE);
          }
        })
        .finally(() => {
          if (alive) setBusy(false);
        });
    });

    // ---- L4: share the file ----
    const l4 = makeSection("④ 发送文件到其他应用");
    actionButton(l4, "发送文件到其他应用", () => {
      if (busy) return;
      setBusy(true);
      void ensureDownloaded(remotePath, item.size, item.name, localKnown || undefined)
        .then(async (local) => {
          if (!alive || !local) return;
          try {
            await openFile(local);
            if (!alive) return;
            showToast("已唤起系统分享，请选择目标应用");
          } catch (err) {
            if (!alive) return;
            showToast(err instanceof Error ? err.message : "分享失败");
          }
        })
        .finally(() => {
          if (alive) setBusy(false);
        });
    });
    mutedLine(
      l4,
      "只发送文件本身，不提供可分享的下载链接：收到的链接在浏览器里打不开（缺少 App 鉴权，镜像会返回 403）。",
    );

    const foot = document.createElement("p");
    foot.className = "muted";
    foot.textContent = "在线预览（L2）不可用是分站鉴权所致，不是网络问题。";
    sections.appendChild(foot);
  };

  load();

  return () => {
    alive = false;
  };
}
