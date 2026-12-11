interface SearchCard {
  name: string;
  kind: string;
  details: string[];
  preview: boolean;
  action?: { label: string; run: () => void };
  download?: HTMLButtonElement;
}

export function createSearchResult(item: SearchCard, observer: ResizeObserver | undefined): HTMLElement {
  const card = document.createElement("article");
  card.className = "file-row search-result";
  const kind = document.createElement("span");
  kind.className = "search-result-kind";
  kind.textContent = item.kind;

  const content = document.createElement("div");
  content.className = "search-result-content";
  const title = document.createElement(item.action ? "button" : "div");
  title.className = "search-result-title";
  title.title = item.name;
  if (title instanceof HTMLButtonElement && item.action) {
    title.type = "button";
    title.setAttribute("aria-label", `${item.action.label}：${item.name}`);
    title.onclick = item.action.run;
  }
  const name = document.createElement("span");
  name.textContent = item.name;
  title.append(name);
  const details = document.createElement("div");
  details.className = "search-result-meta";
  for (const detail of item.details.filter(Boolean)) {
    const part = document.createElement("span");
    part.textContent = detail;
    details.append(part);
  }
  if (item.preview) {
    const status = document.createElement("span");
    status.className = "search-result-preview";
    status.textContent = "可预览";
    details.append(status);
  }
  content.append(title, details);

  const actions = document.createElement("div");
  actions.className = "search-result-actions";
  const expand = document.createElement("button");
  expand.type = "button";
  expand.className = "search-title-expand";
  expand.textContent = "⌄";
  expand.title = "显示完整标题";
  expand.setAttribute("aria-label", "显示完整标题");
  expand.setAttribute("aria-expanded", "false");
  expand.onclick = () => {
    const open = card.classList.toggle("search-title-open");
    expand.setAttribute("aria-expanded", String(open));
    expand.setAttribute("aria-label", open ? "收起完整标题" : "显示完整标题");
    expand.title = open ? "收起完整标题" : "显示完整标题";
    expand.textContent = open ? "⌃" : "⌄";
  };
  actions.append(expand);
  if (item.action) {
    const open = document.createElement("button");
    open.type = "button";
    open.className = item.preview ? "option-btn search-result-primary" : "option-btn";
    open.textContent = item.action.label;
    open.onclick = item.action.run;
    actions.append(open);
  }
  if (item.download) actions.append(item.download);
  card.append(kind, content, actions);
  observer?.observe(title);
  // Engines without ResizeObserver can still expose the full title.
  if (!observer) card.classList.add("search-title-overflow");
  return card;
}

export function updateSearchTitle(title: HTMLElement): void {
  const card = title.closest<HTMLElement>(".search-result");
  const name = title.firstElementChild as HTMLElement | null;
  if (!card || !name || card.classList.contains("search-title-open")) return;
  const overflow = name.scrollWidth - title.clientWidth;
  card.classList.toggle("search-title-overflow", overflow > 1);
  title.style.setProperty("--title-shift", `${-Math.max(0, overflow)}px`);
  title.style.setProperty("--title-duration", `${Math.min(12, Math.max(3, overflow / 35 + 2))}s`);
}
