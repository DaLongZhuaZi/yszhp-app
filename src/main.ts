// App shell: bottom tab bar + route rendering + login gate + toast.
// Tabs: 目录 / 搜索 / 下载 / 离线库 are live pages (M3 added library).
// 设置 is a placeholder page ("即将推出") until M5 — the 5-tab structure
// stays as plan §6 specifies, so the bar does not shift under the user.
// #/login is a standalone notice page (no tab): the source station is
// shut down, login is unavailable, and the page only says so.
import { navigate, onRouteChange, type Route } from "./router";
import { renderCatalogPage } from "./pages/catalog";
import { renderSearchPage } from "./pages/search";
import { renderDownloadsPage } from "./pages/downloads";
import { renderLibraryPage } from "./pages/library";
import { renderLoginPage } from "./pages/login";
import { renderPdfReaderPage } from "./pages/pdf-reader";
import { renderOfficeViewerPage } from "./pages/office-viewer";
import { ensureLoggedIn } from "./components/login-dialog";

const page = document.querySelector<HTMLElement>("#page")!;
const tabButtons = [...document.querySelectorAll<HTMLButtonElement>("#tabs button")];

const TAB_HASH: Record<string, string> = {
  catalog: "#/catalog",
  search: "#/search",
  downloads: "#/downloads",
  library: "#/library",
  settings: "#/settings",
};

const PLACEHOLDER: Record<string, { title: string; milestone: string }> = {
  settings: { title: "设置", milestone: "M5" },
};

for (const tab of tabButtons) {
  tab.addEventListener("click", () => {
    const hash = TAB_HASH[tab.dataset.route ?? ""];
    if (hash) navigate(hash);
  });
}

let cleanup: (() => void) | null = null;

function renderPlaceholder(name: keyof typeof PLACEHOLDER): void {
  const info = PLACEHOLDER[name];
  if (!info) return;
  page.innerHTML = "";
  const el = document.createElement("div");
  el.className = "centered-state placeholder-page";
  const h = document.createElement("h2");
  h.textContent = info.title;
  const p = document.createElement("p");
  p.className = "muted";
  p.textContent = `即将推出（${info.milestone}）`;
  el.append(h, p);
  page.appendChild(el);
}

function setActiveTab(route: Route): void {
  // Login, PDF reader and Office viewer have no tab: nothing is
  // marked active.
  const active =
    route.name === "catalog"
      ? "catalog"
      : route.name === "search"
        ? "search"
        : route.name === "downloads"
          ? "downloads"
          : route.name === "library"
            ? "library"
            : route.name === "login" ||
                route.name === "pdf" ||
                route.name === "office"
              ? ""
              : route.page;
  for (const tab of tabButtons) {
    tab.classList.toggle("active", tab.dataset.route === active);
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
  } else if (route.name === "library") {
    cleanup = renderLibraryPage(page);
  } else if (route.name === "login") {
    cleanup = renderLoginPage(page);
  } else if (route.name === "pdf") {
    cleanup = renderPdfReaderPage(page, route.remote);
  } else if (route.name === "office") {
    cleanup = renderOfficeViewerPage(page, route.remote);
  } else {
    renderPlaceholder(route.page);
  }
}

onRouteChange(render);

// Login gate: no token on first launch, or Auth reporting re-login is
// needed, pops the login dialog. Rendering does not wait for it.
void ensureLoggedIn();
