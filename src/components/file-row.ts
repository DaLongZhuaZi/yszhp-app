// File row in the mygo-music trackRow pattern (UI study §2.2):
// [icon 26px] [title 14/500 + subtitle 12.5 muted] [status column, right].
// Shared by the catalog list and the search results. Mobile: the action
// stays visible (no hover-only key actions, study §5.6).

export interface FileRowItem {
  name: string;
  size: number;
  isDir: boolean;
  /** ISO date string, when known. */
  modified?: string;
  /** Subtitle override (e.g. "远程结果 · 12 KB"). */
  subtitle?: string;
}

export interface FileRowOptions {
  onClick?: (item: FileRowItem) => void;
  /** Right-column text override (default: size for files, "›" for dirs). */
  status?: string;
  /** Extra class for state styling (e.g. "is-selected"). */
  className?: string;
  /** Stagger index for the first-screen enter animation (first 10 rows). */
  index?: number;
}

const FOLDER_ICON =
  '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>';
const FILE_ICON =
  '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"><path d="M6 2h8l4 4v16a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1z"/><path d="M14 2v4h4"/></svg>';

export function formatSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return "—";
  if (bytes === 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let v = bytes;
  let u = 0;
  while (v >= 1024 && u < units.length - 1) {
    v /= 1024;
    u++;
  }
  return `${v >= 100 || u === 0 ? Math.round(v) : v.toFixed(1)} ${units[u]}`;
}

export function formatDate(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString(undefined, {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  });
}

export function createFileRow(item: FileRowItem, opts: FileRowOptions = {}): HTMLElement {
  const row = document.createElement("div");
  row.className = `file-row${item.isDir ? " is-dir" : ""}${opts.className ? ` ${opts.className}` : ""}`;
  row.tabIndex = 0;
  row.setAttribute("role", "button");

  const icon = document.createElement("span");
  icon.className = "file-row-icon";
  icon.innerHTML = item.isDir ? FOLDER_ICON : FILE_ICON;
  row.appendChild(icon);

  const body = document.createElement("span");
  body.className = "file-row-body";
  const title = document.createElement("span");
  title.className = "file-row-title";
  title.textContent = item.name;
  body.appendChild(title);
  const subtitle = document.createElement("span");
  subtitle.className = "file-row-subtitle";
  subtitle.textContent =
    item.subtitle ??
    (item.isDir
      ? "文件夹"
      : [formatSize(item.size), formatDate(item.modified)].filter(Boolean).join(" · "));
  body.appendChild(subtitle);
  row.appendChild(body);

  const status = document.createElement("span");
  status.className = "file-row-status";
  status.textContent = opts.status ?? (item.isDir ? "›" : formatSize(item.size));
  row.appendChild(status);

  if (opts.onClick) {
    const activate = () => opts.onClick!(item);
    row.addEventListener("click", activate);
    row.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        activate();
      }
    });
  }
  if (opts.index !== undefined && opts.index < 10) {
    row.style.setProperty("--i", String(opts.index));
    row.classList.add("row-enter");
  }
  return row;
}
