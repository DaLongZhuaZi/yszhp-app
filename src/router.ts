// Hand-written hash router (no new dependency).
//
// Routes:
//   #/catalog?path=...  directory browsing (default; bare `#/` means root)
//   #/search?q=...      search results
//   #/downloads         download list (M2; real page, renderDownloadsPage)
//   #/login             login-unavailable notice (M2; no tab, renderLoginPage)
//   #/library           offline library (M3; real page, renderLibraryPage)
//   #/settings          settings page (M5, renderSettingsPage)
//   #/storage           storage management (M5; settings sub-page, no tab)

export type Route =
  | { name: "catalog"; path: string }
  | { name: "search"; q: string; subject: string }
  | { name: "downloads"; page: "downloads" }
  | { name: "uploads" }
  | { name: "library" }
  | { name: "login" }
  | { name: "settings" }
  | { name: "storage" }
  | { name: "about"; doc: string }
  | { name: "releases" }
  | { name: "pdf"; remote: string; original?: string; auto?: boolean }
  | { name: "office"; remote: string };

export function parseHash(hash: string): Route {
  const raw = hash.startsWith("#") ? hash.slice(1) : hash;
  const [pathPart = "", queryPart] = raw.split("?");
  const params = new URLSearchParams(queryPart ?? "");
  if (pathPart === "/search") {
    return { name: "search", q: params.get("q") ?? "", subject: params.get("subject") ?? "" };
  }
  if (pathPart === "/downloads") {
    return { name: "downloads", page: "downloads" };
  }
  if (pathPart === "/uploads") {
    return { name: "uploads" };
  }
  if (pathPart === "/library") {
    return { name: "library" };
  }
  if (pathPart === "/login") {
    return { name: "login" };
  }
  if (pathPart === "/settings") {
    return { name: "settings" };
  }
  if (pathPart === "/releases") return { name: "releases" };
  if (pathPart === "/about") return { name: "about", doc: params.get("doc") ?? "terms" };
  if (pathPart === "/storage") {
    return { name: "storage" };
  }
  if (pathPart === "/pdf") {
    return { name: "pdf", remote: params.get("remote") ?? "", original: params.get("original") || undefined, auto: params.get("read") === "1" };
  }
  if (pathPart === "/office") {
    return { name: "office", remote: params.get("remote") ?? "" };
  }
  // Default: catalog. Bare `#/` and `#/catalog` both mean root.
  return { name: "catalog", path: params.get("path") ?? "/" };
}

export function catalogUrl(path: string): string {
  return path === "/" ? "#/catalog" : `#/catalog?path=${encodeURIComponent(path)}`;
}

export function searchUrl(q: string, subject = ""): string {
  const query = new URLSearchParams();
  if (q) query.set("q", q);
  if (subject) query.set("subject", subject);
  return query.size ? "#/search?" + query : "#/search";
}

export function pdfUrl(remotePath: string, original?: string, auto = false): string {
  return `#/pdf?remote=${encodeURIComponent(remotePath)}` + (original ? `&original=${encodeURIComponent(original)}` : "") + (auto ? "&read=1" : "");
}

export function officeUrl(remotePath: string): string {
  return `#/office?remote=${encodeURIComponent(remotePath)}`;
}

export function navigate(hash: string): void {
  if (location.hash === hash) {
    // Same hash (e.g. re-clicking the active tab): still re-render.
    window.dispatchEvent(new HashChangeEvent("hashchange"));
    return;
  }
  location.hash = hash;
}

/** Update the hash without firing a route re-render (e.g. typing in search). */
export function replaceHash(hash: string): void {
  history.replaceState(history.state, "", hash);
  currentRouteHash = currentHashString();
}

const scrollByHash = new Map<string, number>();
try {
  const key = "yszhp:web-update-scroll";
  const saved = JSON.parse(sessionStorage.getItem(key) || "null");
  if (saved && typeof saved.hash === "string" && Number.isFinite(saved.y) && saved.y >= 0) {
    scrollByHash.set(saved.hash || "#/catalog", saved.y);
  }
  sessionStorage.removeItem(key);
} catch { /* Storage is optional. */ }
const catalogPageByPath = new Map<string, number>();
let lastMainHash = "#/catalog";
let currentRouteHash = "";

function isSubpageRoute(route: Route): boolean {
  return route.name === "pdf" || route.name === "office" || route.name === "storage" || route.name === "login";
}

export function currentHashString(): string {
  return location.hash || "#/catalog";
}

export function saveCurrentScroll(): void {
  if (!currentRouteHash) return;
  scrollByHash.set(currentRouteHash, window.scrollY || 0);
}

export function restoreRouteScroll(hash = currentHashString()): void {
  const y = scrollByHash.get(hash);
  if (typeof y === "number" && y > 0) {
    requestAnimationFrame(() => window.scrollTo(0, y));
  } else {
    requestAnimationFrame(() => window.scrollTo(0, 0));
  }
}

export function saveCatalogPage(path: string, page: number): void {
  if (page >= 1) catalogPageByPath.set(path || "/", page);
}

export function getCatalogPage(path: string): number {
  return catalogPageByPath.get(path || "/") ?? 1;
}

export function getBackTarget(fallback: string): string {
  return lastMainHash || fallback;
}

export type RouteListener = (route: Route) => void;

/** Subscribe to route changes; the listener is called immediately with the current route. */
export function onRouteChange(listener: RouteListener): () => void {
  const handler = () => {
    saveCurrentScroll();
    const prevHash = currentRouteHash;
    const nextHash = currentHashString();
    const nextRoute = parseHash(nextHash);
    if (prevHash) {
      const prevRoute = parseHash(prevHash);
      if (!isSubpageRoute(prevRoute)) {
        lastMainHash = prevHash;
      }
    }
    currentRouteHash = nextHash;
    listener(nextRoute);
  };
  window.addEventListener("hashchange", handler);
  handler();
  return () => window.removeEventListener("hashchange", handler);
}
