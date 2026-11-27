// Catalog page: sidebar tree (root subjects) + file list.
// Lazy load per path via Catalog.listDirectory; SWR with a session cache:
// a revisited path renders its cached rows at once, then
// Catalog.refreshDirectory silently refreshes that single layer in the
// background (plan §4: SWR single-layer refresh). The first visit shows
// skeleton rows. Empty directories show the empty state; load failure
// shows the centered error state + Retry (UI study §2.5).
//
// File click is info-only in M1 (no reader until M4): it shows the file
// info (name + size) as a toast. No fake open.
import { Catalog, type FsItem } from "../mygo";
import { catalogUrl, navigate } from "../router";
import { createFileRow, formatSize, formatDate } from "../components/file-row";
import { showToast } from "../components/toast";
import { isAuthError, showLoginDialog } from "../components/login-dialog";

// Session SWR cache: path -> rows shown last time.
const cache = new Map<string, FsItem[]>();
let rootDirs: FsItem[] | null = null;
let rootLoad: Promise<FsItem[]> | null = null;

function childPath(parent: string, name: string): string {
  return parent === "/" ? `/${name}` : `${parent}/${name}`;
}

function segments(path: string): string[] {
  return path.split("/").filter(Boolean);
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

function emptyState(parent: HTMLElement, text: string): void {
  parent.innerHTML = "";
  const el = document.createElement("div");
  el.className = "centered-state";
  el.innerHTML = `<p class="muted">${text}</p>`;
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

  // ---- main: breadcrumb + file list ----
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
  container.appendChild(layout);

  const renderRows = (items: FsItem[]) => {
    list.innerHTML = "";
    if (items.length === 0) {
      emptyState(list, "这个目录是空的");
      return;
    }
    items.forEach((it, i) => {
      list.appendChild(
        createFileRow(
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
                // M1: no reader yet (M4). Show file info only.
                showToast(
                  `${it.name} · ${formatSize(it.size)}${it.modified ? ` · ${formatDate(it.modified)}` : ""}（阅读器 M4）`,
                );
              }
            },
          },
        ),
      );
    });
  };

  const handleError = (err: unknown) => {
    if (isAuthError(err)) void showLoginDialog("登录已过期，请重新登录");
  };

  const load = () => {
    const cached = cache.get(path);
    if (cached) {
      // SWR: show cache at once, refresh one layer in the background.
      renderRows(cached);
      void Catalog.refreshDirectory(path, 1, 0)
        .then((res) => {
          if (!alive) return;
          cache.set(path, res.items);
          renderRows(res.items);
        })
        .catch((err: unknown) => {
          if (!alive) return;
          handleError(err);
          showToast("刷新失败，已显示缓存内容");
        });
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
        handleError(err);
        errorState(
          list,
          err instanceof Error ? err.message : "目录加载失败",
          load,
        );
      });
  };

  load();

  return () => {
    alive = false;
  };
}
