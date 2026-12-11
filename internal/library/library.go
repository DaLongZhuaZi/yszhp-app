// Package library is the Library service (rewrite plan §4/§5, M3): the
// offline library (cached_files), favorites, recent items and reading
// progress, mirroring app_database.dart (Drift, schemaVersion 1).
//
// Ownership: Library owns cached_files / favorites / recent_items /
// reading_progress. download_tasks stays owned by Mirror
// (internal/mirror/taskstore.go). Methods take no context.Context (Mirror
// style); times are INTEGER unix-millis, matching the DDL and Drift's
// DateTimeColumn encoding.
//
// The service is safe for concurrent use; multi-step read-modify-write
// operations (ToggleFavorite, RecordRecentOpen) serialize on an internal
// mutex.
package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"

	"yszhp-mygo-spike/internal/mirror"
	"yszhp-mygo-spike/internal/store"
)

// Tiers for cached_files.tier.
const (
	TierOffline = "offline"
	TierPreview = "preview"
)

// DefaultLimitBytes is the L2 (preview) cache limit: plan §5
// l2_cache_limit_mb default 1024. M5 makes this a user setting.
const DefaultLimitBytes = 1024 * 1024 * 1024

// DefaultRecentLimit is the recent_items cap (Flutter watchRecentItems
// limit: 100).
const DefaultRecentLimit = 100

// minFreeBytes is the storage-full threshold: RegisterDownload refuses a
// new offline file when the vault volume has less than 100 MiB free.
const minFreeBytes = 100 * 1024 * 1024

// ErrProgressNotFound is returned by GetReadingProgress when no row exists
// for the path.
var ErrProgressNotFound = errors.New("library: reading progress not found")

// ErrStorageFull is returned by RegisterDownload when the vault volume
// has less than minFreeBytes free.
var ErrStorageFull = errors.New("library: storage full")

// CachedFile is one row of cached_files.
type CachedFile struct {
	RemotePath      string `json:"remotePath"`
	LocalPath       string `json:"localPath"`
	Tier            string `json:"tier"`
	Subject         string `json:"subject"`
	SizeBytes       int64  `json:"sizeBytes"`
	Fingerprint     string `json:"fingerprint"`
	LastAccessedAt  int64  `json:"lastAccessedAt"`
	RemoteHasUpdate bool   `json:"remoteHasUpdate"`
}

// Favorite is one row of favorites.
type Favorite struct {
	RemotePath string `json:"remotePath"`
	Name       string `json:"name"`
	IsDir      bool   `json:"isDir"`
	Subject    string `json:"subject"`
	Size       int64  `json:"size"`
	CreatedAt  int64  `json:"createdAt"`
}

// RecentItem is one row of recent_items.
type RecentItem struct {
	RemotePath   string `json:"remotePath"`
	Name         string `json:"name"`
	Subject      string `json:"subject"`
	Ext          string `json:"ext"`
	Size         int64  `json:"size"`
	LastOpenedAt int64  `json:"lastOpenedAt"`
	LastPage     int    `json:"lastPage"`
	TotalPages   int    `json:"totalPages"`
}

// ReadingProgress is one row of reading_progress.
type ReadingProgress struct {
	RemotePath string `json:"remotePath"`
	LastPage   int    `json:"lastPage"`
	TotalPages int    `json:"totalPages"`
	UpdatedAt  int64  `json:"updatedAt"`
}

// StorageInfo is the L1/L2/L3 storage summary for the settings page:
// offline (L3, never auto-evicted) and preview (L2, LRU) totals.
type StorageInfo struct {
	OfflineBytes int64 `json:"offlineBytes"`
	PreviewBytes int64 `json:"previewBytes"`
	OfflineCount int   `json:"offlineCount"`
	PreviewCount int   `json:"previewCount"`
	LimitBytes   int64 `json:"limitBytes"`
	// DbBytes is the database file size, or -1 when the path is unknown
	// or the file cannot be statted (L1 in the storage page).
	DbBytes int64 `json:"dbBytes"`
	// FreeBytes is the free space on the vault volume, or -1 when it
	// cannot be determined (e.g. Windows, where Statfs is unavailable).
	FreeBytes int64 `json:"freeBytes"`
}

// Service is the Library binding.
type Service struct {
	db         *sqlite.DB
	mu         sync.Mutex
	vaultDir   string
	limitBytes int64
	// dbPath is the database file path (WithDBPath), used only to report
	// its size in GetStorageInfo; empty means unknown.
	dbPath string
	// share is the system share-sheet call (mygo.Share by default;
	// replaceable in tests via withShare).
	share func(mygo.ShareOptions) error
}

// Option configures a Service.
type Option func(*Service)

// WithVaultDir overrides the vault directory scanned by RefreshFromDisk
// and used for the free-space check (default: Mirror's download
// directory, <user-data>/downloads).
func WithVaultDir(dir string) Option {
	return func(s *Service) { s.vaultDir = dir }
}

// WithLimitBytes overrides the preview-tier (L2) byte limit enforced by
// EnforceLimit (default DefaultLimitBytes).
func WithLimitBytes(n int64) Option {
	return func(s *Service) {
		if n < 0 {
			n = 0
		}
		s.limitBytes = n
	}
}

// WithDBPath records the database file path so GetStorageInfo can report
// its size (L1 in the storage page). Without it DbBytes is -1.
func WithDBPath(path string) Option {
	return func(s *Service) { s.dbPath = path }
}

// NewService builds a Library service on db, normally obtained from a
// store.DBProvider (store.OpenSQLiteStore). The M3 tables must already
// exist; store.createSchema creates them on every open.
func NewService(db *sqlite.DB, opts ...Option) (*Service, error) {
	if db == nil {
		return nil, errors.New("library: nil db")
	}
	s := &Service{db: db, limitBytes: DefaultLimitBytes, share: openWithSystem}
	for _, o := range opts {
		o(s)
	}
	return s, nil
}

// withShare is a test hook (not exported): replace the mygo.Share call
// so OpenFile can be tested without a device.
func withShare(fn func(mygo.ShareOptions) error) Option {
	return func(s *Service) { s.share = fn }
}

func ctx() context.Context { return context.Background() }

func nowMillis() int64 { return time.Now().UnixMilli() }

// resolveVaultDir returns the vault directory: the WithVaultDir override,
// else Mirror's download directory.
func (s *Service) resolveVaultDir() (string, error) {
	if s.vaultDir != "" {
		return s.vaultDir, nil
	}
	return mirror.DefaultDownloadDir()
}

// freeBytes returns the free space on the vault volume, or -1 when it
// cannot be determined.
func (s *Service) freeBytes() int64 {
	dir, err := s.resolveVaultDir()
	if err != nil {
		return -1
	}
	return freeDiskSpace(dir)
}

// localFingerprint computes a cached_files fingerprint for a file on disk
// from its stat (size + mtime), via store.ComputeFingerprint.
func localFingerprint(fi os.FileInfo) string {
	mod := fi.ModTime()
	return store.ComputeFingerprint(fi.Size(), &mod, "")
}

const cachedFileColumns = `remote_path, local_path, tier, subject, size_bytes, fingerprint, last_accessed_at, remote_has_update`

const upsertCachedFileSQL = `INSERT INTO cached_files(` + cachedFileColumns + `) VALUES(?,?,?,?,?,?,?,?)
  ON CONFLICT(remote_path) DO UPDATE SET local_path=excluded.local_path, tier=excluded.tier,
  subject=excluded.subject, size_bytes=excluded.size_bytes, fingerprint=excluded.fingerprint,
  last_accessed_at=excluded.last_accessed_at, remote_has_update=excluded.remote_has_update`

func parseCachedFileRow(row []any) (CachedFile, error) {
	if len(row) != 8 {
		return CachedFile{}, fmt.Errorf("library: cached_files row has %d columns, want 8", len(row))
	}
	return CachedFile{
		RemotePath: str(row[0]), LocalPath: str(row[1]), Tier: str(row[2]),
		Subject: str(row[3]), SizeBytes: num(row[4]), Fingerprint: str(row[5]),
		LastAccessedAt: num(row[6]), RemoteHasUpdate: num(row[7]) != 0,
	}, nil
}

func parseFavoriteRow(row []any) (Favorite, error) {
	if len(row) != 6 {
		return Favorite{}, fmt.Errorf("library: favorites row has %d columns, want 6", len(row))
	}
	return Favorite{
		RemotePath: str(row[0]), Name: str(row[1]), IsDir: num(row[2]) != 0,
		Subject: str(row[3]), Size: num(row[4]), CreatedAt: num(row[5]),
	}, nil
}

func parseRecentRow(row []any) (RecentItem, error) {
	if len(row) != 8 {
		return RecentItem{}, fmt.Errorf("library: recent_items row has %d columns, want 8", len(row))
	}
	return RecentItem{
		RemotePath: str(row[0]), Name: str(row[1]), Subject: str(row[2]),
		Size: num(row[3]), Ext: str(row[4]), LastOpenedAt: num(row[5]),
		LastPage: int(num(row[6])), TotalPages: int(num(row[7])),
	}, nil
}

func str(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	default:
		return ""
	}
}

func num(v any) int64 {
	if n, ok := v.(int64); ok {
		return n
	}
	return 0
}

// RegisterDownload upserts a cached_files row for a completed download
// in the given tier ('offline' or 'preview'; anything else is rejected).
// An empty fingerprint is computed from the local file's stat (size +
// mtime); when the file is not on disk the fingerprint stays empty and
// sizeBytes is stored as given. Re-registering clears
// remote_has_update: a fresh copy has no known remote update. When the
// vault volume has less than minFreeBytes free, ErrStorageFull is
// returned and nothing is written.
func (s *Service) RegisterDownload(remotePath, localPath, subject string, sizeBytes int64, fingerprint string, tier string) error {
	if remotePath == "" {
		return errors.New("library: empty remotePath")
	}
	if localPath == "" {
		return errors.New("library: empty localPath")
	}
	if tier != TierOffline && tier != TierPreview {
		return fmt.Errorf("library: unknown tier %q", tier)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if free := s.freeBytes(); free >= 0 && free < minFreeBytes {
		return ErrStorageFull
	}
	if fingerprint == "" {
		if fi, err := os.Stat(localPath); err == nil {
			fingerprint = localFingerprint(fi)
			sizeBytes = fi.Size()
		}
	}
	_, err := s.db.Execute(ctx(), upsertCachedFileSQL,
		remotePath, localPath, tier, subject, sizeBytes, fingerprint, nowMillis(), 0)
	return err
}

// ErrCachedFileNotFound is returned by GetCachedFile when no row exists
// for the path, in either tier.
var ErrCachedFileNotFound = errors.New("library: cached file not found")

// GetCachedFile returns the cached_files row for remotePath, in either
// tier ('offline' or 'preview'). Callers that need one tier check the
// returned row's Tier: the office viewer does this so a companion PDF
// previously downloaded as preview is not mistaken for an offline copy
// (and vice versa).
func (s *Service) GetCachedFile(remotePath string) (CachedFile, error) {
	rows, err := s.db.Query(ctx(),
		`SELECT `+cachedFileColumns+` FROM cached_files WHERE remote_path=?`, remotePath)
	if err != nil {
		return CachedFile{}, err
	}
	if len(rows.Values) == 0 {
		return CachedFile{}, ErrCachedFileNotFound
	}
	return parseCachedFileRow(rows.Values[0])
}

// ListOffline returns tier='offline' rows, newest access first. An empty
// subject returns all subjects.
func (s *Service) ListOffline(subject string) ([]CachedFile, error) {
	var rows sqlite.Rows
	var err error
	if subject == "" {
		rows, err = s.db.Query(ctx(),
			`SELECT `+cachedFileColumns+` FROM cached_files WHERE tier='offline' ORDER BY last_accessed_at DESC, rowid DESC`)
	} else {
		rows, err = s.db.Query(ctx(),
			`SELECT `+cachedFileColumns+` FROM cached_files WHERE tier='offline' AND subject=? ORDER BY last_accessed_at DESC, rowid DESC`,
			subject)
	}
	if err != nil {
		return nil, err
	}
	out := make([]CachedFile, 0, len(rows.Values))
	for _, r := range rows.Values {
		c, err := parseCachedFileRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// ListRecent returns recent items, most recently opened first.
// limit <= 0 defaults to DefaultRecentLimit (100, Flutter
// watchRecentItems default).
func (s *Service) ListRecent(limit int) ([]RecentItem, error) {
	if limit <= 0 {
		limit = DefaultRecentLimit
	}
	rows, err := s.db.Query(ctx(),
		`SELECT remote_path, name, subject, size, ext, last_opened_at, last_page, total_pages
		 FROM recent_items ORDER BY last_opened_at DESC, rowid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]RecentItem, 0, len(rows.Values))
	for _, r := range rows.Values {
		it, err := parseRecentRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// ListFavorites returns favorites, most recently added first (Flutter
// watchFavorites: created_at DESC).
func (s *Service) ListFavorites() ([]Favorite, error) {
	rows, err := s.db.Query(ctx(),
		`SELECT remote_path, name, is_dir, subject, size, created_at
		 FROM favorites ORDER BY created_at DESC, rowid DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]Favorite, 0, len(rows.Values))
	for _, r := range rows.Values {
		f, err := parseFavoriteRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// ToggleFavorite mirrors Flutter toggleFavorite: deletes the row when
// present (returns false), inserts it otherwise (returns true).
func (s *Service) ToggleFavorite(remotePath, name string, isDir bool, subject string, size int64) (bool, error) {
	if remotePath == "" {
		return false, errors.New("library: empty remotePath")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	fav, err := s.isFavoriteLocked(remotePath)
	if err != nil {
		return false, err
	}
	if fav {
		_, err := s.db.Execute(ctx(), `DELETE FROM favorites WHERE remote_path=?`, remotePath)
		return false, err
	}
	isDirInt := 0
	if isDir {
		isDirInt = 1
	}
	_, err = s.db.Execute(ctx(),
		`INSERT INTO favorites(remote_path, name, is_dir, subject, size, created_at) VALUES(?,?,?,?,?,?)`,
		remotePath, name, isDirInt, subject, size, nowMillis())
	if err != nil {
		return false, err
	}
	return true, nil
}

// IsFavorite mirrors Flutter watchIsFavorite (single-row existence).
func (s *Service) IsFavorite(remotePath string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.isFavoriteLocked(remotePath)
}

func (s *Service) isFavoriteLocked(remotePath string) (bool, error) {
	rows, err := s.db.Query(ctx(), `SELECT 1 FROM favorites WHERE remote_path=?`, remotePath)
	if err != nil {
		return false, err
	}
	return len(rows.Values) > 0, nil
}

// RecordRecentOpen mirrors Flutter recordRecentOpen: upserts a recent_items
// row with last_opened_at=now, carrying lastPage/totalPages from the
// existing reading_progress row (1/0 when none). Rows beyond
// DefaultRecentLimit are pruned, oldest first.
func (s *Service) RecordRecentOpen(remotePath, name, subject string, size int64, ext string) error {
	if remotePath == "" {
		return errors.New("library: empty remotePath")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	lastPage, totalPages := 1, 0
	if p, err := s.getReadingProgressLocked(remotePath); err == nil {
		lastPage, totalPages = p.LastPage, p.TotalPages
	} else if !errors.Is(err, ErrProgressNotFound) {
		return err
	}
	exists, count, err := s.recentStatsLocked(remotePath)
	if err != nil {
		return err
	}
	stmts := []sqlite.Statement{{
		SQL: `INSERT INTO recent_items(remote_path, name, subject, size, ext, last_opened_at, last_page, total_pages)
			VALUES(?,?,?,?,?,?,?,?)
			ON CONFLICT(remote_path) DO UPDATE SET name=excluded.name, subject=excluded.subject,
			size=excluded.size, ext=excluded.ext, last_opened_at=excluded.last_opened_at,
			last_page=excluded.last_page, total_pages=excluded.total_pages`,
		Args: []any{remotePath, name, subject, size, ext, nowMillis(), lastPage, totalPages},
	}}
	// Prune to the cap: an upsert of a new path adds one row.
	excess := count - DefaultRecentLimit
	if !exists {
		excess++
	}
	if excess > 0 {
		stmts = append(stmts, sqlite.Statement{
			SQL:  `DELETE FROM recent_items WHERE remote_path IN (SELECT remote_path FROM recent_items ORDER BY last_opened_at ASC, rowid ASC LIMIT ?)`,
			Args: []any{excess},
		})
	}
	_, err = s.db.Transaction(ctx(), stmts)
	return err
}

func (s *Service) recentStatsLocked(remotePath string) (exists bool, count int, err error) {
	rows, err := s.db.Query(ctx(), `SELECT 1 FROM recent_items WHERE remote_path=?`, remotePath)
	if err != nil {
		return false, 0, err
	}
	exists = len(rows.Values) > 0
	rows, err = s.db.Query(ctx(), `SELECT COUNT(*) FROM recent_items`)
	if err != nil {
		return false, 0, err
	}
	if len(rows.Values) > 0 {
		count = int(num(rows.Values[0][0]))
	}
	return exists, count, nil
}

// SaveReadingProgress mirrors Flutter saveReadingProgress: in one
// transaction, upsert reading_progress and sync lastPage/totalPages into
// the matching recent_items row (if any).
func (s *Service) SaveReadingProgress(remotePath string, lastPage, totalPages int) error {
	if remotePath == "" {
		return errors.New("library: empty remotePath")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Transaction(ctx(), []sqlite.Statement{
		{
			SQL: `INSERT INTO reading_progress(remote_path, last_page, total_pages, updated_at)
				VALUES(?,?,?,?)
				ON CONFLICT(remote_path) DO UPDATE SET last_page=excluded.last_page,
				total_pages=excluded.total_pages, updated_at=excluded.updated_at`,
			Args: []any{remotePath, lastPage, totalPages, nowMillis()},
		},
		{
			SQL:  `UPDATE recent_items SET last_page=?, total_pages=? WHERE remote_path=?`,
			Args: []any{lastPage, totalPages, remotePath},
		},
	})
	return err
}

// GetReadingProgress returns the stored progress, or ErrProgressNotFound
// when the path has never been read.
func (s *Service) GetReadingProgress(remotePath string) (ReadingProgress, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.getReadingProgressLocked(remotePath)
}

func (s *Service) getReadingProgressLocked(remotePath string) (ReadingProgress, error) {
	rows, err := s.db.Query(ctx(),
		`SELECT remote_path, last_page, total_pages, updated_at FROM reading_progress WHERE remote_path=?`,
		remotePath)
	if err != nil {
		return ReadingProgress{}, err
	}
	if len(rows.Values) == 0 {
		return ReadingProgress{}, ErrProgressNotFound
	}
	r := rows.Values[0]
	if len(r) != 4 {
		return ReadingProgress{}, fmt.Errorf("library: reading_progress row has %d columns, want 4", len(r))
	}
	return ReadingProgress{
		RemotePath: str(r[0]), LastPage: int(num(r[1])),
		TotalPages: int(num(r[2])), UpdatedAt: num(r[3]),
	}, nil
}

// MarkUpdatedOfflineFiles compares fingerprints inside this DB: for each
// tier='offline' cached_files row whose path exists in fs_nodes with a
// non-empty fingerprint different from the stored (also non-empty) one,
// set remote_has_update=1. It never deletes files or rows, downloads
// nothing, and returns the number of rows newly flagged (rows already
// flagged are not counted again).
func (s *Service) MarkUpdatedOfflineFiles() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.db.Execute(ctx(),
		`UPDATE cached_files SET remote_has_update=1
		 WHERE tier='offline' AND remote_has_update=0 AND fingerprint <> ''
		 AND EXISTS (SELECT 1 FROM fs_nodes
			WHERE fs_nodes.path = cached_files.remote_path
			AND fs_nodes.fingerprint <> ''
			AND fs_nodes.fingerprint <> cached_files.fingerprint)`)
	if err != nil {
		return 0, err
	}
	return int(res.Changes), nil
}

// OpenFile opens an already-downloaded file with the system share sheet
// (plan §5: mygo.Share), e.g. to hand a PDF to the system reader. The
// file must exist; a missing file or a Share failure is returned as an
// error, never swallowed. It does not download anything and does not
// touch the registry.
func openWithSystem(options mygo.ShareOptions) error {
	if runtime.GOOS == "windows" && len(options.Files) == 1 {
		return mygo.Shell.OpenPath(options.Files[0])
	}
	return mygo.Share(options)
}

func (s *Service) OpenFile(localPath string) error {
	if localPath == "" {
		return errors.New("library: empty localPath")
	}
	if _, err := os.Stat(localPath); err != nil {
		return fmt.Errorf("library: open file %s: %w", localPath, err)
	}
	return s.share(mygo.ShareOptions{Files: []string{localPath}})
}

// RefreshFromDisk walks the vault directory and reconciles cached_files
// rows against the files on disk: a row whose file changed (size/mtime,
// hence fingerprint) gets size/fingerprint/last_accessed updated. Rows
// whose file is gone from disk are kept (never deleted) and do not count
// as changed. Files on disk with no row are ignored. It returns the
// number of rows updated.
func (s *Service) RefreshFromDisk() (int, error) {
	dir, err := s.resolveVaultDir()
	if err != nil {
		return 0, err
	}
	if _, err := os.Stat(dir); err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx(),
		`SELECT remote_path, local_path, size_bytes, fingerprint FROM cached_files`)
	if err != nil {
		return 0, err
	}
	stmts := make([]sqlite.Statement, 0)
	now := nowMillis()
	for _, r := range rows.Values {
		path, localPath, size, fp := str(r[0]), str(r[1]), num(r[2]), str(r[3])
		fi, err := os.Stat(localPath)
		if err != nil {
			continue // file gone: keep the row, do not count
		}
		newFP := localFingerprint(fi)
		if fi.Size() == size && newFP == fp {
			continue
		}
		stmts = append(stmts, sqlite.Statement{
			SQL:  `UPDATE cached_files SET size_bytes=?, fingerprint=?, last_accessed_at=? WHERE remote_path=?`,
			Args: []any{fi.Size(), newFP, now, path},
		})
	}
	if len(stmts) == 0 {
		return 0, nil
	}
	if _, err := s.db.Transaction(ctx(), stmts); err != nil {
		return 0, err
	}
	return len(stmts), nil
}

// SetLimitBytes sets the preview-tier (L2) byte limit. A non-positive
// value is rejected and the old limit is kept. When the new limit is
// smaller than the old one, one EnforceLimit pass runs immediately and
// the bytes it freed are returned (0 when the limit grew, stayed, or
// no preview file had to go). The setting itself is persisted by the
// caller (Preferences key l2_cache_limit_mb); this method only applies
// it to the running service — main.ts re-applies the stored value at
// startup, so the limit survives a restart.
func (s *Service) SetLimitBytes(n int64) (int64, error) {
	if n <= 0 {
		return 0, fmt.Errorf("library: invalid limit %d bytes (must be > 0)", n)
	}
	s.mu.Lock()
	shrink := n < s.limitBytes
	s.limitBytes = n
	s.mu.Unlock()
	if !shrink {
		return 0, nil
	}
	return s.EnforceLimit()
}

// EnforceLimit evicts preview-tier (L2) rows, oldest access first,
// deleting the disk file and the row, until preview bytes are within the
// limit. Offline-tier (L3) rows are never evicted (plan §5 L3). It
// returns the bytes freed. Preview rows are produced by M5's companion
// PDF downloads (Mirror.DownloadPreview); with none present it frees 0.
func (s *Service) EnforceLimit() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx(),
		`SELECT COALESCE(SUM(size_bytes),0), COUNT(*) FROM cached_files WHERE tier='preview'`)
	if err != nil {
		return 0, err
	}
	var total int64
	if len(rows.Values) > 0 {
		total = num(rows.Values[0][0])
	}
	if total <= s.limitBytes {
		return 0, nil
	}
	victims, err := s.db.Query(ctx(),
		`SELECT remote_path, local_path, size_bytes FROM cached_files
		 WHERE tier='preview' ORDER BY last_accessed_at ASC, rowid ASC`)
	if err != nil {
		return 0, err
	}
	var freed int64
	stmts := make([]sqlite.Statement, 0)
	for _, r := range victims.Values {
		if total-freed <= s.limitBytes {
			break
		}
		path, localPath, size := str(r[0]), str(r[1]), num(r[2])
		// Best effort: a file already gone from disk still frees its
		// accounted bytes when the row goes.
		_ = os.Remove(localPath)
		stmts = append(stmts, sqlite.Statement{
			SQL:  `DELETE FROM cached_files WHERE remote_path=?`,
			Args: []any{path},
		})
		freed += size
	}
	if len(stmts) == 0 {
		return 0, nil
	}
	if _, err := s.db.Transaction(ctx(), stmts); err != nil {
		return 0, err
	}
	return freed, nil
}

// ClearPreviewCache deletes every preview-tier (L2) row and its disk
// file, and returns the bytes freed. Offline-tier (L3) rows, the FTS
// index and in-progress downloads (offline tier, .part files) are
// untouched. It is the "clear all of L2" operation behind the storage
// page's clear button; EnforceLimit only ever frees the over-limit
// part. A file already gone from disk still frees its accounted bytes
// when the row goes.
func (s *Service) ClearPreviewCache() (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(ctx(),
		`SELECT remote_path, local_path, size_bytes FROM cached_files WHERE tier='preview'`)
	if err != nil {
		return 0, err
	}
	var freed int64
	stmts := make([]sqlite.Statement, 0, len(rows.Values))
	for _, r := range rows.Values {
		path, localPath, size := str(r[0]), str(r[1]), num(r[2])
		_ = os.Remove(localPath)
		stmts = append(stmts, sqlite.Statement{
			SQL:  `DELETE FROM cached_files WHERE remote_path=?`,
			Args: []any{path},
		})
		freed += size
	}
	if len(stmts) == 0 {
		return 0, nil
	}
	if _, err := s.db.Transaction(ctx(), stmts); err != nil {
		return 0, err
	}
	return freed, nil
}

// dbBytes returns the database file size, or -1 when the path is unknown
// or the file cannot be statted.
func (s *Service) dbBytes() int64 {
	if s.dbPath == "" {
		return -1
	}
	fi, err := os.Stat(s.dbPath)
	if err != nil {
		return -1
	}
	return fi.Size()
}

// GetStorageInfo returns offline/preview byte totals and row counts, the
// preview limit, the database file size (-1 if unknown), and the vault
// volume's free space (-1 if unknown).
func (s *Service) GetStorageInfo() (StorageInfo, error) {
	rows, err := s.db.Query(ctx(),
		`SELECT tier, COALESCE(SUM(size_bytes),0), COUNT(*) FROM cached_files GROUP BY tier`)
	if err != nil {
		return StorageInfo{}, err
	}
	info := StorageInfo{LimitBytes: s.limitBytes, FreeBytes: s.freeBytes(), DbBytes: s.dbBytes()}
	for _, r := range rows.Values {
		switch str(r[0]) {
		case TierOffline:
			info.OfflineBytes = num(r[1])
			info.OfflineCount = int(num(r[2]))
		case TierPreview:
			info.PreviewBytes = num(r[1])
			info.PreviewCount = int(num(r[2]))
		}
	}
	return info, nil
}
