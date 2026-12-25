// Runtime service bridge: routes calls to native mygo bindings inside the
// Android/Windows app (where globalThis.mygo is injected), and to the
// TypeScript browser adapter in the Web runtime.
import { bind } from "mygo-runtime";
import * as mygo from "../mygo";
import { getWebAdapter } from "../web/adapter";

export * from "../mygo";

export function isWebRuntime(): boolean {
  const forcedWeb =
    typeof import.meta !== "undefined" &&
    (import.meta as { env?: Record<string, string> }).env?.VITE_RUNTIME === "web";
  if (forcedWeb) return true;
  if (typeof globalThis !== "undefined") {
    return (globalThis as unknown as { mygo?: unknown }).mygo === undefined;
  }
  return false;
}

const useWeb = isWebRuntime();
const adapter = useWeb ? getWebAdapter() : null;

export const Auth: typeof mygo.Auth = adapter ? (adapter.Auth as unknown as typeof mygo.Auth) : mygo.Auth;
export const Catalog: typeof mygo.Catalog = adapter ? (adapter.Catalog as unknown as typeof mygo.Catalog) : mygo.Catalog;
export const Search: typeof mygo.Search = adapter ? (adapter.Search as unknown as typeof mygo.Search) : mygo.Search;
export const Mirror: typeof mygo.Mirror = adapter ? (adapter.Mirror as unknown as typeof mygo.Mirror) : mygo.Mirror;
export const Library: typeof mygo.Library = adapter ? (adapter.Library as unknown as typeof mygo.Library) : mygo.Library;
export const Reader: typeof mygo.Reader = adapter ? (adapter.Reader as unknown as typeof mygo.Reader) : mygo.Reader;
export const Office: typeof mygo.Office = adapter ? (adapter.Office as unknown as typeof mygo.Office) : mygo.Office;
export const System: typeof mygo.System = adapter ? (adapter.System as unknown as typeof mygo.System) : mygo.System;
export const Updater: typeof mygo.Updater = adapter ? (adapter.Updater as unknown as typeof mygo.Updater) : mygo.Updater;
export const Harness: typeof mygo.Harness = adapter ? (adapter.Harness as unknown as typeof mygo.Harness) : mygo.Harness;
export const events: typeof mygo.events = adapter ? (adapter.events as unknown as typeof mygo.events) : mygo.events;

export function uploadSelectedFile(
  target: File | string,
  opts: mygo.UploadOptions = {},
): Promise<mygo.UploadResult | null> {
  return Harness.uploadFile(target as unknown as string, opts);
}

export const pickNativeUpload = bind<[], string>("System.PickUploadFile", () => []);
