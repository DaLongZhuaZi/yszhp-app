import { pickNativeUpload } from "../platform/bridge";
import { pageHeader } from "../components/page-header";
import {
  Harness,
  events,
  isWebRuntime,
  uploadSelectedFile,
  type OwnUpload,
} from "../platform/bridge";
import { navigate } from "../router";
import { showToast } from "../components/toast";
import { showLoginDialog } from "../components/login-dialog";

const STATUS_LABELS: Record<string, string> = {
  pending: "待审核",
  under_review: "人工复核中",
  approved: "已发布",
  rejected: "未通过",
};

function formatTimestamp(unixSec: number): string {
  if (!unixSec) return "";
  return new Date(unixSec * 1000).toLocaleString();
}

function parseRateLimitSeconds(err: unknown): number {
  if (err && typeof err === "object" && "retryAfter" in err) {
    const raw = Number((err as { retryAfter?: unknown }).retryAfter);
    if (Number.isFinite(raw) && raw > 0) return Math.min(3600, Math.ceil(raw));
  }
  const msg = err instanceof Error ? err.message : String(err ?? "");
  if (!/429|rate_limited|频繁/i.test(msg)) return 0;
  const m = msg.match(/(\d+)\s*(?:秒|s\b)/i);
  if (m && m[1]) {
    const parsed = Number(m[1]);
    if (Number.isFinite(parsed) && parsed > 0) return Math.min(3600, parsed);
  }
  return 15;
}

function isSessionError(error: unknown): boolean {
  return /\b401\b|unauthorized|重新登录|登录.*(?:失效|过期)/i.test(error instanceof Error ? error.message : String(error));
}

export function renderUploadsPage(container: HTMLElement): () => void {
  let alive = true;
  let revision = 0;
  let disposeUpload: (() => void) | undefined;

  const showGate = (message: string, action?: { label: string; run: () => void }) => {
    disposeUpload?.();
    disposeUpload = undefined;
    const page = document.createElement("div");
    page.className = "search-page";
    const card = document.createElement("section");
    card.className = "surface upload-sign-in";
    const status = document.createElement("p");
    status.setAttribute("role", "status");
    status.textContent = message;
    card.append(status);
    if (action) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "btn";
      button.textContent = action.label;
      button.onclick = action.run;
      card.append(button);
    }
    page.append(pageHeader("上传与贡献"), card);
    container.replaceChildren(page);
  };

  const promptLogin = (message = "登录后即可上传资料，并查看审核进度。") => {
    showGate(message, {
      label: "登录",
      run: () => { void showLoginDialog("登录后即可上传资料。").then(checkSession); },
    });
  };

  const checkSession = async (): Promise<void> => {
    if (!alive) return;
    const current = ++revision;
    if (!disposeUpload) showGate("正在检查登录状态…");
    try {
      const session = await Harness.getSession();
      if (!alive || current !== revision) return;
      if (session.mode === "authenticated") {
        disposeUpload ??= renderAuthenticatedUploads(container, () => promptLogin("登录已失效，请重新登录后继续。"));
      } else if (session.mode === "guest") {
        promptLogin();
      } else {
        showGate("暂时无法确认登录状态，请稍后重试。", {
          label: "重试",
          run: () => void checkSession(),
        });
      }
    } catch {
      if (alive && current === revision) {
        showGate("暂时无法检查登录状态，请重试。", { label: "重试", run: () => void checkSession() });
      }
    }
  };

  void checkSession();
  return () => {
    alive = false;
    disposeUpload?.();
  };
}

function renderAuthenticatedUploads(container: HTMLElement, onSessionLost: () => void): () => void {
  let alive = true;
  let pageNum = 1;
  container.innerHTML = "";

  const wrap = document.createElement("div");
  wrap.className = "search-page";

  wrap.append(pageHeader("上传与贡献"));

  // ---- Upload card ----
  const uploadCard = document.createElement("section");
  uploadCard.className = "surface upload-form";

  const upTitle = document.createElement("h2");
  upTitle.textContent = "上传新资料";
  const upHint = document.createElement("p");
  upHint.className = "muted";
  upHint.textContent =
    "上传原文件即可。Office 文件会自动生成预览，上传支持断点续传。";
  uploadCard.append(upTitle, upHint);

  let selectedWebFile: File | null = null;
  let pathInput: HTMLInputElement | null = null;
  let fileInput: HTMLInputElement | null = null;

  if (isWebRuntime()) {
    fileInput = document.createElement("input");
    fileInput.type = "file";
    fileInput.className = "ui-input";
    fileInput.setAttribute("aria-label", "选择上传文件");
    fileInput.addEventListener("change", () => {
      selectedWebFile = fileInput?.files?.[0] ?? null;
    });
    uploadCard.appendChild(fileInput);
  } else {
    pathInput = document.createElement("input");
    pathInput.type = "text";
    pathInput.readOnly = true;
    pathInput.placeholder = "尚未选择文件";
    pathInput.className = "ui-input";
    pathInput.setAttribute("aria-label", "已选文件");
    const choose = document.createElement("button");
    choose.type = "button";
    choose.className = "option-btn";
    choose.textContent = "选择上传文件";
    const chosen = pathInput;
    choose.onclick = () => {
      void pickNativeUpload().then((path) => {
        if (path && alive) chosen.value = path;
      }).catch(() => showToast("无法打开文件选择器，请重试。"));
    };
    uploadCard.append(choose, pathInput);
  }

  const nameInput = document.createElement("input");
  nameInput.type = "text";
  nameInput.placeholder = "可选：自定义上传文件名（含扩展名）";
  nameInput.className = "ui-input";
  nameInput.setAttribute("aria-label", "自定义文件名（选填）");
  uploadCard.appendChild(nameInput);

  const uploadBtn = document.createElement("button");
  uploadBtn.type = "button";
  uploadBtn.className = "btn";
  uploadBtn.textContent = "开始上传";

  const progressText = document.createElement("p");
  progressText.className = "muted";
  progressText.style.marginTop = "8px";

  const barWrap = document.createElement("div");
  barWrap.style.cssText =
    "display:none;height:6px;background:var(--hover);border-radius:3px;overflow:hidden;margin:6px 0;";
  const bar = document.createElement("div");
  bar.style.cssText = "height:100%;width:0%;background:var(--accent);transition:width 150ms;";
  barWrap.appendChild(bar);

  const actionWrap = document.createElement("div");
  actionWrap.style.cssText = "display:none;margin-top:6px;";

  uploadCard.append(uploadBtn, barWrap, progressText, actionWrap);
  wrap.appendChild(uploadCard);

  let cooldownTimer: number | null = null;
  let cooldownUntil = 0;
  const clearCooldown = (): void => {
    if (cooldownTimer !== null) {
      window.clearInterval(cooldownTimer);
      cooldownTimer = null;
    }
    cooldownUntil = 0;
  };
  const startCooldown = (seconds: number): void => {
    clearCooldown();
    cooldownUntil = Date.now() + seconds * 1000;
    const tick = (): void => {
      if (!alive) {
        clearCooldown();
        return;
      }
      const left = Math.max(0, Math.ceil((cooldownUntil - Date.now()) / 1000));
      if (left <= 0) {
        clearCooldown();
        uploadBtn.disabled = false;
        uploadBtn.textContent = "开始上传";
        return;
      }
      uploadBtn.disabled = true;
      uploadBtn.textContent = `限流冷却中 (${left}s)`;
    };
    tick();
    cooldownTimer = window.setInterval(tick, 1000);
  };

  // ---- My uploads list ----
  const mineHead = document.createElement("div");
  mineHead.className = "section-heading";
  const mineTitle = document.createElement("h3");
  mineTitle.style.margin = "0";
  mineTitle.textContent = "我的上传";
  const refreshBtn = document.createElement("button");
  refreshBtn.type = "button";
  refreshBtn.className = "option-btn";
  refreshBtn.textContent = "刷新列表";
  mineHead.append(mineTitle, refreshBtn);

  const listEl = document.createElement("div");
  listEl.className = "file-list";
  const pager = document.createElement("div");
  pager.style.cssText = "display:flex;gap:8px;align-items:center;margin-top:10px;";

  wrap.append(mineHead, listEl, pager);
  container.appendChild(wrap);

  const offProgress = events.uploadProgress.on((p) => {
    if (!alive) return;
    const pct = p.totalBytes > 0 ? Math.round((p.uploadedBytes / p.totalBytes) * 100) : 0;
    barWrap.style.display = "";
    bar.style.width = `${Math.max(0, Math.min(100, pct))}%`;
    const phaseMap: Record<string, string> = {
      hashing: "正在计算 SHA-256…",
      uploading: `正在上传分片 ${p.completedChunks}/${p.totalChunks}（${pct}%）`,
      completing: "正在合并分片…",
      polling: "上传完成，等待服务端审核…",
      done: "处理结束",
    };
    progressText.textContent = phaseMap[p.phase] ?? `${pct}%`;
  });

  const renderMineRows = (items: OwnUpload[], total: number): void => {
    listEl.innerHTML = "";
    pager.innerHTML = "";
    if (items.length === 0) {
      const p = document.createElement("p");
      p.className = "muted";
      p.textContent = "暂无上传记录。";
      listEl.appendChild(p);
      return;
    }
    for (const item of items) {
      const card = document.createElement("div");
      card.style.cssText =
        "border:1px solid var(--hairline);background:var(--card);border-radius:8px;padding:10px 12px;margin-bottom:8px;";
      const top = document.createElement("div");
      top.style.cssText = "display:flex;justify-content:space-between;gap:8px;align-items:center;";
      const name = document.createElement("strong");
      name.textContent = item.title;
      const badge = document.createElement("span");
      badge.className = "muted";
      badge.textContent = STATUS_LABELS[item.status] ?? item.status;
      top.append(name, badge);

      const meta = document.createElement("div");
      meta.className = "muted";
      meta.style.fontSize = "12px";
      meta.textContent = `file_id: ${item.file_id} · ${formatTimestamp(item.created_at)}`;
      card.append(top, meta);

      if (item.status === "rejected" && item.reject_reason) {
        const reason = document.createElement("p");
        reason.style.cssText = "margin:6px 0 0;color:var(--danger);font-size:13px;";
        reason.textContent = `拒绝原因：${item.reject_reason}`;
        card.appendChild(reason);
      }
      listEl.appendChild(card);
    }

    const totalPages = Math.max(1, Math.ceil(total / 20));
    const prev = document.createElement("button");
    prev.type = "button";
    prev.className = "option-btn";
    prev.textContent = "上一页";
    prev.disabled = pageNum <= 1;
    prev.addEventListener("click", () => {
      pageNum = Math.max(1, pageNum - 1);
      void loadMine();
    });

    const info = document.createElement("span");
    info.className = "muted";
    info.textContent = `第 ${pageNum} / ${totalPages} 页（共 ${total} 条）`;

    const next = document.createElement("button");
    next.type = "button";
    next.className = "option-btn";
    next.textContent = "下一页";
    next.disabled = pageNum >= totalPages;
    next.addEventListener("click", () => {
      pageNum++;
      void loadMine();
    });
    pager.append(prev, info, next);
  };

  const loadMine = async (): Promise<void> => {
    listEl.innerHTML = '<p class="muted">正在加载…</p>';
    try {
      const session = await Harness.getSession();
      if (!alive) return;
      if (session.mode !== "authenticated") {
        onSessionLost();
        return;
      }
      const res = await Harness.getMyUploads(pageNum, 20);
      if (!alive) return;
      renderMineRows(res?.items ?? [], res?.total ?? 0);
    } catch (e: unknown) {
      if (!alive) return;
      if (isSessionError(e)) {
        onSessionLost();
        return;
      }
      const message = document.createElement("p");
      message.className = "muted";
      message.textContent = `加载失败：${e instanceof Error ? e.message : "未知错误"}`;
      listEl.replaceChildren(message);
    }
  };

  uploadBtn.addEventListener("click", () => {
    void (async () => {
      const session = await Harness.getSession().catch(() => undefined);
      if (!alive) return;
      if (session?.mode !== "authenticated") {
        onSessionLost();
        return;
      }
      const target: File | string | null = isWebRuntime()
        ? selectedWebFile
        : (pathInput?.value.trim() || null);
      if (!target) {
        showToast("请先选择要上传的文件");
        return;
      }
      uploadBtn.disabled = true;
      progressText.textContent = "准备上传…";
      actionWrap.style.display = "none";
      actionWrap.innerHTML = "";
      try {
        const res = await uploadSelectedFile(target, {
          filename: nameInput.value.trim() || undefined,
          pollIntervalMs: 1500,
          pollTimeoutSeconds: 20,
        });
        if (!alive) return;
        if (res?.duplicate) {
          progressText.textContent = `服务端去重命中（file_id=${res.fileId}）：${res.message || "相同内容已存在"}`;
          const rawLabel = (nameInput.value.trim() || (typeof target === "string" ? target.split(/[/\\]/).pop() ?? "" : target.name)).replace(/\.[^.]+$/, "");
          if (rawLabel) {
            const jumpBtn = document.createElement("button");
            jumpBtn.type = "button";
            jumpBtn.className = "option-btn";
            jumpBtn.textContent = "搜索并直达已有资料";
            jumpBtn.addEventListener("click", () => navigate(`#/search?q=${encodeURIComponent(rawLabel)}`));
            actionWrap.appendChild(jumpBtn);
            actionWrap.style.display = "block";
          }
          showToast("相同内容已发布（409 去重）");
        } else {
          const stText = res ? (STATUS_LABELS[res.status] ?? res.status) : "已提交";
          progressText.textContent = `提交成功（file_id=${res?.fileId ?? 0}，当前状态：${stText}）`;
          if (res?.rejectReason) {
            progressText.textContent += `，原因：${res.rejectReason}`;
          }
          showToast("上传已提交");
        }
        await loadMine();
      } catch (e: unknown) {
        if (!alive) return;
        if (isSessionError(e)) { onSessionLost(); return; }
        const msg = e instanceof Error ? e.message : "上传失败";
        progressText.textContent = `上传失败：${msg}`;
        const waitSec = parseRateLimitSeconds(e);
        if (waitSec > 0) {
          startCooldown(waitSec);
        }
        showToast(msg);
      } finally {
        if (alive && cooldownUntil <= Date.now()) uploadBtn.disabled = false;
      }
    })();
  });

  refreshBtn.addEventListener("click", () => void loadMine());
  void loadMine();

  return () => {
    alive = false;
    offProgress();
    clearCooldown();
  };
}
