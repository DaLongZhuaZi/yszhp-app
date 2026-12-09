import { Harness } from "../platform/bridge";
import { showToast } from "../components/toast";

const POLL_INTERVAL_MS = 30_000;

let timerId: number | null = null;
let knownStatuses = new Map<number, string>();
let initialized = false;

async function pollOnce(): Promise<void> {
  try {
    const session = await Harness.getSession();
    if (session.mode !== "authenticated") {
      knownStatuses.clear();
      initialized = false;
      return;
    }
    const mine = await Harness.getMyUploads(1, 20);
    if (!mine?.items) return;
    if (!initialized) {
      for (const item of mine.items) {
        knownStatuses.set(item.file_id, item.status);
      }
      initialized = true;
      return;
    }
    for (const item of mine.items) {
      const prev = knownStatuses.get(item.file_id);
      knownStatuses.set(item.file_id, item.status);
      if (prev && prev !== item.status) {
        if (item.status === "approved") {
          showToast(`《${item.title}》审核已通过并发布`);
        } else if (item.status === "rejected") {
          showToast(
            `《${item.title}》审核未通过${item.reject_reason ? `：${item.reject_reason}` : ""}`,
          );
        } else if (item.status === "under_review") {
          showToast(`《${item.title}》已转入人工复核`);
        }
      }
    }
  } catch {
    // Silent on transient polling errors.
  }
}

export function startNotificationPolling(): void {
  if (timerId !== null) return;
  void pollOnce();
  timerId = window.setInterval(() => {
    void pollOnce();
  }, POLL_INTERVAL_MS);
}

export function stopNotificationPolling(): void {
  if (timerId !== null) {
    window.clearInterval(timerId);
    timerId = null;
  }
  knownStatuses.clear();
  initialized = false;
}
