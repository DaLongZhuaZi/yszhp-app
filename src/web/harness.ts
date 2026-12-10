import { libOrigin } from "./origin";
import type {
  AuthState,
  CapabilityResponse,
  CollectionsResponse,
  CreateCollectionResponse,
  FavoritesResponse,
  FsNode,
  OwnUploadsResponse,
  PreviewResult,
  RegisterResponse,
  ReportResponse,
  ToggleFavoriteResult,
  UploadOptions,
  UploadProgress,
  UploadResult,
} from "../mygo";
import { WebAPIClient, WebAPIError, type FetchLike } from "./apiclient";
import { WebDB, type KVRecord } from "./db";
import { MirrorRequestError, terminalMirrorError } from "./mirror-policy";

export const DEFAULT_CHUNK_SIZE = 4 * 1024 * 1024;
export const MAX_REFRESH_AGE_MS = 90 * 24 * 3600 * 1000;
export const PRE_REFRESH_WINDOW_MS = 5 * 60 * 1000;

export const INDEX_GATEWAY_URL = "https://api.superterra.online:7443/index.json";
export const INDEX_DEFAULT_URLS = [
  INDEX_GATEWAY_URL,
  "https://dl.superterra.online:7443/index.json",
  "https://h1.superterra.online:7443/index.json",
  "https://us1.superterra.online:7443/index.json",
  "https://sz1.superterra.online:7443/index.json",
] as const;

export const ERR_NO_COMPANION_PDF = "harness: 该文件暂无伴生 PDF 在线预览，请下载查看";
export const ERR_NEEDS_LOGIN = "认证已过期，请重新登录";

const KEY_V2_ACCESS = "yszhp_v2_access_token";
const KEY_V2_REFRESH = "yszhp_v2_refresh_token";
const KEY_V2_ISSUED_AT = "yszhp_v2_issued_at";
const KEY_V2_EXPIRES_AT = "yszhp_v2_expires_at";
const KEY_V2_EMAIL = "yszhp_v2_email";

const OFFICE_EXTS = new Set([
  "doc", "docx", "ppt", "pptx", "xls", "xlsx", "xlsm", "wps", "dps", "et", "odt", "odp", "ods", "rtf",
]);

export interface IndexEntryRaw {
  path: string;
  name: string;
  parent: string;
  subject: string;
  ext: string;
  size: number;
  mtime: number;
  is_dir: boolean;
  file_id?: number;
  source?: string;
  tags?: string[];
  blob_sha256?: string;
  title?: string;
  companion?: {
    has: boolean;
    sha256?: string;
    public_path?: string;
  };
}

export interface IndexDocumentRaw {
  format: string;
  version: number;
  generated_at: string;
  count: number;
  total_bytes: number;
  entries: IndexEntryRaw[];
}

export interface FileLike {
  name: string;
  size: number;
  slice(start?: number, end?: number): Blob | { arrayBuffer(): Promise<ArrayBuffer> };
  arrayBuffer(): Promise<ArrayBuffer>;
}

export type ProgressListener = (p: UploadProgress) => void;

export interface WebHarnessOptions {
  api?: WebAPIClient;
  db?: WebDB;
  fetchImpl?: FetchLike;
  indexUrls?: string[];
  gatewayIndexUrl?: string;
  now?: () => number;
  sleep?: (ms: number) => Promise<void>;
  onProgress?: ProgressListener;
}

export class WebHarness {
  readonly api: WebAPIClient;
  readonly db: WebDB;
  private readonly fetchImpl: FetchLike;
  private readonly indexUrls: string[];
  private readonly gatewayIndexUrl: string;
  private readonly now: () => number;
  private readonly sleepFn: (ms: number) => Promise<void>;
  private readonly listeners = new Set<ProgressListener>();
  private resumeCache = new Map<string, string>();
  private inFlightRefresh: Promise<string> | null = null;
  private readyPromise: Promise<void> | null = null;

  constructor(opts: WebHarnessOptions = {}) {
    this.api = opts.api ?? new WebAPIClient({ fetchImpl: opts.fetchImpl });
    this.db = opts.db ?? new WebDB();
    this.fetchImpl =
      opts.fetchImpl ??
      ((input, init) => {
        if (typeof globalThis.fetch !== "function") throw new Error("fetch is unavailable");
        return globalThis.fetch(input, init);
      });
    const origin = libOrigin();
    this.gatewayIndexUrl = opts.gatewayIndexUrl ?? (origin ? origin + "/index.json" : INDEX_GATEWAY_URL);
    this.indexUrls = opts.indexUrls ?? [...new Set([this.gatewayIndexUrl, ...INDEX_DEFAULT_URLS])];
    this.now = opts.now ?? (() => Date.now());
    this.sleepFn = opts.sleep ?? ((ms) => new Promise((r) => setTimeout(r, ms)));
    if (opts.onProgress) this.listeners.add(opts.onProgress);
  }

  onUploadProgress(listener: ProgressListener): () => void {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  private emitProgress(p: UploadProgress): void {
    for (const l of this.listeners) {
      try {
        l(p);
      } catch {
        // Listener error does not stop upload.
      }
    }
  }

  private async ensureRestored(): Promise<void> {
    if (!this.readyPromise) {
      this.readyPromise = (async () => {
        // Clear legacy OpenList keys so they are never sent to new gateway endpoints.
        for (const legacyKey of ["yszhp_jwt_token", "yszhp_username", "yszhp_password_hash", "yszhp_openlist_base"]) {
          await this.db.del("auth_tokens", legacyKey).catch(() => undefined);
          if (typeof localStorage !== "undefined") {
            localStorage.removeItem(legacyKey);
          }
        }
        const tok = await this.getTokenVal(KEY_V2_ACCESS);
        if (tok && !(await this.isCeilingExceeded())) {
          this.api.setJWT(tok);
        } else if (await this.isCeilingExceeded()) {
          await this.clearTokens();
        }
      })();
    }
    return this.readyPromise;
  }

  private async getTokenVal(key: string): Promise<string> {
    const rec = await this.db.get<KVRecord>("auth_tokens", key);
    if (rec?.value) return rec.value;
    if (typeof localStorage !== "undefined") {
      return localStorage.getItem(key) ?? "";
    }
    return "";
  }

  private async setTokenVal(key: string, value: string): Promise<void> {
    await this.db.put("auth_tokens", { key, value, updatedAt: this.now() });
    if (typeof localStorage !== "undefined") {
      try {
        localStorage.setItem(key, value);
      } catch {
        // Ignore storage quota errors in restricted modes.
      }
    }
  }

  private async clearTokens(): Promise<void> {
    for (const k of [KEY_V2_ACCESS, KEY_V2_REFRESH, KEY_V2_ISSUED_AT, KEY_V2_EXPIRES_AT, KEY_V2_EMAIL]) {
      await this.db.del("auth_tokens", k);
      if (typeof localStorage !== "undefined") localStorage.removeItem(k);
    }
    this.api.setJWT("");
  }

  private async isCeilingExceeded(): Promise<boolean> {
    const raw = await this.getTokenVal(KEY_V2_ISSUED_AT);
    if (!raw) return false;
    const sec = Number(raw);
    if (!Number.isFinite(sec) || sec <= 0) return true;
    return this.now() >= sec * 1000 + MAX_REFRESH_AGE_MS;
  }

  private async saveV2Pair(email: string, tok: string, expiresIn: number, ref: string, preserveIssuedAt: boolean): Promise<void> {
    const nowSec = Math.floor(this.now() / 1000);
    await this.setTokenVal(KEY_V2_ACCESS, tok);
    await this.setTokenVal(KEY_V2_REFRESH, ref);
    await this.setTokenVal(KEY_V2_EXPIRES_AT, String(nowSec + (expiresIn > 0 ? expiresIn : 7200)));
    if (!preserveIssuedAt) {
      await this.setTokenVal(KEY_V2_ISSUED_AT, String(nowSec));
    }
    if (email) {
      await this.setTokenVal(KEY_V2_EMAIL, email);
    }
    this.api.setJWT(tok);
  }

  // ---- Auth (mirrors internal/harness) ----

  async register(email: string, password: string, token: string): Promise<RegisterResponse> {
    await this.ensureRestored();
    const res = await this.api.register(email.trim(), password, token);
    return {
      user_id: String(res.user_id),
      email_verification_required: res.email_verification_required,
    };
  }

  async verify(email: string, code: string): Promise<void> {
    await this.ensureRestored();
    await this.api.verify(email.trim(), code.trim());
  }

  async verifyResend(email: string): Promise<void> {
    await this.ensureRestored();
    await this.api.verifyResend(email.trim());
  }

  async login(email: string, password: string, token: string): Promise<AuthState> {
    await this.ensureRestored();
    const trimmed = email.trim();
    const res = await this.api.login(trimmed, password, token);
    await this.saveV2Pair(trimmed, res.token, res.expires_in, res.refresh_token, false);
    return this.getSession();
  }

  async logout(): Promise<void> {
    await this.ensureRestored();
    const ref = await this.getTokenVal(KEY_V2_REFRESH);
    const tok = await this.getTokenVal(KEY_V2_ACCESS);
    if (ref && tok) {
      this.api.setJWT(tok);
      await this.api.logout(ref).catch(() => undefined);
    }
    await this.clearTokens();
  }

  async refresh(): Promise<AuthState> {
    await this.ensureRestored();
    await this.refreshToken("");
    return this.getSession();
  }

  async getSession(): Promise<AuthState> {
    await this.ensureRestored();
    if (await this.isCeilingExceeded()) {
      await this.clearTokens();
      return { mode: "guest", username: "guest", expiresAtUnix: 0 };
    }
    const tok = await this.getTokenVal(KEY_V2_ACCESS);
    if (!tok) {
      return { mode: "guest", username: "guest", expiresAtUnix: 0 };
    }
    const email = (await this.getTokenVal(KEY_V2_EMAIL)) || "user";
    const exp = Number((await this.getTokenVal(KEY_V2_EXPIRES_AT)) || "0") || 0;
    return { mode: "authenticated", username: email, expiresAtUnix: exp };
  }

  async changePassword(oldPassword: string, newPassword: string): Promise<void> {
    await this.withAuthRetry(() => this.api.changePassword(oldPassword, newPassword));
  }

  private async ensureFreshToken(): Promise<void> {
    await this.ensureRestored();
    const tok = await this.getTokenVal(KEY_V2_ACCESS);
    if (!tok) return;
    if (await this.isCeilingExceeded()) {
      await this.clearTokens();
      throw new Error(ERR_NEEDS_LOGIN);
    }
    const expSec = Number((await this.getTokenVal(KEY_V2_EXPIRES_AT)) || "0");
    if (!expSec || expSec * 1000 <= this.now() + PRE_REFRESH_WINDOW_MS) {
      await this.refreshToken(tok);
    } else {
      this.api.setJWT(tok);
    }
  }

  private async refreshToken(failedToken: string): Promise<string> {
    if (await this.isCeilingExceeded()) {
      await this.clearTokens();
      throw new Error(ERR_NEEDS_LOGIN);
    }
    if (failedToken) {
      const current = await this.getTokenVal(KEY_V2_ACCESS);
      if (current && current !== failedToken) {
        this.api.setJWT(current);
        return current;
      }
    }
    if (this.inFlightRefresh) return this.inFlightRefresh;

    this.inFlightRefresh = (async () => {
      try {
        const ref = await this.getTokenVal(KEY_V2_REFRESH);
        if (!ref) {
          await this.clearTokens();
          throw new Error(ERR_NEEDS_LOGIN);
        }
        const res = await this.api.refresh(ref);
        await this.saveV2Pair("", res.token, res.expires_in, res.refresh_token, true);
        return res.token;
      } catch (err) {
        if (err instanceof WebAPIError && (err.statusCode === 401 || err.statusCode === 403)) {
          await this.clearTokens();
          throw new Error(ERR_NEEDS_LOGIN);
        }
        throw err;
      } finally {
        this.inFlightRefresh = null;
      }
    })();

    return this.inFlightRefresh;
  }

  private async withAuthRetry<T>(fn: () => Promise<T>): Promise<T> {
    await this.ensureFreshToken();
    let refreshed = false;
    let rateRetries = 0;
    while (true) {
      try {
        return await fn();
      } catch (err) {
        if (err instanceof WebAPIError) {
          if (err.statusCode === 401 && !refreshed) {
            refreshed = true;
            await this.refreshToken(this.api.getJWT());
            continue;
          }
          if (err.statusCode === 429 && rateRetries < 2) {
            rateRetries++;
            const waitMs = (err.retryAfter > 0 ? err.retryAfter : 1) * 1000;
            await this.sleepFn(waitMs);
            continue;
          }
        }
        throw err;
      }
    }
  }

  // ---- File list / Index ----

  private async fetchIndexDocument(validator?: { url: string; etag: string }): Promise<
    { doc: IndexDocumentRaw; url: string; etag: string } | null
  > {
    let lastErr: Error | null = null;
    for (const url of this.indexUrls) {
      try {
        const headers: Record<string, string> = { Accept: "application/json" };
        if (validator?.url === url && validator.etag) headers["If-None-Match"] = validator.etag;
        const resp = await this.fetchImpl(url, { headers });
        if (resp.status === 304 && headers["If-None-Match"]) return null;
        if (!resp.ok) {
          const terminal = terminalMirrorError(resp, url === this.gatewayIndexUrl);
          if (terminal) throw terminal;
          lastErr = new Error(`index: GET ${url} HTTP ${resp.status}`);
          continue;
        }
        const doc = (await resp.json()) as IndexDocumentRaw;
        if (
          !doc ||
          doc.format !== "yszhp-mirror-index" ||
          doc.version < 1 ||
          doc.version > 1_000_000 ||
          doc.count !== doc.entries?.length
        ) {
          lastErr = new Error(`index: invalid document from ${url}`);
          continue;
        }
        return { doc, url, etag: resp.headers.get("ETag") ?? "" };
      } catch (err) {
        if (err instanceof MirrorRequestError) {
          throw err;
        }
        lastErr = err instanceof Error ? err : new Error(String(err));
      }
    }
    throw lastErr ?? new Error("index: all endpoints failed");
  }

  private pendingIndexRefresh: Promise<void> | null = null;

  /** 刷新目录只需更新本地索引，无需在 304 时把全表读回内存。 */
  refreshIndex(): Promise<void> {
    if (this.pendingIndexRefresh) return this.pendingIndexRefresh;
    const update = async () => {
      const { version, generatedAt, url: source, etag, populated } = await this.db.readIndexState();
      const validator = populated && source && etag ? { url: source, etag } : undefined;
      const result = await this.fetchIndexDocument(validator);
      const stamp = { key: "index_checked_at", value: String(this.now()) };
      if (!result) {
        await this.db.put("sync_meta", stamp);
        return;
      }
      const { doc, url, etag: nextETag } = result;
      if (populated && Number(version) > doc.version) {
        throw new Error("备用节点的索引版本较旧，已保留本地索引");
      }
      if (populated && generatedAt === doc.generated_at && version === String(doc.version)) {
        // 仅当版本和时间戳对应同一份本地快照时才跳过重建。
        await this.db.put("sync_meta", stamp);
        return;
      }
      const nodes = linkLocalCompanionPdfs(doc.entries.map(entryToFsNode));
      await this.db.replaceNodes(nodes, [
        { key: "index_generated_at", value: doc.generated_at },
        { key: "index_version", value: String(doc.version) },
        { key: "index_source", value: url },
        { key: "index_etag", value: nextETag },
        stamp,
      ]);
    };
    const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
    this.pendingIndexRefresh = (locks ? locks.request("yszhp-index-refresh", update) : update())
      .finally(() => { this.pendingIndexRefresh = null; });
    return this.pendingIndexRefresh;
  }

  async syncIndex(force = false): Promise<FsNode[]> {
    if (force || !(await this.db.hasNodes())) await this.refreshIndex();
    return this.db.getAll<FsNode>("fs_nodes");
  }

  async getFileList(forceRefresh: boolean): Promise<FsNode[]> {
    return this.syncIndex(forceRefresh);
  }

  // ---- Uploads ----

  async uploadFile(file: FileLike, opts: UploadOptions = {}): Promise<UploadResult> {
    if (!file || file.size <= 0) {
      throw new Error("harness: upload requires a non-empty file");
    }
    const filename = (opts.filename ?? file.name).trim() || file.name;
    const dot = filename.lastIndexOf(".");
    const ext = dot >= 0 ? filename.slice(dot + 1).toLowerCase() : "";
    if (!ext) {
      throw new Error("harness: file extension is required");
    }

    this.emitProgress({
      sessionKey: filename,
      uploadId: "",
      filename,
      uploadedBytes: 0,
      totalBytes: file.size,
      completedChunks: 0,
      totalChunks: 0,
      phase: "hashing",
    });

    const rawBuf = await file.arrayBuffer();
    const digestHex = await sha256Hex(rawBuf);
    const cacheKey = `${filename}|${file.size}|${digestHex}`;

    let uploadId = opts.resumeUploadId?.trim() || this.resumeCache.get(cacheKey) || "";
    let chunkSize = DEFAULT_CHUNK_SIZE;
    let totalChunks = Math.ceil(file.size / chunkSize);
    const received = new Set<number>();

    if (uploadId) {
      try {
        const st = await this.withAuthRetry(() => this.api.getUpload(uploadId));
        if (st.total_chunks === totalChunks) {
          for (const idx of st.received_chunks) received.add(idx);
        } else {
          uploadId = "";
        }
      } catch {
        uploadId = "";
      }
    }

    if (!uploadId) {
      const created = await this.withAuthRetry(() => this.api.createUpload(filename, file.size, ext));
      uploadId = created.upload_id;
      if (created.chunk_size > 0) {
        chunkSize = created.chunk_size;
        totalChunks = Math.ceil(file.size / chunkSize);
      }
      this.resumeCache.set(cacheKey, uploadId);
    }

    let uploadedBytes = 0;
    let completedCount = 0;
    const pending: number[] = [];
    for (let i = 0; i < totalChunks; i++) {
      const len = Math.min(chunkSize, file.size - i * chunkSize);
      if (received.has(i)) {
        uploadedBytes += len;
        completedCount++;
      } else {
        pending.push(i);
      }
    }

    this.emitProgress({
      sessionKey: filename,
      uploadId,
      filename,
      uploadedBytes,
      totalBytes: file.size,
      completedChunks: completedCount,
      totalChunks,
      phase: "uploading",
    });

    const concurrency = Math.max(1, Math.min(opts.concurrency ?? 3, pending.length || 1));
    let cursor = 0;
    const worker = async (): Promise<void> => {
      while (cursor < pending.length) {
        const idx = pending[cursor++]!;
        const start = idx * chunkSize;
        const end = Math.min(file.size, start + chunkSize);
        const slice = await file.slice(start, end).arrayBuffer();
        await this.withAuthRetry(() => this.api.putUploadChunk(uploadId, idx, new Uint8Array(slice)));
        uploadedBytes += end - start;
        completedCount++;
        this.emitProgress({
          sessionKey: filename,
          uploadId,
          filename,
          uploadedBytes,
          totalBytes: file.size,
          completedChunks: completedCount,
          totalChunks,
          phase: "uploading",
        });
      }
    };
    if (pending.length > 0) {
      await Promise.all(Array.from({ length: concurrency }, () => worker()));
    }

    this.emitProgress({
      sessionKey: filename,
      uploadId,
      filename,
      uploadedBytes: file.size,
      totalBytes: file.size,
      completedChunks: totalChunks,
      totalChunks,
      phase: "completing",
    });

    let completed;
    try {
      completed = await this.withAuthRetry(() => this.api.completeUpload(uploadId, digestHex));
    } catch (err) {
      if (err instanceof WebAPIError && err.statusCode === 409 && err.isCode("duplicate_content")) {
        this.resumeCache.delete(cacheKey);
        this.emitProgress({
          sessionKey: filename,
          uploadId,
          filename,
          uploadedBytes: file.size,
          totalBytes: file.size,
          completedChunks: totalChunks,
          totalChunks,
          phase: "done",
        });
        return {
          fileId: err.existingFileId,
          status: "duplicate",
          duplicate: true,
          existingUrl: err.existingUrl,
          message: err.message,
        };
      }
      throw err;
    }
    this.resumeCache.delete(cacheKey);

    this.emitProgress({
      sessionKey: filename,
      uploadId,
      filename,
      uploadedBytes: file.size,
      totalBytes: file.size,
      completedChunks: totalChunks,
      totalChunks,
      phase: "polling",
    });

    const timeoutMs = (opts.pollTimeoutSeconds ?? 30) * 1000;
    const intervalMs = opts.pollIntervalMs ?? 1500;
    const deadline = Date.now() + timeoutMs;
    const result: UploadResult = { fileId: completed.file_id, status: completed.status };

    while (Date.now() < deadline) {
      const mine = await this.getMyUploads(1, 50).catch(() => null);
      const found = mine?.items.find((it) => it.file_id === completed.file_id);
      if (found) {
        result.status = found.status;
        result.rejectReason = found.reject_reason || undefined;
        if (found.status !== "pending") {
          break;
        }
      }
      await this.sleepFn(intervalMs);
    }

    this.emitProgress({
      sessionKey: filename,
      uploadId,
      filename,
      uploadedBytes: file.size,
      totalBytes: file.size,
      completedChunks: totalChunks,
      totalChunks,
      phase: "done",
    });
    return result;
  }

  getMyUploads(page = 1, pageSize = 20): Promise<OwnUploadsResponse> {
    return this.withAuthRetry(() => this.api.listOwnUploads(page, pageSize));
  }

  // ---- Interactions (S4) ----

  shareFile(fileId: number, ttlMinutes = 60): Promise<CapabilityResponse> {
    return this.withAuthRetry(() => this.api.shareFile(fileId, ttlMinutes > 0 ? ttlMinutes : undefined));
  }

  reportFile(fileId: number, reason: string): Promise<ReportResponse> {
    return this.withAuthRetry(() => this.api.reportFile(fileId, reason));
  }

  async previewFile(fileId: number): Promise<PreviewResult> {
    if (fileId <= 0) throw new Error("harness: invalid file_id");
    const node = await this.db.getNodeByFileId(fileId);
    if (node && !node.companionHas) {
      throw new Error(ERR_NO_COMPANION_PDF);
    }
    const cap = await this.api.requestPreviewToken(fileId);
    return {
      fileId,
      url: this.previewURL(cap.url),
      token: cap.token,
      expiresAt: cap.expires_at,
      publicPath: node?.companionPublicPath,
    };
  }

  private previewURL(value: string): string {
    const origin = libOrigin();
    if (!origin) return value;
    const url = new URL(value, origin);
    if (url.origin !== new URL(INDEX_GATEWAY_URL).origin || !url.pathname.startsWith("/dl/")) return value;
    return origin + url.pathname + url.search;
  }

  async toggleFavorite(fileId: number): Promise<ToggleFavoriteResult> {
    const favs = await this.getFavorites(1, 100);
    const already = favs.items.some((it) => it.id === fileId);
    if (already) {
      await this.withAuthRetry(() => this.api.removeFavorite(fileId));
    } else {
      await this.withAuthRetry(() => this.api.addFavorite(fileId));
    }
    return { fileId, favorited: !already };
  }

  getFavorites(page = 1, pageSize = 20): Promise<FavoritesResponse> {
    return this.withAuthRetry(() => this.api.listFavorites(page, pageSize));
  }

  async createCollection(title: string): Promise<CreateCollectionResponse> {
    const res = await this.withAuthRetry(() => this.api.createCollection(title));
    return { collection_id: res.collection_id };
  }

  addCollectionItem(collectionId: number, fileId: number): Promise<void> {
    return this.withAuthRetry(() => this.api.addCollectionItem(collectionId, fileId));
  }

  getCollections(page = 1, pageSize = 20): Promise<CollectionsResponse> {
    return this.withAuthRetry(() => this.api.listMyCollections(page, pageSize));
  }
}

async function sha256Hex(buffer: ArrayBuffer): Promise<string> {
  const cryptoObj = globalThis.crypto;
  if (!cryptoObj?.subtle) {
    throw new Error("Web Crypto subtle.digest unavailable");
  }
  const digest = await cryptoObj.subtle.digest("SHA-256", buffer);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, "0"))
    .join("");
}

function entryToFsNode(e: IndexEntryRaw): FsNode {
  const logical = `/${e.path}`;
  const parentPath = e.parent ? `/${e.parent}` : "/";
  const subject = e.subject || e.path.split("/")[0] || "";
  const ext = (e.ext || "").replace(/^\./, "").toLowerCase();
  const modified = e.mtime > 0 ? new Date(e.mtime * 1000).toISOString() : undefined;
  const companionHas = Boolean(e.companion?.has);
  const companionPublicPath = e.companion?.public_path ?? "";
  return {
    path: logical,
    parentPath,
    name: e.name,
    size: e.is_dir ? 0 : e.size,
    modified,
    isDir: e.is_dir,
    subject,
    ext,
    fingerprint: `${e.is_dir ? 0 : e.size}|${modified ?? ""}|`,
    hashInfo: "",
    companionPdfPath: companionHas && companionPublicPath ? companionPublicPath : undefined,
    pinyinFull: `${subject}${e.name}`.toLowerCase(),
    pinyinAbbr: `${subject}${e.name}`.toLowerCase(),
    cachedAt: new Date().toISOString(),
    fileId: e.file_id ?? 0,
    source: e.source ?? "",
    tags: e.tags,
    blobSha256: e.blob_sha256,
    title: e.title,
    companionHas,
    companionSha256: e.companion?.sha256,
    companionPublicPath: companionPublicPath || undefined,
  };
}

function linkLocalCompanionPdfs(nodes: FsNode[]): FsNode[] {
  const pdfMap = new Map<string, Map<string, string>>();
  for (const n of nodes) {
    if (n.isDir || n.ext !== "pdf") continue;
    let m = pdfMap.get(n.parentPath);
    if (!m) {
      m = new Map();
      pdfMap.set(n.parentPath, m);
    }
    m.set(n.name.toLowerCase(), n.path);
  }
  return nodes.map((n) => {
    if (n.isDir || n.companionPdfPath) return n;
    const dot = n.name.lastIndexOf(".");
    const ext = dot >= 0 ? n.name.slice(dot + 1).toLowerCase() : "";
    if (!OFFICE_EXTS.has(ext)) return n;
    const sib = pdfMap.get(n.parentPath);
    if (!sib) return n;
    const stem = dot >= 0 ? n.name.slice(0, dot).toLowerCase() : n.name.toLowerCase();
    const match = sib.get(`${n.name.toLowerCase()}.pdf`) ?? sib.get(`${stem}.pdf`);
    return match ? { ...n, companionPdfPath: match, companionHas: true } : n;
  });
}
