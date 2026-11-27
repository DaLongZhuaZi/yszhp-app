// Search page: debounced search box -> Search.searchLocal; when local
// hits are 0, Search.searchRemote is the fallback and the results are
// labelled "远程结果". Results use file-row; clicking one jumps to its
// containing directory. Empty results show the empty state, errors show
// the centered error state + Retry (UI study §2.5).
//
// Search history (20 entries, key `search_history`, FIFO, latest first)
// lives in the Preferences plugin through the System binding (Go-side
// only, M0.5 verified); see internal/system/preferences.go.
import { Search, System, type SearchResultItem } from "../mygo";
import { catalogUrl, navigate, replaceHash, searchUrl } from "../router";
import { createFileRow, formatSize } from "../components/file-row";
import { createSearchBox } from "../components/search-box";
import { showToast } from "../components/toast";
import { isAuthError, showLoginDialog } from "../components/login-dialog";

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

function skeleton(parent: HTMLElement, rows = 6): void {
  parent.innerHTML = "";
  for (let i = 0; i < rows; i++) {
    const bone = document.createElement("div");
    bone.className = "skeleton-row";
    bone.innerHTML = '<span class="bone bone-icon"></span><span class="bone" style="width: 62%"></span><span class="bone" style="width: 12%"></span>';
    parent.appendChild(bone);
  }
}

export function renderSearchPage(container: HTMLElement, initialQ: string): () => void {
  let alive = true;
  let seq = 0;
  container.innerHTML = "";

  const page = document.createElement("div");
  page.className = "search-page";

  const results = document.createElement("div");
  results.className = "file-list";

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

  const renderItems = (items: SearchResultItem[], remote: boolean) => {
    results.innerHTML = "";
    if (items.length === 0) {
      const el = document.createElement("div");
      el.className = "centered-state";
      const p = document.createElement("p");
      p.className = "muted";
      p.textContent = "没有找到相关结果";
      el.appendChild(p);
      results.appendChild(el);
      return;
    }
    if (remote) {
      const tag = document.createElement("p");
      tag.className = "remote-tag";
      tag.textContent = "远程结果（本地无命中）";
      results.appendChild(tag);
    }
    items.forEach((it, i) => {
      results.appendChild(
        createFileRow(
          {
            name: it.name,
            size: it.size,
            isDir: it.isDir,
            subtitle: remote
              ? `远程结果${it.isDir ? " · 文件夹" : ` · ${formatSize(it.size)}`}`
              : undefined,
          },
          {
            index: i,
            onClick: () => navigate(catalogUrl(parentPath(it.path))),
          },
        ),
      );
    });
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

  const doSearch = async (q: string) => {
    const query = q.trim();
    historyWrap.innerHTML = "";
    if (query === "") {
      results.innerHTML = "";
      await renderHistory();
      return;
    }
    const mySeq = ++seq;
    skeleton(results);
    try {
      const local = await Search.searchLocal(query, "", false, 100);
      if (!alive || mySeq !== seq) return;
      if (local.length > 0) {
        renderItems(local, false);
        void recordHistory(query).catch(() => undefined);
        return;
      }
      // Local 0 hits: remote fallback.
      const remote = await Search.searchRemote(query, "/", 1, 50);
      if (!alive || mySeq !== seq) return;
      renderItems(remote, true);
      void recordHistory(query).catch(() => undefined);
    } catch (err) {
      if (!alive || mySeq !== seq) return;
      if (isAuthError(err)) void showLoginDialog("登录已过期，请重新登录");
      renderError(err instanceof Error ? err.message : "搜索失败", () => void doSearch(query));
    }
  };

  const box = createSearchBox({
    placeholder: "搜索文件、学科…",
    initialValue: initialQ,
    onSearch: (q) => {
      replaceHash(searchUrl(q));
      void doSearch(q);
    },
  });
  page.appendChild(box.element);

  const hint = document.createElement("p");
  hint.className = "muted search-hint";
  hint.textContent = "本地优先搜索；本地无结果时自动尝试远程搜索";
  page.appendChild(hint);

  page.appendChild(historyWrap);
  page.appendChild(results);
  container.appendChild(page);

  if (initialQ.trim() !== "") {
    void doSearch(initialQ);
  } else {
    void renderHistory().catch(() => showToast("搜索历史读取失败"));
  }

  return () => {
    alive = false;
  };
}
