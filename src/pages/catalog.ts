import { pageHeader } from "../components/page-header";
// Catalog page: sidebar tree (root subjects) + file list.
// Reads only the local index via Catalog.listDirectory (M2: the source
// station is shut down, there is no remote listing any more). A
// revisited path renders its session cache at once; the index itself
// is refreshed only through the explicit "刷新索引" button, which
// calls Catalog.refreshDirectory (whole-index re-fetch + rebuild).
// The first visit shows skeleton rows. An empty local index at root
// shows the empty state + Retry (UI study §2.5); a genuinely empty
// subdirectory shows "这个目录是空的".
//
// File click (M4): PDF opens in the in-app pdf.js reader, Office
// documents in the four-level viewer; other files show their info as
// a toast. No fake open.
import { Catalog, Harness, type FsItem } from "../platform/bridge";
import { catalogUrl, navigate, officeUrl, pdfUrl } from "../router";
import { isOfficeDocument } from "./office-viewer";
import { createFileRow, formatSize, formatDate } from "../components/file-row";
import { showToast } from "../components/toast";
import { showLoginDialog } from "../components/login-dialog";
import { listFavorites, recordRecentOpen, toggleFavorite } from "../services/library";

// Session cache: path -> rows shown last time.
const cache = new Map<string, FsItem[]>();
let rootDirs: FsItem[] | null = null;
let rootLoad: Promise<FsItem[]> | null = null;

function childPath(parent: string, name: string): string {
  return parent === "/" ? `/${name}` : `${parent}/${name}`;
}

function segments(path: string): string[] {
  return path.split("/").filter(Boolean);
}

function extOf(name: string): string {
  const i = name.lastIndexOf(".");
  return i > 0 ? name.slice(i + 1).toLowerCase() : "";
}

function loadRootDirs(): Promise<FsItem[]> {
  if (rootDirs) return Promise.resolve(rootDirs);
  if (!rootLoad) {
    rootLoad = Catalog.listDirectory("/", 1, 0).then((res) => {
      rootDirs = res.items.filter((it) => it.isDir);
      return rootDirs;
    });
  }
  return rootLoad;
}

function skeleton(parent: HTMLElement, rows = 8): void {
  parent.innerHTML = "";
  for (let i = 0; i < rows; i++) {
    const bone = document.createElement("div");
    bone.className = "skeleton-row";
    bone.innerHTML = '<span class="bone bone-icon"></span><span class="bone" style="width: 62%"></span><span class="bone" style="width: 12%"></span>';
    parent.appendChild(bone);
  }
}

function emptyState(parent: HTMLElement, text: string, onRetry?: () => void): void {
  parent.innerHTML = "";
  const el = document.createElement("div");
  el.className = "centered-state";
  const p = document.createElement("p");
  p.className = "muted";
  p.textContent = text;
  el.appendChild(p);
  if (onRetry) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn";
    btn.textContent = "重试";
    btn.addEventListener("click", onRetry);
    el.appendChild(btn);
  }
  parent.appendChild(el);
}

function errorState(parent: HTMLElement, message: string, onRetry: () => void): void {
  parent.innerHTML = "";
  const el = document.createElement("div");
  el.className = "centered-state";
  const p = document.createElement("p");
  p.className = "muted";
  p.textContent = message || "加载失败";
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "btn";
  btn.textContent = "重试";
  btn.addEventListener("click", onRetry);
  el.append(p, btn);
  parent.appendChild(el);
}

export function renderCatalogPage(container: HTMLElement, path: string): () => void {
  let alive = true;
  container.innerHTML = "";

  const layout = document.createElement("div");
  layout.className = "catalog-layout";

  // ---- sidebar: root subjects ----
  const sidebar = document.createElement("aside");
  sidebar.className = "sidebar";
  const sideTitle = document.createElement("div");
  sideTitle.className = "sidebar-title";
  sideTitle.textContent = "学科";
  sidebar.appendChild(sideTitle);
  const sideList = document.createElement("div");
  sideList.className = "sidebar-list";
  sidebar.appendChild(sideList);
  layout.appendChild(sidebar);

  const activeSubject = segments(path)[0] ?? "";
  const renderSidebar = (dirs: FsItem[]) => {
    sideList.innerHTML = "";
    for (const d of dirs) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `sidebar-item${d.name === activeSubject ? " active" : ""}`;
      b.textContent = d.name;
      b.addEventListener("click", () => navigate(catalogUrl(childPath("/", d.name))));
      sideList.appendChild(b);
    }
    if (dirs.length === 0) {
      const p = document.createElement("p");
      p.className = "muted sidebar-empty";
      p.textContent = "暂无学科";
      sideList.appendChild(p);
    }
  };
  loadRootDirs()
    .then((dirs) => {
      if (alive) renderSidebar(dirs);
    })
    .catch(() => {
      if (!alive) return;
      sideList.innerHTML = "";
      const b = document.createElement("button");
      b.type = "button";
      b.className = "btn sidebar-retry";
      b.textContent = "侧栏加载失败，重试";
      b.addEventListener("click", () => {
        rootLoad = null;
        loadRootDirs()
          .then((dirs) => {
            if (alive) renderSidebar(dirs);
          })
          .catch(() => showToast("侧栏加载失败"));
      });
      sideList.appendChild(b);
    });

  // ---- main: breadcrumb + refresh + file list ----
  const main = document.createElement("section");
  main.className = "catalog-main";
  const crumbs = document.createElement("nav");
  crumbs.className = "crumbs";
  const home = document.createElement("button");
  home.type = "button";
  home.className = "crumb";
  home.textContent = "全部学科";
  home.addEventListener("click", () => navigate(catalogUrl("/")));
  crumbs.appendChild(home);
  const segs = segments(path);
  segs.forEach((seg, i) => {
    const sep = document.createElement("span");
    sep.className = "crumb-sep";
    sep.textContent = " / ";
    crumbs.appendChild(sep);
    const b = document.createElement("button");
    b.type = "button";
    b.className = "crumb";
    b.textContent = seg;
    const target = `/${segs.slice(0, i + 1).join("/")}`;
    if (i < segs.length - 1) {
      b.addEventListener("click", () => navigate(catalogUrl(target)));
    } else {
      b.disabled = true;
    }
    crumbs.appendChild(b);
  });
  main.appendChild(crumbs);

  const list = document.createElement("div");
  list.className = "file-list";
  main.appendChild(list);
  layout.appendChild(main);
  container.append(pageHeader("资料目录"), layout);

  // Favorite set for this page instance: one listFavorites call, not
  // one isFavorite per row. Stars paint once it resolves; a failed load
  // just leaves every star empty (☆) instead of breaking the list.
  const favorites = new Set<string>();
  void listFavorites()
    .then((favs) => {
      if (!alive) return;
      for (const f of favs) favorites.add(f.remotePath);
      for (const b of list.querySelectorAll<HTMLButtonElement>("[data-fav-for]")) {
        b.textContent = favorites.has(b.dataset.favFor ?? "") ? "★" : "☆";
      }
    })
    .catch(() => undefined);

  const renderRows = (items: FsItem[]) => {
    list.innerHTML = "";
    if (items.length === 0) {
      if (path === "/") {
        // Empty local index (nothing fetched yet, or fetch failed):
        // empty state + Retry, not a bare "empty directory".
        emptyState(list, "索引为空：尚未拉取到远程索引，请检查网络后重试", load);
      } else {
        emptyState(list, "这个目录是空的");
      }
      return;
    }
    items.forEach((it, i) => {
      const remotePath = childPath(path, it.name);
      // Subject is the top-level directory; at root a directory is its
      // own subject, a root file has none.
      const subject = segments(path)[0] ?? (it.isDir ? it.name : "");
      const row = createFileRow(
        {
          name: it.name,
          size: it.size,
          isDir: it.isDir,
          modified: it.modified,
          subtitle: it.isDir
            ? "文件夹"
            : [formatSize(it.size), formatDate(it.modified)].filter(Boolean).join(" · "),
        },
        {
          index: i,
          onClick: () => {
            if (it.isDir) {
              navigate(catalogUrl(childPath(path, it.name)));
            } else {
              // M4: PDF opens in the in-app pdf.js reader, Office
              // documents in the four-level viewer; both pages
              // record the recent open themselves on a successful
              // open. Other files stay info-only.
              if (extOf(it.name) === "pdf") {
                navigate(pdfUrl(remotePath));
              } else if (isOfficeDocument(it.name)) {
                navigate(officeUrl(remotePath));
              } else {
                void recordRecentOpen(
                  remotePath,
                  it.name,
                  subject,
                  it.size,
                  it.name.includes(".") ? (it.name.split(".").pop() ?? "").toLowerCase() : "",
                ).catch(() => undefined);
                showToast(
                  `${it.name} · ${formatSize(it.size)}${it.modified ? ` · ${formatDate(it.modified)}` : ""}（暂不支持打开此格式）`,
                );
              }
            }
          },
        },
      );
      // ★ button appended after the status column (file-row.ts is out
      // of this worker's scope, so the button is attached here, not in
      // the shared component). stopPropagation keeps it from opening
      // the file / directory underneath.
      const star = document.createElement("button");
      star.type = "button";
      star.className = "link-btn";
      star.style.cssText = "font-size:16px;padding:0 4px;";
      star.dataset.favFor = remotePath;
      star.textContent = favorites.has(remotePath) ? "★" : "☆";
      star.setAttribute("aria-label", favorites.has(remotePath) ? "取消收藏" : "收藏");
      star.addEventListener("click", (e) => {
        e.stopPropagation();
        void (async () => {
          try {
            if (it.fileId && it.fileId > 0) {
              const sess = await Harness.getSession();
              if (sess.mode === "authenticated") {
                const res = await Harness.toggleFavorite(it.fileId);
                if (!alive) return;
                const nowFav = Boolean(res?.favorited);
                if (nowFav) favorites.add(remotePath);
                else favorites.delete(remotePath);
                star.textContent = nowFav ? "★" : "☆";
                star.setAttribute("aria-label", nowFav ? "取消收藏" : "收藏");
                void toggleFavorite(remotePath, it.name, it.isDir, subject, it.size).catch(() => undefined);
                return;
              }
            }
            const nowFav = await toggleFavorite(remotePath, it.name, it.isDir, subject, it.size);
            if (!alive) return;
            if (nowFav) favorites.add(remotePath);
            else favorites.delete(remotePath);
            star.textContent = nowFav ? "★" : "☆";
            star.setAttribute("aria-label", nowFav ? "取消收藏" : "收藏");
          } catch (err: unknown) {
            if (!alive) return;
            showToast(err instanceof Error ? err.message : "收藏失败");
          }
        })();
      });
      row.appendChild(star);

      if (!it.isDir && it.fileId && it.fileId > 0) {
        const shareBtn = document.createElement("button");
        shareBtn.type = "button";
        shareBtn.className = "link-btn";
        shareBtn.style.cssText = "font-size:12px;padding:0 4px;";
        shareBtn.textContent = "分享";
        shareBtn.addEventListener("click", (e) => {
          e.stopPropagation();
          void (async () => {
            const sess = await Harness.getSession();
            if (sess.mode !== "authenticated") {
              await showLoginDialog("生成分享链接需要先登录。");
              return;
            }
            try {
              const cap = await Harness.shareFile(it.fileId!, 60);
              if (!cap) return;
              if (navigator.clipboard?.writeText) {
                await navigator.clipboard.writeText(cap.url).catch(() => undefined);
              }
              const exp = new Date(cap.expires_at * 1000).toLocaleString();
              showToast(`分享链接已复制（有效期至 ${exp}）：${cap.url}`);
            } catch (err: unknown) {
              showToast(err instanceof Error ? err.message : "分享失败");
            }
          })();
        });
        row.appendChild(shareBtn);

        const reportBtn = document.createElement("button");
        reportBtn.type = "button";
        reportBtn.className = "link-btn";
        reportBtn.style.cssText = "font-size:12px;padding:0 4px;";
        reportBtn.textContent = "举报";
        reportBtn.addEventListener("click", (e) => {
          e.stopPropagation();
          void (async () => {
            const sess = await Harness.getSession();
            if (sess.mode !== "authenticated") {
              await showLoginDialog("提交举报需要先登录。");
              return;
            }
            const reason = window.prompt(`请输入举报「${it.name}」的原因：`)?.trim();
            if (!reason) return;
            try {
              await Harness.reportFile(it.fileId!, reason);
              showToast("举报已提交，感谢反馈");
            } catch (err: unknown) {
              showToast(err instanceof Error ? err.message : "举报失败");
            }
          })();
        });
        row.appendChild(reportBtn);
      }

      list.appendChild(row);
    });
  };

  const load = () => {
    const cached = cache.get(path);
    if (cached) {
      // Local index only: show cache at once. No background refresh —
      // the index changes only via the explicit "刷新索引" action below.
      renderRows(cached);
      return;
    }
    skeleton(list);
    void Catalog.listDirectory(path, 1, 0)
      .then((res) => {
        if (!alive) return;
        cache.set(path, res.items);
        renderRows(res.items);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        errorState(
          list,
          err instanceof Error ? err.message : "目录加载失败",
          load,
        );
      });
  };

  // Manual index refresh: re-fetch the remote index and rebuild the
  // local store, then re-list this directory. Explicit user action
  // only — never automatic, never silent.
  const refreshBtn = document.createElement("button");
  refreshBtn.type = "button";
  refreshBtn.className = "btn refresh-index-btn";
  refreshBtn.textContent = "刷新索引";
  refreshBtn.addEventListener("click", () => {
    refreshBtn.disabled = true;
    void Catalog.refreshDirectory(path, 1, 0)
      .then((res) => {
        if (!alive) return;
        cache.set(path, res.items);
        if (path === "/") {
          rootDirs = null;
          rootLoad = null;
          void loadRootDirs().then((dirs) => {
            if (alive) renderSidebar(dirs);
          });
        }
        renderRows(res.items);
        showToast("索引已刷新");
      })
      .catch((err: unknown) => {
        if (!alive) return;
        showToast(err instanceof Error ? err.message : "索引刷新失败");
      })
      .finally(() => {
        refreshBtn.disabled = false;
      });
  });
  main.insertBefore(refreshBtn, list);

  load();

  return () => {
    alive = false;
  };
}
