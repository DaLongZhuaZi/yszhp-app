import { originalFileButton } from "../components/original-file";
import { isWebRuntime } from "../platform/bridge";
import { pageHeader } from "../components/page-header";
// Library page: offline files from Library.listOffline, storage info,
// in-library search (Search.searchLocal with onlyOffline=true), subject
// filter chips, recent opens, and favorite stars.
//
// Rows reuse the trackRow pattern (createFileRow). A row with
// remoteHasUpdate shows a "有更新" badge in the status column — the
// remote file changed, the old local copy is kept, nothing is deleted
// automatically (plan §5). Clicking a downloaded PDF opens it in the
// in-app pdf.js reader (M4, #/pdf); clicking a downloaded Office
// document opens the four-level viewer (M4, #/office). Both pages
// record the recent open themselves on a successful open. There is
// no page info from the system reader, so no reading progress is
// invented — the "读到第 X/Y 页" line only ever comes from listRecent,
// i.e. from progress a reader actually reported.
//
// Empty / error states use the centered-state + Retry mode from the
// downloads page. Subject chips reuse the catalog's source: the root
// directory listing (Catalog.listDirectory("/", 1, 0), dirs only).
import { Catalog, Search } from "../platform/bridge";
import { navigate, officeUrl, pdfUrl } from "../router";
import { isOfficeDocument } from "../services/office-type";
import { createFileRow, formatDate, formatSize } from "../components/file-row";
import { createSearchBox } from "../components/search-box";
import { showToast } from "../components/toast";
import {
  enforceLimit,
  getStorageInfo,
  listFavorites,
  listOffline,
  listRecent,
  toggleFavorite,
  type CachedFile,
  type RecentItem,
  type StorageInfo,
} from "../services/library";

// Plan §5 storage: L2 low-disk threshold is 2 GiB; below it the page
// offers cleanup instead of silently filling the disk.
const LOW_FREE_BYTES = 2 * 1024 * 1024 * 1024;

function baseName(remotePath: string): string {
  const i = remotePath.lastIndexOf("/");
  return i >= 0 ? remotePath.slice(i + 1) : remotePath;
}

function extOf(name: string): string {
  const i = name.lastIndexOf(".");
  return i > 0 ? name.slice(i + 1).toLowerCase() : "";
}

function subjectOf(remotePath: string): string {
  const segs = remotePath.split("/").filter(Boolean);
  return segs.length > 1 ? (segs[0] ?? "") : "";
}

function isPdf(name: string): boolean {
  return extOf(name) === "pdf";
}

export function renderLibraryPage(container: HTMLElement): () => void {
  let alive = true;
  let seq = 0;
  container.innerHTML = "";

  const page = document.createElement("div");
  page.className = "search-page";
  page.append(pageHeader("离线库"));

  // ---- storage bar (top) ----
  const storageBar = document.createElement("div");
  storageBar.className = "surface storage-summary";
  page.appendChild(storageBar);

  const loadStorage = () => {
    void getStorageInfo()
      .then((info: StorageInfo) => {
        if (!alive) return;
        storageBar.innerHTML = "";
        const text = document.createElement("span");
        text.textContent =
          `离线占用 ${formatSize(info.offlineBytes)} · ${info.offlineCount} 个文件` +
          ` · 上限 ${formatSize(info.limitBytes)} · 可用 ${formatSize(info.freeBytes)}`;
        storageBar.appendChild(text);
        if (info.freeBytes < LOW_FREE_BYTES) {
          const warn = document.createElement("span");
          warn.textContent = " · 可用空间不足，建议清理预览缓存";
          storageBar.appendChild(warn);
          const btn = document.createElement("button");
          btn.type = "button";
          btn.className = "link-btn";
          btn.textContent = "清理预览缓存";
          btn.addEventListener("click", () => {
            btn.disabled = true;
            void enforceLimit()
              .then((freedBytes) => {
                if (!alive) return;
                showToast(freedBytes > 0 ? `已释放 ${formatSize(freedBytes)} 预览缓存` : "没有可清理的预览缓存");
                loadStorage();
              })
              .catch((err: unknown) => {
                if (!alive) return;
                showToast(err instanceof Error ? err.message : "清理失败");
              })
              .finally(() => {
                btn.disabled = false;
              });
          });
          storageBar.appendChild(document.createTextNode(" "));
          storageBar.appendChild(btn);
        }
      })
      .catch(() => {
        if (!alive) return;
        storageBar.textContent = "存储信息读取失败";
      });
  };

  // ---- subject filter chips ----
  const chips = document.createElement("div");
  chips.className = "history-list";
  chips.style.cssText = "margin-bottom:10px;";
  page.appendChild(chips);
  let subject = "";

  const renderChips = (subjects: string[]) => {
    chips.innerHTML = "";
    for (const s of ["", ...subjects]) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `history-chip${s === subject ? " active" : ""}`;
      b.textContent = s === "" ? "全部" : s;
      b.addEventListener("click", () => {
        subject = s;
        box.setValue("");
        renderChips(subjects);
        void loadFiles();
      });
      chips.appendChild(b);
    }
  };
  void Catalog.listDirectory("/", 1, 0)
    .then((res) => {
      if (!alive) return;
      renderChips(res.items.filter((it) => it.isDir).map((it) => it.name));
    })
    .catch(() => {
      if (alive) renderChips([]);
    });

  // ---- in-library search ----
  const box = createSearchBox({
    placeholder: "在离线库中搜索…",
    onSearch: (q) => {
      void doSearch(q);
    },
  });
  page.appendChild(box.element);
  const hint = document.createElement("p");
  hint.className = "muted search-hint";
  hint.textContent = "仅搜索已下载文件";
  page.appendChild(hint);

  // ---- recent opens ----
  const recentWrap = document.createElement("div");
  page.appendChild(recentWrap);

  // ---- file list ----
  const list = document.createElement("div");
  list.className = "file-list";
  page.appendChild(list);
  container.appendChild(page);

  // Favorite set, loaded once per list load (one call, not N).
  let favorites = new Set<string>();

  const starButton = (
    remotePath: string,
    name: string,
    isDir: boolean,
    fileSubject: string,
    size: number,
  ): HTMLButtonElement => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "link-btn";
    b.style.cssText = "font-size:16px;padding:0 4px;";
    const paint = () => {
      b.textContent = favorites.has(remotePath) ? "★" : "☆";
    };
    paint();
    b.addEventListener("click", (e) => {
      e.stopPropagation();
      void toggleFavorite(remotePath, name, isDir, fileSubject, size)
        .then((nowFav) => {
          if (!alive) return;
          if (nowFav) favorites.add(remotePath);
          else favorites.delete(remotePath);
          paint();
        })
        .catch((err: unknown) => {
          if (!alive) return;
          showToast(err instanceof Error ? err.message : "收藏失败");
        });
    });
    return b;
  };

  const openDownloaded = (f: { remotePath: string; localPath: string; name: string; size: number }) => {
    // M4: PDF opens in the in-app pdf.js reader, Office documents in
    // the four-level viewer. Both pages record the recent open
    // themselves on a successful open, so nothing is recorded here.
    // (localPath/size arrive from the caller but the pages resolve
    // the file through Reader.Prepare / Office.Resolve instead.)
    if (isPdf(f.name)) {
      navigate(pdfUrl(f.remotePath));
      return;
    }
    if (isOfficeDocument(f.name)) {
      navigate(officeUrl(f.remotePath));
      return;
    }
    showToast("暂不支持打开此格式");
  };

  const renderRows = (files: CachedFile[]) => {
    list.innerHTML = "";
    if (files.length === 0) {
      const el = document.createElement("div");
      el.className = "centered-state";
      const p = document.createElement("p");
      p.className = "muted";
      p.textContent = subject === "" ? "离线库是空的：还没有下载过文件" : `「${subject}」还没有已下载文件`;
      el.appendChild(p);
      list.appendChild(el);
      return;
    }
    files.forEach((f, i) => {
      const name = baseName(f.remotePath);
      const row = createFileRow(
        {
          name,
          size: f.sizeBytes,
          isDir: false,
          subtitle: [
            formatSize(f.sizeBytes),
            f.subject || subjectOf(f.remotePath),
            f.lastAccessedAt > 0 ? formatDate(new Date(f.lastAccessedAt).toISOString()) : "",
          ]
            .filter(Boolean)
            .join(" · "),
        },
        {
          index: i,
          status: f.remoteHasUpdate ? "有更新" : undefined,
          onClick: () => openDownloaded({ remotePath: f.remotePath, localPath: f.localPath, name, size: f.sizeBytes }),
        },
      );
      row.appendChild(starButton(f.remotePath, name, false, f.subject || subjectOf(f.remotePath), f.sizeBytes));
      if (isWebRuntime()) row.append(originalFileButton(f.remotePath, name, f.localPath, true));
      list.appendChild(row);
    });
  };

  const errorState = (message: string, onRetry: () => void): void => {
    list.innerHTML = "";
    const el = document.createElement("div");
    el.className = "centered-state";
    const p = document.createElement("p");
    p.className = "muted";
    p.textContent = message || "离线库加载失败";
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn";
    btn.textContent = "重试";
    btn.addEventListener("click", onRetry);
    el.append(p, btn);
    list.appendChild(el);
  };

  const loadFiles = async (): Promise<void> => {
    const mySeq = ++seq;
    try {
      const [files, favs] = await Promise.all([listOffline(subject), listFavorites()]);
      if (!alive || mySeq !== seq) return;
      favorites = new Set(favs.map((f) => f.remotePath));
      renderRows(files);
    } catch (err) {
      if (!alive || mySeq !== seq) return;
      errorState(err instanceof Error ? err.message : "离线库加载失败", () => void loadFiles());
    }
  };

  const loadRecent = () => {
    void listRecent(10)
      .then((items: RecentItem[]) => {
        if (!alive) return;
        recentWrap.innerHTML = "";
        if (items.length === 0) return;
        const head = document.createElement("div");
        head.className = "history-head";
        const title = document.createElement("span");
        title.textContent = "最近浏览";
        head.appendChild(title);
        recentWrap.appendChild(head);
        const rlist = document.createElement("div");
        rlist.className = "file-list";
        items.forEach((it, i) => {
          const row = createFileRow(
            {
              name: it.name,
              size: it.size,
              isDir: false,
              subtitle: [
                it.subject,
                it.totalPages > 0 ? `读到第 ${it.lastPage}/${it.totalPages} 页` : "",
                it.lastOpenedAt > 0 ? formatDate(new Date(it.lastOpenedAt).toISOString()) : "",
              ]
                .filter(Boolean)
                .join(" · "),
            },
            {
              index: i,
              onClick: () => {
                // Recent rows carry no localPath, so resolve the file
                // through the offline list before opening it.
                void listOffline("")
                  .then((files) => {
                    if (!alive) return;
                    const f = files.find((x) => x.remotePath === it.remotePath);
                    if (!f) {
                      showToast("该文件已不在离线库中");
                      return;
                    }
                    openDownloaded({ remotePath: f.remotePath, localPath: f.localPath, name: it.name, size: f.sizeBytes });
                  })
                  .catch(() => {
                    if (alive) showToast("打开失败");
                  });
              },
            },
          );
          rlist.appendChild(row);
        });
        recentWrap.appendChild(rlist);
      })
      .catch(() => {
        // Recent is best-effort; a failed load must not break the page.
      });
  };

  const doSearch = async (q: string): Promise<void> => {
    const query = q.trim();
    if (query === "") {
      await loadFiles();
      return;
    }
    const mySeq = ++seq;
    try {
      // Same call shape as the search page, but onlyOffline=true:
      // the library search is a filter over the offline scope, not a
      // second FTS index (plan §5).
      const hits = await Search.searchLocal(query, subject, true, 100);
      if (!alive || mySeq !== seq) return;
      // SearchResultItem has no localPath/remoteHasUpdate, so map the
      // hits back onto the offline list for opening.
      const files = await listOffline(subject);
      if (!alive || mySeq !== seq) return;
      const byPath = new Map(files.map((f) => [f.remotePath, f]));
      favorites = new Set((await listFavorites()).map((f) => f.remotePath));
      if (!alive || mySeq !== seq) return;
      renderRows(hits.map((h) => byPath.get(h.path)).filter((f): f is CachedFile => f !== undefined));
    } catch (err) {
      if (!alive || mySeq !== seq) return;
      errorState(err instanceof Error ? err.message : "搜索失败", () => void doSearch(query));
    }
  };

  loadStorage();
  void loadFiles();
  loadRecent();

  return () => {
    alive = false;
  };
}
