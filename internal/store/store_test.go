package store

import (
	"errors"
	"testing"
	"time"
)

func TestComputeFingerprint(t *testing.T) {
	mod := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	// Verbatim port of StorageManager.computeFingerprint: Dart's
	// toIso8601String on a UTC time always carries milliseconds.
	want := "380042|2026-01-02T15:04:05.000Z|{\"md5\":\"abc\"}"
	if got := ComputeFingerprint(380042, &mod, `{"md5":"abc"}`); got != want {
		t.Fatalf("ComputeFingerprint = %q, want %q", got, want)
	}
	// Nil modified -> empty segment; empty hash -> trailing empty segment.
	if got := ComputeFingerprint(123, nil, ""); got != "123||" {
		t.Fatalf("ComputeFingerprint(nil) = %q, want %q", got, "123||")
	}
	// Deterministic: same inputs, same output.
	a := ComputeFingerprint(1, &mod, "h")
	if b := ComputeFingerprint(1, &mod, "h"); a != b {
		t.Fatalf("not deterministic: %q vs %q", a, b)
	}
	// Different size/modified/hash change the fingerprint.
	if ComputeFingerprint(2, &mod, "h") == a ||
		ComputeFingerprint(1, nil, "h") == a ||
		ComputeFingerprint(1, &mod, "x") == a {
		t.Fatal("fingerprint does not distinguish inputs")
	}
	// Microseconds survive (Dart prints 6 digits when present).
	micro := time.Date(2026, 1, 2, 15, 4, 5, 123456000, time.UTC)
	if got := ComputeFingerprint(1, &micro, ""); got != "1|2026-01-02T15:04:05.123456Z|" {
		t.Fatalf("microsecond fingerprint = %q", got)
	}
}

func sampleNodes() []FsNode {
	mod := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	return []FsNode{
		{Path: "/数学类", ParentPath: "/", Name: "数学类", IsDir: true, Subject: "数学类"},
		{Path: "/数学类/高数.pdf", ParentPath: "/数学类", Name: "高数.pdf", Size: 380042,
			Modified: &mod, Subject: "数学类", Ext: "pdf",
			Fingerprint: "380042|2026-01-02T15:04:05.000Z|", HashInfo: "null"},
		{Path: "/数学类/线代.pdf", ParentPath: "/数学类", Name: "线代.pdf", Size: 100,
			Subject: "数学类", Ext: "pdf"},
	}
}

// testStoreCRUD exercises the Store interface against any implementation.
func testStoreCRUD(t *testing.T, s Store) {
	t.Helper()
	ctx := t.Context()

	if n, err := s.CountIndexedNodes(ctx); err != nil || n != 0 {
		t.Fatalf("empty store count = %d, %v", n, err)
	}
	if err := s.UpsertNodesWithFts(ctx, sampleNodes()); err != nil {
		t.Fatalf("UpsertNodesWithFts: %v", err)
	}
	if n, err := s.CountIndexedNodes(ctx); err != nil || n != 3 {
		t.Fatalf("count = %d, %v; want 3", n, err)
	}
	got, err := s.GetNode(ctx, "/数学类/高数.pdf")
	if err != nil {
		t.Fatalf("GetNode: %v", err)
	}
	if got.Size != 380042 || got.Fingerprint != "380042|2026-01-02T15:04:05.000Z|" {
		t.Fatalf("GetNode = %+v", got)
	}
	if _, err := s.GetNode(ctx, "/不存在"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("GetNode missing: err = %v, want ErrNodeNotFound", err)
	}
	children, err := s.ListChildren(ctx, "/数学类")
	if err != nil {
		t.Fatalf("ListChildren: %v", err)
	}
	if len(children) != 2 || children[0].Name != "线代.pdf" || children[1].Name != "高数.pdf" {
		t.Fatalf("ListChildren = %v, want [线代.pdf 高数.pdf] (name order)", children)
	}
	roots, err := s.ListChildren(ctx, "/")
	if err != nil || len(roots) != 1 || roots[0].Name != "数学类" {
		t.Fatalf("ListChildren(/) = %v, %v", roots, err)
	}

	// Sync meta round-trip.
	if err := s.SetSyncMeta(ctx, "index_cursor_path", "/数学类"); err != nil {
		t.Fatalf("SetSyncMeta: %v", err)
	}
	meta, err := s.GetSyncMeta(ctx, "index_cursor_path")
	if err != nil || meta.Value != "/数学类" || meta.UpdatedAt.IsZero() {
		t.Fatalf("GetSyncMeta = %+v, %v", meta, err)
	}
	if _, err := s.GetSyncMeta(ctx, "nope"); !errors.Is(err, ErrSyncMetaNotFound) {
		t.Fatalf("GetSyncMeta missing: err = %v, want ErrSyncMetaNotFound", err)
	}

	// ReplaceDirectoryChildren: stale child dropped, new child added.
	if err := s.ReplaceDirectoryChildren(ctx, "/数学类", []FsNode{
		{Path: "/数学类/高数.pdf", ParentPath: "/数学类", Name: "高数.pdf", Size: 380043, Subject: "数学类", Ext: "pdf"},
		{Path: "/数学类/新文件.pdf", ParentPath: "/数学类", Name: "新文件.pdf", Size: 7, Subject: "数学类", Ext: "pdf"},
	}); err != nil {
		t.Fatalf("ReplaceDirectoryChildren: %v", err)
	}
	children, _ = s.ListChildren(ctx, "/数学类")
	if len(children) != 2 {
		t.Fatalf("after replace: %d children, want 2", len(children))
	}
	if _, err := s.GetNode(ctx, "/数学类/线代.pdf"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("stale child survived replace: %v", err)
	}
	updated, _ := s.GetNode(ctx, "/数学类/高数.pdf")
	if updated.Size != 380043 {
		t.Fatalf("replaced node size = %d, want 380043", updated.Size)
	}
	// Unrelated paths untouched.
	if n, _ := s.CountIndexedNodes(ctx); n != 3 {
		t.Fatalf("count after replace = %d, want 3 (root + 2 children)", n)
	}

	// ReplaceAll: whole index replaced atomically, stale rows gone.
	if err := s.ReplaceAll(ctx, []FsNode{
		{Path: "/中文类", ParentPath: "/", Name: "中文类", IsDir: true, Subject: "中文类"},
		{Path: "/中文类/语言学概论.pdf", ParentPath: "/中文类", Name: "语言学概论.pdf", Size: 380042, Subject: "中文类", Ext: "pdf"},
	}); err != nil {
		t.Fatalf("ReplaceAll: %v", err)
	}
	if n, _ := s.CountIndexedNodes(ctx); n != 2 {
		t.Fatalf("count after ReplaceAll = %d, want 2", n)
	}
	if _, err := s.GetNode(ctx, "/数学类/高数.pdf"); !errors.Is(err, ErrNodeNotFound) {
		t.Fatalf("stale node survived ReplaceAll: %v", err)
	}
	if _, err := s.GetNode(ctx, "/中文类/语言学概论.pdf"); err != nil {
		t.Fatalf("replaced node missing: %v", err)
	}
	// ReplaceAll with an empty slice clears the index.
	if err := s.ReplaceAll(ctx, nil); err != nil {
		t.Fatalf("ReplaceAll(nil): %v", err)
	}
	if n, _ := s.CountIndexedNodes(ctx); n != 0 {
		t.Fatalf("count after ReplaceAll(nil) = %d, want 0", n)
	}
}

func TestMemoryStoreCRUD(t *testing.T) {
	testStoreCRUD(t, NewMemoryStore())
}

func TestMemoryStoreUpsertReplaces(t *testing.T) {
	s := NewMemoryStore()
	ctx := t.Context()
	n := sampleNodes()[1]
	if err := s.UpsertNodes(ctx, []FsNode{n}); err != nil {
		t.Fatal(err)
	}
	n.Size = 999
	if err := s.UpsertNodes(ctx, []FsNode{n}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetNode(ctx, n.Path)
	if err != nil || got.Size != 999 {
		t.Fatalf("upsert replace: %+v, %v", got, err)
	}
	if n, _ := s.CountIndexedNodes(ctx); n != 1 {
		t.Fatalf("count = %d, want 1", n)
	}
}
