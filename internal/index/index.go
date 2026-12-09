// Package index is the M2 remote-index service: it fetches the
// `yszhp-mirror-index` v1 JSON from the mirror nodes (public, no
// X-App-Key), validates it, and rebuilds the local SQLite index from it.
//
// The source station (yszhp.gyrs.xyz) is shut down, so there is no
// directory listing API any more; the index file is generated on the
// Huawei mirror node from the on-disk listing and served as a static
// file at /index.json on all four nodes. The app never ships a built-in
// copy of the real index: on first launch with no remote index
// reachable and an empty local store, the catalog shows an empty state
// with Retry.
//
// Fetch/ingest flow (design §2):
//
//  1. FetchIndex GETs the node URLs in order (dl → h1 → us1 → sz1,
//     30s timeout each), falling through on any failure.
//  2. IngestIndex validates format/version/count, compares generated_at
//     with sync_meta `index_generated_at` (same value + non-empty local
//     store = skip), and otherwise rebuilds the whole store atomically
//     via Store.ReplaceAll, then records the new generated_at.
//  3. SyncInBackground runs the same fetch + ingest once in a
//     goroutine at startup without blocking the first screen; Refresh
//     is the manual entry point (directory page "刷新索引").
package index

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"yszhp-mygo-spike/internal/search"
	"yszhp-mygo-spike/internal/store"
)

// Format is the only index format this build accepts.
const Format = "yszhp-mirror-index"

// Version is the baseline index version (the first merged snapshot
// carries version 1). Merged snapshots carry version = the max delta
// sequence, so any version >= Version is accepted (see MaxVersion).
const Version = 1

// MaxVersion is the largest index version accepted. Anything above it
// is treated as corrupt or future data, not a real snapshot: a merged
// snapshot grows by one per delta segment, so a sane version stays
// far below this bound for years.
const MaxVersion = 1_000_000

// SyncMetaKey is the sync_meta key holding the generated_at of the
// index currently in the local store.
const SyncMetaKey = "index_generated_at"

// SyncVersionKey holds the ingested snapshot version alongside SyncMetaKey.
const SyncVersionKey = "index_version"

// DefaultGatewayURL is the unified gateway index URL tried first.
const DefaultGatewayURL = "https://api.superterra.online:7443/index.json"

// DefaultPrimaryURL / DefaultH1URL / DefaultUS1URL / DefaultSZ1URL
// are the direct mirror index fallback URLs in try order (dl → h1 → us1 → sz1).
const DefaultPrimaryURL = "https://dl.superterra.online:7443/index.json"
const DefaultH1URL = "https://h1.superterra.online:7443/index.json"
const DefaultUS1URL = "https://us1.superterra.online:7443/index.json"
const DefaultSZ1URL = "https://sz1.superterra.online:7443/index.json"

// DefaultFallbackURL is the old two-node name for the us1 index URL,
// kept for compatibility; new code uses DefaultUS1URL.
const DefaultFallbackURL = DefaultUS1URL

// DefaultURLs is the authoritative index fetch order: gateway first,
// then direct fallback nodes.
var DefaultURLs = []string{DefaultGatewayURL, DefaultPrimaryURL, DefaultH1URL, DefaultUS1URL, DefaultSZ1URL}

// fetchTimeout is the per-node GET timeout (design §2: 30s).
const fetchTimeout = 30 * time.Second

// maxIndexBytes caps a fetched index document (the real one is ~0.8MB;
// 64MB is a generous guard against a misbehaving endpoint).
const maxIndexBytes = 64 << 20

// CompanionInfo describes a server-generated companion PDF for Office files.
type CompanionInfo struct {
	Has        bool   `json:"has"`
	SHA256     string `json:"sha256,omitempty"`
	PublicPath string `json:"public_path,omitempty"`
}

// Entry is one row of the index document.
type Entry struct {
	Path       string         `json:"path"`
	Name       string         `json:"name"`
	Parent     string         `json:"parent"`
	Subject    string         `json:"subject"`
	Ext        string         `json:"ext"`
	Size       int64          `json:"size"`
	Mtime      int64          `json:"mtime"`
	IsDir      bool           `json:"is_dir"`
	FileID     int64          `json:"file_id,omitempty"`
	Source     string         `json:"source,omitempty"`
	Tags       []string       `json:"tags,omitempty"`
	BlobSHA256 string         `json:"blob_sha256,omitempty"`
	Title      string         `json:"title,omitempty"`
	Companion  *CompanionInfo `json:"companion,omitempty"`
}

// Document is the whole index file.
type Document struct {
	Format      string  `json:"format"`
	Version     int     `json:"version"`
	GeneratedAt string  `json:"generated_at"`
	Count       int     `json:"count"`
	TotalBytes  int64   `json:"total_bytes"`
	Entries     []Entry `json:"entries"`
}

// Service fetches and ingests index documents into a store.
type Service struct {
	store      store.Store
	httpClient *http.Client
	urls       []string
	gatewayURL string

	mu          sync.Mutex
	generatedAt string
	count       int
	lastError   string
	syncing     bool
}

// Option configures a Service.
type Option func(*Service)

// WithHTTPClient overrides the default HTTP client (tests inject an
// httptest transport via a client).
func WithHTTPClient(c *http.Client) Option {
	return func(s *Service) { s.httpClient = c }
}

// WithGatewayURL marks which URL represents the unified gateway so
// a 404 terminates immediately instead of falling back to direct nodes.
func WithGatewayURL(u string) Option {
	return func(s *Service) { s.gatewayURL = strings.TrimSpace(u) }
}

// WithURLs overrides the index URLs tried in order (tests). At least
// one URL is required; an empty call leaves the defaults in place.
func WithURLs(urls ...string) Option {
	return func(s *Service) {
		if len(urls) == 0 {
			return
		}
		s.urls = append([]string(nil), urls...)
	}
}

// NewService builds an index service over st. The store must already
// be open; the service never opens one itself.
func NewService(st store.Store, opts ...Option) *Service {
	s := &Service{
		store:      st,
		httpClient: &http.Client{Timeout: fetchTimeout},
		urls:       append([]string(nil), DefaultURLs...),
		gatewayURL: DefaultGatewayURL,
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Validate rejects a document that must not be ingested: wrong format
// or version, a count that disagrees with the entry list, or an entry
// with an empty or absolute path. Version is accepted as a range
// [Version, MaxVersion]: merged snapshots carry version = the max
// delta sequence, which grows past 1 after the second delta segment,
// so a hard `version == 1` check would freeze the index at the old
// snapshot. Versions 0 / negative / absurdly large are still rejected.
func Validate(doc *Document) error {
	if doc == nil {
		return errors.New("index: document is nil")
	}
	if doc.Format != Format {
		return fmt.Errorf("index: format = %q, want %q", doc.Format, Format)
	}
	if doc.Version < Version || doc.Version > MaxVersion {
		return fmt.Errorf("index: version = %d, want %d..%d", doc.Version, Version, MaxVersion)
	}
	if doc.Count != len(doc.Entries) {
		return fmt.Errorf("index: count = %d, want %d (entries)", doc.Count, len(doc.Entries))
	}
	for i, e := range doc.Entries {
		if e.Path == "" {
			return fmt.Errorf("index: entry %d has an empty path", i)
		}
		if strings.HasPrefix(e.Path, "/") {
			return fmt.Errorf("index: entry %d path %q must be relative", i, e.Path)
		}
		if e.Name == "" {
			return fmt.Errorf("index: entry %d (%s) has an empty name", i, e.Path)
		}
	}
	return nil
}

var errGatewayNotFound = errors.New("index: gateway returned 404")

// FetchIndex downloads the index document: gateway first, then direct
// fallback nodes on transport error / timeout / 5xx (or other non-404
// node failures). If the unified gateway returns HTTP 404, FetchIndex
// terminates immediately without falling back to direct nodes.
func (s *Service) FetchIndex(ctx context.Context) (*Document, error) {
	var lastErr error
	for i, url := range s.urls {
		doc, err := s.fetchURL(ctx, url)
		if err == nil {
			return doc, nil
		}
		if errors.Is(err, errGatewayNotFound) {
			return nil, fmt.Errorf("index: %s returned 404 (terminal): %w", url, err)
		}
		if i == 0 {
			lastErr = fmt.Errorf("index: %s failed (%v)", url, err)
		} else {
			lastErr = fmt.Errorf("%v; %s failed (%w)", lastErr, url, err)
		}
	}
	if lastErr == nil {
		return nil, errors.New("index: no index URLs configured")
	}
	return nil, lastErr
}

func (s *Service) fetchURL(ctx context.Context, url string) (*Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		if resp.StatusCode == http.StatusNotFound && s.gatewayURL != "" && url == s.gatewayURL {
			return nil, fmt.Errorf("%w: GET %s: HTTP 404", errGatewayNotFound, url)
		}
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	var doc Document
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxIndexBytes)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("index: %s: JSON 解析失败: %w", url, err)
	}
	if err := Validate(&doc); err != nil {
		return nil, fmt.Errorf("index: %s: %w", url, err)
	}
	return &doc, nil
}

// IngestIndex validates doc and rebuilds the local store from it,
// unless the store already holds this exact generated_at (and is
// non-empty), in which case it is a no-op. Rebuild is atomic
// (Store.ReplaceAll) and ends with sync_meta `index_generated_at`.
// A validation failure ingests nothing.
func (s *Service) IngestIndex(ctx context.Context, doc *Document) error {
	if err := Validate(doc); err != nil {
		return err
	}
	if skip, err := s.alreadyIngested(ctx, doc.GeneratedAt, doc.Version); err != nil {
		return err
	} else if skip {
		s.setStatus(doc.GeneratedAt, doc.Count, "")
		return nil
	}
	nodes := make([]store.FsNode, 0, len(doc.Entries))
	for _, e := range doc.Entries {
		n, err := entryToNode(e)
		if err != nil {
			return err
		}
		nodes = append(nodes, n)
	}
	// LinkCompanionPDFs computes local same-directory PDF matches for
	// mirror files without an explicit companion object.
	nodes = LinkCompanionPDFs(nodes)
	if err := s.store.ReplaceAll(ctx, nodes); err != nil {
		s.setLastError(err.Error())
		return fmt.Errorf("index: rebuild failed: %w", err)
	}
	if err := s.store.SetSyncMeta(ctx, SyncMetaKey, doc.GeneratedAt); err != nil {
		s.setLastError(err.Error())
		return fmt.Errorf("index: record generated_at failed: %w", err)
	}
	if err := s.store.SetSyncMeta(ctx, SyncVersionKey, strconv.Itoa(doc.Version)); err != nil {
		s.setLastError(err.Error())
		return fmt.Errorf("index: record version failed: %w", err)
	}
	s.setStatus(doc.GeneratedAt, doc.Count, "")
	return nil
}

// alreadyIngested reports whether the store already holds this
// generated_at and version with a non-empty index.
func (s *Service) alreadyIngested(ctx context.Context, generatedAt string, version int) (bool, error) {
	if generatedAt == "" {
		return false, nil
	}
	meta, err := s.store.GetSyncMeta(ctx, SyncMetaKey)
	if err != nil {
		if errors.Is(err, store.ErrSyncMetaNotFound) {
			return false, nil
		}
		return false, err
	}
	if meta.Value != generatedAt {
		return false, nil
	}
	verMeta, err := s.store.GetSyncMeta(ctx, SyncVersionKey)
	if err != nil {
		if errors.Is(err, store.ErrSyncMetaNotFound) {
			return false, nil
		}
		return false, err
	}
	if verMeta.Value != strconv.Itoa(version) {
		return false, nil
	}
	n, err := s.store.CountIndexedNodes(ctx)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// Refresh is the manual refresh entry point: fetch the latest index
// from the nodes and ingest it (skip when unchanged). It returns the
// fetch/ingest error so the caller can show it; the local store is
// untouched on failure.
func (s *Service) Refresh(ctx context.Context) error {
	doc, err := s.FetchIndex(ctx)
	if err != nil {
		s.setLastError(err.Error())
		return err
	}
	if err := s.IngestIndex(ctx, doc); err != nil {
		s.setLastError(err.Error())
		return err
	}
	return nil
}

// SyncInBackground fetches and ingests the index once in a goroutine
// (startup sync; never blocks the first screen). A second call while
// a sync is running is a no-op. Failures are recorded in the status
// (IndexStatus) and the previous local index, if any, stays in place.
func (s *Service) SyncInBackground() {
	s.mu.Lock()
	if s.syncing {
		s.mu.Unlock()
		return
	}
	s.syncing = true
	s.mu.Unlock()

	go func() {
		defer func() {
			s.mu.Lock()
			s.syncing = false
			s.mu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := s.Refresh(ctx); err != nil {
			s.setLastError(err.Error())
		}
	}()
}

// IndexStatus returns the generated_at and entry count of the index
// currently in the local store, plus the last fetch/ingest error
// ("" when the last sync succeeded or none has run). It best-effort
// reads the store so the values are right even before the first
// ingest through this service instance; on a store read failure it
// falls back to the last values this service recorded.
func (s *Service) IndexStatus() (generatedAt string, count int, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if meta, err := s.store.GetSyncMeta(ctx, SyncMetaKey); err == nil {
		s.generatedAt = meta.Value
	}
	if n, err := s.store.CountIndexedNodes(ctx); err == nil {
		s.count = n
	}
	return s.generatedAt, s.count, s.lastError
}

func (s *Service) setStatus(generatedAt string, count int, lastError string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generatedAt = generatedAt
	s.count = count
	s.lastError = lastError
}

func (s *Service) setLastError(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastError = msg
}

// entryToNode maps one index entry onto the store's logical paths:
// "/"+path, parent "/"+parent ("/" when parent is ""). Pinyin keys
// follow the M1 rule: "$subject $name", except top-level children
// (parent "") which use just the name.
func entryToNode(e Entry) (store.FsNode, error) {
	logical := "/" + e.Path
	parent := "/"
	if e.Parent != "" {
		parent = "/" + e.Parent
	}
	subject := e.Subject
	if subject == "" {
		subject = strings.SplitN(e.Path, "/", 2)[0]
	}
	ext := strings.ToLower(strings.TrimPrefix(e.Ext, "."))
	size := e.Size
	if e.IsDir {
		size = 0
	}
	var modified *time.Time
	if e.Mtime > 0 {
		t := time.Unix(e.Mtime, 0).UTC()
		modified = &t
	}
	source := e.Name
	if parent != "/" {
		source = subject + " " + e.Name
	}
	keys := search.BuildPinyinKeys(source)
	node := store.FsNode{
		Path:        logical,
		ParentPath:  parent,
		Name:        e.Name,
		Size:        size,
		Modified:    modified,
		IsDir:       e.IsDir,
		Subject:     subject,
		Ext:         ext,
		Fingerprint: store.ComputeFingerprint(size, modified, ""),
		PinyinFull:  keys.Full,
		PinyinAbbr:  keys.Abbr,
		FileID:      e.FileID,
		Source:      e.Source,
		Tags:        append([]string(nil), e.Tags...),
		BlobSHA256:  e.BlobSHA256,
		Title:       e.Title,
	}
	if e.Companion != nil {
		node.CompanionHas = e.Companion.Has
		node.CompanionSHA256 = e.Companion.SHA256
		node.CompanionPublicPath = e.Companion.PublicPath
		if e.Companion.Has && e.Companion.PublicPath != "" {
			cp := e.Companion.PublicPath
			node.CompanionPDFPath = &cp
		}
	}
	return node, nil
}
