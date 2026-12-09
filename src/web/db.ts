// Browser IndexedDB metadata store (with an automatic in-memory fallback
// for Node/unit-test environments).
import type {
  CachedFile,
  DownloadTask,
  Favorite,
  FsNode,
  ReadingProgress,
  RecentItem,
} from "../mygo";

const DB_NAME = "yszhp_web_v1";
const DB_VERSION = 3;

export type StoreName =
  | "fs_nodes"
  | "sync_meta"
  | "cached_files"
  | "download_tasks"
  | "favorites"
  | "recent_items"
  | "reading_progress"
  | "settings"
  | "auth_tokens";

const ALL_STORES: { name: StoreName; keyPath: string }[] = [
  { name: "fs_nodes", keyPath: "path" },
  { name: "sync_meta", keyPath: "key" },
  { name: "cached_files", keyPath: "remotePath" },
  { name: "download_tasks", keyPath: "id" },
  { name: "favorites", keyPath: "remotePath" },
  { name: "recent_items", keyPath: "remotePath" },
  { name: "reading_progress", keyPath: "remotePath" },
  { name: "settings", keyPath: "key" },
  { name: "auth_tokens", keyPath: "key" },
];

function orderedNodes(nodes: Iterable<FsNode>) {
  return [...nodes]
    .sort((a, b) => Number(b.isDir) - Number(a.isDir) ||
      a.name.localeCompare(b.name) || a.path.localeCompare(b.path))
    .map((node, directoryRank) => ({ ...node, directoryRank }));
}

export interface KVRecord {
  key: string;
  value: string;
  updatedAt?: number;
}

export class WebDB {
  private idbPromise: Promise<IDBDatabase | null> | null = null;
  private mem = new Map<StoreName, Map<string, unknown>>();

  private memStore(name: StoreName): Map<string, unknown> {
    let m = this.mem.get(name);
    if (!m) {
      m = new Map();
      this.mem.set(name, m);
    }
    return m;
  }

  private openIDB(): Promise<IDBDatabase | null> {
    if (typeof indexedDB === "undefined") {
      return Promise.resolve(null);
    }
    if (!this.idbPromise) {
      this.idbPromise = new Promise((resolve) => {
        const req = indexedDB.open(DB_NAME, DB_VERSION);
        req.onupgradeneeded = () => {
          const db = req.result;
          for (const s of ALL_STORES) {
            if (!db.objectStoreNames.contains(s.name)) {
              db.createObjectStore(s.name, { keyPath: s.keyPath });
            }
          }
          const nodes = req.transaction!.objectStore("fs_nodes");
          if (!nodes.indexNames.contains("by_parent")) nodes.createIndex("by_parent", "parentPath");
          if (!nodes.indexNames.contains("by_directory_order")) {
            nodes.createIndex("by_directory_order", ["parentPath", "directoryRank"]);
            // 升级事务内回填旧索引，失败时整个升级回滚。
            const all = nodes.getAll();
            all.onsuccess = () => {
              for (const node of orderedNodes(all.result as FsNode[])) nodes.put(node);
            };
          }
        };
        req.onsuccess = () => {
          const db = req.result;
          db.onversionchange = () => {
            db.close();
            this.idbPromise = null;
          };
          resolve(db);
        };
        req.onerror = () => resolve(null);
      });
    }
    return this.idbPromise;
  }

  private keyFor(store: StoreName, value: Record<string, unknown>): string {
    const spec = ALL_STORES.find((s) => s.name === store)!;
    return String(value[spec.keyPath] ?? "");
  }

  async get<T>(store: StoreName, key: string): Promise<T | null> {
    const db = await this.openIDB();
    if (!db) {
      return (this.memStore(store).get(key) as T | undefined) ?? null;
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction(store, "readonly");
      const req = tx.objectStore(store).get(key);
      req.onsuccess = () => resolve((req.result as T | undefined) ?? null);
      req.onerror = () => reject(req.error);
    });
  }

  async put<T extends object>(store: StoreName, value: T): Promise<void> {
    const db = await this.openIDB();
    if (!db) {
      const k = this.keyFor(store, value as Record<string, unknown>);
      this.memStore(store).set(k, value);
      return;
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction(store, "readwrite");
      tx.objectStore(store).put(value);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  }

  async del(store: StoreName, key: string): Promise<void> {
    const db = await this.openIDB();
    if (!db) {
      this.memStore(store).delete(key);
      return;
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction(store, "readwrite");
      tx.objectStore(store).delete(key);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  }

  async clear(store: StoreName): Promise<void> {
    const db = await this.openIDB();
    if (!db) {
      this.memStore(store).clear();
      return;
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction(store, "readwrite");
      tx.objectStore(store).clear();
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  }

  async getAll<T>(store: StoreName): Promise<T[]> {
    const db = await this.openIDB();
    if (!db) {
      return [...this.memStore(store).values()] as T[];
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction(store, "readonly");
      const req = tx.objectStore(store).getAll();
      req.onsuccess = () => resolve((req.result as T[]) ?? []);
      req.onerror = () => reject(req.error);
    });
  }

  async hasNodes(): Promise<boolean> {
    const db = await this.openIDB();
    if (!db) return this.memStore("fs_nodes").size > 0;
    return new Promise((resolve, reject) => {
      const req = db.transaction("fs_nodes").objectStore("fs_nodes").count();
      req.onsuccess = () => resolve(req.result > 0);
      req.onerror = () => reject(req.error);
    });
  }

  async listChildren(parentPath: string, page = 1, perPage = 0): Promise<{ items: FsNode[]; total: number }> {
    const db = await this.openIDB();
    const offset = perPage > 0 ? (Math.max(page, 1) - 1) * perPage : 0;
    if (!db) {
      const children = orderedNodes(this.memStore("fs_nodes").values() as Iterable<FsNode>)
        .filter((node) => node.parentPath === parentPath);
      return { items: perPage > 0 ? children.slice(offset, offset + perPage) : children, total: children.length };
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction("fs_nodes");
      const store = tx.objectStore("fs_nodes");
      const count = store.index("by_parent").count(parentPath);
      const range = IDBKeyRange.bound([parentPath, 0], [parentPath, Number.MAX_SAFE_INTEGER]);
      const request = store.index("by_directory_order").openCursor(range);
      const items: FsNode[] = [];
      let skipped = false;
      request.onsuccess = () => {
        const cursor = request.result;
        if (!cursor) return;
        if (!skipped && offset > 0) {
          skipped = true;
          cursor.advance(offset);
          return;
        }
        items.push(cursor.value as FsNode);
        if (perPage <= 0 || items.length < perPage) cursor.continue();
      };
      tx.oncomplete = () => resolve({ items, total: count.result });
      tx.onabort = () => reject(tx.error);
    });
  }

  async replaceNodes(nodes: FsNode[]): Promise<void> {
    const db = await this.openIDB();
    if (!db) {
      const m = this.memStore("fs_nodes");
      m.clear();
      for (const n of nodes) m.set(n.path, n);
      return;
    }
    return new Promise((resolve, reject) => {
      const tx = db.transaction("fs_nodes", "readwrite");
      const os = tx.objectStore("fs_nodes");
      os.clear();
      for (const n of orderedNodes(nodes)) os.put(n);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  }

  async getNodeByFileId(fileId: number): Promise<FsNode | null> {
    const all = await this.getAll<FsNode>("fs_nodes");
    return all.find((n) => n.fileId === fileId) ?? null;
  }

  // Typed helpers for service consumers
  getSetting(key: string): Promise<KVRecord | null> {
    return this.get<KVRecord>("settings", key);
  }
  setSetting(key: string, value: string): Promise<void> {
    return this.put("settings", { key, value, updatedAt: Date.now() });
  }
  getCachedFiles(): Promise<CachedFile[]> {
    return this.getAll<CachedFile>("cached_files");
  }
  getDownloadTasks(): Promise<DownloadTask[]> {
    return this.getAll<DownloadTask>("download_tasks");
  }
  getFavorites(): Promise<Favorite[]> {
    return this.getAll<Favorite>("favorites");
  }
  getRecents(): Promise<RecentItem[]> {
    return this.getAll<RecentItem>("recent_items");
  }
  getProgress(remotePath: string): Promise<ReadingProgress | null> {
    return this.get<ReadingProgress>("reading_progress", remotePath);
  }
}
