import { listTasks, onDownloadProgress } from "./services/download";
// App shell: bottom tab bar + route rendering + login gate + toast.
// Tabs: 目录 / 搜索 / 下载 / 离线库 / 设置 are live pages (M5 added
// settings). #/login is a standalone notice page (no tab): the source
// station is shut down, login is unavailable, and the page only says so.
import { navigate, onRouteChange, type Route } from "./router";
import { renderCatalogPage } from "./pages/catalog";
import { renderSearchPage } from "./pages/search";
import { renderDownloadsPage } from "./pages/downloads";
import { renderLibraryPage } from "./pages/library";
import { applySavedSettings } from "./services/preferences";
import { ensureLoggedIn } from "./components/login-dialog";
import { isWebRuntime } from "./platform/bridge";

const page = document.querySelector<HTMLElement>("#page")!;
const tabButtons = [...document.querySelectorAll<HTMLButtonElement>("#tabs button")];

const TAB_HASH: Record<string, string> = {
  catalog: "#/catalog",
  search: "#/search",
  downloads: "#/downloads",
  uploads: "#/uploads",
  library: "#/library",
  settings: "#/settings",
};

for (const tab of tabButtons) {
  tab.addEventListener("click", () => {
    const hash = TAB_HASH[tab.dataset.route ?? ""];
    if (hash) navigate(hash);
  });
}

if (isWebRuntime()) {
  const downloads = tabButtons.find((tab) => tab.dataset.route === "downloads")!;
  let timer: number | undefined;
  const updateDownloads = async () => {
    try {
      const active = (await listTasks()).filter((task) => task.status === "queued" || task.status === "running").length;
      downloads.dataset.count = active ? String(active) : "";
      downloads.setAttribute("aria-label", active ? `下载，${active} 项进行中` : "下载");
      if (active && timer === undefined) timer = window.setTimeout(() => {
        timer = undefined;
        void updateDownloads();
      }, 4000);
    } catch { /* Offline task storage may be unavailable. */ }
  };
  onDownloadProgress(() => {
    if (timer === undefined) timer = window.setTimeout(() => {
      timer = undefined;
      void updateDownloads();
    }, 300);
  });
  window.addEventListener("focus", () => void updateDownloads());
  void updateDownloads();
}

let cleanup: (() => void) | null = null;

function setActiveTab(route: Route): void {
  // Login, PDF reader and Office viewer have no tab: nothing is
  // marked active. Storage is a settings sub-page: it keeps the
  // settings tab active.
  const active =
    route.name === "catalog"
      ? "catalog"
      : route.name === "search"
        ? "search"
        : route.name === "downloads"
          ? "downloads"
          : route.name === "uploads"
            ? "uploads"
            : route.name === "library"
              ? "library"
              : route.name === "settings" || route.name === "storage" || route.name === "about"
                ? "settings"
                : "";
  for (const tab of tabButtons) {
    const selected = tab.dataset.route === active;
    tab.classList.toggle("active", selected);
    if (selected) tab.setAttribute("aria-current", "page");
    else tab.removeAttribute("aria-current");
  }
}

let navigation = 0;

type MountPage = () => () => void;

async function loadPage(id: number, route: Route, load: () => Promise<MountPage>): Promise<void> {
  const status = document.createElement("p");
  status.setAttribute("role", "status");
  status.textContent = "正在加载…";
  page.replaceChildren(status);
  try {
    const mount = await load();
    if (id === navigation) cleanup = mount();
  } catch {
    if (id !== navigation) return;
    status.textContent = "页面加载失败。";
    const retry = document.createElement("button");
    retry.type = "button";
    retry.textContent = "重试";
    retry.addEventListener("click", () => render(route));
    page.replaceChildren(status, retry);
  }
}

function render(route: Route): void {
  const id = ++navigation;
  cleanup?.();
  cleanup = null;
  setActiveTab(route);
  if (route.name === "catalog") {
    cleanup = renderCatalogPage(page, route.path);
  } else if (route.name === "search") {
    cleanup = renderSearchPage(page, route.q, route.subject);
  } else if (route.name === "downloads") {
    cleanup = renderDownloadsPage(page);
  } else if (route.name === "uploads") {
    void loadPage(id, route, () => import("./pages/uploads").then(({ renderUploadsPage }) => () => renderUploadsPage(page)));
  } else if (route.name === "library") {
    cleanup = renderLibraryPage(page);
  } else if (route.name === "login") {
    void loadPage(id, route, () => import("./pages/login").then(({ renderLoginPage }) => () => renderLoginPage(page)));
  } else if (route.name === "settings") {
    void loadPage(id, route, () => import("./pages/settings").then(({ renderSettingsPage }) => () => renderSettingsPage(page)));
  } else if (route.name === "releases") {
    void loadPage(id, route, () => import("./pages/releases").then(({ renderReleasesPage }) => () => renderReleasesPage(page)));
  } else if (route.name === "about") {
    void loadPage(id, route, () => import("./pages/about").then(({ renderAboutPage }) => () => renderAboutPage(page, route.doc)));
  } else if (route.name === "storage") {
    void loadPage(id, route, () => import("./pages/storage").then(({ renderStoragePage }) => () => renderStoragePage(page)));
  } else if (route.name === "pdf") {
    void loadPage(id, route, () => import("./pages/pdf-reader").then(({ renderPdfReaderPage }) => () => renderPdfReaderPage(page, route.remote, route.original, route.auto)));
  } else if (route.name === "office") {
    void loadPage(id, route, () => import("./pages/office-viewer").then(({ renderOfficeViewerPage }) => () => renderOfficeViewerPage(page, route.remote)));
  }
}

// Re-apply the stored settings (theme / L2 limit / mirror node) at
// startup. This is async (Preferences is a Go-side plugin), so the
// first paint may briefly use the system theme until it resolves;
// the settings page re-applies on mount as well.
void applySavedSettings();

onRouteChange(render);

// Login gate: no token on first launch, or Auth reporting re-login is
// needed, pops the login dialog. Rendering does not wait for it.
void ensureLoggedIn();

if (isWebRuntime() && typeof navigator !== "undefined" && "serviceWorker" in navigator) {
  void navigator.serviceWorker.register("./sw.js").catch(() => undefined);
}

if (!isWebRuntime()) void import("./components/native-update").then(({ watchNativeUpdates }) => watchNativeUpdates());

if (isWebRuntime()) void import("./services/web-update").then(({ watchWebUpdates }) => watchWebUpdates());
