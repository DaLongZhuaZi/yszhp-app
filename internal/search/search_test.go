package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/catalog"
	"yszhp-mygo-spike/internal/store"
)

// seedNodes are the M0.5 sample rows, keyed the production way
// (pinyin source "$subject $name", catalog_repository.dart _toCompanion).
func seedNodes(t *testing.T, st *store.SQLiteStore) {
	t.Helper()
	rows := [][4]string{
		{"/数学类/高等数学.pdf", "高等数学", "数学类", "数学类 高等数学"},
		{"/数学类/线性代数.pdf", "线性代数", "数学类", "数学类 线性代数"},
		{"/中文类/语言学概论.pdf", "语言学概论", "中文类", "中文类 语言学概论"},
		{"/数学类/高数习题集.pdf", "高数习题集", "数学类", "数学类 高数习题集"},
		{"/数学类/线代笔记.pdf", "线代笔记", "数学类", "数学类 线代笔记"},
	}
	nodes := make([]store.FsNode, 0, len(rows))
	for _, r := range rows {
		keys := BuildPinyinKeys(r[3])
		nodes = append(nodes, store.FsNode{
			Path: r[0], ParentPath: "/" + r[2], Name: r[1],
			Subject: r[2], PinyinFull: keys.Full, PinyinAbbr: keys.Abbr,
		})
	}
	if err := st.UpsertNodesWithFts(t.Context(), nodes); err != nil {
		t.Fatalf("seed: %v", err)
	}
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

func pathsOf(items []SearchResultItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Path)
	}
	return out
}

// Note on 语言学概论: M0.5's hand-written seed row lists abbr "yyxg",
// but Flutter's buildPinyinKeys takes the first letter of every
// character's pinyin (语y 言y 学x 概g 论l), i.e. "yyxgl" — the M0.5
// seed dropped the final 'l'. go-pinyin agrees with Flutter here, so
// the test pins "yyxgl".
func TestBuildPinyinKeys(t *testing.T) {
	cases := []struct {
		in       string
		full     string
		abbr     string
	}{
		{"高等数学", "gaodengshuxue", "gdsx"},
		{"语言学概论", "yuyanxuegailun", "yyxgl"},
		{"线性代数", "xianxingdaishu", "xxds"},
		{"数学类 高等数学", "shuxueleigaodengshuxue", "sxlgdsx"},
		{"中文类 语言学概论", "zhongwenleiyuyanxuegailun", "zwlyyxgl"},
		{"高数2024", "gaoshu2024", "gs2024"},
		{"", "", ""},
		{"   ", "", ""},
	}
	for _, tc := range cases {
		got := BuildPinyinKeys(tc.in)
		if got.Full != tc.full || got.Abbr != tc.abbr {
			t.Errorf("BuildPinyinKeys(%q) = %+v, want full=%q abbr=%q", tc.in, got, tc.full, tc.abbr)
		}
	}
}

// TestSearchLocalRouting pins the four M0.5 cases end to end through the
// service: 高等数学 -> FTS 1 row; 高数/线代/gs -> LIKE 1/1/2 rows.
// (Production keys are "$subject $name", so 'gs' still hits the same 2
// rows: 高数习题集 via abbr sxlgsxtj, 高等数学 via full
// shuxueleigaodengshuxue.)
func TestSearchLocalRouting(t *testing.T) {
	st := newTestStore(t)
	seedNodes(t, st)
	svc := NewService(st, nil)

	for _, tc := range []struct {
		q    string
		via  string
		want []string
	}{
		{"高等数学", "fts", []string{"/数学类/高等数学.pdf"}},
		{"高数", "like", []string{"/数学类/高数习题集.pdf"}},
		{"线代", "like", []string{"/数学类/线代笔记.pdf"}},
		{"gs", "like", []string{"/数学类/高等数学.pdf", "/数学类/高数习题集.pdf"}},
	} {
		items, err := svc.SearchLocal(t.Context(), tc.q, "", false, 0)
		if err != nil {
			t.Fatalf("SearchLocal(%q): %v", tc.q, err)
		}
		if len(items) != len(tc.want) {
			t.Fatalf("SearchLocal(%q) = %v, want %d rows %v", tc.q, pathsOf(items), len(tc.want), tc.want)
		}
		for _, it := range items {
			if it.Via != tc.via || it.Source != "local" {
				t.Errorf("SearchLocal(%q) item %+v: want via=%q source=local", tc.q, it, tc.via)
			}
		}
		got := pathsOf(items)
		for i, w := range tc.want {
			if got[i] != w {
				t.Errorf("SearchLocal(%q) paths = %v, want %v", tc.q, got, tc.want)
				break
			}
		}
	}
}

func TestSearchLocalMultiTokenAnd(t *testing.T) {
	st := newTestStore(t)
	seedNodes(t, st)
	svc := NewService(st, nil)

	items, err := svc.SearchLocal(t.Context(), "数学 高等", "", false, 0)
	if err != nil {
		t.Fatalf("SearchLocal: %v", err)
	}
	if got := pathsOf(items); len(got) != 1 || got[0] != "/数学类/高等数学.pdf" {
		t.Fatalf(`SearchLocal("数学 高等") = %v, want [/数学类/高等数学.pdf]`, got)
	}
	if items[0].Via != "like" {
		t.Errorf(`via = %q, want "like" (both tokens are 2-rune)`, items[0].Via)
	}
	// One FTS token + one LIKE token -> mixed route, still AND.
	items, err = svc.SearchLocal(t.Context(), "高等数学 高等", "", false, 0)
	if err != nil {
		t.Fatalf("SearchLocal: %v", err)
	}
	if got := pathsOf(items); len(got) != 1 || got[0] != "/数学类/高等数学.pdf" {
		t.Fatalf(`SearchLocal("高等数学 高等") = %v, want [/数学类/高等数学.pdf]`, got)
	}
	if items[0].Via != "mixed" {
		t.Errorf(`via = %q, want "mixed"`, items[0].Via)
	}

	items, err = svc.SearchLocal(t.Context(), "高等数学 线性代数", "", false, 0)
	if err != nil {
		t.Fatalf("SearchLocal: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf(`SearchLocal("高等数学 线性代数") = %v, want 0 rows (AND)`, pathsOf(items))
	}
}

func TestSearchLocalFiltersAndEmpty(t *testing.T) {
	st := newTestStore(t)
	seedNodes(t, st)
	svc := NewService(st, nil)
	ctx := t.Context()

	// Empty query, no filters -> no rows.
	if items, err := svc.SearchLocal(ctx, "", "", false, 0); err != nil || len(items) != 0 {
		t.Fatalf("empty query = %v, %v; want 0 rows", items, err)
	}
	// Empty query + subject filter -> the filtered rows.
	if items, err := svc.SearchLocal(ctx, "", "数学类", false, 0); err != nil || len(items) != 4 {
		t.Fatalf("subject-only = %v, %v; want 4 rows", pathsOf(items), err)
	}
	// Query + subject filter.
	items, err := svc.SearchLocal(ctx, "gs", "中文类", false, 0)
	if err != nil || len(items) != 0 {
		t.Fatalf(`SearchLocal("gs", subject=中文类) = %v, %v; want 0`, pathsOf(items), err)
	}
	items, err = svc.SearchLocal(ctx, "gs", "数学类", false, 0)
	if err != nil || len(items) != 2 {
		t.Fatalf(`SearchLocal("gs", subject=数学类) = %v, %v; want 2`, pathsOf(items), err)
	}
	// Limit clamps the result.
	items, err = svc.SearchLocal(ctx, "", "数学类", false, 2)
	if err != nil || len(items) != 2 {
		t.Fatalf("limit=2 = %v, %v; want 2 rows", pathsOf(items), err)
	}
	// onlyOffline with no cached_files table (M3): nothing can be
	// offline, so the answer is empty, not an error.
	items, err = svc.SearchLocal(ctx, "高等数学", "", true, 0)
	if err != nil || len(items) != 0 {
		t.Fatalf("onlyOffline without cached_files = %v, %v; want 0 rows", pathsOf(items), err)
	}
}

func TestSearchLocalOnlyOfflineWithTable(t *testing.T) {
	st := newTestStore(t)
	seedNodes(t, st)
	ctx := t.Context()
	db := st.DB()
	if _, err := db.Execute(ctx, `CREATE TABLE cached_files (remote_path TEXT NOT NULL PRIMARY KEY, tier TEXT NOT NULL)`); err != nil {
		t.Fatalf("create cached_files: %v", err)
	}
	if _, err := db.Execute(ctx, `INSERT INTO cached_files(remote_path, tier) VALUES(?, 'offline'), (?, 'preview')`,
		"/数学类/高等数学.pdf", "/数学类/线性代数.pdf"); err != nil {
		t.Fatalf("insert cached_files: %v", err)
	}
	svc := NewService(st, nil)

	items, err := svc.SearchLocal(ctx, "", "", true, 0)
	if err != nil {
		t.Fatalf("SearchLocal onlyOffline: %v", err)
	}
	if got := pathsOf(items); len(got) != 1 || got[0] != "/数学类/高等数学.pdf" {
		t.Fatalf("onlyOffline = %v, want [/数学类/高等数学.pdf]", got)
	}
	items, err = svc.SearchLocal(ctx, "线性代数", "", true, 0)
	if err != nil || len(items) != 0 {
		t.Fatalf("preview-only file must not match onlyOffline: %v, %v", pathsOf(items), err)
	}
}

func TestSearchLocalNeedsSQLiteStore(t *testing.T) {
	svc := NewService(store.NewMemoryStore(), nil)
	if _, err := svc.SearchLocal(t.Context(), "高数", "", false, 0); err == nil {
		t.Fatal("SearchLocal on a memory store must fail (no SQLite DB)")
	}
}

// --- remote fallback ---

type mockRemote struct {
	calls int
	items []catalog.FsItem
	err   error
}

func (m *mockRemote) SearchRemote(ctx context.Context, keywords, parent string, scope, page, perPage int) ([]catalog.FsItem, error) {
	m.calls++
	return m.items, m.err
}

func TestSearchRemoteWriteBack(t *testing.T) {
	st := newTestStore(t)
	mod := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	remote := &mockRemote{items: []catalog.FsItem{
		{Name: "语言学概论.pdf", Size: 380042, IsDir: false, Modified: &mod,
			ParentPath: "/中文类", HashInfo: `{"md5":"abc"}`},
	}}
	svc := NewService(st, remote)
	ctx := t.Context()

	items, err := svc.SearchRemote(ctx, "语言学概论", "/", 1, 50)
	if err != nil {
		t.Fatalf("SearchRemote: %v", err)
	}
	if len(items) != 1 || items[0].Path != "/中文类/语言学概论.pdf" ||
		items[0].Source != "remote" || items[0].Via != "remote" {
		t.Fatalf("SearchRemote = %+v, want 1 remote item at /中文类/语言学概论.pdf", items)
	}
	// Written back with pinyin keys (Flutter searchRemote: "$subject $name").
	node, err := st.GetNode(ctx, "/中文类/语言学概论.pdf")
	if err != nil {
		t.Fatalf("written-back node missing: %v", err)
	}
	if node.PinyinFull != "zhongwenleiyuyanxuegailunpdf" || node.PinyinAbbr != "zwlyyxglpdf" {
		t.Fatalf("written-back pinyin = %q/%q, want zhongwenleiyuyanxuegailunpdf/zwlyyxglpdf",
			node.PinyinFull, node.PinyinAbbr)
	}
	if node.Subject != "中文类" || node.Ext != "pdf" {
		t.Fatalf("written-back node = %+v", node)
	}
	// ... and immediately findable locally.
	local, err := svc.SearchLocal(ctx, "语言学概论", "", false, 0)
	if err != nil {
		t.Fatalf("SearchLocal after write-back: %v", err)
	}
	if len(local) != 1 || local[0].Path != "/中文类/语言学概论.pdf" {
		t.Fatalf("SearchLocal after write-back = %v, want 1 row", pathsOf(local))
	}
	// Empty query never touches the remote.
	if _, err := svc.SearchRemote(ctx, "  ", "/", 1, 50); err != nil {
		t.Fatalf("empty SearchRemote: %v", err)
	}
	if remote.calls != 1 {
		t.Fatalf("remote calls = %d, want 1 (empty query must not call)", remote.calls)
	}
}

func TestSearchRemoteNoRemote(t *testing.T) {
	svc := NewService(store.NewMemoryStore(), nil)
	if _, err := svc.SearchRemote(t.Context(), "高数", "/", 1, 50); err == nil {
		t.Fatal("SearchRemote without a remote must fail")
	}
}

// TestRefreshDirectoryWritesPinyinKeys proves the catalog wiring: the
// injected generator (search.BuildPinyinKeys via main.go) fills the
// index keys when a directory is refreshed. It runs a local mock
// OpenList server; no real network.
func TestRefreshDirectoryWritesPinyinKeys(t *testing.T) {
	mux := http.NewServeMux()
	writeEnvelope := func(w http.ResponseWriter, code int, data any) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := json.Marshal(map[string]any{"code": code, "message": "ok", "data": data})
		_, _ = w.Write(body)
	}
	mux.HandleFunc("/api/fs/list", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 200, map[string]any{
			"content": []map[string]any{{
				"name": "高数.pdf", "size": 380042, "is_dir": false,
				"modified": "2026-01-02 15:04:05", "created": "2026-01-02 15:04:05",
				"sign": "", "thumb": "", "type": 0,
				"hash_info": map[string]string{"md5": "abc"},
			}},
			"total": 1, "readme": "", "header": "",
		})
	})
	mux.HandleFunc("/api/auth/login/hash", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 200, map[string]string{"token": "unused"})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 200, map[string]any{"id": 2, "username": "guest"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	authSvc := auth.NewService(auth.NewMemoryTokenStore(), auth.WithBaseURL(srv.URL))
	st := newTestStore(t)
	cat := catalog.NewService(authSvc,
		catalog.WithLimiter(catalog.NewRequestRateLimiter(0)),
		catalog.WithStore(st),
		catalog.WithPinyinKeys(func(input string) (string, string) {
			k := BuildPinyinKeys(input)
			return k.Full, k.Abbr
		}),
	)
	if _, err := cat.RefreshDirectory(t.Context(), "/数学类", 1, 0); err != nil {
		t.Fatalf("RefreshDirectory: %v", err)
	}
	node, err := st.GetNode(t.Context(), "/数学类/高数.pdf")
	if err != nil {
		t.Fatalf("cached node missing: %v", err)
	}
	// Pinyin source is "$subject $name" = "数学类 高数.pdf".
	if node.PinyinFull != "shuxueleigaoshupdf" || node.PinyinAbbr != "sxlgspdf" {
		t.Fatalf("pinyin = %q/%q, want shuxueleigaoshupdf/sxlgspdf",
			node.PinyinFull, node.PinyinAbbr)
	}
}
