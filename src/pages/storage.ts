// Storage management page (M5, plan §5 settings_page +
// storage_management_page, §7 M5 acceptance, §7 edge case "清缓存时
// 正在下载").
//
// What this page does, and what it deliberately does NOT do:
//
//   - Occupancy: Library.GetStorageInfo, split L1 db file / L2
//     preview_cache / L3 offline_vault + vault-volume free space.
//     L1 size comes from StorageInfo.dbBytes (-1 means unknown and
//     is shown as "—", never an invented number). Free space -1 means
//     "unknown" (e.g. Windows, where Statfs is unavailable) and is
//     shown as 未知, never 0.
//   - Clear L2: Library.clearPreviewCache — it deletes every
//     preview-tier row and its disk file, and can never touch offline
//     rows, the FTS index, or a running download's .part file (its
//     DELETE is WHERE tier='preview' and it only removes preview
//     local_paths; proven by TestClearPreviewCache). The button
//     therefore clears ALL of L2 and says so in its confirm copy.
//     (enforceLimit still exists for the limit-shrink path in the
//     settings page; this page does not use it.)
//   - Storage full: when free space is known and below 100 MiB — the
//     same threshold as library.minFreeBytes, at which
//     Library.RegisterDownload refuses new files with ErrStorageFull
//     — the page shows a full banner and pauses the whole queue once
//     via Mirror.PauseAll (new in M5; running attempts keep their
//     .part for resume, queued/failed tasks are held, completed /
//     canceled tasks are untouched). When free space is unknown (-1)
//     the page never auto-pauses: it cannot know the disk is full.
//   - Share / export — decision (a) + (c), NOT a bare link:
//     only the file itself is shared, through the system chooser
//     (Library.OpenFile = mygo.Share, already used by the Office
//     viewer L4). A bare mirror /dl/ link is NOT offered: the
//     coordinator verified 2026-11-28 05:35 that a bare /dl/ URL with
//     no auth header returns 403 on both dl and us1, while the same
//     URL with `Referer: https://yszhp.gyrs.xyz/` returns 200 /
//     380042 bytes — so a bare link handed to someone else is a
//     guaranteed 403, and must never be presented as working. An
//     in-app deep link (#/catalog?path=...) is likewise NOT offered
//     as a share action: it only opens for someone who already has
//     the app AND the local index, which is not a file share. The
//     page therefore links to the offline library, where files are
//     shared with the chooser. This matches the Office viewer L4
//     note ("只发送文件本身，不提供可分享的下载链接").
//
// WIRING (coordinator, router.ts / main.ts — this worker must not
// touch those files): route #/storage, reached from the settings
// page (NOT a bottom tab: plan §6 caps the tab bar at 5, and it
// already holds 目录 / 搜索 / 下载 / 离线库 / 设置). Exact snippet
// is in the M5 worker-B report.
import { getBackTarget, navigate } from "../router";
import { isWebRuntime } from "../platform/bridge";
import { formatSize } from "../components/file-row";
import { showToast } from "../components/toast";
import { clearPreviewCache, getStorageInfo, type StorageInfo } from "../services/library";
import { listTasks, pauseAllTasks, type DownloadTask } from "../services/download";

// Storage-full threshold, bytes: mirrors library.minFreeBytes
// (100 MiB), the threshold at which Library.RegisterDownload refuses
// a new offline file with ErrStorageFull. The storage page pauses the
// queue at the same line, so "full" means the same thing on both
// sides. Plan §5's 2 GiB low-disk line is a different, softer
// threshold (L2 shrink); it is not used here.
const STORAGE_FULL_BYTES = 100 * 1024 * 1024;

function countByStatus(tasks: DownloadTask[], status: string): number {
  let n = 0;
  for (const t of tasks) if (t.status === status) n++;
  return n;
}

function pausableCount(tasks: DownloadTask[]): number {
  let n = 0;
  for (const t of tasks) {
    if (t.status === "queued" || t.status === "running" || t.status === "failed") n++;
  }
  return n;
}

export function renderStoragePage(container: HTMLElement): () => void {
  let alive = true;
  let busy = false;
  let autoPausedForFull = false;
  container.innerHTML = "";

  const page = document.createElement("div");
  page.className = "search-page";

  const head = document.createElement("h2");
  head.textContent = "存储管理";
  page.appendChild(head);

  const back = document.createElement("button");
  back.type = "button";
  back.className = "link-btn";
  back.textContent = "← 返回";
  back.addEventListener("click", () => navigate(getBackTarget("#/settings")));
  page.appendChild(back);

  const status = document.createElement("p");
  status.className = "muted";
  status.setAttribute("aria-live", "polite");
  status.textContent = "正在加载…";
  page.appendChild(status);

  const sections = document.createElement("div");
  page.appendChild(sections);
  container.appendChild(page);

  const makeSection = (title: string): HTMLElement => {
    const box = document.createElement("div");
    box.style.cssText = "border:1px solid var(--hairline);background:var(--card);border-radius:8px;padding:12px 14px;margin:12px 0;";
    const h = document.createElement("div");
    h.style.cssText = "font-weight:600;margin-bottom:6px;";
    h.textContent = title;
    box.appendChild(h);
    sections.appendChild(box);
    return box;
  };

  const line = (box: HTMLElement, text: string): HTMLParagraphElement => {
    const p = document.createElement("p");
    p.className = "muted";
    p.style.margin = "4px 0";
    p.textContent = text;
    box.appendChild(p);
    return p;
  };

  const actionButton = (box: HTMLElement, label: string, onClick: () => void): HTMLButtonElement => {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "btn";
    b.textContent = label;
    b.addEventListener("click", onClick);
    box.appendChild(b);
    return b;
  };

  const setBusy = (v: boolean): void => {
    busy = v;
    for (const b of sections.querySelectorAll<HTMLButtonElement>("button")) {
      b.disabled = v;
    }
  };

  const load = (): void => {
    if (!alive) return;
    status.textContent = "正在加载…";
    sections.innerHTML = "";
    void Promise.all([getStorageInfo(), listTasks()])
      .then(([info, tasks]) => {
        if (!alive) return;
        render(info, tasks);
      })
      .catch((err: unknown) => {
        if (!alive) return;
        status.textContent = err instanceof Error ? err.message : "加载失败";
        const retry = document.createElement("button");
        retry.type = "button";
        retry.className = "btn";
        retry.textContent = "重试";
        retry.addEventListener("click", load);
        sections.appendChild(retry);
      });
  };

  const render = (info: StorageInfo, tasks: DownloadTask[]): void => {
    sections.innerHTML = "";
    const isFull = info.freeBytes >= 0 && info.freeBytes < STORAGE_FULL_BYTES;
    status.textContent = isFull
      ? "存储空间不足：下载队列已暂停，请清理预览缓存或删除离线文件。"
      : "";

    // ---- Storage-full banner + one auto-pause per page load ----
    if (isFull && !autoPausedForFull) {
      autoPausedForFull = true;
      const banner = makeSection("存储空间不足");
      line(banner, `卷剩余空间仅 ${formatSize(info.freeBytes)}（低于 ${formatSize(STORAGE_FULL_BYTES)}），新文件已无法写入，正在暂停全部下载任务…`);
      void pauseAllTasks()
        .then((n) => {
          if (!alive) return;
          line(banner, n > 0 ? `已暂停 ${n} 个下载任务（.part 文件保留，可恢复）。` : "当前没有可暂停的下载任务。");
          showToast(n > 0 ? `存储空间不足，已暂停 ${n} 个下载任务` : "存储空间不足，当前没有可暂停的下载任务");
          load();
        })
        .catch((err: unknown) => {
          if (!alive) return;
          line(banner, `暂停下载队列失败：${err instanceof Error ? err.message : "未知错误"}，请到下载页手动暂停。`);
        });
    }

    // ---- Occupancy ----
    const occ = makeSection("存储占用");
    line(
      occ,
      info.dbBytes < 0
        ? "L1 数据库：—（未提供统计接口）"
        : `L1 数据库：${formatSize(info.dbBytes)}`,
    );
    line(occ, `L2 预览缓存：${formatSize(info.previewBytes)} · ${info.previewCount} 个文件 · 上限 ${formatSize(info.limitBytes)}`);
    line(occ, `L3 离线库：${formatSize(info.offlineBytes)} · ${info.offlineCount} 个文件 · 永不自动淘汰`);
    line(
      occ,
      info.freeBytes < 0
        ? "卷剩余空间：未知（本平台取不到卷空闲，如 Windows）"
        : `卷剩余空间：${formatSize(info.freeBytes)}`,
    );
    if (info.freeBytes >= 0 && info.freeBytes < STORAGE_FULL_BYTES) {
      line(occ, "剩余空间低于 100 MiB：新下载会被拒绝（存储已满），请先清理。");
    }

    // ---- Clear L2 ----
    const l2 = makeSection("清理预览缓存");
    line(l2, "清理全部 L2 预览缓存（伴生 PDF 等临时文件）。离线库文件与搜索索引不受影响；正在下载的文件（离线 tier、.part 文件）不会被误删或中断。");
    const clearBtn = actionButton(
      l2,
      info.previewCount === 0
        ? "清理预览缓存（当前为空）"
        : `清理全部预览缓存（${info.previewCount} 个文件，约 ${formatSize(info.previewBytes)}）`,
      () => {
        if (busy) return;
        if (info.previewCount === 0) {
          showToast("预览缓存为空，无需清理");
          return;
        }
        const ok = window.confirm(
          `将删除全部 ${info.previewCount} 个预览缓存文件，释放约 ${formatSize(info.previewBytes)}；离线库文件与搜索索引不受影响。确定清理吗？`,
        );
        if (!ok) return;
        setBusy(true);
        void clearPreviewCache()
          .then((freed) => {
            if (!alive) return;
            showToast(freed > 0 ? `已释放 ${formatSize(freed)} 预览缓存` : "预览缓存已为空，未释放空间");
            load();
          })
          .catch((err: unknown) => {
            if (!alive) return;
            showToast(err instanceof Error ? err.message : "清理失败");
          })
          .finally(() => {
            if (alive) setBusy(false);
          });
      },
    );
    void clearBtn;
    line(l2, "上限档位在设置页调整（l2_cache_limit_mb，M5 设置页）；本页只显示当前生效的上限。");

    // ---- Download queue ----
    const q = makeSection("下载队列");
    const running = countByStatus(tasks, "running");
    const queued = countByStatus(tasks, "queued");
    const failed = countByStatus(tasks, "failed");
    line(q, `下载中 ${running} · 排队中 ${queued} · 失败待重试 ${failed} · 共 ${tasks.length} 个任务`);
    actionButton(q, "暂停全部下载", () => {
      if (busy) return;
      const n = pausableCount(tasks);
      if (n === 0) {
        showToast("当前没有可暂停的下载任务");
        return;
      }
      const ok = window.confirm(`将暂停 ${n} 个下载任务（下载中 / 排队中 / 失败待重试），已下载的部分保留，可恢复。确定吗？`);
      if (!ok) return;
      setBusy(true);
      void pauseAllTasks()
        .then((paused) => {
          if (!alive) return;
          showToast(paused > 0 ? `已暂停 ${paused} 个下载任务` : "没有可暂停的下载任务");
          load();
        })
        .catch((err: unknown) => {
          if (!alive) return;
          showToast(err instanceof Error ? err.message : "暂停失败");
        })
        .finally(() => {
          if (alive) setBusy(false);
        });
    });
    line(q, "去下载页可逐个暂停 / 续传 / 取消。");
    actionButton(q, "去下载页", () => navigate("#/downloads"));

    // ---- Share / export ----
    // Decision (a) + (c): share the file itself only; a bare download
    // link is marked unavailable with the 403 evidence (see the file
    // header). No link is generated here, and no deep link is offered
    // as a share action.
    const sh = makeSection("分享 / 导出");
    line(sh, "目录页中已登录用户可直接点击「分享」生成带时效令牌的分享链接；本地已下载文件可在离线库导出或分享。");
    actionButton(sh, "去离线库选择文件分享", () => navigate("#/library"));

    if (isWebRuntime()) {
      const webSec = makeSection("Web 端存储与运行时限制说明");
      line(webSec, "1. 离线文件存于浏览器私有 OPFS 空间，无法直接暴露为系统文件系统路径（仍可导出保存）。");
      line(webSec, "2. 关闭浏览器标签页后无法在系统后台继续下载；请保留标签页开启直至下载完成。");
      line(webSec, "3. 账号登录凭证保存于浏览器 IndexedDB/localStorage，安全隔离弱于原生 Keystore/Keychain。");
      line(webSec, "4. 浏览器可能受配额与清理策略影响，系统已自动申请持久化存储（navigator.storage.persist）。");
      if (typeof navigator !== "undefined" && navigator.storage?.persisted) {
        void navigator.storage.persisted().then((ok) => {
          if (!alive) return;
          line(webSec, `当前浏览器持久化存储状态：${ok ? "已授予（Persistent）" : "未授予（Best-effort）"}`);
        });
      }
    }
  };

  load();

  return () => {
    alive = false;
  };
}
