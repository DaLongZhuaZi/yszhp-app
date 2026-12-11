import { isWebRuntime } from "../platform/bridge";
import { showToast } from "./toast";
import { downloadFile, getTask } from "../services/download";
import { getCachedFile, openFile } from "../services/library";

const pending = new Map<string, Promise<string>>();

async function locateOriginal(path: string): Promise<string> {
  const cached = await getCachedFile(path).catch(() => undefined);
  if (cached?.localPath) return cached.localPath;
  const id = await downloadFile(path);
  for (;;) {
    const task = await getTask(id);
    if (task.status === "completed") return task.localPath;
    if (["failed", "paused", "canceled"].includes(task.status)) {
      throw new Error(task.errorMessage || "下载未完成，请在下载任务中继续。");
    }
    await new Promise((resolve) => window.setTimeout(resolve, 500));
  }
}

export function originalFileButton(path: string, name: string, localPath?: string, compact = false): HTMLButtonElement {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "option-btn original-file";
  const label = compact ? "下载" : "下载原文件";
  button.textContent = label;
  button.title = "下载原文件，用你选择的应用打开";
  button.setAttribute("aria-label", `下载原文件：${name}`);
  button.addEventListener("click", async (event) => {
    event.stopPropagation();
    if (button.disabled) return;
    button.disabled = true;
    button.textContent = "正在准备…";
    try {
      let task = pending.get(path);
      if (!task) {
        task = (localPath ? Promise.resolve(localPath) : locateOriginal(path)).finally(() => pending.delete(path));
        pending.set(path, task);
      }
      await openFile(await task);
      showToast(isWebRuntime() ? "原文件已交给浏览器下载。" : "原文件已保存，已交给系统打开。");
    } catch (error) {
      showToast(error instanceof Error ? error.message : "无法下载原文件，请重试。");
    } finally {
      button.textContent = label;
      button.disabled = false;
    }
  });
  return button;
}
