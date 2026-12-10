// App shell: bottom tab bar + route rendering + login gate + toast.
// Tabs: 目录 / 搜索 / 下载 / 离线库 / 设置 are live pages (M5 added
// settings). #/login is a standalone notice page (no tab): the source
// station is shut down, login is unavailable, and the page only says so.
import { navigate, onRouteChange, type Route } from "./router";
import { renderCatalogPage } from "./pages/catalog";
import { renderSearchPage } from "./pages/search";
import { renderDownloadsPage } from "./pages/downloads";
import { renderUploadsPage } from "./pages/uploads";
import { renderLibraryPage } from "./pages/library";
import { renderPdfReaderPage } from "./pages/pdf-reader";
import { renderOfficeViewerPage } from "./pages/office-viewer";
import { applySavedSettings, renderSettingsPage } from "./pages/settings";
import { renderStoragePage } from "./pages/storage";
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
              : route.name === "settings" || route.name === "storage"
                ? "settings"
                : "";
  for (const tab of tabButtons) {
    const selected = tab.dataset.route === active;
    tab.classList.toggle("active", selected);
    if (selected) tab.setAttribute("aria-current", "page");
    else tab.removeAttribute("aria-current");
  }
}

function render(route: Route): void {
  cleanup?.();
  cleanup = null;
  setActiveTab(route);
  if (route.name === "catalog") {
    cleanup = renderCatalogPage(page, route.path);
  } else if (route.name === "search") {
    cleanup = renderSearchPage(page, route.q);
  } else if (route.name === "downloads") {
    cleanup = renderDownloadsPage(page);
  } else if (route.name === "uploads") {
    cleanup = renderUploadsPage(page);
  } else if (route.name === "library") {
    cleanup = renderLibraryPage(page);
  } else if (route.name === "login") {
    let active = true;
    let unload: (() => void) | undefined;
    const loading = document.createElement("p");
    loading.className = "muted";
    loading.setAttribute("role", "status");
    loading.textContent = "正在加载账号页面…";
    page.replaceChildren(loading);
    cleanup = () => { active = false; unload?.(); };
    void import("./pages/login").then(({ renderLoginPage }) => {
      if (active) unload = renderLoginPage(page);
    }).catch(() => {
      if (active) loading.textContent = "账号页面加载失败，请刷新重试。";
    });
  } else if (route.name === "settings") {
    cleanup = renderSettingsPage(page);
  } else if (route.name === "storage") {
    cleanup = renderStoragePage(page);
  } else if (route.name === "pdf") {
    cleanup = renderPdfReaderPage(page, route.remote);
  } else if (route.name === "office") {
    cleanup = renderOfficeViewerPage(page, route.remote);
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
