package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
)

// Schema: plan §4 DDL. M1 subset — fs_nodes (all columns), sync_meta,
// fs_nodes_fts (trigram) and the two fs_nodes indexes — plus the M3
// tables (cached_files, favorites, recent_items, reading_progress) and
// the cached_files LRU index, created here. download_tasks is NOT created
// here: M2's internal/mirror/taskstore.go owns it.
const (
	schemaFSNodes = `CREATE TABLE IF NOT EXISTS fs_nodes (
  path TEXT NOT NULL PRIMARY KEY, parent_path TEXT NOT NULL, name TEXT NOT NULL,
  size INTEGER NOT NULL DEFAULT 0, modified INTEGER, is_dir INTEGER NOT NULL DEFAULT 0,
  subject TEXT NOT NULL DEFAULT '', ext TEXT NOT NULL DEFAULT '',
  fingerprint TEXT NOT NULL DEFAULT '', hash_info TEXT NOT NULL DEFAULT '',
  companion_pdf_path TEXT, pinyin_full TEXT NOT NULL DEFAULT '',
  pinyin_abbr TEXT NOT NULL DEFAULT '', cached_at INTEGER NOT NULL,
  file_id INTEGER NOT NULL DEFAULT 0, source TEXT NOT NULL DEFAULT '',
  tags TEXT NOT NULL DEFAULT '[]', blob_sha256 TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '', companion_has INTEGER NOT NULL DEFAULT 0,
  companion_sha256 TEXT NOT NULL DEFAULT '', companion_public_path TEXT NOT NULL DEFAULT '')`

	schemaSyncMeta = `CREATE TABLE IF NOT EXISTS sync_meta (
  key TEXT NOT NULL PRIMARY KEY, value TEXT NOT NULL, updated_at INTEGER NOT NULL)`

	schemaCachedFiles = `CREATE TABLE IF NOT EXISTS cached_files (
  remote_path TEXT NOT NULL PRIMARY KEY, local_path TEXT NOT NULL,
  tier TEXT NOT NULL, -- 'preview' | 'offline'
  subject TEXT NOT NULL DEFAULT '', size_bytes INTEGER NOT NULL DEFAULT 0,
  fingerprint TEXT NOT NULL DEFAULT '', last_accessed_at INTEGER NOT NULL,
  remote_has_update INTEGER NOT NULL DEFAULT 0)`

	schemaFavorites = `CREATE TABLE IF NOT EXISTS favorites (
  remote_path TEXT NOT NULL PRIMARY KEY, name TEXT NOT NULL,
  is_dir INTEGER NOT NULL DEFAULT 0, subject TEXT NOT NULL DEFAULT '',
  size INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL)`

	schemaRecentItems = `CREATE TABLE IF NOT EXISTS recent_items (
  remote_path TEXT NOT NULL PRIMARY KEY, name TEXT NOT NULL,
  subject TEXT NOT NULL DEFAULT '', size INTEGER NOT NULL DEFAULT 0,
  ext TEXT NOT NULL DEFAULT '', last_opened_at INTEGER NOT NULL,
  last_page INTEGER NOT NULL DEFAULT 1, total_pages INTEGER NOT NULL DEFAULT 0)`

	schemaReadingProgress = `CREATE TABLE IF NOT EXISTS reading_progress (
  remote_path TEXT NOT NULL PRIMARY KEY,
  last_page INTEGER NOT NULL DEFAULT 1, total_pages INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL)`

	schemaFTS = `CREATE VIRTUAL TABLE IF NOT EXISTS fs_nodes_fts USING fts5(
  path UNINDEXED, name, subject, pinyin_full, pinyin_abbr, tokenize='trigram')`

	schemaIdxParent             = `CREATE INDEX IF NOT EXISTS idx_fs_nodes_parent ON fs_nodes(parent_path)`
	schemaIdxSubject            = `CREATE INDEX IF NOT EXISTS idx_fs_nodes_subject ON fs_nodes(subject)`
	schemaIdxFileID             = `CREATE INDEX IF NOT EXISTS idx_fs_nodes_file_id ON fs_nodes(file_id)`
	schemaIdxCachedFilesTierLRU = `CREATE INDEX IF NOT EXISTS idx_cached_files_tier_lru ON cached_files(tier, last_accessed_at)`
)

const fsNodeColumns = `path, parent_path, name, size, modified, is_dir, subject, ext, fingerprint, hash_info, companion_pdf_path, pinyin_full, pinyin_abbr, cached_at, file_id, source, tags, blob_sha256, title, companion_has, companion_sha256, companion_public_path`

const upsertNodeSQL = `INSERT OR REPLACE INTO fs_nodes(` + fsNodeColumns + `) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`

const deleteFTSSQL = `DELETE FROM fs_nodes_fts WHERE path = ?`

const insertFTSSQL = `INSERT INTO fs_nodes_fts(path, name, subject, pinyin_full, pinyin_abbr) VALUES(?,?,?,?,?)`

// DefaultDBPath returns the production database path:
// <PathUserData>/db/yszhp.sqlite.
//
// Basis: the plan pins the file name `db/yszhp.sqlite` (Flutter side:
// application-support-dir/db/yszhp.sqlite) and leaves the mygo-side
// directory "to the SQLite plugin convention"; the plugin's convention is
// mygo.PathUserData as the per-app data root (sqlite.Options.Directory
// defaults to PathUserData, and M0.5's smoke.go resolves its probe DB with
// mygo.App.Path(mygo.PathUserData)). PathUserData is
// $XDG_CONFIG_HOME/<app-name> on Linux and the app's files dir on Android.
func DefaultDBPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "db", "yszhp.sqlite"), nil
}

// SQLiteStore is the Store implementation backed by the mygo SQLite plugin
// (FTS5 trigram compiled in on all three platforms, verified by M0.5).
// Go-side sqlite.Open needs no mygo.Use registration (plugin docs: Go apps
// call Open directly); times are stored as INTEGER unix-millis, matching
// the DDL and Drift's DateTimeColumn encoding.
type SQLiteStore struct {
	db   *sqlite.DB
	path string
}

// OpenSQLiteStore opens (creating parent dirs) and migrates the DB at path.
func OpenSQLiteStore(ctx context.Context, path string) (*SQLiteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("store: mkdir %s: %w", filepath.Dir(path), err)
	}
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	s := &SQLiteStore{db: db, path: path}
	if err := s.createSchema(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// DB hands out the underlying connection so the search layer can run
// M0.5's searcher interface against it unchanged (see DBProvider).
func (s *SQLiteStore) DB() *sqlite.DB { return s.db }

// Path returns the database file path.
func (s *SQLiteStore) Path() string { return s.path }

// Close closes the connection.
func (s *SQLiteStore) Close() error { return s.db.Close() }

func (s *SQLiteStore) createSchema(ctx context.Context) error {
	for _, ddl := range []string{schemaFSNodes, schemaSyncMeta, schemaCachedFiles, schemaFavorites, schemaRecentItems, schemaReadingProgress, schemaFTS, schemaIdxParent, schemaIdxSubject, schemaIdxCachedFilesTierLRU} {
		if _, err := s.db.Execute(ctx, ddl); err != nil {
			return fmt.Errorf("store: schema: %w", err)
		}
	}
	if err := s.migrateFSNodesColumns(ctx); err != nil {
		return err
	}
	if _, err := s.db.Execute(ctx, schemaIdxFileID); err != nil {
		return fmt.Errorf("store: schema file_id index: %w", err)
	}
	return nil
}

func (s *SQLiteStore) migrateFSNodesColumns(ctx context.Context) error {
	rows, err := s.db.Query(ctx, `PRAGMA table_info(fs_nodes)`)
	if err != nil {
		return fmt.Errorf("store: inspect fs_nodes columns: %w", err)
	}
	existing := make(map[string]bool, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) > 1 {
			if name, ok := r[1].(string); ok {
				existing[name] = true
			}
		}
	}
	additions := []struct {
		name string
		ddl  string
	}{
		{"file_id", `ALTER TABLE fs_nodes ADD COLUMN file_id INTEGER NOT NULL DEFAULT 0`},
		{"source", `ALTER TABLE fs_nodes ADD COLUMN source TEXT NOT NULL DEFAULT ''`},
		{"tags", `ALTER TABLE fs_nodes ADD COLUMN tags TEXT NOT NULL DEFAULT '[]'`},
		{"blob_sha256", `ALTER TABLE fs_nodes ADD COLUMN blob_sha256 TEXT NOT NULL DEFAULT ''`},
		{"title", `ALTER TABLE fs_nodes ADD COLUMN title TEXT NOT NULL DEFAULT ''`},
		{"companion_has", `ALTER TABLE fs_nodes ADD COLUMN companion_has INTEGER NOT NULL DEFAULT 0`},
		{"companion_sha256", `ALTER TABLE fs_nodes ADD COLUMN companion_sha256 TEXT NOT NULL DEFAULT ''`},
		{"companion_public_path", `ALTER TABLE fs_nodes ADD COLUMN companion_public_path TEXT NOT NULL DEFAULT ''`},
	}
	for _, col := range additions {
		if existing[col.name] {
			continue
		}
		if _, err := s.db.Execute(ctx, col.ddl); err != nil {
			return fmt.Errorf("store: migrate fs_nodes.%s: %w", col.name, err)
		}
	}
	return nil
}

func nodeArgs(n FsNode, cachedAt time.Time) []any {
	var modified any
	if n.Modified != nil {
		modified = n.Modified.UnixMilli()
	}
	var companion any
	if n.CompanionPDFPath != nil {
		companion = *n.CompanionPDFPath
	}
	return []any{
		n.Path, n.ParentPath, n.Name, n.Size, modified, n.IsDir,
		n.Subject, n.Ext, n.Fingerprint, n.HashInfo, companion,
		n.PinyinFull, n.PinyinAbbr, cachedAt.UnixMilli(),
		n.FileID, n.Source, encodeTags(n.Tags), n.BlobSHA256,
		n.Title, n.CompanionHas, n.CompanionSHA256, n.CompanionPublicPath,
	}
}

func (s *SQLiteStore) upsertStatements(nodes []FsNode, withFTS bool, now time.Time) []sqlite.Statement {
	stmts := make([]sqlite.Statement, 0, len(nodes)*3)
	for _, n := range nodes {
		cachedAt := n.CachedAt
		if cachedAt.IsZero() {
			cachedAt = now
		}
		stmts = append(stmts, sqlite.Statement{SQL: upsertNodeSQL, Args: nodeArgs(n, cachedAt)})
		if withFTS {
			stmts = append(stmts,
				sqlite.Statement{SQL: deleteFTSSQL, Args: []any{n.Path}},
				sqlite.Statement{SQL: insertFTSSQL, Args: []any{n.Path, n.Name, n.Subject, n.PinyinFull, n.PinyinAbbr}},
			)
		}
	}
	return stmts
}

func (s *SQLiteStore) UpsertNodes(ctx context.Context, nodes []FsNode) error {
	if len(nodes) == 0 {
		return nil
	}
	_, err := s.db.Transaction(ctx, s.upsertStatements(nodes, false, time.Now()))
	return err
}

func (s *SQLiteStore) UpsertNodesWithFts(ctx context.Context, nodes []FsNode) error {
	if len(nodes) == 0 {
		return nil
	}
	_, err := s.db.Transaction(ctx, s.upsertStatements(nodes, true, time.Now()))
	return err
}

func (s *SQLiteStore) ReplaceDirectoryChildren(ctx context.Context, parentPath string, nodes []FsNode) error {
	// Current child paths first: FTS rows are deleted per path (the FTS
	// table's path column is UNINDEXED, so a per-path DELETE is the
	// reliable form).
	rows, err := s.db.Query(ctx, `SELECT path FROM fs_nodes WHERE parent_path = ?`, parentPath)
	if err != nil {
		return err
	}
	stmts := make([]sqlite.Statement, 0, len(rows.Values)+1+len(nodes)*3)
	for _, r := range rows.Values {
		if p, ok := r[0].(string); ok {
			stmts = append(stmts, sqlite.Statement{SQL: deleteFTSSQL, Args: []any{p}})
		}
	}
	stmts = append(stmts, sqlite.Statement{
		SQL:  `DELETE FROM fs_nodes WHERE parent_path = ?`,
		Args: []any{parentPath},
	})
	stmts = append(stmts, s.upsertStatements(nodes, true, time.Now())...)
	_, err = s.db.Transaction(ctx, stmts)
	return err
}

// ReplaceAll atomically replaces the whole index in one transaction:
// clear fs_nodes_fts + fs_nodes, then re-insert the given nodes with
// their FTS rows. Statements are built in 400-node chunks (the M2
// design's rebuild chunk size) but committed as a single transaction,
// so a failed rebuild never leaves a half-written index.
func (s *SQLiteStore) ReplaceAll(ctx context.Context, nodes []FsNode) error {
	stmts := []sqlite.Statement{
		{SQL: `DELETE FROM fs_nodes_fts`},
		{SQL: `DELETE FROM fs_nodes`},
	}
	const chunk = 400
	now := time.Now()
	for start := 0; start < len(nodes); start += chunk {
		end := start + chunk
		if end > len(nodes) {
			end = len(nodes)
		}
		stmts = append(stmts, s.upsertStatements(nodes[start:end], true, now)...)
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func parseFsNodeRow(row []any) (FsNode, error) {
	if len(row) != 22 {
		return FsNode{}, fmt.Errorf("store: fs_nodes row has %d columns, want 22", len(row))
	}
	str := func(v any) string {
		switch t := v.(type) {
		case string:
			return t
		case []byte:
			return string(t)
		default:
			return ""
		}
	}
	num := func(v any) int64 {
		if n, ok := v.(int64); ok {
			return n
		}
		return 0
	}
	boolean := func(v any) bool { return num(v) != 0 }
	millis := func(v any) *time.Time {
		if n, ok := v.(int64); ok {
			t := time.UnixMilli(n).UTC()
			return &t
		}
		return nil
	}
	var companion *string
	if s, ok := row[10].(string); ok {
		companion = &s
	}
	return FsNode{
		Path: str(row[0]), ParentPath: str(row[1]), Name: str(row[2]),
		Size: num(row[3]), Modified: millis(row[4]), IsDir: boolean(row[5]),
		Subject: str(row[6]), Ext: str(row[7]), Fingerprint: str(row[8]),
		HashInfo: str(row[9]), CompanionPDFPath: companion,
		PinyinFull: str(row[11]), PinyinAbbr: str(row[12]),
		CachedAt:            time.UnixMilli(num(row[13])).UTC(),
		FileID:              num(row[14]),
		Source:              str(row[15]),
		Tags:                decodeTags(str(row[16])),
		BlobSHA256:          str(row[17]),
		Title:               str(row[18]),
		CompanionHas:        boolean(row[19]),
		CompanionSHA256:     str(row[20]),
		CompanionPublicPath: str(row[21]),
	}, nil
}

func (s *SQLiteStore) ListChildren(ctx context.Context, parentPath string) ([]FsNode, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+fsNodeColumns+` FROM fs_nodes WHERE parent_path = ? ORDER BY is_dir DESC, name ASC`,
		parentPath)
	if err != nil {
		return nil, err
	}
	out := make([]FsNode, 0, len(rows.Values))
	for _, r := range rows.Values {
		n, err := parseFsNodeRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func (s *SQLiteStore) GetNode(ctx context.Context, path string) (FsNode, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+fsNodeColumns+` FROM fs_nodes WHERE path = ?`, path)
	if err != nil {
		return FsNode{}, err
	}
	if len(rows.Values) == 0 {
		return FsNode{}, fmt.Errorf("%w: %s", ErrNodeNotFound, path)
	}
	return parseFsNodeRow(rows.Values[0])
}

func (s *SQLiteStore) GetNodeByFileID(ctx context.Context, fileID int64) (FsNode, error) {
	if fileID <= 0 {
		return FsNode{}, fmt.Errorf("%w: file_id=%d", ErrNodeNotFound, fileID)
	}
	rows, err := s.db.Query(ctx,
		`SELECT `+fsNodeColumns+` FROM fs_nodes WHERE file_id = ? LIMIT 1`, fileID)
	if err != nil {
		return FsNode{}, err
	}
	if len(rows.Values) == 0 {
		return FsNode{}, fmt.Errorf("%w: file_id=%d", ErrNodeNotFound, fileID)
	}
	return parseFsNodeRow(rows.Values[0])
}

func (s *SQLiteStore) ListAllNodes(ctx context.Context) ([]FsNode, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+fsNodeColumns+` FROM fs_nodes ORDER BY path ASC`)
	if err != nil {
		return nil, err
	}
	out := make([]FsNode, 0, len(rows.Values))
	for _, r := range rows.Values {
		n, err := parseFsNodeRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

func (s *SQLiteStore) SetSyncMeta(ctx context.Context, key, value string) error {
	_, err := s.db.Execute(ctx,
		`INSERT OR REPLACE INTO sync_meta(key, value, updated_at) VALUES(?,?,?)`,
		key, value, time.Now().UnixMilli())
	return err
}

func (s *SQLiteStore) GetSyncMeta(ctx context.Context, key string) (SyncMeta, error) {
	rows, err := s.db.Query(ctx,
		`SELECT key, value, updated_at FROM sync_meta WHERE key = ?`, key)
	if err != nil {
		return SyncMeta{}, err
	}
	if len(rows.Values) == 0 {
		return SyncMeta{}, fmt.Errorf("%w: %s", ErrSyncMetaNotFound, key)
	}
	r := rows.Values[0]
	v, ok := r[1].(string)
	if !ok {
		return SyncMeta{}, fmt.Errorf("store: sync_meta value is %T, want string", r[1])
	}
	var updatedAt time.Time
	if ms, ok := r[2].(int64); ok {
		updatedAt = time.UnixMilli(ms).UTC()
	}
	return SyncMeta{Key: key, Value: v, UpdatedAt: updatedAt}, nil
}

func (s *SQLiteStore) CountIndexedNodes(ctx context.Context) (int, error) {
	rows, err := s.db.Query(ctx, `SELECT COUNT(*) FROM fs_nodes`)
	if err != nil {
		return 0, err
	}
	if len(rows.Values) == 0 {
		return 0, nil
	}
	if n, ok := rows.Values[0][0].(int64); ok {
		return int(n), nil
	}
	return 0, fmt.Errorf("store: COUNT(*) returned %T", rows.Values[0][0])
}
