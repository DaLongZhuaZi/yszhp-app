import { isWebRuntime } from "../platform/bridge";
import { continuePanel } from "../components/continue-panel";
import { originalFileButton } from "../components/original-file";
import { pageHeader } from "../components/page-header";
// Catalog page: sidebar tree (root subjects) + file list.
// Reads only the local index via Catalog.listDirectory (M2: the source
// station is shut down, there is no remote listing any more). A
// revisited path reads the current local page; the index itself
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
import { catalogUrl, getCatalogPage, navigate, officeUrl, pdfUrl, restoreRouteScroll, saveCatalogPage } from "../router";
import { isOfficeDocument } from "../services/office-type";
import { createFileRow, formatSize, formatDate } from "../components/file-row";
import { showToast } from "../components/toast";
import { showLoginDialog } from "../components/login-dialog";
import { listFavorites, recordRecentOpen, toggleFavorite } from "../services/library";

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
      const folders = res.items.filter((it) => it.isDir);
      if (folders.length > 0) rootDirs = folders;
      return folders;
    }).finally(() => {
      if (!rootDirs) rootLoad = null;
    });
  }
  return rootLoad;
}

function openReportDialog(fileName: string): Promise<string | null> {
  return new Promise((resolve) => {
    const overlay = document.createElement("div");
    overlay.className = "dialog-overlay";
    const dialog = document.createElement("div");
    dialog.className = "dialog";
    dialog.setAttribute("role", "dialog");
    dialog.setAttribute("aria-label", "提交举报");

    const title = document.createElement("h2");
    title.textContent = "举报资料";
    const desc = document.createElement("p");
    desc.className = "muted";
    desc.textContent = `请说明举报「${fileName}」的原因：`;

    const input = document.createElement("textarea");
    input.placeholder = "例如：内容损坏、排版错误或不符合规范";
    input.rows = 3;
    input.style.cssText = "width:100%;padding:8px;border-radius:8px;border:1px solid var(--hairline);background:var(--bg);box-sizing:border-box;margin:8px 0;font:inherit;color:inherit;";

    const actions = document.createElement("div");
    actions.style.cssText = "display:flex;gap:8px;justify-content:flex-end;margin-top:8px;";
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "option-btn";
    cancelBtn.textContent = "取消";
    const okBtn = document.createElement("button");
    okBtn.type = "button";
    okBtn.className = "btn";
    okBtn.textContent = "提交举报";

    const close = (val: string | null) => {
      overlay.remove();
      resolve(val);
    };
    cancelBtn.addEventListener("click", () => close(null));
    okBtn.addEventListener("click", () => {
      const text = input.value.trim();
      if (!text) {
        showToast("请输入举报原因");
        input.focus();
        return;
      }
      close(text);
    });
    actions.append(cancelBtn, okBtn);
    dialog.append(title, desc, input, actions);
    overlay.appendChild(dialog);
    document.body.appendChild(overlay);
    input.focus();
  });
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
  const subjectMenu = document.createElement("select");
  subjectMenu.className = "ui-select catalog-subject-select";
  subjectMenu.setAttribute("aria-label", "选择学科");
  subjectMenu.disabled = true;
  subjectMenu.add(new Option("正在加载学科…", ""));
  subjectMenu.onchange = () => navigate(catalogUrl(subjectMenu.value ? childPath("/", subjectMenu.value) : "/"));
  sidebar.append(subjectMenu, sideList);
  layout.appendChild(sidebar);

  const activeSubject = segments(path)[0] ?? "";
  const renderSidebar = (dirs: FsItem[]) => {
    sideList.innerHTML = "";
    subjectMenu.replaceChildren(new Option("全部学科", ""));
    for (const d of dirs) subjectMenu.add(new Option(d.name, d.name));
    subjectMenu.value = activeSubject;
    subjectMenu.disabled = dirs.length === 0;
    sidebar.classList.remove("catalog-subject-error");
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
      b.textContent = "重试加载学科";
      sidebar.classList.add("catalog-subject-error");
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
  const heading = pageHeader("资料目录");
  if (isWebRuntime() && path === "/") {
    const releasePage = document.createElement("a");
    releasePage.className = "link-btn";
    releasePage.href = "#/releases";
    releasePage.textContent = "下载客户端";
    heading.classList.add("section-heading");
    heading.append(releasePage);
  }
  container.append(heading);
  if (path === "/") container.append(continuePanel());
  container.append(layout);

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

  // The startup index sync runs in a Go goroutine and may finish after
  // this page's first read of the local store. While the root listing is
  // empty, poll the local store (never the network) every 3s, up to 30
  // times (the sync's own timeout is 90s), and render once rows appear.
  let pollTimer: number | undefined;
  let pollCount = 0;
  const startEmptyPoll = () => {
    if (pollTimer !== undefined || pollCount >= 30 || !alive) return;
    pollTimer = window.setTimeout(() => {
      pollTimer = undefined;
      pollCount++;
      if (!alive) return;
      void Catalog.listDirectory(path, 1, pageSize)
        .then((res) => {
          if (!alive) return;
          if (res.items.length > 0) {
            if (busy) { startEmptyPoll(); return; }
            total = res.total;
            currentPage = 1;
            saveCatalogPage(path, 1);
            updateControls();
            rootDirs = null;
            rootLoad = null;
            void loadRootDirs().then((dirs) => {
              if (alive) renderSidebar(dirs);
            });
            renderRows(res.items);
          } else {
            startEmptyPoll();
          }
        })
        .catch(() => startEmptyPoll());
    }, 3000);
  };

  const renderRows = (items: FsItem[]) => {
    list.innerHTML = "";
    if (items.length === 0) {
      if (path === "/") {
        // Empty local index (nothing fetched yet, or fetch failed):
        // empty state + Retry, not a bare "empty directory". The page
        // keeps polling the local store in case the startup sync is
        // still running.
        emptyState(list, "索引为空：正在等待远程索引，也可检查网络后重试", () => void load(1, false, true));
        startEmptyPoll();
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
      if (!it.isDir) row.append(originalFileButton(remotePath, it.name, undefined, true));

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
            const reason = await openReportDialog(it.name);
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

  const pageSize = 40;
  let currentPage = getCatalogPage(path);
  let total = 0;
  let busy = false;
  const controls = document.createElement("nav");
  controls.setAttribute("aria-label", "目录分页");
  const previous = document.createElement("button");
  const next = document.createElement("button");
  const summary = document.createElement("span");
  summary.setAttribute("aria-live", "polite");
  for (const button of [previous, next]) {
    button.type = "button";
    button.className = "btn";
  }
  previous.textContent = "上一页";
  next.textContent = "下一页";
  controls.append(previous, summary, next);
  main.appendChild(controls);

  const refreshBtn = document.createElement("button");
  refreshBtn.type = "button";
  refreshBtn.className = "btn refresh-index-btn";
  refreshBtn.textContent = "刷新索引";
  main.insertBefore(refreshBtn, list);

  function updateControls(): void {
    const pages = Math.max(1, Math.ceil(total / pageSize));
    summary.textContent = `第 ${currentPage} / ${pages} 页`;
    previous.disabled = busy || currentPage <= 1;
    next.disabled = busy || currentPage >= pages;
    refreshBtn.disabled = busy;
    // 保留焦点，避免最后一页或第一页的按钮从 DOM 中消失。
    controls.hidden = pages === 1;
  }

  async function load(target = 1, refresh = false, initial = false): Promise<void> {
    if (busy || !alive) return;
    busy = true;
    updateControls();
    list.setAttribute("aria-busy", "true");
    if (initial) skeleton(list);
    try {
      let res = refresh
        ? await Catalog.refreshDirectory(path, 1, pageSize)
        : await Catalog.listDirectory(path, target, pageSize);
      // 索引更新可能缩短目录，回到现在有效的最后一页。
      const last = Math.max(1, Math.ceil(res.total / pageSize));
      if (target > last) {
        target = last;
        res = await Catalog.listDirectory(path, target, pageSize);
      }
      if (!alive) return;
      currentPage = target;
      saveCatalogPage(path, target);
      total = res.total;
      renderRows(res.items);
      if (initial) restoreRouteScroll();
      if (refresh) {
        rootDirs = null;
        rootLoad = null;
        void loadRootDirs().then((dirs) => {
          if (alive) renderSidebar(dirs);
        }).catch(() => undefined);
        showToast("索引已刷新");
      }
    } catch (err: unknown) {
      if (!alive) return;
      const message = err instanceof Error ? err.message : "目录加载失败";
      if (initial) errorState(list, message, () => void load(1, false, true));
      else showToast(message);
    } finally {
      if (alive) {
        busy = false;
        list.removeAttribute("aria-busy");
        updateControls();
      }
    }
  }

  previous.addEventListener("click", () => void load(currentPage - 1));
  next.addEventListener("click", () => void load(currentPage + 1));
  refreshBtn.addEventListener("click", () => void load(1, true));
  void load(currentPage, false, true);

  return () => {
    alive = false;
    if (pollTimer !== undefined) window.clearTimeout(pollTimer);
  };
}
