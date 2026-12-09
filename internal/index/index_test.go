package index

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/store"
)

func loadFixture(t *testing.T) *Document {
	t.Helper()
	raw, err := os.ReadFile("testdata/index-fixture.json")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var doc Document
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	return &doc
}

func newTestStore(t *testing.T) *store.SQLiteStore {
	t.Helper()
	st, err := store.OpenSQLiteStore(t.Context(), filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestFixtureParsesAndValidates(t *testing.T) {
	doc := loadFixture(t)
	if err := Validate(doc); err != nil {
		t.Fatalf("fixture must validate: %v", err)
	}
	if doc.Format != Format || doc.Version != Version {
		t.Fatalf("fixture format/version = %q/%d", doc.Format, doc.Version)
	}
	if doc.Count != 10 || len(doc.Entries) != 10 {
		t.Fatalf("fixture count = %d / %d entries, want 10", doc.Count, len(doc.Entries))
	}
	var smoke *Entry
	for i := range doc.Entries {
		if doc.Entries[i].Path == "中文类/复习资料/语言学概论知识梳理(期末重点).pdf" {
			smoke = &doc.Entries[i]
		}
	}
	if smoke == nil {
		t.Fatal("smoke file missing from fixture")
	}
	if smoke.Size != 380042 || smoke.Parent != "中文类/复习资料" || smoke.Subject != "中文类" || smoke.Ext != "pdf" {
		t.Fatalf("smoke entry = %+v", smoke)
	}
}

func TestValidateRejects(t *testing.T) {
	base := loadFixture(t)
	cases := []struct {
		name string
		mut  func(*Document)
	}{
		{"bad format", func(d *Document) { d.Format = "other" }},
		{"version zero", func(d *Document) { d.Version = 0 }},
		{"version negative", func(d *Document) { d.Version = -1 }},
		{"version absurdly large", func(d *Document) { d.Version = MaxVersion + 1 }},
		{"count mismatch", func(d *Document) { d.Count = 9 }},
		{"empty path", func(d *Document) { d.Entries[0].Path = "" }},
		{"absolute path", func(d *Document) { d.Entries[0].Path = "/中文类" }},
		{"empty name", func(d *Document) { d.Entries[0].Name = "" }},
	}
	for _, tc := range cases {
		doc := *base
		entries := make([]Entry, len(base.Entries))
		copy(entries, base.Entries)
		doc.Entries = entries
		tc.mut(&doc)
		if err := Validate(&doc); err == nil {
			t.Errorf("%s: Validate must fail", tc.name)
		}
	}
	if err := Validate(nil); err == nil {
		t.Error("Validate(nil) must fail")
	}
}

// TestValidateAcceptsVersionAtLeastOne is the S1 2-1 regression test:
// merged snapshots carry version = max delta sequence, so version 2
// (and any later version up to MaxVersion) must validate, while 0 /
// negative versions are still rejected.
func TestValidateAcceptsVersionAtLeastOne(t *testing.T) {
	base := loadFixture(t)
	for _, v := range []int{1, 2, 100, MaxVersion} {
		doc := *base
		entries := make([]Entry, len(base.Entries))
		copy(entries, base.Entries)
		doc.Entries = entries
		doc.Version = v
		if err := Validate(&doc); err != nil {
			t.Errorf("version %d: Validate must pass, got %v", v, err)
		}
	}
	for _, v := range []int{0, -1, MaxVersion + 1} {
		doc := *base
		entries := make([]Entry, len(base.Entries))
		copy(entries, base.Entries)
		doc.Entries = entries
		doc.Version = v
		if err := Validate(&doc); err == nil {
			t.Errorf("version %d: Validate must fail", v)
		}
	}
}

func TestIngestBuildsLocalIndex(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	doc := loadFixture(t)
	if err := svc.IngestIndex(t.Context(), doc); err != nil {
		t.Fatalf("IngestIndex: %v", err)
	}
	if n, _ := st.CountIndexedNodes(t.Context()); n != 10 {
		t.Fatalf("count = %d, want 10", n)
	}
	node, err := st.GetNode(t.Context(), "/中文类/复习资料/语言学概论知识梳理(期末重点).pdf")
	if err != nil {
		t.Fatalf("smoke node missing: %v", err)
	}
	if node.Size != 380042 || node.ParentPath != "/中文类/复习资料" ||
		node.Subject != "中文类" || node.Ext != "pdf" || node.IsDir {
		t.Fatalf("smoke node = %+v", node)
	}
	// Top-level dir maps to parent "/".
	dir, err := st.GetNode(t.Context(), "/中文类")
	if err != nil || dir.ParentPath != "/" || !dir.IsDir || dir.Size != 0 {
		t.Fatalf("top-level dir = %+v, %v", dir, err)
	}
	// Pinyin keys follow the M1 rule ("$subject $name").
	if node.PinyinFull == "" || node.PinyinAbbr == "" {
		t.Fatalf("smoke node has no pinyin keys: %+v", node)
	}
	if node.PinyinFull != "zhongwenleiyuyanxuegailunzhishishuliqimozhongdianpdf" {
		t.Fatalf("smoke pinyin full = %q", node.PinyinFull)
	}
	// sync_meta records generated_at.
	meta, err := st.GetSyncMeta(t.Context(), SyncMetaKey)
	if err != nil || meta.Value != doc.GeneratedAt {
		t.Fatalf("sync_meta = %+v, %v", meta, err)
	}
	// Status reflects the ingested index.
	gen, count, lastErr := svc.IndexStatus()
	if gen != doc.GeneratedAt || count != 10 || lastErr != "" {
		t.Fatalf("IndexStatus = %q/%d/%q", gen, count, lastErr)
	}
}

func TestIngestSkipsWhenGeneratedAtSame(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	doc := loadFixture(t)
	ctx := t.Context()
	if err := svc.IngestIndex(ctx, doc); err != nil {
		t.Fatal(err)
	}
	// Tamper with a node: a skipped re-ingest must not overwrite it.
	node, _ := st.GetNode(ctx, "/数学类/高等数学.pdf")
	node.Size = 999
	if err := st.UpsertNodes(ctx, []store.FsNode{node}); err != nil {
		t.Fatal(err)
	}
	if err := svc.IngestIndex(ctx, doc); err != nil {
		t.Fatalf("second IngestIndex: %v", err)
	}
	after, _ := st.GetNode(ctx, "/数学类/高等数学.pdf")
	if after.Size != 999 {
		t.Fatalf("same generated_at must skip rebuild (size %d, want tampered 999)", after.Size)
	}
	if n, _ := st.CountIndexedNodes(ctx); n != 10 {
		t.Fatalf("count = %d, want 10", n)
	}
}

func TestIngestRebuildsWhenGeneratedAtDiffers(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	doc := loadFixture(t)
	ctx := t.Context()
	if err := svc.IngestIndex(ctx, doc); err != nil {
		t.Fatal(err)
	}
	// A stale node that is not in the new document.
	if err := st.UpsertNodes(ctx, []store.FsNode{
		{Path: "/数学类/旧文件.pdf", ParentPath: "/数学类", Name: "旧文件.pdf", Subject: "数学类", Ext: "pdf"},
	}); err != nil {
		t.Fatal(err)
	}
	doc2 := *doc
	doc2.GeneratedAt = "2026-11-28T04:00:00Z"
	if err := svc.IngestIndex(ctx, &doc2); err != nil {
		t.Fatalf("IngestIndex (new generated_at): %v", err)
	}
	if n, _ := st.CountIndexedNodes(ctx); n != 10 {
		t.Fatalf("count = %d, want 10 after rebuild", n)
	}
	if _, err := st.GetNode(ctx, "/数学类/旧文件.pdf"); err == nil {
		t.Fatal("stale node survived rebuild")
	}
	meta, _ := st.GetSyncMeta(ctx, SyncMetaKey)
	if meta.Value != doc2.GeneratedAt {
		t.Fatalf("sync_meta = %q, want %q", meta.Value, doc2.GeneratedAt)
	}
}

func TestIngestRebuildsWhenLocalStoreEmpty(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	doc := loadFixture(t)
	ctx := t.Context()
	if err := svc.IngestIndex(ctx, doc); err != nil {
		t.Fatal(err)
	}
	// Wipe the nodes but leave sync_meta behind: same generated_at
	// must still rebuild because the local store is empty.
	if err := st.ReplaceAll(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := svc.IngestIndex(ctx, doc); err != nil {
		t.Fatalf("IngestIndex on empty store: %v", err)
	}
	if n, _ := st.CountIndexedNodes(ctx); n != 10 {
		t.Fatalf("count = %d, want 10 after rebuild on empty store", n)
	}
}

func TestIngestRejectsInvalidDocWithoutTouchingStore(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	doc := loadFixture(t)
	doc.Count = 999
	if err := svc.IngestIndex(t.Context(), doc); err == nil {
		t.Fatal("IngestIndex must reject a count-mismatched doc")
	}
	if n, _ := st.CountIndexedNodes(t.Context()); n != 0 {
		t.Fatalf("invalid doc wrote %d nodes, want 0", n)
	}
	if _, err := st.GetSyncMeta(t.Context(), SyncMetaKey); err == nil {
		t.Fatal("invalid doc wrote sync_meta")
	}
}

// --- fetch ---

func fixtureServer(t *testing.T, status int, body string, seen *atomic.Int32, sawAppKey *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			seen.Add(1)
		}
		if r.Header.Get("X-App-Key") != "" && sawAppKey != nil {
			sawAppKey.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchIndexPrimaryOK(t *testing.T) {
	raw, _ := os.ReadFile("testdata/index-fixture.json")
	var seen atomic.Int32
	var sawAppKey atomic.Int32
	srv := fixtureServer(t, 200, string(raw), &seen, &sawAppKey)
	svc := NewService(store.NewMemoryStore(), WithURLs(srv.URL, srv.URL))
	doc, err := svc.FetchIndex(t.Context())
	if err != nil {
		t.Fatalf("FetchIndex: %v", err)
	}
	if doc.Count != 10 {
		t.Fatalf("count = %d, want 10", doc.Count)
	}
	if seen.Load() != 1 {
		t.Fatalf("primary hit %d times, want 1 (no fallback needed)", seen.Load())
	}
	if sawAppKey.Load() != 0 {
		t.Fatal("index fetch must not send X-App-Key")
	}
}

func TestFetchIndexFallsBackToSecondary(t *testing.T) {
	raw, _ := os.ReadFile("testdata/index-fixture.json")
	var primaryHits atomic.Int32
	primary := fixtureServer(t, 500, "boom", &primaryHits, nil)
	var fallbackHits atomic.Int32
	fallback := fixtureServer(t, 200, string(raw), &fallbackHits, nil)
	svc := NewService(store.NewMemoryStore(), WithURLs(primary.URL, fallback.URL))
	doc, err := svc.FetchIndex(t.Context())
	if err != nil {
		t.Fatalf("FetchIndex with dead primary: %v", err)
	}
	if doc.Count != 10 {
		t.Fatalf("count = %d, want 10", doc.Count)
	}
	if primaryHits.Load() != 1 || fallbackHits.Load() != 1 {
		t.Fatalf("hits primary=%d fallback=%d, want 1/1", primaryHits.Load(), fallbackHits.Load())
	}
}

func TestFetchIndexTriesAllURLsInOrder(t *testing.T) {
	// S1 1-4: the index fetch walks the whole URL list (dl → h1 →
	// us1 → sz1), not just a primary/fallback pair.
	raw, _ := os.ReadFile("testdata/index-fixture.json")
	var hits [4]atomic.Int32
	var servers [4]*httptest.Server
	for i := 0; i < 3; i++ {
		servers[i] = fixtureServer(t, 500, "boom", &hits[i], nil)
	}
	servers[3] = fixtureServer(t, 200, string(raw), &hits[3], nil)
	svc := NewService(store.NewMemoryStore(), WithURLs(
		servers[0].URL, servers[1].URL, servers[2].URL, servers[3].URL))
	doc, err := svc.FetchIndex(t.Context())
	if err != nil {
		t.Fatalf("FetchIndex: %v", err)
	}
	if doc.Count != 10 {
		t.Fatalf("count = %d, want 10", doc.Count)
	}
	for i := 0; i < 4; i++ {
		if hits[i].Load() != 1 {
			t.Errorf("URL %d hit %d times, want 1", i, hits[i].Load())
		}
	}
}

func TestFetchIndexBothNodesFail(t *testing.T) {
	primary := fixtureServer(t, 500, "boom", nil, nil)
	fallback := fixtureServer(t, 403, "nope", nil, nil)
	svc := NewService(store.NewMemoryStore(), WithURLs(primary.URL, fallback.URL))
	if _, err := svc.FetchIndex(t.Context()); err == nil {
		t.Fatal("FetchIndex must fail when all nodes fail")
	}
}

func TestFetchIndexRejectsInvalidDoc(t *testing.T) {
	// 200 + wrong format: must not be accepted even though HTTP is fine.
	srv := fixtureServer(t, 200, `{"format":"nope","version":1,"count":0,"entries":[]}`, nil, nil)
	svc := NewService(store.NewMemoryStore(), WithURLs(srv.URL, srv.URL))
	if _, err := svc.FetchIndex(t.Context()); err == nil {
		t.Fatal("FetchIndex must reject a wrong-format document")
	}
}

// --- sync / status ---

func TestSyncInBackgroundBothFailEmptyStore(t *testing.T) {
	st := newTestStore(t)
	primary := fixtureServer(t, 500, "boom", nil, nil)
	fallback := fixtureServer(t, 500, "boom", nil, nil)
	svc := NewService(st, WithURLs(primary.URL, fallback.URL))
	svc.SyncInBackground()
	// Sync is async; wait for the failure to be recorded.
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, count, lastErr := svc.IndexStatus()
		if lastErr != "" {
			if count != 0 {
				t.Fatalf("count = %d, want 0 (empty store, sync failed)", count)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("SyncInBackground did not record the failure within 5s")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestSyncInBackgroundSuccess(t *testing.T) {
	st := newTestStore(t)
	raw, _ := os.ReadFile("testdata/index-fixture.json")
	srv := fixtureServer(t, 200, string(raw), nil, nil)
	svc := NewService(st, WithURLs(srv.URL, srv.URL))
	svc.SyncInBackground()
	deadline := time.Now().Add(5 * time.Second)
	for {
		gen, count, lastErr := svc.IndexStatus()
		// The completion signal is the recorded generated_at, not the
		// node count: IngestIndex writes the nodes (count becomes 10)
		// before it records sync_meta, so polling on count alone can
		// observe 10 with generated_at still empty.
		if gen == "2026-11-28T03:40:00Z" && count == 10 && lastErr == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("background sync did not finish within 5s (gen=%q count=%d err=%q)", gen, count, lastErr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestRefreshUsesFallbackAndIngests(t *testing.T) {
	st := newTestStore(t)
	raw, _ := os.ReadFile("testdata/index-fixture.json")
	primary := fixtureServer(t, 500, "boom", nil, nil)
	fallback := fixtureServer(t, 200, string(raw), nil, nil)
	svc := NewService(st, WithURLs(primary.URL, fallback.URL))
	if err := svc.Refresh(t.Context()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if n, _ := st.CountIndexedNodes(t.Context()); n != 10 {
		t.Fatalf("count = %d, want 10", n)
	}
	if !strings.Contains(readFixtureGeneratedAt(t), "2026-11-28") {
		t.Fatal("fixture generated_at unexpected")
	}
}

func readFixtureGeneratedAt(t *testing.T) string {
	t.Helper()
	return loadFixture(t).GeneratedAt
}

func TestFetchIndexGateway404IsTerminal(t *testing.T) {
	raw, _ := os.ReadFile("testdata/index-fixture.json")
	var gwHits, directHits atomic.Int32
	gw := fixtureServer(t, 404, "not found", &gwHits, nil)
	direct := fixtureServer(t, 200, string(raw), &directHits, nil)
	svc := NewService(store.NewMemoryStore(), WithURLs(gw.URL, direct.URL), WithGatewayURL(gw.URL))
	if _, err := svc.FetchIndex(t.Context()); err == nil {
		t.Fatal("gateway 404 must fail immediately")
	}
	if gwHits.Load() != 1 || directHits.Load() != 0 {
		t.Fatalf("hits gw=%d direct=%d, want 1/0 (must not fallback on gateway 404)", gwHits.Load(), directHits.Load())
	}
}

func TestIngestPersistsCompleteSnapshotFieldsAndVersionBump(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	ctx := t.Context()
	doc := &Document{
		Format:      Format,
		Version:     3,
		GeneratedAt: "2026-12-10T01:00:00Z",
		Count:       2,
		Entries: []Entry{
			{
				Path: "高等数学/课件.pptx", Name: "课件.pptx", Parent: "高等数学", Subject: "高等数学",
				Ext: "pptx", Size: 2048, Mtime: 1796800000, FileID: 101, Source: "community",
				Tags: []string{"期末", "讲义"}, BlobSHA256: strings.Repeat("a", 64), Title: "高数课件",
				Companion: &CompanionInfo{Has: true, SHA256: strings.Repeat("b", 64), PublicPath: "/dl/community/_preview/101/1.pdf"},
			},
			{
				Path: "高等数学/讲义.docx", Name: "讲义.docx", Parent: "高等数学", Subject: "高等数学",
				Ext: "docx", Size: 1024, Mtime: 1796800001, FileID: 102, Source: "community",
				BlobSHA256: strings.Repeat("c", 64), Companion: &CompanionInfo{Has: false},
			},
		},
	}
	if err := svc.IngestIndex(ctx, doc); err != nil {
		t.Fatal(err)
	}
	n1, err := st.GetNodeByFileID(ctx, 101)
	if err != nil {
		t.Fatal(err)
	}
	if n1.Source != "community" || len(n1.Tags) != 2 || !n1.CompanionHas || n1.CompanionPublicPath != "/dl/community/_preview/101/1.pdf" {
		t.Fatalf("unexpected node 101: %+v", n1)
	}
	n2, err := st.GetNodeByFileID(ctx, 102)
	if err != nil {
		t.Fatal(err)
	}
	if n2.CompanionHas || n2.CompanionPublicPath != "" {
		t.Fatalf("unexpected companion on node 102: %+v", n2)
	}
	// Version bump with same generated_at triggers rebuild.
	doc2 := *doc
	doc2.Version = 4
	doc2.Entries = []Entry{doc.Entries[0]}
	doc2.Count = 1
	if err := svc.IngestIndex(ctx, &doc2); err != nil {
		t.Fatal(err)
	}
	if cnt, _ := st.CountIndexedNodes(ctx); cnt != 1 {
		t.Fatalf("count after version bump = %d, want 1", cnt)
	}
}
