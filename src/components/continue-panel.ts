import { navigate, officeUrl, pdfUrl } from "../router";
import { listTasks } from "../services/download";
import { listRecent } from "../services/library";
import { isOfficeDocument } from "../services/office-type";
import { webReading } from "../services/web-reading";

export function continuePanel(): HTMLElement {
  const panel = document.createElement("section");
  panel.className = "continue-panel surface";
  panel.hidden = true;
  const heading = document.createElement("h2");
  heading.textContent = "接着上次";
  const actions = document.createElement("div");
  actions.className = "continue-actions";
  panel.append(heading, actions);
  const add = (name: string, detail: string, target: string) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "continue-action";
    const label = document.createElement("strong");
    label.textContent = name;
    const hint = document.createElement("span");
    hint.textContent = detail;
    button.append(label, hint);
    button.onclick = () => navigate(target);
    actions.append(button);
    panel.hidden = false;
  };
  const recent = webReading();
  if (recent.length) {
    for (const item of recent) {
      add(item.original.split("/").pop() || "文档", `继续阅读 · 第 ${item.page} 页`, pdfUrl(item.path, item.original, true));
    }
  } else {
    void listRecent(6).then((items) => {
      if (!panel.isConnected) return;
      for (const item of items.filter((r) => !r.remotePath.startsWith("/dl/community/_preview/") &&
        (r.ext === "pdf" || isOfficeDocument(r.name))).slice(0, 3)) {
        add(item.name, item.lastPage ? `继续阅读 · 第 ${item.lastPage} 页` : "继续阅读",
          item.ext === "pdf" ? pdfUrl(item.remotePath, undefined, true) : officeUrl(item.remotePath));
      }
    }).catch(() => undefined);
  }
  void listTasks().then((tasks) => {
    if (!panel.isConnected) return;
    const count = tasks.filter((t) => ["queued", "running", "paused", "failed"].includes(t.status)).length;
    if (count) add("未完成下载", `${count} 个任务 · 查看或继续`, "#/downloads");
  }).catch(() => undefined);
  return panel;
}
