import { originalFileButton } from "../components/original-file";
import { isWebRuntime } from "../platform/bridge";
import { pageHeader } from "../components/page-header";
// Search page: debounced search box -> Search.searchLocal (local
// SQLite/FTS index only, M2). Remote search is dead with the source
// station: there is no fallback any more, and zero local hits just
// show the empty state. Results use file-row; clicking one jumps to
// its containing directory. Errors show the centered error state +
// Retry (UI study §2.5).
//
// Search history (20 entries, key `search_history`, FIFO, latest first)
// lives in the Preferences plugin through the System binding (Go-side
// only, M0.5 verified); see internal/system/preferences.go.
import { Catalog, Search, System, type SearchResultItem } from "../platform/bridge";
import { catalogUrl, navigate, officeUrl, pdfUrl, replaceHash, restoreRouteScroll, searchUrl } from "../router";
import { isOfficeDocument } from "../services/office-type";
import { formatSize } from "../components/file-row";
import { createSearchResult, updateSearchTitle } from "../components/search-result";
import { createSearchBox } from "../components/search-box";
import { showToast } from "../components/toast";

const HISTORY_KEY = "search_history";
const HISTORY_LIMIT = 20;

async function loadHistory(): Promise<string[]> {
  try {
    const raw = await System.getSetting(HISTORY_KEY);
    if (!raw) return [];
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((x): x is string => typeof x === "string") : [];
  } catch {
    return [];
  }
}

async function saveHistory(items: string[]): Promise<void> {
  try {
    await System.setSetting(HISTORY_KEY, JSON.stringify(items.slice(0, HISTORY_LIMIT)));
  } catch {
    // History is best-effort; a failed write must not break search.
  }
}

/** Prepend q (deduped), evict the oldest past the 20-item cap. */
async function recordHistory(q: string): Promise<string[]> {
  const next = [q, ...(await loadHistory()).filter((x) => x !== q)].slice(0, HISTORY_LIMIT);
  await saveHistory(next);
  return next;
}

function parentPath(path: string): string {
  const i = path.lastIndexOf("/");
  return i <= 0 ? "/" : path.slice(0, i);
}

function extOf(name: string): string {
  const i = name.lastIndexOf(".");
  return i > 0 ? name.slice(i + 1).toLowerCase() : "";
}

function skeleton(parent: HTMLElement, rows = 6): void {
  parent.innerHTML = "";
  for (let i = 0; i < rows; i++) {
    const bone = document.createElement("div");
    bone.className = "skeleton-row";
    bone.innerHTML = '<span class="bone bone-icon"></span><span class="bone" style="width: 62%"></span><span class="bone" style="width: 12%"></span>';
    parent.appendChild(bone);
  }
}

export function renderSearchPage(container: HTMLElement, initialQ: string, initialSubject = ""): () => void {
  let alive = true;
  let seq = 0;
  container.innerHTML = "";

  const page = document.createElement("div");
  page.className = "search-page";
  page.append(pageHeader("搜索资料"));

  const results = document.createElement("div");
  results.className = "file-list search-results";
  const titleObserver = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver((entries) => {
    for (const { target } of entries) if (target instanceof HTMLElement) updateSearchTitle(target);
  });
  const resultsSummary = document.createElement("p");
  resultsSummary.className = "search-results-summary muted";
  resultsSummary.setAttribute("role", "status");

  const historyWrap = document.createElement("div");
  historyWrap.className = "history-wrap";

  const renderHistory = async () => {
    const items = await loadHistory();
    if (!alive) return;
    historyWrap.innerHTML = "";
    if (items.length === 0) {
      const p = document.createElement("p");
      p.className = "muted";
      p.textContent = "输入关键词开始搜索";
      historyWrap.appendChild(p);
      return;
    }
    const head = document.createElement("div");
    head.className = "history-head";
    const title = document.createElement("span");
    title.textContent = "搜索历史";
    const clear = document.createElement("button");
    clear.type = "button";
    clear.className = "link-btn";
    clear.textContent = "清除";
    clear.addEventListener("click", () => {
      void saveHistory([]).then(() => {
        if (alive) void renderHistory();
      });
    });
    head.append(title, clear);
    historyWrap.appendChild(head);
    const list = document.createElement("div");
    list.className = "history-list";
    for (const q of items) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "history-chip";
      b.textContent = q;
      b.addEventListener("click", () => {
        box.setValue(q);
        void doSearch(q);
      });
      list.appendChild(b);
    }
    historyWrap.appendChild(list);
  };

  const renderItems = (items: SearchResultItem[]) => {
    titleObserver?.disconnect();
    results.innerHTML = "";
    resultsSummary.textContent = items.length ? (items.length === 100 ? "显示前 100 条结果" : `${items.length} 条结果`) : "";
    if (items.length === 0) {
      const el = document.createElement("div");
      el.className = "centered-state";
      const p = document.createElement("p");
      p.className = "muted";
      p.textContent = "没有找到相关资料。试试更短的关键词。";
      el.appendChild(p);
      if (subject) {
        const clear = document.createElement("button");
        clear.type = "button";
        clear.className = "option-btn";
        clear.textContent = "搜索全部学科";
        clear.onclick = () => {
          subjectMenu.value = "";
          subjectMenu.dispatchEvent(new Event("change"));
        };
        el.append(clear);
      }
      results.appendChild(el);
      return;
    }
    const entries = document.createDocumentFragment();
    for (const it of items) {
      const ext = extOf(it.name);
      const office = isOfficeDocument(it.name);
      const hasPreview = ext === "pdf" || office && "companionAvailable" in it && it.companionAvailable === true;
      const download = !it.isDir && isWebRuntime() ? originalFileButton(it.path, it.name, undefined, true) : undefined;
      const action = it.isDir
        ? { label: "打开目录", run: () => navigate(catalogUrl(it.path)) }
        : ext === "pdf"
          ? { label: "预览", run: () => navigate(pdfUrl(it.path, undefined, isWebRuntime() && it.size <= 50 * 1024 * 1024)) }
          : office
            ? { label: hasPreview ? "预览" : "查看", run: () => navigate(officeUrl(it.path)) }
            : download ? undefined : { label: "打开目录", run: () => navigate(catalogUrl(parentPath(it.path))) };
      entries.append(createSearchResult({
        name: it.name,
        kind: it.isDir ? "目录" : ext.toUpperCase() || "文件",
        details: [it.subject, it.isDir ? "" : formatSize(it.size)],
        preview: hasPreview,
        action,
        download,
      }, titleObserver));
    }
    results.append(entries);
  };

  const renderError = (message: string, retry: () => void) => {
    results.innerHTML = "";
    const el = document.createElement("div");
    el.className = "centered-state";
    const p = document.createElement("p");
    p.className = "muted";
    p.textContent = message || "搜索失败";
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn";
    btn.textContent = "重试";
    btn.addEventListener("click", retry);
    el.append(p, btn);
    results.appendChild(el);
  };

  let subject = initialSubject;
  const doSearch = async (q: string) => {
    const query = q.trim();
    const mySeq = ++seq;
    historyWrap.innerHTML = "";
    titleObserver?.disconnect();
    resultsSummary.textContent = "";
    if (query === "") {
      results.innerHTML = "";
      await renderHistory();
      return;
    }
    skeleton(results);
    try {
      // Local index only (M2): no remote fallback exists any more.
      const local = await Search.searchLocal(query, subject, false, 100);
      if (!alive || mySeq !== seq) return;
      renderItems(local);
      restoreRouteScroll();
      void recordHistory(query).catch(() => undefined);
    } catch (err) {
      if (!alive || mySeq !== seq) return;
      renderError(err instanceof Error ? err.message : "搜索失败", () => void doSearch(query));
    }
  };

  const box = createSearchBox({
    placeholder: "输入文件名或关键词…",
    initialValue: initialQ,
    onSearch: (q) => {
      replaceHash(searchUrl(q, subject));
      void doSearch(q);
    },
  });
  const subjectMenu = document.createElement("select");
  subjectMenu.className = "ui-select";
  subjectMenu.setAttribute("aria-label", "搜索范围");
  subjectMenu.add(new Option("全部学科", ""));
  if (subject) subjectMenu.add(new Option(subject, subject, true, true));
  subjectMenu.disabled = true;
  subjectMenu.onchange = () => {
    subject = subjectMenu.value;
    const query = box.element.querySelector("input")?.value ?? "";
    replaceHash(searchUrl(query, subject));
    void doSearch(query);
  };
  void Catalog.listDirectory("/", 1, 0).then(({ items }) => {
    if (!alive) return;
    const subjects = items.filter((item) => item.isDir).map((item) => item.name);
    if (subject && !subjects.includes(subject)) subjects.unshift(subject);
    subjectMenu.replaceChildren(new Option("全部学科", ""), ...subjects.map((name) => new Option(name, name)));
    subjectMenu.value = subject;
    subjectMenu.disabled = subjectMenu.options.length < 2;
    // An initial search may have run before the local index was ready.
    const currentQuery = box.element.querySelector("input")?.value ?? "";
    if (initialQ && currentQuery.trim() === initialQ.trim()) void doSearch(currentQuery);
  }).catch(() => undefined);
  const controls = document.createElement("div");
  controls.className = "search-controls";
  controls.append(box.element, subjectMenu);
  page.appendChild(controls);

  const hint = document.createElement("p");
  hint.className = "muted search-hint";
  hint.textContent = "找不到资料时，可换个关键词或刷新目录。";
  page.appendChild(hint);

  page.append(historyWrap, resultsSummary);
  page.appendChild(results);
  container.appendChild(page);

  if (initialQ.trim() !== "") {
    void doSearch(initialQ);
  } else {
    void renderHistory().catch(() => showToast("搜索历史读取失败"));
  }

  return () => {
    alive = false;
    titleObserver?.disconnect();
  };
}
