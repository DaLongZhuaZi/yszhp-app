// Browser OPFS storage wrapper for offline/preview files, Blob URLs, and
// quota/persistence requests (falls back to memory Map in Node tests).
export interface StorageQuota {
  usage: number;
  quota: number;
  persisted: boolean;
}

export class WebOPFS {
  private memFiles = new Map<string, Uint8Array>();
  private blobUrls = new Map<string, string>();
  private persistAttempted = false;

  private normalized(remotePath: string): string {
    return remotePath.replace(/^\/+/, "").replace(/\/+$/, "");
  }

  async requestPersistence(): Promise<boolean> {
    if (typeof navigator === "undefined" || !navigator.storage) return false;
    if (!this.persistAttempted && navigator.storage.persist) {
      this.persistAttempted = true;
      await navigator.storage.persist().catch(() => false);
    }
    if (navigator.storage.persisted) {
      return navigator.storage.persisted().catch(() => false);
    }
    return false;
  }

  async getQuotaEstimate(): Promise<StorageQuota> {
    const persisted = await this.requestPersistence();
    if (typeof navigator !== "undefined" && navigator.storage?.estimate) {
      const est = await navigator.storage.estimate().catch(() => ({ usage: 0, quota: 0 }));
      return {
        usage: est.usage ?? 0,
        quota: est.quota ?? 0,
        persisted,
      };
    }
    let used = 0;
    for (const v of this.memFiles.values()) used += v.byteLength;
    return { usage: used, quota: 0, persisted };
  }

  private async getRootDir(): Promise<FileSystemDirectoryHandle | null> {
    if (typeof navigator === "undefined" || !navigator.storage?.getDirectory) {
      return null;
    }
    return navigator.storage.getDirectory().catch(() => null);
  }

  private async resolveFileHandle(
    relPath: string,
    create: boolean,
  ): Promise<FileSystemFileHandle | null> {
    const root = await this.getRootDir();
    if (!root) return null;
    const parts = this.normalized(relPath).split("/").filter(Boolean);
    if (parts.length === 0) return null;
    let dir = root;
    for (let i = 0; i < parts.length - 1; i++) {
      dir = await dir.getDirectoryHandle(parts[i]!, { create });
    }
    return dir.getFileHandle(parts[parts.length - 1]!, { create });
  }

  async writeFile(remotePath: string, bytes: Uint8Array): Promise<void> {
    await this.requestPersistence();
    const key = this.normalized(remotePath);
    const oldUrl = this.blobUrls.get(key);
    if (oldUrl && typeof URL !== "undefined" && URL.revokeObjectURL) {
      URL.revokeObjectURL(oldUrl);
      this.blobUrls.delete(key);
    }

    const handle = await this.resolveFileHandle(key, true);
    if (!handle) {
      this.memFiles.set(key, bytes);
      return;
    }
    const writable = await handle.createWritable();
    const copy = new Uint8Array(bytes.byteLength);
    copy.set(bytes);
    await writable.write(copy.buffer);
    await writable.close();
  }

  async appendFile(remotePath: string, offset: number, chunk: Uint8Array<ArrayBuffer>): Promise<void> {
    const key = this.normalized(remotePath);
    const handle = await this.resolveFileHandle(key, true);
    if (!handle) {
      const prior = this.memFiles.get(key);
      if ((prior?.length ?? 0) !== offset) throw new Error("暂存文件偏移已改变");
      // 内存后备用于小文件和测试，避免无 OPFS 的浏览器累积大型文件。
      if (offset + chunk.length > 16 * 1024 * 1024) throw new Error("浏览器不支持大文件离线存储");
      const merged = new Uint8Array(offset + chunk.length);
      if (prior) merged.set(prior);
      merged.set(chunk, offset);
      this.memFiles.set(key, merged);
      return;
    }
    if ((await handle.getFile()).size !== offset) throw new Error("暂存文件偏移已改变");
    const writer = await handle.createWritable({ keepExistingData: offset > 0 });
    try {
      await writer.write({ type: "write", position: offset, data: chunk });
      await writer.close();
    } catch (error) {
      await writer.abort().catch(() => undefined);
      throw error;
    }
  }

  async promoteFile(part: string, remotePath: string): Promise<void> {
    const source = await this.resolveFileHandle(part, false).catch(() => null);
    if (!source) {
      const bytes = this.memFiles.get(this.normalized(part));
      if (!bytes) throw new Error("暂存文件不存在");
      await this.writeFile(remotePath, bytes);
      await this.deleteFile(part);
      return;
    }
    const dest = await this.resolveFileHandle(remotePath, true);
    if (!dest) throw new Error("浏览器存储不可用");
    const file = await source.getFile();
    await file.stream().pipeTo(await dest.createWritable());
    const key = this.normalized(remotePath);
    const previous = this.blobUrls.get(key);
    if (previous) URL.revokeObjectURL(previous);
    this.blobUrls.delete(key);
    await this.deleteFile(part);
  }

  async readFile(remotePath: string): Promise<Uint8Array | null> {
    const key = this.normalized(remotePath);
    const handle = await this.resolveFileHandle(key, false).catch(() => null);
    if (!handle) {
      return this.memFiles.get(key) ?? null;
    }
    const file = await handle.getFile();
    return new Uint8Array(await file.arrayBuffer());
  }

  async exists(remotePath: string): Promise<{ exists: boolean; size: number }> {
    const key = this.normalized(remotePath);
    const handle = await this.resolveFileHandle(key, false).catch(() => null);
    if (!handle) {
      const m = this.memFiles.get(key);
      return m ? { exists: true, size: m.byteLength } : { exists: false, size: 0 };
    }
    try {
      const f = await handle.getFile();
      return { exists: true, size: f.size };
    } catch {
      return { exists: false, size: 0 };
    }
  }

  async deleteFile(remotePath: string): Promise<void> {
    const key = this.normalized(remotePath);
    const oldUrl = this.blobUrls.get(key);
    if (oldUrl && typeof URL !== "undefined" && URL.revokeObjectURL) {
      URL.revokeObjectURL(oldUrl);
      this.blobUrls.delete(key);
    }
    this.memFiles.delete(key);
    const root = await this.getRootDir();
    if (!root) return;
    const parts = key.split("/").filter(Boolean);
    if (parts.length === 0) return;
    let dir = root;
    try {
      for (let i = 0; i < parts.length - 1; i++) {
        dir = await dir.getDirectoryHandle(parts[i]!, { create: false });
      }
      await dir.removeEntry(parts[parts.length - 1]!);
    } catch {
      // Missing entry is harmless.
    }
  }

  async getBlobUrl(remotePath: string, mime = "application/pdf"): Promise<string> {
    const key = this.normalized(remotePath);
    const cached = this.blobUrls.get(key);
    if (cached) return cached;
    if (typeof URL === "undefined" || !URL.createObjectURL) {
      const st = await this.exists(key);
      if (!st.exists) throw new Error(`opfs: file not found ${key}`);
      return `opfs://${key}`;
    }
    const handle = await this.resolveFileHandle(key, false).catch(() => null);
    if (handle) {
      const file = await handle.getFile();
      const typed = file.type === mime ? file : file.slice(0, file.size, mime);
      const url = URL.createObjectURL(typed);
      this.blobUrls.set(key, url);
      return url;
    }
    const data = this.memFiles.get(key);
    if (!data) {
      throw new Error(`opfs: file not found ${key}`);
    }
    const copy = new Uint8Array(data.byteLength);
    copy.set(data);
    const url = URL.createObjectURL(new Blob([copy.buffer], { type: mime }));
    this.blobUrls.set(key, url);
    return url;
  }
}
