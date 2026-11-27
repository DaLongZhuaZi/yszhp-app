// Package office is the M4 Office four-level chain, Go side.
//
// It owns the two pieces of Office logic that must stay identical
// everywhere they are used:
//
//   - IsOfficeDocument: the Office extension set, a verbatim port of
//     Flutter's isOfficeDocument (app/lib/core/utils/format_utils.dart:
//     _officeExtensions at lines 14-27, isOfficeDocument at 111-112).
//     internal/index (companion-PDF linking at ingest) and this package
//     share this one definition; the TypeScript page carries a copy of
//     the same set (src/pages/office-viewer.ts) because TS cannot import
//     Go, and that copy cites this file.
//   - BuildKkFileViewURL: the kkFileView URL formula, a verbatim port of
//     Flutter's buildKkFileViewUrl (app/lib/core/network/mirror_path.dart:
//     117-125).
//
// L2 AVAILABILITY CONCLUSION (kkFileView online preview):
//
// kkFileView previews a file by having ITS server fetch the file URL
// itself; the app never uploads the file and cannot attach anything to
// that server-to-server fetch — no X-App-Key header, no
// "Referer: https://yszhp.gyrs.xyz". The mirror /dl/ endpoint only
// serves a request carrying one of those two credentials and answers
// 403 to everything else, so a kkFileView fetch of a /dl/ URL is
// refused. The only URL kkFileView could fetch — the source station's
// signed direct link (OpenList /api/fs/get rawUrl,
// https://yszhp.gyrs.xyz/p/<path>?sign=...) — died with the source
// station (shut down 2026-11-27), and there is no replacement signer.
//
// Therefore, under a mirror-only deployment, L2 has NO application-side
// solution: the correct behaviour is "unavailable, with the reason
// shown", never a silent failure and never a dead link presented as an
// actionable button. BuildKkFileViewURL stays in the tree (and is
// unit-tested) so the URL construction is ready the day a fetchable
// file URL exists again; the office page keeps the construction logic
// behind an explicit enable condition and does not call it today.
//
// NODE-SIDE FUTURE OPTIONS (M5/M6 proposals, NOT implemented here):
//
//   - A time-limited preview grant: the node mints a short-lived,
//     single-use (or kkFileView-server-IP-bound) token for one file and
//     /dl/ accepts it without X-App-Key/Referer. kkFileView then gets a
//     URL like /dl/<path>?preview=<token> that it can fetch. The grant
//     must be scoped to one file, expire in minutes, and be issued only
//     on an authenticated app request — it must NOT become a general
//     unauthenticated /dl/ bypass.
//   - A node-side fetch proxy: the node itself fetches the file and
//     streams it to kkFileView (or runs its own kkFileView instance
//     next to the mirror, where /dl/ can trust loopback). This keeps
//     all auth inside the node, but it is a new service to run.
//
// Either option is a node/nginx change, not an app change; do not
// "fix" L2 by loosening mirror auth, changing nginx, or re-pointing
// the app at an unauthenticated URL.
package office

import (
	"encoding/base64"
	"net/url"
	"strings"

	"yszhp-mygo-spike/internal/store"
)

// DefaultKkFileViewBase is the kkFileView base URL (Flutter
// AppConfig.defaultKkFileViewBase, app/lib/core/config/app_config.dart:44).
const DefaultKkFileViewBase = "https://kkfile.gyrs.xyz"

// officeExtensions is the exact Office extension set from Flutter's
// _officeExtensions (format_utils.dart:14-27), all lowercase, no dots.
var officeExtensions = map[string]struct{}{
	"doc": {}, "docx": {}, "ppt": {}, "pptx": {},
	"xls": {}, "xlsx": {}, "xlsm": {},
	"wps": {}, "dps": {}, "et": {},
	"odt": {}, "odp": {}, "ods": {},
	"rtf": {},
}

// ExtOf extracts the lowercase file extension without the dot, mirroring
// Flutter's extractExtension (format_utils.dart): the substring after
// the last '.', or "" when there is no dot or the dot is the last
// character. A leading-dot name (".docx") yields "docx" here, matching
// Dart (lastIndexOf('.') == 0 is not special in extractExtension).
func ExtOf(fileName string) string {
	idx := strings.LastIndex(fileName, ".")
	if idx < 0 || idx == len(fileName)-1 {
		return ""
	}
	return strings.ToLower(fileName[idx+1:])
}

// StripExtension removes the file extension, mirroring Flutter's
// stripExtension (format_utils.dart): the substring before the last
// '.', or the whole name when there is no dot or the dot is at index 0
// (".docx" stays ".docx"; "nodot" stays "nodot").
func StripExtension(fileName string) string {
	idx := strings.LastIndex(fileName, ".")
	if idx <= 0 {
		return fileName
	}
	return fileName[:idx]
}

// IsOfficeDocument reports whether fileName is an Office document, i.e.
// its (lowercased) extension is in officeExtensions. Case-insensitive:
// "REPORT.DOCX" is an Office document, exactly as in Flutter (whose
// extractExtension lowercases before the set lookup).
func IsOfficeDocument(fileName string) bool {
	_, ok := officeExtensions[ExtOf(fileName)]
	return ok
}

// BuildKkFileViewURL builds a kkFileView online-preview URL, strictly
// following Flutter's buildKkFileViewUrl (mirror_path.dart:117-125):
//
//	{base}/onlinePreview?url={base64(utf8(fileURL)) then URL-encoded}
//
// The base has trailing slashes trimmed (Flutter trimTrailingSlash
// also trims surrounding whitespace first); an empty base falls back
// to DefaultKkFileViewBase. The base64 is standard encoding WITH
// padding (Dart base64Encode), and the whole base64 string is then
// URL-encoded. Go's url.QueryEscape and Dart's Uri.encodeComponent
// agree on every character the base64 alphabet can produce
// (A-Z a-z 0-9 + / =): '+' -> %2B, '/' -> %2F, '=' -> %3D, and the
// alphanumerics pass through untouched in both.
//
// The fileURL is the URL kkFileView's server fetches. Today there is
// no fetchable one (see the package doc: /dl/ needs app auth the
// kkFileView server cannot send, and the source signed link is dead),
// so callers must not present a URL built here as a working preview
// until a node-side preview grant exists.
func BuildKkFileViewURL(fileURL, base string) string {
	cleanBase := strings.TrimRight(strings.TrimSpace(base), "/")
	if cleanBase == "" {
		cleanBase = DefaultKkFileViewBase
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(fileURL))
	return cleanBase + "/onlinePreview?url=" + url.QueryEscape(b64)
}

// Resolution is the result contract for the Office.Resolve binding
// (NOT implemented in this package — the coordinator wires it in
// main.go, see the wiring note in the M4 worker-B report).
//
// Resolve takes one remote (logical) path, e.g. "/中文类/复习资料/foo.docx",
// and returns:
//   - Node: the fs_nodes row for that path (store.GetNode), carrying
//     CompanionPDFPath when a companion PDF was linked at ingest.
//   - LocalPath: the cached_files.local_path for that remote path, or
//     "" when the file has never been downloaded.
//   - CompanionLocalPath: the cached_files.local_path for the companion
//     PDF path, or "" when the companion has never been downloaded (or
//     there is no companion).
//
// Errors: store.ErrNodeNotFound (wrapped) when the path is not in the
// local index. A missing cached_files row is NOT an error — it is an
// empty LocalPath / CompanionLocalPath. Resolve performs no download
// and no network call.
type Resolution struct {
	Node               store.FsNode `json:"node"`
	LocalPath          string       `json:"localPath"`
	CompanionLocalPath string       `json:"companionLocalPath"`
}
