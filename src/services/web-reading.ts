interface Reading {
  path: string;
  original: string;
  page: number;
}
const storageKey = "yszhp:web-reading";

export function webReading(): Reading[] {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(storageKey) || "[]");
    return Array.isArray(saved) ? saved.filter((r): r is Reading =>
      !!r && typeof r.path === "string" && typeof r.original === "string" &&
      Number.isInteger(r.page) && r.page > 0,
    ).slice(0, 3) : [];
  } catch { return []; }
}

export function setWebReading(entry: Reading): void {
  try {
    localStorage.setItem(storageKey, JSON.stringify([entry, ...webReading().filter((r) => r.original !== entry.original)].slice(0, 3)));
  } catch { /* Reading still works with storage disabled. */ }
}
