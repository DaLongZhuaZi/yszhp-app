// Reader service: thin frontend facade over the Go Reader binding.
//
// NOTE (coordinator step): this file prefers the generated `Reader`
// binding from ../mygo, which only exists after main.go binds the
// Reader service (`mygo.BindAs("Reader", readerSvc)`) and `mygo
// generate` regenerates src/mygo.ts (Go methods Prepare / FileURL ->
// reader.prepare / reader.fileUrl; PreparedFile fields localPath /
// fileUrl / sizeBytes / downloaded). Do not hand-edit src/mygo.ts.
//
// Until that wiring lands, preparePdf falls back to the already
// generated Library binding: it resolves the file through
// listOffline (cached_files) and builds the yszhp-files:// URL with
// the TypeScript port of Go reader.FileURL below. The fallback returns
// the same shape, so src/pages/pdf-reader.ts works unchanged either
// way; once `mygo generate` has run, the binding path is taken and
// the fallback is dead code for that build.
//
// The URL rule (both sides): yszhp-files:/// + the vault-relative
// path (remote path without its leading "/"), slashes preserved, each
// segment escaped. Go uses url.PathEscape per segment; here
// encodeURIComponent per segment is the equivalent (it escapes at
// least as much, and the Go FileServer decodes %XX the same way).
import * as mygo from "../platform/bridge";
import { listOffline } from "./library";

/** One resolved file, mirroring Go reader.PreparedFile. */
export interface PreparedFile {
  localPath: string;
  fileUrl: string;
  sizeBytes: number;
  downloaded: boolean;
}

type ReaderBinding = {
  prepare: (remotePath: string) => Promise<PreparedFile>;
  // Generated name for Go FileURL is spelling-dependent (fileUrl vs
  // fileURL); accept either. preparePdf (the page's only call) uses
  // `prepare`, whose generated name is unambiguous.
  fileUrl?: (remotePath: string) => Promise<string>;
  fileURL?: (remotePath: string) => Promise<string>;
};

/** The generated Reader binding, or null before `mygo generate`. */
function readerBinding(): ReaderBinding | null {
  const r = (mygo as unknown as { Reader?: ReaderBinding }).Reader;
  return r ?? null;
}

/** TypeScript port of Go reader.FileURL (pure URL construction). */
export function fileUrlFor(remotePath: string): string {
  const rel = remotePath.replace(/^\/+/, "").replace(/\/+$/, "");
  if (rel === "") throw new Error("reader: empty remote path");
  for (const seg of rel.split("/")) {
    if (seg === "" || seg === "." || seg === "..") {
      throw new Error(`reader: invalid path segment ${JSON.stringify(seg)}`);
    }
  }
  return `yszhp-files:///${rel.split("/").map((s) => encodeURIComponent(s)).join("/")}`;
}

/**
 * Resolve a remote path to its local file state. Prefers the Go Reader
 * binding (Prepare: cached_files lookup + on-disk check); before the
 * binding is generated, resolves via the offline registry instead.
 * Never downloaded -> {downloaded: false} with no error.
 */
export async function preparePdf(remotePath: string): Promise<PreparedFile> {
  const binding = readerBinding();
  if (binding) return binding.prepare(remotePath);
  const rel = remotePath.replace(/^\/+/, "");
  const files = await listOffline("");
  const row = files.find((f) => f.remotePath === remotePath || f.remotePath === rel || f.remotePath === `/${rel}`);
  return {
    localPath: row?.localPath ?? "",
    fileUrl: fileUrlFor(remotePath),
    sizeBytes: row?.sizeBytes ?? 0,
    // The registry only holds files that were downloaded; a row means
    // downloaded (the Go side additionally stats the file — after
    // wiring, that check applies; a stale row surfaces as a load
    // error in the reader page, which reports it explicitly).
    downloaded: row !== undefined,
  };
}

/** File URL via the Go binding when generated, else the local port. */
export async function readerFileUrl(remotePath: string): Promise<string> {
  const binding = readerBinding();
  const fn = binding?.fileUrl ?? binding?.fileURL;
  if (fn) return fn(remotePath);
  return fileUrlFor(remotePath);
}
