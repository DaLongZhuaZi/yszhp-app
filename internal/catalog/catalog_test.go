package catalog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/store"
)

// --- rate limiter tests ---

func TestLimiterClampsBelowFloor(t *testing.T) {
	l := NewRequestRateLimiter(100 * time.Millisecond)
	if got := l.MinInterval(); got != 2000*time.Millisecond {
		t.Fatalf("MinInterval = %v, want 2000ms (clamped)", got)
	}
	l.SetMinInterval(time.Millisecond)
	if got := l.MinInterval(); got != 2000*time.Millisecond {
		t.Fatalf("after SetMinInterval(1ms): %v, want 2000ms", got)
	}
	l.SetMinInterval(3 * time.Second)
	if got := l.MinInterval(); got != 3*time.Second {
		t.Fatalf("after SetMinInterval(3s): %v", got)
	}
}

func TestLimiterSerializesAndSpacesCalls(t *testing.T) {
	l := NewRequestRateLimiter(2000 * time.Millisecond)
	// Fake clock + instant sleep: deterministic, no 2s waits.
	fakeNow := time.Now()
	l.now = func() time.Time { return fakeNow }
	var slept []time.Duration
	l.sleep = func(_ context.Context, d time.Duration) error {
		slept = append(slept, d)
		fakeNow = fakeNow.Add(d)
		return nil
	}

	// Concurrent schedules must run one at a time, in order, each spaced
	// exactly minInterval after the previous call started.
	var order []int
	var wgDone = make(chan struct{})
	go func() {
		for i := 0; i < 3; i++ {
			i := i
			_, _ = Schedule(l, context.Background(), func(_ context.Context) (int, error) {
				order = append(order, i)
				fakeNow = fakeNow.Add(100 * time.Millisecond) // simulate work
				return i, nil
			})
		}
		close(wgDone)
	}()
	// Run the same from a second goroutine to prove serialization.
	go func() {
		for i := 3; i < 5; i++ {
			i := i
			_, _ = Schedule(l, context.Background(), func(_ context.Context) (int, error) {
				order = append(order, i)
				return i, nil
			})
		}
	}()
	<-wgDone
	// Wait for the second goroutine by scheduling a final call.
	_, _ = Schedule(l, context.Background(), func(_ context.Context) (int, error) { return 0, nil })

	if len(order) != 5 {
		t.Fatalf("ran %d calls, want 5: %v", len(order), order)
	}
	seen := map[int]bool{}
	for _, v := range order {
		if seen[v] {
			t.Fatalf("call %d ran twice", v)
		}
		seen[v] = true
	}
	if len(slept) == 0 {
		t.Fatal("no throttle sleep happened between calls")
	}
	for _, d := range slept {
		if d <= 0 || d > 2000*time.Millisecond {
			t.Fatalf("throttle sleep %v out of range", d)
		}
	}
}

func TestLimiterRealTimeInterval(t *testing.T) {
	l := NewRequestRateLimiter(2000 * time.Millisecond)
	start := time.Now()
	for i := 0; i < 2; i++ {
		if _, err := Schedule(l, context.Background(), func(_ context.Context) (int, error) {
			return 0, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	if elapsed := time.Since(start); elapsed < 2000*time.Millisecond {
		t.Fatalf("two scheduled calls took %v, want >= 2000ms", elapsed)
	}
}

// --- catalog tests ---

// testJWT builds an unsigned JWT with the given exp (unix seconds).
// Only the payload is ever parsed.
func testJWT(expUnix int64) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, expUnix)))
	return header + "." + payload + ".sig"
}

func writeEnvelope(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := json.Marshal(map[string]any{"code": code, "message": "ok", "data": data})
	_, _ = w.Write(body)
}

func listItemJSON(name string, size int64, isDir bool, modified string) map[string]any {
	return map[string]any{
		"name": name, "size": size, "is_dir": isDir, "modified": modified,
		"created": modified, "sign": "", "thumb": "", "type": 0,
		"hash_info": map[string]string{"md5": "abc"},
	}
}

func newListServer(t *testing.T, pages map[int][]map[string]any, total int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/fs/list", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct {
			Page    int `json:"page"`
			PerPage int `json:"per_page"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeEnvelope(w, 200, map[string]any{
			"content": pages[req.Page], "total": total, "readme": "", "header": "",
		})
	})
	mux.HandleFunc("/api/fs/search", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		writeEnvelope(w, 200, map[string]any{
			"content": []map[string]any{listItemJSON("语言学概论.pdf", 380042, false, "2026-01-02 15:04:05")},
		})
	})
	// Auth endpoints: guest mode, no token needed.
	mux.HandleFunc("/api/auth/login/hash", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 200, map[string]string{"token": "unused"})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		writeEnvelope(w, 200, map[string]any{"id": 2, "username": "guest"})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &calls
}

// guestService builds a Catalog service with no stored token (guest mode)
// and an instant limiter so tests don't wait 2s per call.
func guestService(t *testing.T, srv *httptest.Server) *Service {
	t.Helper()
	authSvc := auth.NewService(auth.NewMemoryTokenStore(), auth.WithBaseURL(srv.URL))
	limiter := NewRequestRateLimiter(0)
	limiter.sleep = func(_ context.Context, _ time.Duration) error { return nil }
	return NewService(authSvc, WithLimiter(limiter))
}

func TestListDirectoryNoPagination(t *testing.T) {
	pages := map[int][]map[string]any{
		1: {listItemJSON("中文类", 0, true, ""), listItemJSON("高数.pdf", 123, false, "2026-01-02 15:04:05")},
	}
	srv, calls := newListServer(t, pages, 2)
	svc := guestService(t, srv)

	res, err := svc.ListDirectory(t.Context(), "/", 1, 0)
	if err != nil {
		t.Fatalf("ListDirectory: %v", err)
	}
	if len(res.Items) != 2 || res.Total != 2 {
		t.Fatalf("got %d items total %d, want 2/2", len(res.Items), res.Total)
	}
	if !res.Items[0].IsDir || res.Items[0].Name != "中文类" {
		t.Fatalf("first item = %+v", res.Items[0])
	}
	if res.Items[1].HashInfo != `{"md5":"abc"}` {
		t.Fatalf("hashInfo = %q, want compact JSON of hash_info", res.Items[1].HashInfo)
	}
	if res.Items[1].Modified == nil {
		t.Fatal("modified was not parsed")
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("perPage=0 made %d calls, want 1", got)
	}
}

func TestListDirectoryPaginates(t *testing.T) {
	pages := map[int][]map[string]any{
		1: {listItemJSON("a.pdf", 1, false, "")},
		2: {listItemJSON("b.pdf", 2, false, "")},
	}
	srv, calls := newListServer(t, pages, 2)
	svc := guestService(t, srv)

	res, err := svc.ListDirectory(t.Context(), "/中文类", 1, 1)
	if err != nil {
		t.Fatalf("ListDirectory: %v", err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("got %d items, want 2 (paginated)", len(res.Items))
	}
	if res.Items[1].ParentPath != "/中文类" {
		t.Fatalf("parentPath = %q", res.Items[1].ParentPath)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("made %d calls, want 2 pages", got)
	}
}

func TestSearchRemoteDefaults(t *testing.T) {
	var seen map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/fs/search", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&seen)
		writeEnvelope(w, 200, map[string]any{"content": []any{}})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	svc := guestService(t, srv)

	items, err := svc.SearchRemote(t.Context(), "语言学概论", "", 0, 0, 0)
	if err != nil {
		t.Fatalf("SearchRemote: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("got %d items, want 0", len(items))
	}
	if seen["parent"] != "/" || seen["scope"] != float64(0) ||
		seen["page"] != float64(1) || seen["per_page"] != float64(50) {
		t.Fatalf("request body defaults wrong: %v", seen)
	}
	if seen["keywords"] != "语言学概论" {
		t.Fatalf("keywords = %v", seen["keywords"])
	}
}

func TestListDirectory401RefreshesOnce(t *testing.T) {
	// First /api/fs/list answers envelope code 401; the login endpoint
	// returns a fresh token; the retried list succeeds. Login hit once.
	// The old token is a valid far-future JWT so no pre-refresh fires
	// before the request (that would be a second login hit).
	var listCalls atomic.Int32
	var loginHits atomic.Int32
	oldToken := testJWT(time.Now().Add(48 * time.Hour).Unix())
	newToken := testJWT(time.Now().Add(49 * time.Hour).Unix())
	mux := http.NewServeMux()
	mux.HandleFunc("/api/fs/list", func(w http.ResponseWriter, r *http.Request) {
		if listCalls.Add(1) == 1 {
			writeEnvelope(w, 401, nil)
			return
		}
		if got := r.Header.Get("Authorization"); got != newToken {
			t.Errorf("retry Authorization = %q, want new token", got)
		}
		writeEnvelope(w, 200, map[string]any{
			"content": []map[string]any{listItemJSON("a.pdf", 1, false, "")},
			"total":   1, "readme": "", "header": "",
		})
	})
	mux.HandleFunc("/api/auth/login/hash", func(w http.ResponseWriter, r *http.Request) {
		loginHits.Add(1)
		writeEnvelope(w, 200, map[string]string{"token": newToken})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	store := auth.NewMemoryTokenStore()
	_ = store.Set(auth.KeyToken, oldToken)
	_ = store.Set(auth.KeyUsername, "reader")
	_ = store.Set(auth.KeyPasswordHash, auth.HashPassword("test-password-123"))
	authSvc := auth.NewService(store, auth.WithBaseURL(srv.URL))
	limiter := NewRequestRateLimiter(0)
	limiter.sleep = func(_ context.Context, _ time.Duration) error { return nil }
	svc := NewService(authSvc, WithLimiter(limiter))

	res, err := svc.ListDirectory(t.Context(), "/", 1, 0)
	if err != nil {
		t.Fatalf("ListDirectory after 401: %v", err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("got %d items, want 1", len(res.Items))
	}
	if loginHits.Load() != 1 {
		t.Fatalf("login hits = %d, want 1", loginHits.Load())
	}
	if listCalls.Load() != 2 {
		t.Fatalf("list calls = %d, want 2", listCalls.Load())
	}
}

func TestNormalizeLogicalPath(t *testing.T) {
	cases := map[string]string{
		"": "/", "/": "/", "  /中文类/ ": "/中文类",
		"中文类//复习资料": "/中文类/复习资料",
	}
	for in, want := range cases {
		got, err := NormalizeLogicalPath(in)
		if err != nil || got != want {
			t.Errorf("NormalizeLogicalPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"..", "/a/../b", "a/./b"} {
		if _, err := NormalizeLogicalPath(bad); err == nil {
			t.Errorf("NormalizeLogicalPath(%q) must reject traversal", bad)
		}
	}
}

func TestFsItemFingerprint(t *testing.T) {
	mod := time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)
	it := FsItem{Name: "a.pdf", Size: 380042, Modified: &mod, HashInfo: `{"md5":"abc"}`}
	want := `380042|2026-01-02T15:04:05.000Z|{"md5":"abc"}`
	if got := it.Fingerprint(); got != want {
		t.Fatalf("Fingerprint = %q, want %q", got, want)
	}
}

func TestRefreshDirectoryWritesStore(t *testing.T) {
	pages := map[int][]map[string]any{
		1: {listItemJSON("高数.pdf", 380042, false, "2026-01-02 15:04:05")},
	}
	srv, _ := newListServer(t, pages, 1)
	authSvc := auth.NewService(auth.NewMemoryTokenStore(), auth.WithBaseURL(srv.URL))
	limiter := NewRequestRateLimiter(0)
	limiter.sleep = func(_ context.Context, _ time.Duration) error { return nil }
	mem := store.NewMemoryStore()
	svc := NewService(authSvc, WithLimiter(limiter), WithStore(mem))

	res, err := svc.RefreshDirectory(t.Context(), "/数学类", 1, 0)
	if err != nil {
		t.Fatalf("RefreshDirectory: %v", err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("got %d items", len(res.Items))
	}
	node, err := mem.GetNode(t.Context(), "/数学类/高数.pdf")
	if err != nil {
		t.Fatalf("cached node missing: %v", err)
	}
	if node.ParentPath != "/数学类" || node.Subject != "数学类" || node.Ext != "pdf" {
		t.Fatalf("cached node = %+v", node)
	}
	if node.Fingerprint != `380042|2026-01-02T15:04:05.000Z|{"md5":"abc"}` {
		t.Fatalf("cached fingerprint = %q", node.Fingerprint)
	}
	if n, _ := mem.CountIndexedNodes(t.Context()); n != 1 {
		t.Fatalf("count = %d, want 1", n)
	}
}

func TestRefreshDirectoryWithoutStore(t *testing.T) {
	srv, _ := newListServer(t, map[int][]map[string]any{1: {}}, 0)
	svc := guestService(t, srv)
	if _, err := svc.RefreshDirectory(t.Context(), "/", 1, 0); err == nil {
		t.Fatal("RefreshDirectory without a store must fail")
	}
}
