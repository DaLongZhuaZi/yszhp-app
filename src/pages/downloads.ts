import { originalFileButton } from "../components/original-file";
import { isWebRuntime } from "../platform/bridge";
import { pageHeader } from "../components/page-header";
// Downloads page: task list with inline progress bars + pause / resume /
// cancel per task (plan §5 downloads_page: a task-row list, each row with
// file name + progress bar + status + actions; mobile keeps the bar and
// the actions always visible, no hover-only key actions).
//
// Live updates come from two sources: the download-progress event (bar
// moves between polls) and a 1s ListTasks poll (authoritative status;
// a missed event can never strand the UI). Progress-bar styling is
// inline here on purpose: src/style.css is outside the M2 download
// worker's file scope, so no classes are added there.
//
// Wiring (coordinator, main.ts): route.name === "downloads" should call
// renderDownloadsPage(page) instead of the placeholder.
import {
  STATUS_LABEL,
  cancelTask,
  listTasks,
  onDownloadProgress,
  pauseTask,
  resumeTask,
  type DownloadProgress,
  type DownloadTask,
} from "../services/download";
import { navigate, officeUrl, pdfUrl } from "../router";
import { isOfficeDocument } from "../services/office-type";
import { formatSize } from "../components/file-row";
import { showToast } from "../components/toast";

function progressText(t: DownloadTask): string {
  if (t.expectedSize > 0) {
    return `${formatSize(t.downloadedBytes)} / ${formatSize(t.expectedSize)}`;
  }
  return `${formatSize(t.downloadedBytes)} / 未知大小`;
}

export function renderDownloadsPage(container: HTMLElement): () => void {
  let alive = true;
  container.innerHTML = "";

  const wrap = document.createElement("div");
  wrap.className = "search-page";
  wrap.append(pageHeader("下载任务"));
  const list = document.createElement("div");
  list.className = "file-list";
  wrap.appendChild(list);
  container.appendChild(wrap);

  // Latest progress frame per task (for the live bar between polls).
  const latest = new Map<string, DownloadProgress>();
  const seenSeq = new Map<string, number>();

  const applyProgressToRow = (p: DownloadProgress): void => {
    const row = list.querySelector<HTMLElement>(`[data-task-id="${CSS.escape(p.taskId)}"]`);
    if (!row) return;
    const fill = row.querySelector<HTMLElement>(".dl-fill");
    const bytes = row.querySelector<HTMLElement>(".dl-bytes");
    if (fill && p.expectedSize > 0) {
      fill.style.width = `${Math.min(100, (p.downloadedBytes / p.expectedSize) * 100)}%`;
    }
    if (bytes) {
      bytes.textContent =
        p.expectedSize > 0
          ? `${formatSize(p.downloadedBytes)} / ${formatSize(p.expectedSize)} · ${Math.floor(Math.min(1, p.downloadedBytes / p.expectedSize) * 100)}%`
          : `${formatSize(p.downloadedBytes)} / 未知大小`;
    }
  };

  const unsubscribe = onDownloadProgress((p) => {
    if (!alive) return;
    const last = seenSeq.get(p.taskId) ?? -1;
    if (p.seq <= last) return; // drop stale / duplicate frames
    seenSeq.set(p.taskId, p.seq);
    latest.set(p.taskId, p);
    applyProgressToRow(p);
  });

  const actionButton = (
    label: string,
    fn: (taskId: string) => Promise<void>,
    taskId: string,
    failMsg: string,
  ): HTMLButtonElement => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "link-btn";
    b.textContent = label;
    b.addEventListener("click", (e) => {
      e.stopPropagation();
      void fn(taskId)
        .then(() => void refresh())
        .catch((err: unknown) => showToast(err instanceof Error ? err.message : failMsg));
    });
    return b;
  };

  const renderRows = (tasks: DownloadTask[]): void => {
    list.innerHTML = "";
    if (tasks.length === 0) {
      const el = document.createElement("div");
      el.className = "centered-state";
      const p = document.createElement("p");
      p.className = "muted";
      p.textContent = "暂无下载任务";
      el.appendChild(p);
      list.appendChild(el);
      return;
    }
    tasks.forEach((t, i) => {
      const row = document.createElement("div");
      row.className = "file-row";
      row.dataset.taskId = t.id;
      if (i < 10) {
        row.style.setProperty("--i", String(i));
        row.classList.add("row-enter");
      }

      const icon = document.createElement("span");
      icon.className = "file-row-icon";
      icon.textContent = "↓";
      row.appendChild(icon);

      const body = document.createElement("span");
      body.className = "file-row-body";
      const title = document.createElement("span");
      title.className = "file-row-title";
      title.textContent = t.fileName;
      body.appendChild(title);

      const sub = document.createElement("span");
      sub.className = "file-row-subtitle";
      const live = latest.get(t.id);
      const dl = live ? live.downloadedBytes : t.downloadedBytes;
      const exp = live ? live.expectedSize : t.expectedSize;
      sub.textContent = `${STATUS_LABEL[t.status as keyof typeof STATUS_LABEL] ?? t.status}${t.errorMessage && t.status === "failed" ? ` · ${t.errorMessage}` : ""}`;
      body.appendChild(sub);

      // Progress bar (inline styles; style.css is out of scope for M2).
      const bar = document.createElement("div");
      bar.style.cssText =
        "height:6px;border-radius:3px;background:var(--hover);overflow:hidden;margin-top:6px;";
      const fill = document.createElement("div");
      fill.className = "dl-fill";
      const ratio = exp > 0 ? Math.min(1, dl / exp) : 0;
      fill.style.cssText = `height:100%;background:var(--accent);border-radius:3px;width:${ratio * 100}%;transition:width 120ms ease-out;`;
      bar.appendChild(fill);
      body.appendChild(bar);

      const bytes = document.createElement("span");
      bytes.className = "file-row-subtitle dl-bytes";
      bytes.textContent =
        exp > 0
          ? `${formatSize(dl)} / ${formatSize(exp)} · ${Math.floor(ratio * 100)}%`
          : `${formatSize(dl)} / 未知大小`;
      body.appendChild(bytes);
      row.appendChild(body);

      const actions = document.createElement("span");
      actions.className = "file-row-status";
      actions.style.cssText = "display:flex;gap:2px;align-items:center;";
      if (t.status === "running") {
        actions.append(
          actionButton("暂停", pauseTask, t.id, "暂停失败"),
          actionButton("取消", cancelTask, t.id, "取消失败"),
        );
      } else if (t.status === "queued") {
        actions.append(actionButton("取消", cancelTask, t.id, "取消失败"));
      } else if (t.status === "paused" || t.status === "failed") {
        actions.append(
          actionButton("继续", resumeTask, t.id, "继续失败"),
          actionButton("取消", cancelTask, t.id, "取消失败"),
        );
      } else {
        // completed / canceled: no actions; show the size instead.
        const s = document.createElement("span");
        s.textContent = progressText(t);
        actions.appendChild(s);
      }
      // Completed rows offer both their in-app reader and the original file.
      if (t.status === "completed") {
        if (isWebRuntime()) actions.append(originalFileButton(t.remotePath, t.fileName, t.localPath, true));
        row.style.cursor = "pointer";
        row.addEventListener("click", () => {
          if (!alive) return;
          const i = t.fileName.lastIndexOf(".");
          const ext = i > 0 ? t.fileName.slice(i + 1).toLowerCase() : "";
          if (ext === "pdf") {
            navigate(pdfUrl(t.remotePath));
          } else if (isOfficeDocument(t.fileName)) {
            navigate(officeUrl(t.remotePath));
          } else {
            showToast("暂不支持打开此格式");
          }
        });
      }
      row.appendChild(actions);
      list.appendChild(row);
    });
  };

  const errorState = (message: string, onRetry: () => void): void => {
    list.innerHTML = "";
    const el = document.createElement("div");
    el.className = "centered-state";
    const p = document.createElement("p");
    p.className = "muted";
    p.textContent = message || "下载列表加载失败";
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn";
    btn.textContent = "重试";
    btn.addEventListener("click", onRetry);
    el.append(p, btn);
    list.appendChild(el);
  };

  const refresh = (): void => {
    void listTasks()
      .then((tasks) => {
        if (alive) renderRows(tasks);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        errorState(err instanceof Error ? err.message : "下载列表加载失败", refresh);
      });
  };

  refresh();
  // 1s poll while the page is alive: authoritative status; the event
  // stream only moves the bar between polls.
  const timer = window.setInterval(() => {
    if (alive) refresh();
  }, 1000);

  return () => {
    alive = false;
    window.clearInterval(timer);
    unsubscribe();
  };
}
