// Download service: thin frontend facade over the Go Mirror binding.
//
// NOTE (coordinator step): this file imports Mirror / events /
// DownloadTask / DownloadProgress from ../mygo, which only exist after
// main.go binds the Mirror service and `mygo generate` regenerates
// src/mygo.ts (Go methods Download/Pause/Resume/Cancel/ListTasks/GetTask
// -> mirror.download/pause/resume/cancel/listTasks/getTask; the
// "download-progress" event -> events.downloadProgress). Do not hand-edit
// src/mygo.ts; regenerate it.
//
// Progress arrives two ways and the page uses both: the
// download-progress event (250ms throttled, live bar updates) and a 1s
// ListTasks poll (authoritative status; a missed event can never strand
// the UI).
import { Mirror, events, type DownloadProgress, type DownloadTask } from "../platform/bridge";

export type { DownloadTask, DownloadProgress };

export const DOWNLOAD_STATUSES = [
  "queued",
  "running",
  "paused",
  "completed",
  "failed",
  "canceled",
] as const;

export type DownloadStatus = (typeof DOWNLOAD_STATUSES)[number];

export const STATUS_LABEL: Record<DownloadStatus, string> = {
  queued: "排队中",
  running: "下载中",
  paused: "已暂停",
  completed: "已完成",
  failed: "失败",
  canceled: "已取消",
};

/** Enqueue a download of remotePath (e.g. "中文类/复习资料/x.pdf"). */
export function downloadFile(remotePath: string): Promise<string> {
  return Mirror.download(remotePath);
}

/**
 * Enqueue a preview-tier download (M5): transient render artifacts such
 * as companion PDFs. Same transport as downloadFile; registers in the
 * preview tier (L2, LRU-evictable) on completion, never in the offline
 * library. Use it for files the user did not ask to keep.
 */
export function downloadPreviewFile(remotePath: string): Promise<string> {
  return Mirror.downloadPreview(remotePath);
}

export function pauseTask(taskId: string): Promise<void> {
  return Mirror.pause(taskId);
}

/**
 * Pause every pausable task (queued/running/failed); resolves to the
 * number of tasks moved to paused. M5 storage-full handling: the
 * storage page calls this when the vault volume is below the
 * storage-full threshold; completed/canceled tasks are untouched and
 * paused tasks stay resumable.
 */
export function pauseAllTasks(): Promise<number> {
  return Mirror.pauseAll();
}

export function resumeTask(taskId: string): Promise<void> {
  return Mirror.resume(taskId);
}

export function cancelTask(taskId: string): Promise<void> {
  return Mirror.cancel(taskId);
}

export function listTasks(): Promise<DownloadTask[]> {
  return Mirror.listTasks();
}

export function getTask(taskId: string): Promise<DownloadTask> {
  return Mirror.getTask(taskId);
}

/**
 * Subscribe to live download progress. Returns an unsubscribe function.
 * Payload: {taskId, downloadedBytes, expectedSize, seq} with seq
 * monotonically increasing per task; drop frames whose seq is not newer
 * than the last one seen for that task.
 */
export function onDownloadProgress(
  listener: (p: DownloadProgress) => void,
): () => void {
  return events.downloadProgress.on(listener);
}
