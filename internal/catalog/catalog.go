// Package catalog is the M2 local-index directory service.
//
// M1 read directories from the OpenList source station
// (POST /api/fs/list, POST /api/fs/search, via the 2000ms metadata rate
// limiter). The source station is shut down (2026-11-27), so M2 reads
// only the local SQLite index built from the remote index.json by
// internal/index. There is no remote call left in this package: the
// rate limiter, postJSON and the OpenList envelope parser are deleted.
//
// ListDirectory keeps its M1 signature and ListResult shape; it pages
// over the store's ListChildren (directories first, then by name).
// RefreshDirectory no longer fetches remotely: when the coordinator
// wires an index-refresh hook (WithIndexRefresh, normally
// index.Service.Refresh) it re-syncs the whole index and re-lists;
// without the hook it returns an explicit error instead of silently
// serving stale data. SearchRemote always returns "远程搜索不可用".
package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/store"
)

// FsItem is one directory entry. It keeps the M1 shape (the fields
// the frontend renders); remote-only fields (Sign/Thumb/RawURL) are
// always empty for local-index rows.
type FsItem struct {
	Name                string     `json:"name"`
	Size                int64      `json:"size"`
	IsDir               bool       `json:"isDir"`
	Modified            *time.Time `json:"modified,omitempty"`
	Created             *time.Time `json:"created,omitempty"`
	Sign                string     `json:"sign"`
	Thumb               string     `json:"thumb"`
	Type                int        `json:"type"`
	HashInfo            string     `json:"hashInfo"`
	RawURL              string     `json:"rawUrl,omitempty"`
	ParentPath          string     `json:"parentPath,omitempty"`
	FileID              int64      `json:"fileId,omitempty"`
	Source              string     `json:"source,omitempty"`
	Tags                []string   `json:"tags,omitempty"`
	BlobSHA256          string     `json:"blobSha256,omitempty"`
	Title               string     `json:"title,omitempty"`
	CompanionHas        bool       `json:"companionHas,omitempty"`
	CompanionPublicPath string     `json:"companionPublicPath,omitempty"`
}

// Fingerprint mirrors OpenListFsItem.fingerprint:
// "<size>|<modified UTC ISO-8601>|<hashInfo>" (store.ComputeFingerprint,
// the verbatim port of StorageManager.computeFingerprint).
func (it FsItem) Fingerprint() string {
	return store.ComputeFingerprint(it.Size, it.Modified, it.HashInfo)
}

// ListResult is one (possibly multi-page) directory listing.
type ListResult struct {
	Items  []FsItem `json:"items"`
	Total  int      `json:"total"`
	Readme string   `json:"readme"`
	Header string   `json:"header"`
}

// ErrRemoteSearchUnavailable is returned by SearchRemote: the source
// station's remote search is dead and there is no replacement.
var ErrRemoteSearchUnavailable = errors.New("远程搜索不可用")

// ErrIndexRefreshUnavailable is returned by RefreshDirectory when no
// index-refresh hook is wired: a single directory cannot be refreshed
// remotely any more; the whole index must be re-fetched.
var ErrIndexRefreshUnavailable = errors.New("目录刷新需重新拉取索引")

// Service is the local-index directory service. It reads only the
// attached store; it makes no network calls.
type Service struct {
	// auth is kept only so NewService keeps its M1 signature (main.go
	// passes the auth service); it is not used for any request any
	// more — browsing and downloading need no login.
	auth         *auth.Service
	store        store.Store // required for ListDirectory
	indexRefresh func(ctx context.Context) error
	// pinyinKeys is retained for API compatibility (main.go wires
	// search.BuildPinyinKeys); the index service now owns pinyin-key
	// generation, so catalog no longer calls it.
	pinyinKeys func(input string) (full, abbr string)
}

// Option configures a Service.
type Option func(*Service)

// WithStore attaches the local index store. Without it ListDirectory
// returns an error.
func WithStore(st store.Store) Option {
	return func(s *Service) { s.store = st }
}

// WithPinyinKeys attaches the pinyin-key generator. Retained for
// main.go compatibility; catalog no longer generates pinyin keys
// (internal/index does that at ingest time).
func WithPinyinKeys(fn func(input string) (full, abbr string)) Option {
	return func(s *Service) { s.pinyinKeys = fn }
}

// WithIndexRefresh wires the whole-index refresh used by
// RefreshDirectory (normally index.Service.Refresh, set by the
// coordinator in main.go). Without it RefreshDirectory returns
// ErrIndexRefreshUnavailable.
func WithIndexRefresh(fn func(ctx context.Context) error) Option {
	return func(s *Service) { s.indexRefresh = fn }
}

// NewService builds a Catalog service. authSvc is accepted for
// signature compatibility and is not used.
func NewService(authSvc *auth.Service, opts ...Option) *Service {
	s := &Service{auth: authSvc}
	for _, o := range opts {
		o(s)
	}
	return s
}

// NormalizeLogicalPath mirrors mirror_path.dart normalizeLogicalPath: empty
// or "/" stays "/", duplicate slashes collapse, and "." / ".." segments
// are rejected (directory traversal).
func NormalizeLogicalPath(rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || trimmed == "/" {
		return "/", nil
	}
	var segments []string
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" {
			continue
		}
		if seg == "." || seg == ".." {
			return "", fmt.Errorf("catalog: path traversal is not allowed: %q", rawPath)
		}
		segments = append(segments, seg)
	}
	if len(segments) == 0 {
		return "/", nil
	}
	return "/" + strings.Join(segments, "/"), nil
}

// ListDirectory lists one directory level from the local index
// (store.ListChildren: directories first, then by name). perPage=0
// means no pagination; otherwise the requested page is sliced out
// of the full child list. An empty store yields an empty result, not
// an error — the frontend shows the empty state + Retry.
func (s *Service) ListDirectory(ctx context.Context, path string, page, perPage int) (ListResult, error) {
	normalized, err := NormalizeLogicalPath(path)
	if err != nil {
		return ListResult{}, err
	}
	if s.store == nil {
		return ListResult{}, errors.New("catalog: no store attached")
	}
	nodes, err := s.store.ListChildren(ctx, normalized)
	if err != nil {
		return ListResult{}, err
	}
	items := make([]FsItem, 0, len(nodes))
	for _, n := range nodes {
		items = append(items, FsItem{
			Name:                n.Name,
			Size:                n.Size,
			IsDir:               n.IsDir,
			Modified:            n.Modified,
			HashInfo:            n.HashInfo,
			ParentPath:          normalized,
			FileID:              n.FileID,
			Source:              n.Source,
			Tags:                n.Tags,
			BlobSHA256:          n.BlobSHA256,
			Title:               n.Title,
			CompanionHas:        n.CompanionHas,
			CompanionPublicPath: n.CompanionPublicPath,
		})
	}
	total := len(items)
	if perPage > 0 {
		if page < 1 {
			page = 1
		}
		start := (page - 1) * perPage
		if start >= total {
			items = nil
		} else {
			end := start + perPage
			if end > total {
				end = total
			}
			items = items[start:end]
		}
	}
	return ListResult{Items: items, Total: total}, nil
}

// RefreshDirectory re-syncs the whole remote index (via the
// WithIndexRefresh hook) and then re-lists the directory from the
// local store. Without a hook it returns ErrIndexRefreshUnavailable:
// a single directory can no longer be refreshed from the dead source
// station, and stale data must never be served silently.
func (s *Service) RefreshDirectory(ctx context.Context, path string, page, perPage int) (ListResult, error) {
	if s.store == nil {
		return ListResult{}, errors.New("catalog: no store attached")
	}
	if s.indexRefresh == nil {
		return ListResult{}, ErrIndexRefreshUnavailable
	}
	if err := s.indexRefresh(ctx); err != nil {
		return ListResult{}, err
	}
	return s.ListDirectory(ctx, path, page, perPage)
}

// SearchRemote is dead with the source station: remote search is
// unavailable. It always returns ErrRemoteSearchUnavailable — never
// a silent empty result, never a hang.
func (s *Service) SearchRemote(ctx context.Context, keywords, parent string, scope, page, perPage int) ([]FsItem, error) {
	return nil, ErrRemoteSearchUnavailable
}
