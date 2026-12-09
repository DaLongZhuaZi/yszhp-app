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
  | { name: "search"; q: string }
  | { name: "downloads"; page: "downloads" }
  | { name: "uploads" }
  | { name: "library" }
  | { name: "login" }
  | { name: "settings" }
  | { name: "storage" }
  | { name: "pdf"; remote: string }
  | { name: "office"; remote: string };

export function parseHash(hash: string): Route {
  const raw = hash.startsWith("#") ? hash.slice(1) : hash;
  const [pathPart = "", queryPart] = raw.split("?");
  const params = new URLSearchParams(queryPart ?? "");
  if (pathPart === "/search") {
    return { name: "search", q: params.get("q") ?? "" };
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
  if (pathPart === "/storage") {
    return { name: "storage" };
  }
  if (pathPart === "/pdf") {
    return { name: "pdf", remote: params.get("remote") ?? "" };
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

export function searchUrl(q: string): string {
  return q === "" ? "#/search" : `#/search?q=${encodeURIComponent(q)}`;
}

export function pdfUrl(remotePath: string): string {
  return `#/pdf?remote=${encodeURIComponent(remotePath)}`;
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
  history.replaceState(null, "", hash);
}

export type RouteListener = (route: Route) => void;

/** Subscribe to route changes; the listener is called immediately with the current route. */
export function onRouteChange(listener: RouteListener): () => void {
  const handler = () => listener(parseHash(location.hash));
  window.addEventListener("hashchange", handler);
  handler();
  return () => window.removeEventListener("hashchange", handler);
}
