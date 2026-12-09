// Package store is the offline index store: the fs_nodes / sync_meta tables
// from the rewrite plan's DDL (mirroring app_database.dart FsNodes and
// SyncMeta, schemaVersion 1).
//
// The Store interface is written against the DDL columns so the SQLite
// implementation (once the M0.5 plugin verdict lands) can replace
// MemoryStore without changing callers. No SQLite code lives here.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

// FsNode is one row of fs_nodes. Field types follow the DDL columns:
// modified/cached_at are unix-millis in SQLite; companion_pdf_path is
// nullable, hence *string.
type FsNode struct {
	Path                string     `json:"path"`
	ParentPath          string     `json:"parentPath"`
	Name                string     `json:"name"`
	Size                int64      `json:"size"`
	Modified            *time.Time `json:"modified,omitempty"`
	IsDir               bool       `json:"isDir"`
	Subject             string     `json:"subject"`
	Ext                 string     `json:"ext"`
	Fingerprint         string     `json:"fingerprint"`
	HashInfo            string     `json:"hashInfo"`
	CompanionPDFPath    *string    `json:"companionPdfPath,omitempty"`
	PinyinFull          string     `json:"pinyinFull"`
	PinyinAbbr          string     `json:"pinyinAbbr"`
	CachedAt            time.Time  `json:"cachedAt"`
	FileID              int64      `json:"fileId"`
	Source              string     `json:"source"`
	Tags                []string   `json:"tags,omitempty"`
	BlobSHA256          string     `json:"blobSha256,omitempty"`
	Title               string     `json:"title,omitempty"`
	CompanionHas        bool       `json:"companionHas"`
	CompanionSHA256     string     `json:"companionSha256,omitempty"`
	CompanionPublicPath string     `json:"companionPublicPath,omitempty"`
}

func encodeTags(tags []string) string {
	if len(tags) == 0 {
		return "[]"
	}
	b, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeTags(raw string) []string {
	if raw == "" || raw == "[]" || raw == "null" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil || len(out) == 0 {
		return nil
	}
	return out
}

// SyncMeta is one row of sync_meta (index cursor / last-full-sync time /
// totals, e.g. keys index_cursor_path, index_last_full_at,
// index_total_indexed).
type SyncMeta struct {
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ErrNodeNotFound is returned by GetNode for an unknown path.
var ErrNodeNotFound = errors.New("store: node not found")

// ErrSyncMetaNotFound is returned by GetSyncMeta for an unknown key.
var ErrSyncMetaNotFound = errors.New("store: sync_meta key not found")

// Store covers the fs_nodes and sync_meta tables. Implementations must be
// safe for concurrent use.
type Store interface {
	// UpsertNodes inserts or replaces nodes by path (INSERT OR REPLACE).
	// It writes fs_nodes only; use UpsertNodesWithFts when the FTS index
	// must stay in sync.
	UpsertNodes(ctx context.Context, nodes []FsNode) error
	// UpsertNodesWithFts upserts nodes and their FTS rows in one
	// transaction (DELETE + INSERT per row in fs_nodes_fts), mirroring
	// app_database.dart upsertFsNodesWithFts.
	UpsertNodesWithFts(ctx context.Context, nodes []FsNode) error
	// ReplaceDirectoryChildren replaces one directory level (SWR single-
	// layer refresh, app_database.dart replaceDirectoryChildren): all
	// current children of parentPath (rows + FTS rows) are deleted and the
	// given nodes inserted, atomically.
	ReplaceDirectoryChildren(ctx context.Context, parentPath string, nodes []FsNode) error
	// ReplaceAll atomically replaces the whole index: all fs_nodes and
	// FTS rows are deleted and the given nodes inserted in one
	// transaction. Used by the M2 index rebuild (remote index.json
	// ingest); an empty nodes slice clears the index.
	ReplaceAll(ctx context.Context, nodes []FsNode) error
	// ListChildren returns the direct children of parentPath, directories
	// first, then by name.
	ListChildren(ctx context.Context, parentPath string) ([]FsNode, error)
	// GetNode returns one node by full path.
	GetNode(ctx context.Context, path string) (FsNode, error)
	// GetNodeByFileID returns one node by server file_id.
	GetNodeByFileID(ctx context.Context, fileID int64) (FsNode, error)
	// ListAllNodes returns all indexed nodes ordered by path.
	ListAllNodes(ctx context.Context) ([]FsNode, error)
	// SetSyncMeta writes a sync_meta row (updated_at = now).
	SetSyncMeta(ctx context.Context, key, value string) error
	// GetSyncMeta reads a sync_meta row.
	GetSyncMeta(ctx context.Context, key string) (SyncMeta, error)
	// CountIndexedNodes returns the number of indexed fs_nodes rows
	// (index-build progress signal for M1 acceptance).
	CountIndexedNodes(ctx context.Context) (int, error)
}

// DBProvider is implemented by stores backed by a *sqlite.DB. The search
// layer uses it to run M0.5's searcher interface (ftsSearcher /
// likeSearcher, unchanged signatures and SQL) directly against the store's
// connection:
//
//	if p, ok := store.(store.DBProvider); ok {
//	    paths, err := searchLocal(ctx, p.DB(), q)
//	}
//
// MemoryStore does not implement it: there is no DB to hand out.
type DBProvider interface {
	DB() *sqlite.DB
}

// ComputeFingerprint is a verbatim port of StorageManager.computeFingerprint
// (storage_manager.dart):
//
//	'$size|${modified?.toUtc().toIso8601String() ?? ''}|$hashInfo'
//
// A nil modified yields an empty segment. The timestamp is formatted the
// way Dart's DateTime.toIso8601String renders UTC: always at least
// milliseconds (".000Z"), microseconds when present.
func ComputeFingerprint(size int64, modified *time.Time, hashInfo string) string {
	modStr := ""
	if modified != nil {
		modStr = formatISO8601UTC(*modified)
	}
	return fmt.Sprintf("%d|%s|%s", size, modStr, hashInfo)
}

func formatISO8601UTC(t time.Time) string {
	t = t.UTC()
	base := t.Format("2006-01-02T15:04:05")
	us := t.Nanosecond() / 1000
	switch {
	case us == 0:
		return base + ".000Z"
	case us%1000 == 0:
		return fmt.Sprintf("%s.%03dZ", base, us/1000)
	default:
		return fmt.Sprintf("%s.%06dZ", base, us)
	}
}

// MemoryStore is the in-memory Store implementation. It exists so Auth /
// Catalog / Search can be built and tested before the SQLite plugin
// verdict; the SQLite implementation will implement the same interface.
type MemoryStore struct {
	mu    sync.RWMutex
	nodes map[string]FsNode
	meta  map[string]SyncMeta
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		nodes: make(map[string]FsNode),
		meta:  make(map[string]SyncMeta),
	}
}

func (s *MemoryStore) UpsertNodes(ctx context.Context, nodes []FsNode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range nodes {
		if n.CachedAt.IsZero() {
			n.CachedAt = now
		}
		s.nodes[n.Path] = n
	}
	return nil
}

// UpsertNodesWithFts is UpsertNodes for the memory store (no FTS to keep).
func (s *MemoryStore) UpsertNodesWithFts(ctx context.Context, nodes []FsNode) error {
	return s.UpsertNodes(ctx, nodes)
}

// ReplaceDirectoryChildren drops the current children of parentPath and
// inserts the given nodes.
func (s *MemoryStore) ReplaceDirectoryChildren(ctx context.Context, parentPath string, nodes []FsNode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	for path, n := range s.nodes {
		if n.ParentPath == parentPath {
			delete(s.nodes, path)
		}
	}
	s.mu.Unlock()
	return s.UpsertNodes(ctx, nodes)
}

// ReplaceAll drops every node and inserts the given ones, atomically
// under one lock.
func (s *MemoryStore) ReplaceAll(ctx context.Context, nodes []FsNode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make(map[string]FsNode, len(nodes))
	for _, n := range nodes {
		if n.CachedAt.IsZero() {
			n.CachedAt = now
		}
		next[n.Path] = n
	}
	s.nodes = next
	return nil
}

func (s *MemoryStore) ListChildren(ctx context.Context, parentPath string) ([]FsNode, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	children := make([]FsNode, 0)
	for _, n := range s.nodes {
		if n.ParentPath == parentPath {
			children = append(children, n)
		}
	}
	sort.Slice(children, func(i, j int) bool {
		if children[i].IsDir != children[j].IsDir {
			return children[i].IsDir // directories first
		}
		return children[i].Name < children[j].Name
	})
	return children, nil
}

func (s *MemoryStore) GetNode(ctx context.Context, path string) (FsNode, error) {
	if err := ctx.Err(); err != nil {
		return FsNode{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	n, ok := s.nodes[path]
	if !ok {
		return FsNode{}, fmt.Errorf("%w: %s", ErrNodeNotFound, path)
	}
	return n, nil
}

func (s *MemoryStore) GetNodeByFileID(ctx context.Context, fileID int64) (FsNode, error) {
	if err := ctx.Err(); err != nil {
		return FsNode{}, err
	}
	if fileID <= 0 {
		return FsNode{}, fmt.Errorf("%w: file_id=%d", ErrNodeNotFound, fileID)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.nodes {
		if n.FileID == fileID {
			return n, nil
		}
	}
	return FsNode{}, fmt.Errorf("%w: file_id=%d", ErrNodeNotFound, fileID)
}

func (s *MemoryStore) ListAllNodes(ctx context.Context) ([]FsNode, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]FsNode, 0, len(s.nodes))
	for _, n := range s.nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (s *MemoryStore) SetSyncMeta(ctx context.Context, key, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.meta[key] = SyncMeta{Key: key, Value: value, UpdatedAt: time.Now()}
	return nil
}

func (s *MemoryStore) GetSyncMeta(ctx context.Context, key string) (SyncMeta, error) {
	if err := ctx.Err(); err != nil {
		return SyncMeta{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.meta[key]
	if !ok {
		return SyncMeta{}, fmt.Errorf("%w: %s", ErrSyncMetaNotFound, key)
	}
	return m, nil
}

func (s *MemoryStore) CountIndexedNodes(ctx context.Context) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.nodes), nil
}
