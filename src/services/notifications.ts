import { Harness } from "../platform/bridge";
import { showToast } from "../components/toast";

const POLL_INTERVAL_MS = 30_000;
const VISIBILITY_THROTTLE_MS = 5_000;

let timerId: number | null = null;
let knownStatuses = new Map<number, string>();
let initialized = false;
let active = false;
let lastPollAt = 0;

async function pollOnce(): Promise<void> {
  if (typeof document !== "undefined" && document.hidden) return;
  lastPollAt = Date.now();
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

function scheduleTimer(): void {
  if (timerId !== null) return;
  timerId = window.setInterval(() => {
    void pollOnce();
  }, POLL_INTERVAL_MS);
}

function clearTimer(): void {
  if (timerId !== null) {
    window.clearInterval(timerId);
    timerId = null;
  }
}

function onVisibilityChange(): void {
  if (!active || typeof document === "undefined") return;
  if (document.hidden) {
    clearTimer();
    return;
  }
  scheduleTimer();
  if (Date.now() - lastPollAt >= VISIBILITY_THROTTLE_MS) {
    void pollOnce();
  }
}

export function startNotificationPolling(): void {
  if (active) return;
  active = true;
  if (typeof document !== "undefined") {
    document.addEventListener("visibilitychange", onVisibilityChange);
  }
  if (typeof document === "undefined" || !document.hidden) {
    void pollOnce();
    scheduleTimer();
  }
}

export function stopNotificationPolling(): void {
  active = false;
  clearTimer();
  if (typeof document !== "undefined") {
    document.removeEventListener("visibilitychange", onVisibilityChange);
  }
  knownStatuses.clear();
  initialized = false;
  lastPollAt = 0;
}
