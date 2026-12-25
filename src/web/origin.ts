// The stable Web host exposes the writer routes on the same origin.
// Other runtimes continue to use their configured gateway and mirrors.
export const LIB_WEB_ORIGIN = "https://lib.superterra.online:7443";

export function libOrigin(): string | undefined {
  return globalThis.location?.origin === LIB_WEB_ORIGIN ? LIB_WEB_ORIGIN : undefined;
}
