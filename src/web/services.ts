import { libOrigin } from "./origin";
import type {
  AuthState,
  CachedFile,
  DownloadProgress,
  DownloadTask,
  Favorite,
  FsItem,
  FsNode,
  ListResult,
  PreparedFile,
  Progress,
  ReadingProgress,
  RecentItem,
  Resolution,
  SearchResultItem,
  Status,
  StorageInfo,
  UpdateInfo,
  UploadProgress,
  UserInfo,
} from "../mygo";
import { WebDB } from "./db";
import { WebHarness } from "./harness";
import { WebOPFS } from "./opfs";
import { downloadRange, strongDownloadETag, writeDownloadStream } from "./download-stream";
import { LocalSearch, type SearchQuery } from "./local-search";
import { MirrorRequestError, terminalMirrorError } from "./mirror-policy";

const DOWNLOAD_GATEWAY = libOrigin() ?? "https://api.superterra.online:7443";
const DIRECT_MIRRORS = [
  "https://dl.superterra.online:7443",
  "https://h1.superterra.online:7443",
  "https://us1.superterra.online:7443",
  "https://sz1.superterra.online:7443",
] as const;

const NOT_FOUND_MESSAGE = "文件已下架或不存在（可能被举报下架）";

class EventBus<T> {
  private listeners = new Set<(payload: T) => void>();
  on(listener: (payload: T) => void): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }
  emit(payload: T): void {
    for (const l of this.listeners) {
      try {
        l(payload);
      } catch {
        // Ignore listener errors.
      }
    }
  }
}

export class WebServices {
  readonly db: WebDB;
  readonly opfs: WebOPFS;
  readonly harness: WebHarness;

  readonly downloadBus = new EventBus<DownloadProgress>();
  readonly updateBus = new EventBus<Progress>();
  readonly uploadBus = new EventBus<UploadProgress>();

  private preferredNode = "gateway";
  private limitBytes = 1024 * 1024 * 1024;
  private activeAbort = new Map<string, AbortController>();
  private seqMap = new Map<string, number>();

  constructor(harness: WebHarness, opfs = new WebOPFS()) {
    this.harness = harness;
    this.db = harness.db;
    this.opfs = opfs;
    this.harness.onUploadProgress((p) => this.uploadBus.emit(p));
  }

  private nodeChain(): string[] {
    const map: Record<string, string> = {
      gateway: DOWNLOAD_GATEWAY,
      dl: DIRECT_MIRRORS[0],
      h1: DIRECT_MIRRORS[1],
      us1: DIRECT_MIRRORS[2],
      sz1: DIRECT_MIRRORS[3],
    };
    const preferred = map[this.preferredNode];
    const fallback = DIRECT_MIRRORS.filter((url) => url !== preferred);
    return preferred && preferred !== DOWNLOAD_GATEWAY
      ? [DOWNLOAD_GATEWAY, preferred, ...fallback]
      : [DOWNLOAD_GATEWAY, ...fallback];
  }

  private normalizePath(raw: string): string {
    const clean = raw.trim().replace(/^\/+/, "").replace(/\/+$/, "");
    if (!clean) return "/";
    for (const seg of clean.split("/")) {
      if (seg === "." || seg === "..") {
        throw new Error(`catalog: invalid path ${raw}`);
      }
    }
    return `/${clean}`;
  }

  private toFsItem(n: FsNode, parentPath: string): FsItem {
    return {
      name: n.name,
      size: n.size,
      isDir: n.isDir,
      modified: n.modified,
      sign: "",
      thumb: "",
      type: n.isDir ? 1 : 0,
      hashInfo: n.hashInfo,
      parentPath,
      fileId: n.fileId || undefined,
      source: n.source || undefined,
      tags: n.tags,
      blobSha256: n.blobSha256,
      title: n.title,
      companionHas: n.companionHas || undefined,
      companionPublicPath: n.companionPublicPath,
    };
  }

  // ---- Auth ----
  authBinding() {
    return {
      login: (email: string, password: string): Promise<AuthState> => this.harness.login(email, password, ""),
      logout: (): Promise<void> => this.harness.logout(),
      status: (): Promise<AuthState> => this.harness.getSession(),
      ensureFreshToken: async (): Promise<void> => {
        await this.harness.getSession();
      },
      getMe: async (): Promise<UserInfo> => {
        const me = await this.harness.api.me();
        return {
          id: me.user_id,
          username: me.email,
          basePath: "/",
          role: 0,
          disabled: me.status !== "active",
          permission: 0,
          isGuest: false,
        };
      },
    };
  }

  // ---- Catalog ----
  catalogBinding() {
    return {
      listDirectory: async (path: string, page: number, perPage: number): Promise<ListResult> => {
        const normalized = this.normalizePath(path);
        let result = await this.db.listChildren(normalized, page, perPage);
        if (result.total === 0 && !(await this.db.hasNodes())) {
          await this.harness.refreshIndex();
          result = await this.db.listChildren(normalized, page, perPage);
        }
        return { items: result.items.map((n) => this.toFsItem(n, normalized)),
          total: result.total, readme: "", header: "" };
      },
      refreshDirectory: async (path: string, page: number, perPage: number): Promise<ListResult> => {
        await this.harness.refreshIndex();
        return this.catalogBinding().listDirectory(path, page, perPage);
      },
      searchRemote: async (): Promise<FsItem[]> => {
        throw new Error("远程搜索不可用");
      },
    };
  }

  private searchWorker: Worker | null = null;
  private searchWorkerUnavailable = false;
  private searchSequence = 0;
  private fallbackSearch?: LocalSearch;
  private readonly searchRequests = new Map<number, (result?: SearchResultItem[]) => void>();

  private async searchWithWorker(query: SearchQuery): Promise<SearchResultItem[]> {
    if (!query.query.trim() && !query.subject.trim() && !query.onlyOffline) return [];
    if (!this.searchWorkerUnavailable && typeof Worker !== "undefined" &&
        typeof indexedDB !== "undefined" && await this.db.usesPersistentStorage()) {
      try {
        if (!this.searchWorker) {
          const worker = new Worker(new URL("./search-worker.ts", import.meta.url), { type: "module" });
          const fail = () => {
            worker.terminate();
            this.searchWorker = null;
            this.searchWorkerUnavailable = true;
            for (const finish of this.searchRequests.values()) finish();
          };
          worker.onerror = fail;
          worker.onmessageerror = fail;
          worker.onmessage = (event: MessageEvent<{ id: number; results?: SearchResultItem[] }>) =>
            this.searchRequests.get(event.data.id)?.(event.data.results);
          this.searchWorker = worker;
        }
        const worker = this.searchWorker;
        const id = ++this.searchSequence;
        const results = await new Promise<SearchResultItem[] | undefined>((resolve) => {
          const timeout = setTimeout(() => {
            this.searchWorkerUnavailable = true;
            worker.terminate();
            if (this.searchWorker === worker) this.searchWorker = null;
            for (const finish of this.searchRequests.values()) finish();
          }, 5_000);
          this.searchRequests.set(id, (result) => {
            clearTimeout(timeout);
            this.searchRequests.delete(id);
            resolve(result);
          });
          try { worker.postMessage({ id, query }); }
          catch { this.searchRequests.get(id)?.(); }
        });
        if (results) return results;
      } catch {
        this.searchWorkerUnavailable = true;
      }
    }
    return (this.fallbackSearch ??= new LocalSearch(this.db)).run(query);
  }

  // ---- Search ----
  searchBinding() {
    return {
      searchLocal: async (
        query: string,
        subjectFilter: string,
        onlyOffline: boolean,
        limit: number,
      ): Promise<SearchResultItem[]> => {
        const request = { query, subject: subjectFilter, onlyOffline, limit };
        return this.searchWithWorker(request);
      },
      searchRemote: async (): Promise<SearchResultItem[]> => {
        throw new Error("远程搜索不可用");
      },
    };
  }

  // ---- Mirror (OPFS + fetch Range + gateway fallback) ----
  private async enqueueDownload(remotePath: string, tier: "offline" | "preview"): Promise<string> {
    const rel = remotePath.replace(/^\/+/, "");
    if (!rel) throw new Error("mirror: empty remote path");
    const taskId = `web_${Date.now()}_${Math.random().toString(16).slice(2, 8)}`;
    const now = Date.now();
    const task: DownloadTask = {
      id: taskId,
      remotePath: rel,
      fileName: rel.split("/").pop() || rel,
      subject: rel.includes("/") ? rel.split("/")[0]! : "",
      tier,
      status: "queued",
      priority: 1,
      expectedSize: 0,
      downloadedBytes: 0,
      etag: "",
      localPath: `opfs://${rel}`,
      partPath: `opfs://${rel}.part`,
      activeMirror: "",
      retryCount: 0,
      errorMessage: "",
      createdAt: now,
      updatedAt: now,
    };
    await this.db.put("download_tasks", task);
    void this.runDownload(task);
    return taskId;
  }

  private readonly fileWrites = new Map<string, Promise<void>>();
  private readonly downloadRuns = new Map<string, Promise<void>>();

  private withFileWrite(path: string, action: () => Promise<void>): Promise<void> {
    const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
    if (locks) return locks.request("yszhp-download:" + path, action);
    const previous = this.fileWrites.get(path) ?? Promise.resolve();
    const current = previous.catch(() => undefined).then(action).finally(() => {
      if (this.fileWrites.get(path) === current) this.fileWrites.delete(path);
    });
    this.fileWrites.set(path, current);
    return current;
  }

  private runDownload(task: DownloadTask): Promise<void> {
    const running = this.downloadRuns.get(task.id);
    if (running) return running;
    const pending = this.withFileWrite(task.remotePath, async () => {
      const latest = await this.db.get<DownloadTask>("download_tasks", task.id);
      if (latest?.status === "queued") await this.downloadLocked(latest);
    }).finally(() => this.downloadRuns.delete(task.id));
    this.downloadRuns.set(task.id, pending);
    return pending;
  }

  private async downloadLocked(task: DownloadTask): Promise<void> {
    const ctrl = new AbortController();
    this.activeAbort.set(task.id, ctrl);
    task.status = "running";
    task.updatedAt = Date.now();
    await this.db.put("download_tasks", { ...task });

    try {
      const node = await this.db.get<FsNode>("fs_nodes", `/${task.remotePath}`);
      const isComm = node?.source === "community";
      const dlRel =
        isComm && !task.remotePath.startsWith("community/")
          ? `community/${task.remotePath}`
          : task.remotePath;
      const encodedRel = dlRel
        .split("/")
        .map((s) => encodeURIComponent(s))
        .join("/");

      const envAppKey =
        typeof import.meta !== "undefined"
          ? ((import.meta as unknown as { env?: Record<string, string> }).env?.VITE_APP_KEY ?? "")
          : "";

      let allNotFound = true;
      let lastErr: Error | null = null;
      // Generated companions are private capability URLs. Keep the token
      // in this attempt only and never send it to fallback mirrors.
      const previewId = task.tier === "preview"
        ? /^dl\/community\/_preview\/(\d+)\/\d+\.pdf$/.exec(task.remotePath)?.[1]
        : undefined;
      let previewURL: string | undefined;
      if (previewId) {
        const capability = await this.harness.previewFile(Number(previewId));
        const url = new URL(capability.url);
        if (url.origin !== DOWNLOAD_GATEWAY || url.pathname !== "/" + task.remotePath || !url.searchParams.has("token")) {
          throw new Error("预览凭证对应的文件已变更，请重新打开文档。");
        }
        previewURL = url.href;
      }
      const chain = previewURL ? [DOWNLOAD_GATEWAY] : this.nodeChain();

      for (const base of chain) {
        if (ctrl.signal.aborted) break;
        task.activeMirror = base;
        try {
          const part = task.partPath.replace(/^opfs:\/\//, "");
          const stored = await this.opfs.exists(part);
          let offset = !previewURL && stored.size === task.downloadedBytes && strongDownloadETag(task.etag)
            ? stored.size : 0;
          const request = (position: number) => {
            const headers: Record<string, string> = {};
            if (envAppKey && !previewURL) headers["X-App-Key"] = envAppKey;
            if (position > 0) {
              headers["Range"] = `bytes=${position}-`;
              headers["If-Range"] = task.etag;
            }
            return fetch(previewURL ?? `${base}/dl/${encodedRel}`, { headers, signal: ctrl.signal });
          };
          let resp = await request(offset);
          let total = downloadRange(resp, offset, task.etag);
          if (offset > 0 && (resp.status === 416 || resp.status === 206 && total === null)) {
            await resp.body?.cancel();
            offset = 0;
            resp = await request(0);
            total = null;
          }
          const terminal = terminalMirrorError(resp, base === DOWNLOAD_GATEWAY);
          if (terminal) throw terminal;
          if (resp.status === 404) {
            lastErr = new Error(NOT_FOUND_MESSAGE);
            continue;
          }
          if (!resp.ok && resp.status !== 206) {
            allNotFound = false;
            lastErr = new Error(`HTTP ${resp.status} from ${base}`);
            continue;
          }

          allNotFound = false;
          if (resp.status !== 200 && (resp.status !== 206 || total === null)) {
            await resp.body?.cancel();
            throw new Error("下载响应的范围无效");
          }
          if (resp.status === 200) {
            offset = 0;
            await this.opfs.deleteFile(part);
            const header = resp.headers.get("Content-Length");
            const length = header === null ? NaN : Number(header);
            total = resp.headers.get("Content-Encoding") === null && Number.isSafeInteger(length) && length >= 0
              ? length : node?.size && node.size > 0 ? node.size : null;
            task.etag = strongDownloadETag(resp.headers.get("ETag"));
            task.downloadedBytes = 0;
          }
          task.expectedSize = total ?? 0;
          await this.db.put("download_tasks", { ...task });
          const received = await writeDownloadStream(resp.body, offset, total, ctrl.signal, async (position, block) => {
            await this.opfs.appendFile(part, position, block);
            task.downloadedBytes = position + block.length;
            await this.db.put("download_tasks", { ...task });
            this.emitDownloadProgress(task);
          });
          ctrl.signal.throwIfAborted();
          if (received === 0) await this.opfs.writeFile(part, new Uint8Array());
          await this.opfs.promoteFile(part, task.remotePath);

          task.downloadedBytes = received;
          task.expectedSize = received;
          task.status = "completed";
          task.updatedAt = Date.now();
          this.emitDownloadProgress(task);
          await this.db.put("download_tasks", { ...task });

          await this.db.put("cached_files", {
            remotePath: `/${task.remotePath}`,
            localPath: `opfs://${task.remotePath}`,
            tier: task.tier,
            subject: task.subject,
            sizeBytes: received,
            fingerprint: node?.fingerprint ?? `${received}||`,
            lastAccessedAt: Date.now(),
            remoteHasUpdate: false,
          } satisfies CachedFile);
          return;
        } catch (err) {
          if (ctrl.signal.aborted) break;
          if (err instanceof MirrorRequestError) {
            task.status = "failed";
            task.errorMessage = err.message;
            task.updatedAt = Date.now();
            await this.db.put("download_tasks", { ...task });
            return;
          }
          allNotFound = false;
          lastErr = err instanceof Error ? err : new Error(String(err));
        }
      }

      if (ctrl.signal.aborted) {
        const latest = await this.db.get<DownloadTask>("download_tasks", task.id);
        if (latest?.status === "canceled") return;
        if (task.status === "running") task.status = "paused";
        task.updatedAt = Date.now();
        await this.db.put("download_tasks", { ...task });
        return;
      }

      task.status = "failed";
      task.errorMessage = allNotFound ? NOT_FOUND_MESSAGE : (lastErr?.message ?? "下载失败");
      task.updatedAt = Date.now();
      await this.db.put("download_tasks", { ...task });
    } finally {
      this.activeAbort.delete(task.id);
    }
  }

  private emitDownloadProgress(t: DownloadTask): void {
    const seq = (this.seqMap.get(t.id) ?? 0) + 1;
    this.seqMap.set(t.id, seq);
    this.downloadBus.emit({
      taskId: t.id,
      downloadedBytes: t.downloadedBytes,
      expectedSize: t.expectedSize,
      seq,
    });
  }

  mirrorBinding() {
    return {
      download: (remotePath: string) => this.enqueueDownload(remotePath, "offline"),
      downloadPreview: (remotePath: string) => this.enqueueDownload(remotePath, "preview"),
      pause: async (taskId: string) => {
        const t = await this.db.get<DownloadTask>("download_tasks", taskId);
        if (!t) throw new Error("task not found");
        t.status = "paused";
        await this.db.put("download_tasks", t);
        this.activeAbort.get(taskId)?.abort();
      },
      pauseAll: async (): Promise<number> => {
        const all = await this.db.getDownloadTasks();
        let n = 0;
        for (const t of all) {
          if (t.status === "queued" || t.status === "running" || t.status === "failed") {
            t.status = "paused";
            await this.db.put("download_tasks", t);
            this.activeAbort.get(t.id)?.abort();
            n++;
          }
        }
        return n;
      },
      resume: async (taskId: string) => {
        if (this.activeAbort.get(taskId)?.signal.aborted) await this.downloadRuns.get(taskId);
        const t = await this.db.get<DownloadTask>("download_tasks", taskId);
        if (!t) throw new Error("task not found");
        t.status = "queued";
        await this.db.put("download_tasks", t);
        void this.runDownload(t);
      },
      cancel: async (taskId: string) => {
        const t = await this.db.get<DownloadTask>("download_tasks", taskId);
        if (!t) throw new Error("task not found");
        t.status = "canceled";
        await this.db.put("download_tasks", t);
        this.activeAbort.get(taskId)?.abort();
        await this.withFileWrite(t.remotePath, () => this.opfs.deleteFile(`${t.remotePath}.part`));
      },
      listTasks: async (): Promise<DownloadTask[]> => {
        const list = await this.db.getDownloadTasks();
        return list.sort((a, b) => b.createdAt - a.createdAt);
      },
      getTask: async (taskId: string): Promise<DownloadTask> => {
        const t = await this.db.get<DownloadTask>("download_tasks", taskId);
        if (!t) throw new Error("task not found");
        return t;
      },
      setPreferredNode: async (node: string): Promise<void> => {
        if (node !== "gateway" && node !== "dl" && node !== "h1" && node !== "us1") {
          throw new Error(`unknown node ${node}`);
        }
        this.preferredNode = node;
      },
    };
  }

  // ---- Library ----
  libraryBinding() {
    return {
      listOffline: async (subject: string): Promise<CachedFile[]> => {
        const all = await this.db.getCachedFiles();
        return all
          .filter((c) => c.tier === "offline" && (!subject || c.subject === subject))
          .sort((a, b) => b.lastAccessedAt - a.lastAccessedAt);
      },
      getCachedFile: async (remotePath: string): Promise<CachedFile> => {
        const key = remotePath.startsWith("/") ? remotePath : `/${remotePath}`;
        const row = await this.db.get<CachedFile>("cached_files", key);
        if (!row) throw new Error("cached file not found");
        return row;
      },
      listRecent: async (limit: number): Promise<RecentItem[]> => {
        const all = await this.db.getRecents();
        return all
          .sort((a, b) => b.lastOpenedAt - a.lastOpenedAt)
          .slice(0, limit > 0 ? limit : 20);
      },
      listFavorites: async (): Promise<Favorite[]> => {
        const all = await this.db.getFavorites();
        return all.sort((a, b) => b.createdAt - a.createdAt);
      },
      toggleFavorite: async (
        remotePath: string,
        name: string,
        isDir: boolean,
        subject: string,
        size: number,
      ): Promise<boolean> => {
        const cur = await this.db.get<Favorite>("favorites", remotePath);
        if (cur) {
          await this.db.del("favorites", remotePath);
          return false;
        }
        await this.db.put("favorites", {
          remotePath,
          name,
          isDir,
          subject,
          size,
          createdAt: Date.now(),
        } satisfies Favorite);
        return true;
      },
      isFavorite: async (remotePath: string): Promise<boolean> => {
        return (await this.db.get("favorites", remotePath)) !== null;
      },
      recordRecentOpen: async (
        remotePath: string,
        name: string,
        subject: string,
        size: number,
        ext: string,
      ): Promise<void> => {
        const prog = await this.db.getProgress(remotePath);
        await this.db.put("recent_items", {
          remotePath,
          name,
          subject,
          ext,
          size,
          lastOpenedAt: Date.now(),
          lastPage: prog?.lastPage ?? 1,
          totalPages: prog?.totalPages ?? 0,
        } satisfies RecentItem);
      },
      saveReadingProgress: async (
        remotePath: string,
        lastPage: number,
        totalPages: number,
      ): Promise<void> => {
        await this.db.put("reading_progress", {
          remotePath,
          lastPage,
          totalPages,
          updatedAt: Date.now(),
        } satisfies ReadingProgress);
        const rec = await this.db.get<RecentItem>("recent_items", remotePath);
        if (rec) {
          rec.lastPage = lastPage;
          rec.totalPages = totalPages;
          await this.db.put("recent_items", rec);
        }
      },
      getReadingProgress: async (remotePath: string): Promise<ReadingProgress> => {
        const prog = await this.db.getProgress(remotePath);
        if (!prog) throw new Error("progress not found");
        return prog;
      },
      refreshFromDisk: async (): Promise<number> => {
        const all = await this.db.getCachedFiles();
        let seen = 0;
        for (const c of all) {
          const st = await this.opfs.exists(c.remotePath);
          if (st.exists) seen++;
          else await this.db.del("cached_files", c.remotePath);
        }
        return seen;
      },
      enforceLimit: async (): Promise<number> => {
        const all = await this.db.getCachedFiles();
        const previews = all
          .filter((c) => c.tier === "preview")
          .sort((a, b) => a.lastAccessedAt - b.lastAccessedAt);
        let sum = previews.reduce((acc, c) => acc + c.sizeBytes, 0);
        let freed = 0;
        for (const p of previews) {
          if (sum <= this.limitBytes) break;
          await this.opfs.deleteFile(p.remotePath);
          await this.db.del("cached_files", p.remotePath);
          sum -= p.sizeBytes;
          freed += p.sizeBytes;
        }
        return freed;
      },
      clearPreviewCache: async (): Promise<number> => {
        const all = await this.db.getCachedFiles();
        let freed = 0;
        for (const c of all) {
          if (c.tier === "preview") {
            await this.opfs.deleteFile(c.remotePath);
            await this.db.del("cached_files", c.remotePath);
            freed += c.sizeBytes;
          }
        }
        return freed;
      },
      getStorageInfo: async (): Promise<StorageInfo> => {
        const all = await this.db.getCachedFiles();
        let offlineBytes = 0;
        let previewBytes = 0;
        let offlineCount = 0;
        let previewCount = 0;
        for (const c of all) {
          if (c.tier === "offline") {
            offlineBytes += c.sizeBytes;
            offlineCount++;
          } else {
            previewBytes += c.sizeBytes;
            previewCount++;
          }
        }
        const est = await this.opfs.getQuotaEstimate();
        const freeBytes = est.quota > 0 ? Math.max(0, est.quota - est.usage) : -1;
        return {
          offlineBytes,
          previewBytes,
          offlineCount,
          previewCount,
          limitBytes: this.limitBytes,
          dbBytes: est.usage,
          freeBytes,
        };
      },
      setLimitBytes: async (bytes: number): Promise<number> => {
        if (bytes > 0) this.limitBytes = bytes;
        return this.libraryBinding().enforceLimit();
      },
      openFile: async (localPath: string): Promise<void> => {
        const rel = localPath.replace(/^opfs:\/\//, "").replace(/^\/+/, "");
        const blobUrl = await this.opfs.getBlobUrl(rel, "application/octet-stream");
        if (typeof document !== "undefined") {
          const a = document.createElement("a");
          a.href = blobUrl;
          a.download = rel.split("/").pop() || "file";
          document.body.appendChild(a);
          a.click();
          a.remove();
        }
      },
    };
  }

  // ---- Reader ----
  readerBinding() {
    return {
      prepare: async (remotePath: string): Promise<PreparedFile> => {
        const key = remotePath.startsWith("/") ? remotePath : `/${remotePath}`;
        const cached = await this.db.get<CachedFile>("cached_files", key);
        const st = await this.opfs.exists(key);
        if (cached && st.exists) {
          const fileUrl = await this.opfs.getBlobUrl(key, "application/pdf");
          return {
            localPath: cached.localPath,
            fileUrl,
            sizeBytes: st.size,
            downloaded: true,
          };
        }
        return {
          localPath: "",
          fileUrl: "",
          sizeBytes: cached?.sizeBytes ?? 0,
          downloaded: false,
        };
      },
      fileURL: async (remotePath: string): Promise<string> => {
        return this.opfs.getBlobUrl(remotePath, "application/pdf");
      },
    };
  }

  // ---- Office ----
  officeBinding() {
    return {
      resolve: async (remotePath: string): Promise<Resolution> => {
        const norm = this.normalizePath(remotePath);
        let node = await this.db.get<FsNode>("fs_nodes", norm);
        if (!node?.companionHas) {
          // A missing companion in IndexedDB may predate the worker's
          // latest published index. Conditional refresh is deduplicated.
          await this.harness.refreshIndex();
          node = await this.db.get<FsNode>("fs_nodes", norm);
        }
        if (!node) throw new Error(`store: node not found: ${norm}`);
        const cached = await this.db.get<CachedFile>("cached_files", norm);
        let companionLocalPath = "";
        if (node.companionPdfPath) {
          const compKey = node.companionPdfPath.startsWith("/")
            ? node.companionPdfPath
            : `/${node.companionPdfPath}`;
          const compCached = await this.db.get<CachedFile>("cached_files", compKey);
          if (compCached) companionLocalPath = compCached.localPath;
        }
        return {
          node,
          localPath: cached?.localPath ?? "",
          companionLocalPath,
        };
      },
    };
  }

  // ---- System ----
  systemBinding() {
    return {
      getSetting: async (key: string): Promise<string> => {
        const rec = await this.db.getSetting(key);
        if (rec) return rec.value;
        if (typeof localStorage !== "undefined") {
          return localStorage.getItem(`yszhp_setting_${key}`) ?? "";
        }
        return "";
      },
      setSetting: async (key: string, value: string): Promise<void> => {
        await this.db.setSetting(key, value);
        if (typeof localStorage !== "undefined") {
          try {
            localStorage.setItem(`yszhp_setting_${key}`, value);
          } catch {
            // Ignore restricted storage errors.
          }
        }
      },
    };
  }

  // ---- Updater ----
  updaterBinding() {
    return {
      checkForUpdate: async (): Promise<UpdateInfo | null> => null,
      downloadUpdate: async (): Promise<string> => {
        throw new Error("Web 版自动随浏览器加载最新版本");
      },
      getStatus: async (): Promise<Status> => ({
        currentVersion: "0.0.9-web",
        currentVersionCode: 9,
        lastCheckAt: new Date().toISOString(),
        lastUpdateVersion: "",
        downloadedPath: "",
      }),
      shareDownloadedAPK: async (): Promise<void> => {
        throw new Error("Web 版无独立 APK 安装包");
      },
    };
  }
}
