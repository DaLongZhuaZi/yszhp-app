// Office extension set: same 14 extensions as Go office.IsOfficeDocument
// (internal/office/office.go) and Flutter _officeExtensions
// (app/lib/core/utils/format_utils.dart:14-27). TS cannot import Go, so
// the set is copied here; keep the three in sync.
const OFFICE_EXTENSIONS: ReadonlySet<string> = new Set([
  "doc", "docx", "ppt", "pptx",
  "xls", "xlsx", "xlsm",
  "wps", "dps", "et",
  "odt", "odp", "ods",
  "rtf",
]);

export function extOf(name: string): string {
  const i = name.lastIndexOf(".");
  return i < 0 || i === name.length - 1 ? "" : name.slice(i + 1).toLowerCase();
}

export function isOfficeDocument(name: string): boolean {
  return OFFICE_EXTENSIONS.has(extOf(name));
}
