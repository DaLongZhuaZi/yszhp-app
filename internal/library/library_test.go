package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/store"
)

func openTestService(t *testing.T, opts ...Option) (*Service, *store.SQLiteStore, string) {
	t.Helper()
	ctx := context.Background()
	vault := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenSQLiteStore(ctx, filepath.Join(t.TempDir(), "t.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	all := append([]Option{WithVaultDir(vault)}, opts...)
	svc, err := NewService(st.DB(), all...)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, vault
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterAndListOffline(t *testing.T) {
	svc, _, vault := openTestService(t)
	a := filepath.Join(vault, "gaoshu.pdf")
	b := filepath.Join(vault, "xiandai.pdf")
	writeFile(t, a, "aaa")
	writeFile(t, b, "bbbb")
	if err := svc.RegisterDownload("/数学类/高数.pdf", a, "数学类", 3, "", TierOffline); err != nil {
		t.Fatalf("RegisterDownload a: %v", err)
	}
	if err := svc.RegisterDownload("/数学类/线代.pdf", b, "数学类", 4, "", TierOffline); err != nil {
		t.Fatalf("RegisterDownload b: %v", err)
	}
	// Explicit fingerprint is stored verbatim.
	if err := svc.RegisterDownload("/语文类/古文.pdf", filepath.Join(vault, "guwen.pdf"), "语文类", 9, "9||h", TierOffline); err != nil {
		t.Fatalf("RegisterDownload c: %v", err)
	}

	all, err := svc.ListOffline("")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("ListOffline all = %d, want 3", len(all))
	}
	for _, c := range all {
		if c.Tier != TierOffline {
			t.Fatalf("tier = %q, want offline", c.Tier)
		}
		if c.RemoteHasUpdate {
			t.Fatalf("RemoteHasUpdate true on fresh register: %+v", c)
		}
	}
	// Newest access first: c (registered last) first.
	if all[0].RemotePath != "/语文类/古文.pdf" {
		t.Fatalf("first = %q, want /语文类/古文.pdf", all[0].RemotePath)
	}
	// Empty fingerprint was computed from the local file stat.
	if all[1].Fingerprint == "" || all[2].Fingerprint == "" {
		t.Fatalf("computed fingerprint empty: %+v", all)
	}
	if all[1].SizeBytes != 4 || all[2].SizeBytes != 3 {
		t.Fatalf("sizes = %d/%d, want 4/3", all[1].SizeBytes, all[2].SizeBytes)
	}
	if all[0].Fingerprint != "9||h" || all[0].SizeBytes != 9 {
		t.Fatalf("explicit fingerprint/size not kept: %+v", all[0])
	}

	math, err := svc.ListOffline("数学类")
	if err != nil {
		t.Fatal(err)
	}
	if len(math) != 2 {
		t.Fatalf("ListOffline 数学类 = %d, want 2", len(math))
	}
	if got := len(mustListOffline(t, svc, "不存在")); got != 0 {
		t.Fatalf("ListOffline unknown subject = %d, want 0", got)
	}

	// Re-register updates the row (size + fingerprint) and clears the flag.
	if err := svc.RegisterDownload("/数学类/高数.pdf", a, "数学类", 3, "new-fp", TierOffline); err != nil {
		t.Fatal(err)
	}
	math, _ = svc.ListOffline("数学类")
	if len(math) != 2 {
		t.Fatalf("re-register grew rows to %d, want 2", len(math))
	}
	for _, c := range math {
		if c.RemotePath == "/数学类/高数.pdf" && c.Fingerprint != "new-fp" {
			t.Fatalf("fingerprint after re-register = %q, want new-fp", c.Fingerprint)
		}
	}
}

func mustListOffline(t *testing.T, svc *Service, subject string) []CachedFile {
	t.Helper()
	out, err := svc.ListOffline(subject)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestToggleFavoriteRoundTrip(t *testing.T) {
	svc, _, _ := openTestService(t)
	if fav, err := svc.IsFavorite("/a/b.pdf"); err != nil || fav {
		t.Fatalf("IsFavorite fresh = %v, %v, want false, nil", fav, err)
	}
	on, err := svc.ToggleFavorite("/a/b.pdf", "b.pdf", false, "数学类", 42)
	if err != nil || !on {
		t.Fatalf("ToggleFavorite 1st = %v, %v, want true, nil", on, err)
	}
	if fav, _ := svc.IsFavorite("/a/b.pdf"); !fav {
		t.Fatal("IsFavorite after toggle-on = false, want true")
	}
	favs, err := svc.ListFavorites()
	if err != nil {
		t.Fatal(err)
	}
	if len(favs) != 1 || favs[0].Name != "b.pdf" || favs[0].Subject != "数学类" || favs[0].Size != 42 || favs[0].IsDir {
		t.Fatalf("ListFavorites = %+v, want 1 row b.pdf", favs)
	}
	on, err = svc.ToggleFavorite("/a/b.pdf", "b.pdf", false, "数学类", 42)
	if err != nil || on {
		t.Fatalf("ToggleFavorite 2nd = %v, %v, want false, nil", on, err)
	}
	if fav, _ := svc.IsFavorite("/a/b.pdf"); fav {
		t.Fatal("IsFavorite after toggle-off = true, want false")
	}
	if favs, _ := svc.ListFavorites(); len(favs) != 0 {
		t.Fatalf("ListFavorites after toggle-off = %d, want 0", len(favs))
	}
}

func TestRecentLimit100(t *testing.T) {
	svc, _, _ := openTestService(t)
	for i := 0; i < 101; i++ {
		if err := svc.RecordRecentOpen(fmt.Sprintf("/s/f%03d.pdf", i), fmt.Sprintf("f%03d.pdf", i), "s", int64(i), ".pdf"); err != nil {
			t.Fatalf("RecordRecentOpen %d: %v", i, err)
		}
	}
	items, err := svc.ListRecent(0) // 0 => default 100
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 100 {
		t.Fatalf("ListRecent = %d, want 100", len(items))
	}
	for _, it := range items {
		if it.RemotePath == "/s/f000.pdf" {
			t.Fatal("oldest item /s/f000.pdf survived the cap")
		}
	}
	if items[0].RemotePath != "/s/f100.pdf" {
		t.Fatalf("newest = %q, want /s/f100.pdf", items[0].RemotePath)
	}
	// Re-opening an existing item keeps the total at 100 (no double count).
	if err := svc.RecordRecentOpen("/s/f050.pdf", "f050.pdf", "s", 50, ".pdf"); err != nil {
		t.Fatal(err)
	}
	if items, _ := svc.ListRecent(0); len(items) != 100 {
		t.Fatalf("ListRecent after re-open = %d, want 100", len(items))
	}
	if items, _ := svc.ListRecent(2); len(items) != 2 {
		t.Fatalf("ListRecent(2) = %d, want 2", len(items))
	}
}

func TestReadingProgressSyncsRecent(t *testing.T) {
	svc, _, _ := openTestService(t)
	if _, err := svc.GetReadingProgress("/a/b.pdf"); !errors.Is(err, ErrProgressNotFound) {
		t.Fatalf("GetReadingProgress fresh err = %v, want ErrProgressNotFound", err)
	}
	if err := svc.RecordRecentOpen("/a/b.pdf", "b.pdf", "数学类", 10, ".pdf"); err != nil {
		t.Fatal(err)
	}
	// No progress yet: recent defaults to 1/0 (Flutter recordRecentOpen).
	items, _ := svc.ListRecent(0)
	if len(items) != 1 || items[0].LastPage != 1 || items[0].TotalPages != 0 {
		t.Fatalf("recent before progress = %+v, want lastPage 1 totalPages 0", items)
	}
	if err := svc.SaveReadingProgress("/a/b.pdf", 5, 10); err != nil {
		t.Fatalf("SaveReadingProgress: %v", err)
	}
	p, err := svc.GetReadingProgress("/a/b.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if p.LastPage != 5 || p.TotalPages != 10 || p.RemotePath != "/a/b.pdf" {
		t.Fatalf("progress = %+v, want 5/10", p)
	}
	// recent_items row synced in the same transaction.
	items, _ = svc.ListRecent(0)
	if len(items) != 1 || items[0].LastPage != 5 || items[0].TotalPages != 10 {
		t.Fatalf("recent after progress = %+v, want lastPage 5 totalPages 10", items)
	}
	// A later RecordRecentOpen carries the stored progress forward.
	if err := svc.RecordRecentOpen("/a/b.pdf", "b.pdf", "数学类", 10, ".pdf"); err != nil {
		t.Fatal(err)
	}
	items, _ = svc.ListRecent(0)
	if items[0].LastPage != 5 || items[0].TotalPages != 10 {
		t.Fatalf("recent after re-open = %+v, want 5/10 carried over", items[0])
	}
}

func TestMarkUpdatedOfflineFiles(t *testing.T) {
	svc, st, vault := openTestService(t)
	ctx := context.Background()
	f := filepath.Join(vault, "a.pdf")
	writeFile(t, f, "aaa")
	if err := svc.RegisterDownload("/a.pdf", f, "", 3, "3|2026-01-01T00:00:00.000Z|", TierOffline); err != nil {
		t.Fatal(err)
	}
	// A second offline row whose stored fingerprint is empty: never flagged.
	g := filepath.Join(vault, "b.pdf")
	writeFile(t, g, "bb")
	if err := svc.RegisterDownload("/b.pdf", g, "", 2, "", TierOffline); err != nil {
		t.Fatal(err)
	}
	// Seed the index (fs_nodes) with the same fingerprint first.
	if err := st.UpsertNodes(ctx, []store.FsNode{{Path: "/a.pdf", ParentPath: "/", Name: "a.pdf", Fingerprint: "3|2026-01-01T00:00:00.000Z|"}}); err != nil {
		t.Fatal(err)
	}
	flag := func() bool {
		t.Helper()
		rows, _ := svc.ListOffline("")
		for _, r := range rows {
			if r.RemotePath == "/a.pdf" {
				return r.RemoteHasUpdate
			}
		}
		t.Fatal("offline row /a.pdf missing")
		return false
	}

	// Same fingerprint on both sides: nothing flagged.
	if n, err := svc.MarkUpdatedOfflineFiles(); err != nil || n != 0 {
		t.Fatalf("MarkUpdated same fp = (%d, %v), want (0, nil)", n, err)
	}
	if flag() {
		t.Fatal("flag set on identical fingerprint")
	}
	// Remote node absent from fs_nodes: untouched.
	if n, err := svc.MarkUpdatedOfflineFiles(); err != nil || n != 0 {
		t.Fatalf("MarkUpdated absent node = (%d, %v), want (0, nil)", n, err)
	}
	// Changed fingerprint in fs_nodes: flag = 1, count = 1.
	if err := st.UpsertNodes(ctx, []store.FsNode{{Path: "/a.pdf", ParentPath: "/", Name: "a.pdf", Fingerprint: "4|2026-02-01T00:00:00.000Z|"}}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.MarkUpdatedOfflineFiles(); err != nil || n != 1 {
		t.Fatalf("MarkUpdated changed fp = (%d, %v), want (1, nil)", n, err)
	}
	if !flag() {
		t.Fatal("flag not set on changed fingerprint")
	}
	// Second run: already flagged, not counted again.
	if n, err := svc.MarkUpdatedOfflineFiles(); err != nil || n != 0 {
		t.Fatalf("MarkUpdated repeat = (%d, %v), want (0, nil)", n, err)
	}
	// Empty fingerprint on the fs_nodes side: untouched (unflag a fresh row).
	if err := svc.RegisterDownload("/c.pdf", filepath.Join(vault, "c.pdf"), "", 1, "x-fp", TierOffline); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertNodes(ctx, []store.FsNode{{Path: "/c.pdf", ParentPath: "/", Name: "c.pdf", Fingerprint: ""}}); err != nil {
		t.Fatal(err)
	}
	if n, err := svc.MarkUpdatedOfflineFiles(); err != nil || n != 0 {
		t.Fatalf("MarkUpdated empty remote fp = (%d, %v), want (0, nil)", n, err)
	}
}

func TestOpenFile(t *testing.T) {
	// Empty path: rejected before any share call.
	svc, _, vault := openTestService(t)
	if err := svc.OpenFile(""); err == nil {
		t.Fatal("OpenFile(\"\") returned nil error")
	}
	// Missing file: rejected, error wraps the stat failure.
	if err := svc.OpenFile(filepath.Join(vault, "nope.pdf")); err == nil {
		t.Fatal("OpenFile(missing) returned nil error")
	}
	// Existing file: the share call receives exactly this file; a share
	// failure propagates. The share itself is stubbed (withShare) — no
	// device, no real share sheet, so this verifies the wiring only,
	// not the on-device open behavior.
	f := filepath.Join(vault, "a.pdf")
	writeFile(t, f, "aaa")
	var got []string
	calls := 0
	shareErr := errors.New("share boom")
	svc2, _, _ := openTestService(t, withShare(func(o mygo.ShareOptions) error {
		calls++
		got = o.Files
		return shareErr
	}))
	if err := svc2.OpenFile(f); !errors.Is(err, shareErr) {
		t.Fatalf("OpenFile share error = %v, want %v", err, shareErr)
	}
	if calls != 1 || len(got) != 1 || got[0] != f {
		t.Fatalf("share called %d times with %v, want 1 call with [%s]", calls, got, f)
	}
	svc3, _, _ := openTestService(t, withShare(func(o mygo.ShareOptions) error {
		if len(o.Files) != 1 || o.Files[0] != f {
			t.Fatalf("share Files = %v, want [%s]", o.Files, f)
		}
		return nil
	}))
	if err := svc3.OpenFile(f); err != nil {
		t.Fatalf("OpenFile with stubbed share = %v, want nil", err)
	}
}

func TestEnforceLimitLRU(t *testing.T) {
	// Limit 10 bytes: 3 preview rows of 8 bytes each must evict oldest-first.
	svc, st, vault := openTestService(t, WithLimitBytes(10))
	ctx := context.Background()
	// One offline row (L3): must never be evicted, however large.
	off := filepath.Join(vault, "off.pdf")
	writeFile(t, off, "offline-bytes")
	if err := svc.RegisterDownload("/off.pdf", off, "", 13, "", TierOffline); err != nil {
		t.Fatal(err)
	}
	// Preview rows do not come from RegisterDownload (tier is fixed
	// offline), so seed them directly — M3 has no preview producer yet.
	for i, name := range []string{"p1.pdf", "p2.pdf", "p3.pdf"} {
		p := filepath.Join(vault, name)
		writeFile(t, p, "12345678")
		_, err := st.DB().Execute(ctx,
			`INSERT INTO cached_files(remote_path, local_path, tier, subject, size_bytes, fingerprint, last_accessed_at, remote_has_update)
			 VALUES(?,?,?,?,?,?,?,?)`,
			"/"+name, p, TierPreview, "", 8, "fp", int64(1000+i), 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	freed, err := svc.EnforceLimit()
	if err != nil {
		t.Fatal(err)
	}
	// Total preview 24 -> must drop to <= 10: evict p1 + p2 (16 bytes).
	if freed != 16 {
		t.Fatalf("freed = %d, want 16", freed)
	}
	if _, err := os.Stat(filepath.Join(vault, "p1.pdf")); !os.IsNotExist(err) {
		t.Fatal("p1.pdf still on disk after eviction")
	}
	if _, err := os.Stat(filepath.Join(vault, "p2.pdf")); !os.IsNotExist(err) {
		t.Fatal("p2.pdf still on disk after eviction")
	}
	if _, err := os.Stat(filepath.Join(vault, "p3.pdf")); err != nil {
		t.Fatalf("newest preview p3.pdf was evicted: %v", err)
	}
	if _, err := os.Stat(off); err != nil {
		t.Fatalf("offline file was evicted: %v", err)
	}
	info, err := svc.GetStorageInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.PreviewBytes != 8 || info.PreviewCount != 1 {
		t.Fatalf("preview after evict = %d bytes / %d rows, want 8 / 1", info.PreviewBytes, info.PreviewCount)
	}
	if info.OfflineBytes != 13 || info.OfflineCount != 1 {
		t.Fatalf("offline after evict = %d bytes / %d rows, want 13 / 1", info.OfflineBytes, info.OfflineCount)
	}
	if info.LimitBytes != 10 {
		t.Fatalf("limit = %d, want 10", info.LimitBytes)
	}
	// Second call: already within limit, frees nothing.
	if freed, _ := svc.EnforceLimit(); freed != 0 {
		t.Fatalf("second EnforceLimit freed %d, want 0", freed)
	}
}

func TestEnforceLimitKeepsOfflineFtsAndRunningDownload(t *testing.T) {
	// Limit 0: EnforceLimit evicts EVERY preview row. (ClearPreviewCache
	// is the explicit full-clear operation; this test still proves the
	// eviction can only ever touch preview-tier rows and their files:
	// offline rows, the FTS index and an in-progress download's .part
	// file must all survive byte-for-byte.)
	svc, st, vault := openTestService(t, WithLimitBytes(0))
	ctx := context.Background()
	// One offline row (L3): must never be evicted, however large.
	off := filepath.Join(vault, "off.pdf")
	writeFile(t, off, "offline-bytes")
	if err := svc.RegisterDownload("/off.pdf", off, "", 13, "", TierOffline); err != nil {
		t.Fatal(err)
	}
	// Two preview rows (L2), seeded directly.
	for i, name := range []string{"p1.pdf", "p2.pdf"} {
		p := filepath.Join(vault, name)
		writeFile(t, p, "12345678")
		_, err := st.DB().Execute(ctx,
			`INSERT INTO cached_files(remote_path, local_path, tier, subject, size_bytes, fingerprint, last_accessed_at, remote_has_update)
			 VALUES(?,?,?,?,?,?,?,?)`,
			"/"+name, p, TierPreview, "", 8, "fp", int64(1000+i), 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	// One FTS row (the search index must survive a cache clear).
	// Name is 4 runes: trigram MATCH needs >= 3 runes ('高数' alone
	// is 2 runes and returns 0 rows by design, M0.5).
	if err := st.UpsertNodesWithFts(ctx, []store.FsNode{{
		Path: "/数学类/高等数学.pdf", ParentPath: "/数学类", Name: "高等数学.pdf",
		Subject: "数学类", PinyinFull: "gaodengshuxue", PinyinAbbr: "gdsx",
	}}); err != nil {
		t.Fatal(err)
	}
	// A running offline download's .part file: it is NOT a cached_files
	// row of any tier, so eviction must never see it. (Mirror.Download
	// hardcodes tier "offline", so a running task is always offline-tier
	// with a .part beside the future finished file.)
	part := filepath.Join(vault, "downloading.pdf.part")
	writeFile(t, part, "partial-bytes")
	ftsCount := func() int {
		t.Helper()
		rows, err := st.DB().Query(ctx, `SELECT COUNT(*) FROM fs_nodes_fts`)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows.Values) == 0 {
			t.Fatal("fts count query returned no rows")
		}
		return int(num(rows.Values[0][0]))
	}
	if got := ftsCount(); got != 1 {
		t.Fatalf("fts rows before clear = %d, want 1", got)
	}

	freed, err := svc.EnforceLimit()
	if err != nil {
		t.Fatal(err)
	}
	if freed != 16 {
		t.Fatalf("freed = %d, want 16 (both preview rows)", freed)
	}
	for _, name := range []string{"p1.pdf", "p2.pdf"} {
		if _, err := os.Stat(filepath.Join(vault, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still on disk after eviction", name)
		}
	}
	if _, err := os.Stat(off); err != nil {
		t.Fatalf("offline file was evicted: %v", err)
	}
	if rows, _ := svc.ListOffline(""); len(rows) != 1 || rows[0].RemotePath != "/off.pdf" {
		t.Fatalf("offline rows after clear = %v, want [/off.pdf]", rows)
	}
	if got := ftsCount(); got != 1 {
		t.Fatalf("fts rows after clear = %d, want 1", got)
	}
	rows, err := st.DB().Query(ctx, `SELECT path FROM fs_nodes_fts WHERE fs_nodes_fts MATCH '高等数学'`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.Values) != 1 {
		t.Fatalf("fts MATCH '高等数学' = %d rows, want 1", len(rows.Values))
	}
	// The in-progress download is untouched: .part bytes intact, and
	// no row was created or altered for it.
	if data, err := os.ReadFile(part); err != nil || string(data) != "partial-bytes" {
		t.Fatalf(".part after clear = %q, %v, want partial-bytes, nil", data, err)
	}
}

func TestRefreshFromDisk(t *testing.T) {
	svc, _, vault := openTestService(t)
	f := filepath.Join(vault, "a.pdf")
	writeFile(t, f, "aaa")
	if err := svc.RegisterDownload("/a.pdf", f, "", 3, "", TierOffline); err != nil {
		t.Fatal(err)
	}
	// No change: 0 rows.
	if n, err := svc.RefreshFromDisk(); err != nil || n != 0 {
		t.Fatalf("RefreshFromDisk clean = %d, %v, want 0, nil", n, err)
	}
	// Change the file on disk (size changes, mtime may or may not tick):
	// fingerprint must update.
	writeFile(t, f, "aaaaaaa")
	n, err := svc.RefreshFromDisk()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("RefreshFromDisk after edit = %d, want 1", n)
	}
	rows, _ := svc.ListOffline("")
	if rows[0].SizeBytes != 7 {
		t.Fatalf("size after refresh = %d, want 7", rows[0].SizeBytes)
	}
	// Delete the file: row is kept, not counted as changed.
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	n, err = svc.RefreshFromDisk()
	if err != nil || n != 0 {
		t.Fatalf("RefreshFromDisk after delete = %d, %v, want 0, nil", n, err)
	}
	if rows, _ := svc.ListOffline(""); len(rows) != 1 {
		t.Fatalf("row deleted with its file: %d rows left, want 1", len(rows))
	}
}

func TestGetStorageInfo(t *testing.T) {
	svc, _, vault := openTestService(t)
	a := filepath.Join(vault, "a.pdf")
	writeFile(t, a, "aaaa")
	if err := svc.RegisterDownload("/a.pdf", a, "数学类", 4, "", TierOffline); err != nil {
		t.Fatal(err)
	}
	info, err := svc.GetStorageInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.OfflineBytes != 4 || info.OfflineCount != 1 {
		t.Fatalf("info = %+v, want offline 4 bytes / 1 row", info)
	}
	if info.PreviewBytes != 0 || info.PreviewCount != 0 {
		t.Fatalf("info = %+v, want preview 0 / 0", info)
	}
	if info.LimitBytes != DefaultLimitBytes {
		t.Fatalf("limit = %d, want %d", info.LimitBytes, DefaultLimitBytes)
	}
	if runtime.GOOS == "windows" {
		// Windows has no free-space probe (disk_free_windows.go):
		// -1 means "unknown", by design — never a negative real value.
		if info.FreeBytes != -1 {
			t.Fatalf("FreeBytes = %d, want -1 (unknown) on Windows", info.FreeBytes)
		}
	} else if info.FreeBytes < 0 {
		t.Fatalf("FreeBytes = %d, want >= 0 on Linux", info.FreeBytes)
	}
}

func TestNewServiceNilDB(t *testing.T) {
	if _, err := NewService(nil); err == nil {
		t.Fatal("NewService(nil) returned nil error")
	}
}

func TestSetLimitBytes(t *testing.T) {
	svc, st, vault := openTestService(t, WithLimitBytes(10))
	ctx := context.Background()
	// 3 preview rows x 8 bytes, oldest access first (same seeding as
	// TestEnforceLimitLRU: M3 has no preview producer yet).
	for i, name := range []string{"p1.pdf", "p2.pdf", "p3.pdf"} {
		p := filepath.Join(vault, name)
		writeFile(t, p, "12345678")
		_, err := st.DB().Execute(ctx,
			`INSERT INTO cached_files(remote_path, local_path, tier, subject, size_bytes, fingerprint, last_accessed_at, remote_has_update)
			 VALUES(?,?,?,?,?,?,?,?)`,
			"/"+name, p, TierPreview, "", 8, "fp", int64(1000+i), 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	limit := func() int64 {
		t.Helper()
		info, err := svc.GetStorageInfo()
		if err != nil {
			t.Fatal(err)
		}
		return info.LimitBytes
	}
	// Grow 10 -> 16: no eviction, returns 0.
	if freed, err := svc.SetLimitBytes(16); err != nil || freed != 0 {
		t.Fatalf("SetLimitBytes(16) = (%d, %v), want (0, nil)", freed, err)
	}
	if limit() != 16 {
		t.Fatalf("limit after grow = %d, want 16", limit())
	}
	// Shrink 16 -> 8: preview total 24 must drop to <= 8, oldest first.
	if freed, err := svc.SetLimitBytes(8); err != nil || freed != 16 {
		t.Fatalf("SetLimitBytes(8) = (%d, %v), want (16, nil)", freed, err)
	}
	if _, err := os.Stat(filepath.Join(vault, "p1.pdf")); !os.IsNotExist(err) {
		t.Fatal("p1.pdf still on disk after shrink-eviction")
	}
	if _, err := os.Stat(filepath.Join(vault, "p2.pdf")); !os.IsNotExist(err) {
		t.Fatal("p2.pdf still on disk after shrink-eviction")
	}
	if _, err := os.Stat(filepath.Join(vault, "p3.pdf")); err != nil {
		t.Fatalf("newest preview p3.pdf was evicted: %v", err)
	}
	if info, _ := svc.GetStorageInfo(); info.LimitBytes != 8 || info.PreviewBytes != 8 {
		t.Fatalf("info after shrink = %+v, want limit 8 / preview 8", info)
	}
	// Same value: no-op.
	if freed, err := svc.SetLimitBytes(8); err != nil || freed != 0 {
		t.Fatalf("SetLimitBytes(8) again = (%d, %v), want (0, nil)", freed, err)
	}
	// Illegal values: rejected, limit stays 8.
	for _, bad := range []int64{0, -1, -1 << 20} {
		if freed, err := svc.SetLimitBytes(bad); err == nil || freed != 0 {
			t.Fatalf("SetLimitBytes(%d) = (%d, %v), want error + 0", bad, freed, err)
		}
	}
	if limit() != 8 {
		t.Fatalf("limit after illegal values = %d, want 8", limit())
	}
	// Shrink 8 -> 4: evicts the last preview row (8 bytes).
	if freed, err := svc.SetLimitBytes(4); err != nil || freed != 8 {
		t.Fatalf("SetLimitBytes(4) = (%d, %v), want (8, nil)", freed, err)
	}
	if info, _ := svc.GetStorageInfo(); info.PreviewBytes != 0 || info.PreviewCount != 0 {
		t.Fatalf("preview after final shrink = %+v, want 0 / 0", info)
	}
}

func TestRegisterDownloadPreviewTier(t *testing.T) {
	svc, _, vault := openTestService(t)
	p := filepath.Join(vault, "comp.pdf")
	writeFile(t, p, "preview-bytes")
	if err := svc.RegisterDownload("/中文类/comp.pdf", p, "中文类", 13, "", TierPreview); err != nil {
		t.Fatalf("RegisterDownload preview: %v", err)
	}
	// Preview rows never appear in the offline library.
	off, err := svc.ListOffline("")
	if err != nil {
		t.Fatalf("ListOffline: %v", err)
	}
	for _, f := range off {
		if f.RemotePath == "/中文类/comp.pdf" {
			t.Fatalf("preview row listed as offline: %+v", f)
		}
	}
	// ...but the tier-aware lookup finds it, with its tier.
	got, err := svc.GetCachedFile("/中文类/comp.pdf")
	if err != nil {
		t.Fatalf("GetCachedFile: %v", err)
	}
	if got.Tier != TierPreview {
		t.Errorf("Tier = %q, want %q", got.Tier, TierPreview)
	}
	if got.LocalPath != p {
		t.Errorf("LocalPath = %q, want %q", got.LocalPath, p)
	}
	// Unknown tier is rejected.
	if err := svc.RegisterDownload("/中文类/bad.pdf", p, "中文类", 1, "", "bogus"); err == nil {
		t.Errorf("RegisterDownload bogus tier: got nil error")
	}
	// Missing path is not found.
	if _, err := svc.GetCachedFile("/中文类/nope.pdf"); err != ErrCachedFileNotFound {
		t.Errorf("GetCachedFile missing: err = %v, want ErrCachedFileNotFound", err)
	}
}

func TestClearPreviewCache(t *testing.T) {
	svc, st, vault := openTestService(t)
	ctx := context.Background()
	// Two preview files + one offline file, registered through the real
	// path (RegisterDownload with a tier).
	p1 := filepath.Join(vault, "p1.pdf")
	p2 := filepath.Join(vault, "p2.pdf")
	off := filepath.Join(vault, "off.pdf")
	writeFile(t, p1, "12345678")
	writeFile(t, p2, "12345678")
	writeFile(t, off, "offline-bytes")
	if err := svc.RegisterDownload("/p1.pdf", p1, "", 8, "", TierPreview); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterDownload("/p2.pdf", p2, "", 8, "", TierPreview); err != nil {
		t.Fatal(err)
	}
	if err := svc.RegisterDownload("/off.pdf", off, "", 13, "", TierOffline); err != nil {
		t.Fatal(err)
	}
	// One FTS row (the search index must survive a cache clear).
	if err := st.UpsertNodesWithFts(ctx, []store.FsNode{{
		Path: "/数学类/高等数学.pdf", ParentPath: "/数学类", Name: "高等数学.pdf",
		Subject: "数学类", PinyinFull: "gaodengshuxue", PinyinAbbr: "gdsx",
	}}); err != nil {
		t.Fatal(err)
	}
	// A running download's .part file: not a cached_files row of any
	// tier, so the clear must never see it.
	part := filepath.Join(vault, "downloading.pdf.part")
	writeFile(t, part, "partial-bytes")

	freed, err := svc.ClearPreviewCache()
	if err != nil {
		t.Fatal(err)
	}
	if freed != 16 {
		t.Fatalf("freed = %d, want 16 (both preview rows)", freed)
	}
	for _, name := range []string{"p1.pdf", "p2.pdf"} {
		if _, err := os.Stat(filepath.Join(vault, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still on disk after clear", name)
		}
	}
	if _, err := svc.GetCachedFile("/p1.pdf"); err != ErrCachedFileNotFound {
		t.Fatalf("preview row /p1.pdf survived the clear: err = %v", err)
	}
	if _, err := os.Stat(off); err != nil {
		t.Fatalf("offline file was cleared: %v", err)
	}
	if _, err := svc.GetCachedFile("/off.pdf"); err != nil {
		t.Fatalf("offline row was cleared: %v", err)
	}
	rows, err := st.DB().Query(ctx, `SELECT COUNT(*) FROM fs_nodes_fts`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.Values) == 0 || int(num(rows.Values[0][0])) != 1 {
		t.Fatalf("fts rows after clear = %v, want 1", rows.Values)
	}
	if _, err := os.Stat(part); err != nil {
		t.Fatalf(".part file was cleared: %v", err)
	}
	// Second call: nothing left to clear.
	if freed, _ := svc.ClearPreviewCache(); freed != 0 {
		t.Fatalf("second ClearPreviewCache freed %d, want 0", freed)
	}
}

func TestGetStorageInfoDbBytes(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "t.sqlite")
	st, err := store.OpenSQLiteStore(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	svc, err := NewService(st.DB(), WithDBPath(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	info, err := svc.GetStorageInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.DbBytes <= 0 {
		t.Errorf("DbBytes = %d, want > 0", info.DbBytes)
	}
	// Without WithDBPath the size is unknown.
	svc2, err := NewService(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	info2, err := svc2.GetStorageInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info2.DbBytes != -1 {
		t.Errorf("DbBytes without path = %d, want -1", info2.DbBytes)
	}
}
