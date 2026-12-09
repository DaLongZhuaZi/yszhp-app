// Runtime service bridge: re-exports service bindings so UI pages and
// domain services remain identical between mygo (Android/Windows) and Web.
import * as mygo from "../mygo";
export * from "../mygo";

export function isWebRuntime(): boolean {
  return (
    typeof import.meta !== "undefined" &&
    (import.meta as { env?: Record<string, string> }).env?.VITE_RUNTIME === "web"
  );
}

/**
 * Helper to invoke Harness.uploadFile from UI: accepts a local path string
 * on native mygo or a browser File object in the Web runtime.
 */
export function uploadSelectedFile(
  target: File | string,
  opts: mygo.UploadOptions = {},
): Promise<mygo.UploadResult | null> {
  return mygo.Harness.uploadFile(target as unknown as string, opts);
}
