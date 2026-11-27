package store

import (
	"context"
	"path/filepath"
	"testing"
)

// TestSQLiteStoreCRUD runs the shared Store-interface suite against the
// real SQLite implementation (same engine M0.5 verified, incl. FTS5).
func TestSQLiteStoreCRUD(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLiteStore(ctx, filepath.Join(t.TempDir(), "db", "yszhp.sqlite"))
	if err != nil {
		t.Fatalf("OpenSQLiteStore: %v", err)
	}
	defer s.Close()
	testStoreCRUD(t, s)
}

// TestSQLiteStorePersistsAcrossReopen verifies the DB file survives close
// + reopen (the index must not live only in memory).
func TestSQLiteStorePersistsAcrossReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db", "yszhp.sqlite")
	s, err := OpenSQLiteStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertNodesWithFts(ctx, sampleNodes()); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSyncMeta(ctx, "index_last_full_at", "2026-11-28T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := OpenSQLiteStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if n, _ := s2.CountIndexedNodes(ctx); n != 3 {
		t.Fatalf("count after reopen = %d, want 3", n)
	}
	if _, err := s2.GetNode(ctx, "/数学类/高数.pdf"); err != nil {
		t.Fatalf("GetNode after reopen: %v", err)
	}
	meta, err := s2.GetSyncMeta(ctx, "index_last_full_at")
	if err != nil || meta.Value != "2026-11-28T00:00:00Z" {
		t.Fatalf("GetSyncMeta after reopen = %+v, %v", meta, err)
	}
}

// TestSQLiteStoreFTSSync verifies upsertFsNodesWithFts semantics end to
// end: FTS rows track fs_nodes through upsert and replace, and the M0.5
// searcher SQL (verbatim) runs against the store's DB via DBProvider.
func TestSQLiteStoreFTSSync(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLiteStore(ctx, filepath.Join(t.TempDir(), "yszhp.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	nodes := []FsNode{
		{Path: "/数学类/高等数学.pdf", ParentPath: "/数学类", Name: "高等数学", Subject: "数学类", PinyinFull: "gaodengshuxue", PinyinAbbr: "gdsx"},
		{Path: "/数学类/高数习题集.pdf", ParentPath: "/数学类", Name: "高数习题集", Subject: "数学类", PinyinFull: "gaoshuxitiji", PinyinAbbr: "gsxtj"},
		{Path: "/数学类/线代笔记.pdf", ParentPath: "/数学类", Name: "线代笔记", Subject: "数学类", PinyinFull: "xiandabiji", PinyinAbbr: "xdbj"},
	}
	if err := s.UpsertNodesWithFts(ctx, nodes); err != nil {
		t.Fatalf("UpsertNodesWithFts: %v", err)
	}

	// The store must expose its DB for M0.5's searcher interface.
	p, ok := any(s).(DBProvider)
	if !ok {
		t.Fatal("SQLiteStore does not implement DBProvider")
	}
	db := p.DB()
	if db == nil {
		t.Fatal("DB() is nil")
	}
	fts := func(q string) []string {
		t.Helper()
		rows, err := db.Query(ctx, `SELECT path FROM fs_nodes_fts WHERE fs_nodes_fts MATCH ?`, q)
		if err != nil {
			t.Fatalf("MATCH %q: %v", q, err)
		}
		var out []string
		for _, v := range rows.Values {
			out = append(out, v[0].(string))
		}
		return out
	}
	like := func(q string) []string {
		t.Helper()
		rows, err := db.Query(ctx,
			`SELECT path FROM fs_nodes WHERE name LIKE ? OR path LIKE ? OR pinyin_full LIKE ? OR pinyin_abbr LIKE ?`,
			"%"+q+"%", "%"+q+"%", "%"+q+"%", "%"+q+"%")
		if err != nil {
			t.Fatalf("LIKE %q: %v", q, err)
		}
		var out []string
		for _, v := range rows.Values {
			out = append(out, v[0].(string))
		}
		return out
	}

	// >=3 runes: FTS MATCH hits; <3 runes: MATCH returns 0 rows (M0.5).
	if got := fts("高等数学"); len(got) != 1 {
		t.Fatalf("MATCH 高等数学 = %v, want 1 row", got)
	}
	if got := fts("高数"); len(got) != 0 {
		t.Fatalf("MATCH 高数 = %v, want 0 rows", got)
	}
	// LIKE fallback covers the short words; 'gs' is broad (M0.5: 2 rows).
	if got := like("高数"); len(got) != 1 {
		t.Fatalf("LIKE 高数 = %v, want 1 row", got)
	}
	if got := like("gs"); len(got) != 2 {
		t.Fatalf("LIKE gs = %v, want 2 rows (broad pinyin match)", got)
	}

	// Replace one directory level: the removed node's FTS row must go.
	if err := s.ReplaceDirectoryChildren(ctx, "/数学类", []FsNode{
		{Path: "/数学类/高等数学.pdf", ParentPath: "/数学类", Name: "高等数学", Subject: "数学类", PinyinFull: "gaodengshuxue", PinyinAbbr: "gdsx"},
	}); err != nil {
		t.Fatalf("ReplaceDirectoryChildren: %v", err)
	}
	if got := fts("高等数学"); len(got) != 1 {
		t.Fatalf("MATCH 高等数学 after replace = %v, want 1 row", got)
	}
	// '高数' is not contiguous in '高等数学', so LIKE no longer matches
	// it once 高数习题集 is gone; 'gs' still hits via pinyin_full.
	if got := like("高数"); len(got) != 0 {
		t.Fatalf("LIKE 高数 after replace = %v, want 0 rows", got)
	}
	if got := like("高等数学"); len(got) != 1 {
		t.Fatalf("LIKE 高等数学 after replace = %v, want 1 row", got)
	}
	if got := like("gs"); len(got) != 1 {
		t.Fatalf("LIKE gs after replace = %v, want 1 row (stale 高数习题集 must be gone)", got)
	}
	if n, _ := s.CountIndexedNodes(ctx); n != 1 {
		t.Fatalf("count after replace = %d, want 1", n)
	}
}

// TestSQLiteStoreM3TablesExist verifies the M3 DDL (plan §4): a freshly
// opened DB has cached_files / favorites / recent_items /
// reading_progress plus idx_cached_files_tier_lru, and reopening the same
// file is idempotent (createSchema runs on every open, IF NOT EXISTS).
func TestSQLiteStoreM3TablesExist(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db", "yszhp.sqlite")
	check := func(s *SQLiteStore) {
		t.Helper()
		for _, table := range []string{"cached_files", "favorites", "recent_items", "reading_progress"} {
			rows, err := s.DB().Query(ctx,
				`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table)
			if err != nil {
				t.Fatal(err)
			}
			if c, _ := rows.Values[0][0].(int64); c != 1 {
				t.Fatalf("table %s present = %d, want 1", table, c)
			}
		}
		rows, err := s.DB().Query(ctx,
			`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_cached_files_tier_lru'`)
		if err != nil {
			t.Fatal(err)
		}
		if c, _ := rows.Values[0][0].(int64); c != 1 {
			t.Fatalf("idx_cached_files_tier_lru present = %d, want 1", c)
		}
	}
	s, err := OpenSQLiteStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	check(s)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// Reopen: same tables, no error, no duplicates.
	s2, err := OpenSQLiteStore(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	check(s2)
}

// TestSQLiteStoreUpsertWithoutFtsLeavesIndexStale documents the split
// between UpsertNodes (fs_nodes only) and UpsertNodesWithFts.
func TestSQLiteStoreUpsertWithoutFtsLeavesIndexStale(t *testing.T) {
	ctx := context.Background()
	s, err := OpenSQLiteStore(ctx, filepath.Join(t.TempDir(), "yszhp.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	n := FsNode{Path: "/a/b.pdf", ParentPath: "/a", Name: "b.pdf", Subject: "a"}
	if err := s.UpsertNodes(ctx, []FsNode{n}); err != nil {
		t.Fatal(err)
	}
	rows, err := s.DB().Query(ctx, `SELECT COUNT(*) FROM fs_nodes_fts`)
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := rows.Values[0][0].(int64); c != 0 {
		t.Fatalf("FTS rows after plain upsert = %d, want 0", c)
	}
}
