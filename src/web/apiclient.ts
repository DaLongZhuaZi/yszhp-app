import { libOrigin } from "./origin";
// Low-level fetch client for the unified gateway API
// (https://api.superterra.online:7443/api/v1).
export const DEFAULT_API_BASE_URL = "https://api.superterra.online:7443/api/v1";

export class WebAPIError extends Error {
  statusCode: number;
  code: string;
  retryAfter: number;
  existingFileId: number;
  existingUrl: string;

  constructor(
    statusCode: number,
    code: string,
    message: string,
    retryAfter = 0,
    existingFileId = 0,
    existingUrl = "",
  ) {
    super(code ? `apiclient: HTTP ${statusCode} ${code}: ${message}` : `apiclient: HTTP ${statusCode}: ${message}`);
    this.name = "WebAPIError";
    this.statusCode = statusCode;
    this.code = code;
    this.retryAfter = retryAfter;
    this.existingFileId = existingFileId;
    this.existingUrl = existingUrl;
  }

  isCode(code: string): boolean {
    return this.code === code;
  }
}

export interface RegisterResult {
  user_id: string | number;
  email_verification_required: boolean;
}

export interface LoginResult {
  token: string;
  expires_in: number;
  refresh_token: string;
}

export interface UserProfile {
  user_id: number;
  email: string;
  status: string;
}

export interface CreateUploadResult {
  upload_id: string;
  chunk_size: number;
}

export interface UploadSessionStatus {
  received_chunks: number[];
  total_chunks: number;
}

export interface CompleteUploadResult {
  file_id: number;
  status: string;
}

export interface OwnUploadItem {
  file_id: number;
  title: string;
  status: string;
  reject_reason: string;
  created_at: number;
}

export interface OwnUploadsPage {
  items: OwnUploadItem[];
  total: number;
  page: number;
  page_size: number;
}

export interface CapabilityTokenResult {
  url: string;
  token: string;
  expires_at: number;
}

export interface ReportResult {
  report_id: number;
}

export interface FavoriteRemoteItem {
  id: number;
  title: string;
  subject: string | null;
  tags: string[];
  size: number;
  ext: string;
  source: string;
  version: number;
  created_at: number;
}

export interface FavoritesPage {
  items: FavoriteRemoteItem[];
  total: number;
  page: number;
  page_size: number;
}

export interface CollectionRemoteItem {
  id: number;
  title: string;
  created_at: number;
}

export interface CollectionsPage {
  items: CollectionRemoteItem[];
  total: number;
  page: number;
  page_size: number;
}

export type FetchLike = (input: string, init?: RequestInit) => Promise<Response>;

export interface WebAPIClientOptions {
  baseUrl?: string;
  appKey?: string;
  fetchImpl?: FetchLike;
}

export class WebAPIClient {
  readonly baseUrl: string;
  private readonly appKey: string;
  private readonly fetchImpl: FetchLike;
  private jwt = "";

  constructor(opts: WebAPIClientOptions = {}) {
    const envAppKey =
      typeof import.meta !== "undefined"
        ? ((import.meta as unknown as { env?: Record<string, string> }).env?.VITE_APP_KEY ?? "")
        : "";
    const origin = libOrigin();
    this.baseUrl = (opts.baseUrl ?? (origin ? origin + "/api/v1" : DEFAULT_API_BASE_URL)).replace(/\/+$/, "");
    this.appKey = opts.appKey ?? envAppKey;
    this.fetchImpl =
      opts.fetchImpl ??
      ((input, init) => {
        if (typeof globalThis.fetch !== "function") {
          throw new Error("fetch is unavailable");
        }
        return globalThis.fetch(input, init);
      });
  }

  setJWT(jwt: string): void {
    this.jwt = jwt;
  }

  getJWT(): string {
    return this.jwt;
  }

  private async requestJSON<T>(
    method: string,
    path: string,
    body: unknown,
    auth: "none" | "bearer" | "appKey",
  ): Promise<T> {
    const headers: Record<string, string> = { Accept: "application/json" };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    if (auth === "bearer") {
      if (!this.jwt) throw new Error(`apiclient: ${method} ${path} requires login`);
      headers["Authorization"] = `Bearer ${this.jwt}`;
    } else if (auth === "appKey" && this.appKey) {
      headers["X-App-Key"] = this.appKey;
    }

    const resp = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    if (!resp.ok) {
      throw await this.parseError(resp);
    }
    const text = await resp.text();
    if (!text) return undefined as T;
    return JSON.parse(text) as T;
  }

  private async requestRaw<T>(
    method: string,
    path: string,
    body: Blob | Uint8Array | ArrayBuffer,
    auth: "bearer",
  ): Promise<T> {
    if (!this.jwt) throw new Error(`apiclient: ${method} ${path} requires login`);
    const headers: Record<string, string> = {
      Accept: "application/json",
      "Content-Type": "application/octet-stream",
      Authorization: `Bearer ${this.jwt}`,
    };
    const payload: BodyInit =
      body instanceof Uint8Array
        ? (body.buffer.slice(body.byteOffset, body.byteOffset + body.byteLength) as ArrayBuffer)
        : body;
    const resp = await this.fetchImpl(`${this.baseUrl}${path}`, {
      method,
      headers,
      body: payload,
    });
    if (!resp.ok) {
      throw await this.parseError(resp);
    }
    const text = await resp.text();
    return (text ? JSON.parse(text) : undefined) as T;
  }

  private async parseError(resp: Response): Promise<WebAPIError> {
    const retryAfterRaw = resp.headers.get("Retry-After") ?? "";
    const retryAfter = /^\d+$/.test(retryAfterRaw.trim()) ? Number(retryAfterRaw.trim()) : 0;
    const text = await resp.text().catch(() => "");
    try {
      const parsed = JSON.parse(text) as {
        error?: string;
        message?: string;
        existing_file_id?: number;
        existing_url?: string;
      };
      if (parsed && (parsed.error || parsed.message)) {
        return new WebAPIError(
          resp.status,
          parsed.error ?? "",
          parsed.message || parsed.error || resp.statusText,
          retryAfter,
          parsed.existing_file_id ?? 0,
          parsed.existing_url ?? "",
        );
      }
    } catch {
      // Non-JSON error body falls through.
    }
    return new WebAPIError(resp.status, "", text.trim() || resp.statusText, retryAfter);
  }

  register(email: string, password: string, turnstile_token: string): Promise<RegisterResult> {
    return this.requestJSON("POST", "/auth/register", { email, password, turnstile_token }, "none");
  }

  forgotPassword(email: string): Promise<{ ok: boolean }> {
    return this.requestJSON("POST", "/auth/forgot-password", { email }, "none");
  }

  resetPassword(email: string, code: string, new_password: string): Promise<{ ok: boolean }> {
    return this.requestJSON("POST", "/auth/reset-password", { email, code, new_password }, "none");
  }

  verify(email: string, code: string): Promise<{ verified: boolean }> {
    return this.requestJSON("POST", "/auth/verify", { email, code }, "none");
  }

  verifyResend(email: string): Promise<{ ok: boolean }> {
    return this.requestJSON("POST", "/auth/verify-resend", { email }, "none");
  }

  login(email: string, password: string, turnstile_token: string): Promise<LoginResult> {
    return this.requestJSON("POST", "/auth/login", { email, password, turnstile_token }, "none");
  }

  refresh(refreshToken: string): Promise<LoginResult> {
    return this.requestJSON("POST", "/auth/refresh", { refresh_token: refreshToken }, "none");
  }

  logout(refreshToken: string): Promise<{ ok: boolean }> {
    return this.requestJSON("POST", "/auth/logout", { refresh_token: refreshToken }, "bearer");
  }

  changePassword(oldPassword: string, newPassword: string): Promise<{ ok: boolean }> {
    return this.requestJSON(
      "POST",
      "/auth/change-password",
      { old_password: oldPassword, new_password: newPassword },
      "bearer",
    );
  }

  me(): Promise<UserProfile> {
    return this.requestJSON("GET", "/auth/me", undefined, "bearer");
  }

  createUpload(filename: string, size: number, ext: string): Promise<CreateUploadResult> {
    return this.requestJSON("POST", "/uploads", { filename, size, ext }, "bearer");
  }

  putUploadChunk(
    uploadId: string,
    chunkIndex: number,
    chunk: Blob | Uint8Array | ArrayBuffer,
  ): Promise<{ received: number }> {
    return this.requestRaw(
      "PUT",
      `/uploads/${encodeURIComponent(uploadId)}/chunks/${chunkIndex}`,
      chunk,
      "bearer",
    );
  }

  getUpload(uploadId: string): Promise<UploadSessionStatus> {
    return this.requestJSON("GET", `/uploads/${encodeURIComponent(uploadId)}`, undefined, "bearer");
  }

  completeUpload(uploadId: string, sha256: string): Promise<CompleteUploadResult> {
    return this.requestJSON(
      "POST",
      `/uploads/${encodeURIComponent(uploadId)}/complete`,
      { sha256: sha256.toLowerCase() },
      "bearer",
    );
  }

  listOwnUploads(page = 1, pageSize = 20): Promise<OwnUploadsPage> {
    return this.requestJSON("GET", `/uploads/mine?page=${page}&page_size=${pageSize}`, undefined, "bearer");
  }

  shareFile(fileId: number, ttlMinutes?: number): Promise<CapabilityTokenResult> {
    const body: Record<string, unknown> = { purpose: "share" };
    if (ttlMinutes && ttlMinutes > 0) body.ttl_minutes = ttlMinutes;
    return this.requestJSON("POST", `/files/${fileId}/share`, body, "bearer");
  }

  reportFile(fileId: number, reason: string): Promise<ReportResult> {
    return this.requestJSON("POST", `/files/${fileId}/report`, { reason }, "bearer");
  }

  requestPreviewToken(fileId: number, ttlMinutes?: number): Promise<CapabilityTokenResult> {
    const body: Record<string, unknown> = { file_id: fileId };
    if (ttlMinutes && ttlMinutes > 0) body.ttl_minutes = ttlMinutes;
    return this.requestJSON("POST", "/tokens/preview", body, "appKey");
  }

  addFavorite(fileId: number): Promise<{ file_id: number; created_at: number }> {
    return this.requestJSON("POST", `/favorites/${fileId}`, undefined, "bearer");
  }

  removeFavorite(fileId: number): Promise<{ deleted: boolean }> {
    return this.requestJSON("DELETE", `/favorites/${fileId}`, undefined, "bearer");
  }

  listFavorites(page = 1, pageSize = 20): Promise<FavoritesPage> {
    return this.requestJSON("GET", `/favorites?page=${page}&page_size=${pageSize}`, undefined, "bearer");
  }

  createCollection(title: string): Promise<{ collection_id: number }> {
    return this.requestJSON("POST", "/collections", { title }, "bearer");
  }

  addCollectionItem(collectionId: number, fileId: number): Promise<void> {
    return this.requestJSON("POST", `/collections/${collectionId}/items`, { file_id: fileId }, "bearer");
  }

  listMyCollections(page = 1, pageSize = 20): Promise<CollectionsPage> {
    return this.requestJSON("GET", `/collections/mine?page=${page}&page_size=${pageSize}`, undefined, "bearer");
  }
}
