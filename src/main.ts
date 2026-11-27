// Minimal app shell: mount point + bottom tab bar + route placeholder.
// Pages land in later milestones (M1 catalog/search, M2 downloads,
// M3 library, M5 settings); no Go bindings are called here.

const routes = ["catalog", "search", "downloads", "library", "settings"] as const;
type Route = (typeof routes)[number];

const labels: Record<Route, string> = {
  catalog: "目录",
  search: "搜索",
  downloads: "下载",
  library: "离线库",
  settings: "设置",
};

const page = document.querySelector<HTMLElement>("#page")!;
const tabs = [...document.querySelectorAll<HTMLButtonElement>("#tabs button")];

function render(route: Route): void {
  page.textContent = `「${labels[route]}」页面占位`;
  for (const tab of tabs) {
    tab.classList.toggle("active", tab.dataset.route === route);
  }
}

for (const tab of tabs) {
  tab.addEventListener("click", () => render(tab.dataset.route as Route));
}

render("catalog");
