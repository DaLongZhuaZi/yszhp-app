// Library service: thin frontend facade over the Go Library binding.
//
// NOTE (coordinator step): this file imports Library / CachedFile /
// Favorite / RecentItem / ReadingProgress / StorageInfo from ../mygo,
// which only exist after main.go binds the Library service and `mygo
// generate` regenerates src/mygo.ts (Go methods ListOffline /
// ListRecent / ListFavorites / ToggleFavorite / IsFavorite /
// RecordRecentOpen / SaveReadingProgress / GetReadingProgress /
// RefreshFromDisk / EnforceLimit / GetStorageInfo ->
// library.listOffline / listRecent / listFavorites / toggleFavorite /
// isFavorite / recordRecentOpen / saveReadingProgress /
// getReadingProgress / refreshFromDisk / enforceLimit / getStorageInfo).
// Do not hand-edit src/mygo.ts; regenerate it.
//
// Contract note: the Go method names below are the ones worker A was
// given (see the M3 brief). Times arrive as unix-millis numbers, field
// names follow the Go json tags.
import {
  Library,
  type CachedFile,
  type Favorite,
  type ReadingProgress,
  type RecentItem,
  type StorageInfo,
} from "../platform/bridge";

export type { CachedFile, Favorite, ReadingProgress, RecentItem, StorageInfo };

/** List downloaded (offline-tier) files; empty subject = all. */
export function listOffline(subject: string): Promise<CachedFile[]> {
  return Library.listOffline(subject);
}

/**
 * The cached_files row for remotePath, in either tier. Rejects with
 * ErrCachedFileNotFound when there is no row. Callers that need one
 * tier check the returned row's `tier` field.
 */
export function getCachedFile(remotePath: string): Promise<CachedFile> {
  return Library.getCachedFile(remotePath);
}

export function listRecent(limit: number): Promise<RecentItem[]> {
  return Library.listRecent(limit);
}

export function listFavorites(): Promise<Favorite[]> {
  return Library.listFavorites();
}

/** Toggle a favorite; resolves to the state after the toggle. */
export function toggleFavorite(
  remotePath: string,
  name: string,
  isDir: boolean,
  subject: string,
  size: number,
): Promise<boolean> {
  return Library.toggleFavorite(remotePath, name, isDir, subject, size);
}

export function isFavorite(remotePath: string): Promise<boolean> {
  return Library.isFavorite(remotePath);
}

/** Record that a file was opened (recent list + lastPage/totalPages). */
export function recordRecentOpen(
  remotePath: string,
  name: string,
  subject: string,
  size: number,
  ext: string,
): Promise<void> {
  return Library.recordRecentOpen(remotePath, name, subject, size, ext);
}

export function saveReadingProgress(
  remotePath: string,
  lastPage: number,
  totalPages: number,
): Promise<void> {
  return Library.saveReadingProgress(remotePath, lastPage, totalPages);
}

/**
 * Reading progress for a file, or null when there is none. The Go side
 * returns ErrProgressNotFound for a file never opened in the reader, so
 * a rejection here is "no progress", not a failure.
 */
export async function getReadingProgress(
  remotePath: string,
): Promise<ReadingProgress | null> {
  try {
    return await Library.getReadingProgress(remotePath);
  } catch {
    return null;
  }
}

/** Re-scan the vault directory on disk; resolves to files (re)seen. */
export function refreshFromDisk(): Promise<number> {
  return Library.refreshFromDisk();
}

/** Enforce the storage limit (LRU eviction); resolves to bytes freed. */
export function enforceLimit(): Promise<number> {
  return Library.enforceLimit();
}

/**
 * Delete every preview-tier (L2) row and its disk file; resolves to
 * bytes freed. Offline-tier (L3) rows, the FTS index and in-progress
 * downloads are untouched. This is the storage page's "clear all of
 * L2" operation; enforceLimit only ever frees the over-limit part.
 */
export function clearPreviewCache(): Promise<number> {
  return Library.clearPreviewCache();
}

export function getStorageInfo(): Promise<StorageInfo> {
  return Library.getStorageInfo();
}

/**
 * Open a downloaded file with the system reader (M3 minimal PDF open).
 *
 * CONTRACT EXTENSION (not in worker A's original method list — needs
 * the coordinator's sign-off and one Go method on the Library service):
 *   Library.OpenFile(localPath string) error
 * Go side: `mygo.Share(mygo.ShareOptions{Files: []string{localPath}})`
 * (plan §5 share_export_service: mygo.Share shows the system share
 * sheet / ACTION_SEND chooser, which offers the installed PDF readers).
 * Chosen over a minimal pdf.js embed because pdf.js (version pin,
 * worker bundling, CJK, 50MB perf) is M4's component, and embedding it
 * in M3 would drag M4's scope forward plus need a package.json change
 * outside this worker's file scope. No page info comes back from the
 * system reader, so callers must not invent reading progress.
 */
export function openFile(localPath: string): Promise<void> {
  return Library.openFile(localPath);
}
