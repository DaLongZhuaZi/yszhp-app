package reader

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/library"
	"yszhp-mygo-spike/internal/store"
)

// Tests never touch the network or the real vault: the DB is a temp
// SQLite store (same createSchema as production, via
// store.OpenSQLiteStore) and the served directory is a TempDir.

func openTestService(t *testing.T) (*Service, *library.Service, string) {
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
	libSvc, err := library.NewService(st.DB(), library.WithVaultDir(vault))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return svc, libSvc, vault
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

func TestNewServiceNilDB(t *testing.T) {
	if _, err := NewService(nil); err == nil {
		t.Fatal("NewService(nil) = nil error, want an error")
	}
}

func TestRegisterFileScheme(t *testing.T) {
	// Missing vault directory: error, and the directory is not created.
	missing := filepath.Join(t.TempDir(), "no-such-vault")
	if err := RegisterFileScheme(missing); err == nil {
		t.Fatal("RegisterFileScheme(missing) = nil error, want an error")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("RegisterFileScheme created the vault dir, must not: %v", err)
	}
	// A file, not a directory: error.
	f := filepath.Join(t.TempDir(), "afile")
	if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFileScheme(f); err == nil {
		t.Fatal("RegisterFileScheme(file) = nil error, want an error")
	}
	// Valid directory: registers once; a second call with a different
	// directory is a no-op returning nil (sync.Once, first wins).
	vault := filepath.Join(t.TempDir(), "vault")
	if err := os.MkdirAll(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFileScheme(vault); err != nil {
		t.Fatalf("RegisterFileScheme(vault): %v", err)
	}
	other := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFileScheme(other); err != nil {
		t.Fatalf("second RegisterFileScheme: %v, want nil (idempotent)", err)
	}
	if !mygo.Protocol.IsHandled(Scheme) {
		t.Fatalf("scheme %q not handled after RegisterFileScheme", Scheme)
	}
}

func TestFileURL(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"a/b.pdf", "yszhp-files:///a/b.pdf"},
		{"/a/b.pdf", "yszhp-files:///a/b.pdf"},
		// Chinese path segments: per-segment PathEscape, slashes kept.
		{"中文类/复习资料/语言学概论.pdf", "yszhp-files:///%E4%B8%AD%E6%96%87%E7%B1%BB/%E5%A4%8D%E4%B9%A0%E8%B5%84%E6%96%99/%E8%AF%AD%E8%A8%80%E5%AD%A6%E6%A6%82%E8%AE%BA.pdf"},
		// Spaces escaped, "/" inside a name is a separator, not data.
		{"a/my file.pdf", "yszhp-files:///a/my%20file.pdf"},
		{"土建类（含交通）/土力学.pdf", "yszhp-files:///%E5%9C%9F%E5%BB%BA%E7%B1%BB%EF%BC%88%E5%90%AB%E4%BA%A4%E9%80%9A%EF%BC%89/%E5%9C%9F%E5%8A%9B%E5%AD%A6.pdf"},
	}
	for _, c := range cases {
		got, err := FileURL(c.in)
		if err != nil {
			t.Fatalf("FileURL(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Fatalf("FileURL(%q) = %q, want %q", c.in, got, c.want)
		}
		// The Service method must agree with the package function.
		svc, _, _ := openTestService(t)
		got2, err := svc.FileURL(c.in)
		if err != nil || got2 != c.want {
			t.Fatalf("Service.FileURL(%q) = %q, %v, want %q", c.in, got2, err, c.want)
		}
	}
	for _, bad := range []string{"", "  ", "/", "a//b", "a/./b", "a/../b", "../x.pdf", "a/.."} {
		if _, err := FileURL(bad); err == nil {
			t.Fatalf("FileURL(%q) = nil error, want an error", bad)
		}
	}
}

// TestFileServerRange exercises the handler RegisterFileScheme installs
// (mygo.FileServer) directly through httptest: full GET, Range 206
// with the exact bytes + Content-Range, 404 for a missing file, and a
// traversal attempt that must never serve a file outside the vault.
func TestFileServerRange(t *testing.T) {
	vault := t.TempDir()
	content := strings.Repeat("0123456789abcdef", 64) // 1024 bytes, deterministic
	writeFile(t, filepath.Join(vault, "sub", "book.pdf"), content)
	// A file OUTSIDE the vault: a traversal must never leak it.
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("TOP-SECRET-OUTSIDE"), 0o644); err != nil {
		t.Fatal(err)
	}
	// A Chinese-named file, served through its escaped URL.
	writeFile(t, filepath.Join(vault, "中文.pdf"), content[:100])

	handler := mygo.FileServer(os.DirFS(vault))
	get := func(target string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// No Range: 200 + full body.
	rec := get("/sub/book.pdf", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET book.pdf = %d, want 200", rec.Code)
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if string(body) != content {
		t.Fatalf("GET book.pdf body len %d, want %d", len(body), len(content))
	}

	// Range bytes=10-19: 206 + exact Content-Range + exact 10 bytes.
	rec = get("/sub/book.pdf", map[string]string{"Range": "bytes=10-19"})
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("Range GET = %d, want 206", rec.Code)
	}
	if cr := rec.Header().Get("Content-Range"); cr != "bytes 10-19/1024" {
		t.Fatalf("Content-Range = %q, want %q", cr, "bytes 10-19/1024")
	}
	body, _ = io.ReadAll(rec.Result().Body)
	if string(body) != content[10:20] {
		t.Fatalf("Range body = %q, want %q", body, content[10:20])
	}

	// Open-ended Range: 206 from the offset to the end.
	rec = get("/sub/book.pdf", map[string]string{"Range": "bytes=1000-"})
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("open Range GET = %d, want 206", rec.Code)
	}
	body, _ = io.ReadAll(rec.Result().Body)
	if string(body) != content[1000:] {
		t.Fatalf("open Range body len %d, want %d", len(body), len(content[1000:]))
	}

	// Escaped Chinese filename: 200.
	rec = get("/%E4%B8%AD%E6%96%87.pdf", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET escaped Chinese file = %d, want 200", rec.Code)
	}

	// Missing file: 404.
	rec = get("/sub/missing.pdf", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET missing = %d, want 404", rec.Code)
	}

	// Traversal: must never serve the outside file. Acceptable
	// outcomes are 404 or a redirect to a cleaned in-vault path (Go's
	// http.FileServer redirects ".." out); the secret bytes must never
	// appear in the body.
	rec = get("/../outside.txt", nil)
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusMovedPermanently && rec.Code != http.StatusFound {
		t.Fatalf("traversal GET = %d, want 404 or redirect, body must not leak", rec.Code)
	}
	body, _ = io.ReadAll(rec.Result().Body)
	if strings.Contains(string(body), "TOP-SECRET-OUTSIDE") {
		t.Fatal("traversal served the outside file")
	}
}

func TestPrepare(t *testing.T) {
	svc, libSvc, vault := openTestService(t)

	// downloaded=true: row exists (leading-slash form, as M3 stores
	// it) and the file is on disk.
	local := filepath.Join(vault, "gaoshu.pdf")
	writeFile(t, local, "pdf-bytes-here")
	if err := libSvc.RegisterDownload("/数学类/高数.pdf", local, "数学类", 0, "", library.TierOffline); err != nil {
		t.Fatalf("RegisterDownload: %v", err)
	}
	pf, err := svc.Prepare("/数学类/高数.pdf")
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if !pf.Downloaded {
		t.Fatalf("Prepare downloaded=false, want true: %+v", pf)
	}
	if pf.LocalPath != local {
		t.Fatalf("localPath = %q, want %q", pf.LocalPath, local)
	}
	if pf.SizeBytes != int64(len("pdf-bytes-here")) {
		t.Fatalf("sizeBytes = %d, want %d (on-disk size wins)", pf.SizeBytes, len("pdf-bytes-here"))
	}
	if pf.FileURL != "yszhp-files:///%E6%95%B0%E5%AD%A6%E7%B1%BB/%E9%AB%98%E6%95%B0.pdf" {
		t.Fatalf("fileUrl = %q", pf.FileURL)
	}
	// Same file, no leading slash: the normalized form must resolve too.
	pf2, err := svc.Prepare("数学类/高数.pdf")
	if err != nil || !pf2.Downloaded || pf2.LocalPath != local {
		t.Fatalf("Prepare without leading slash = %+v, %v", pf2, err)
	}

	// downloaded=false, no error: never downloaded (no row at all).
	// fileUrl is still built so the caller can show / retry it.
	pf, err = svc.Prepare("/不存在/没下过.pdf")
	if err != nil {
		t.Fatalf("Prepare unknown path: %v, want nil error", err)
	}
	if pf.Downloaded {
		t.Fatalf("Prepare unknown path downloaded=true, want false: %+v", pf)
	}
	if pf.LocalPath != "" || pf.SizeBytes != 0 {
		t.Fatalf("Prepare unknown path = %+v, want empty localPath/sizeBytes", pf)
	}
	if pf.FileURL != "yszhp-files:///%E4%B8%8D%E5%AD%98%E5%9C%A8/%E6%B2%A1%E4%B8%8B%E8%BF%87.pdf" {
		t.Fatalf("Prepare unknown path fileUrl = %q", pf.FileURL)
	}

	// downloaded=false, no error: row exists but the file is gone from
	// disk (registered with an explicit fingerprint so RegisterDownload
	// does not need the file to exist).
	gone := filepath.Join(vault, "gone.pdf")
	if err := libSvc.RegisterDownload("/数学类/线代.pdf", gone, "数学类", 9, "9||h", library.TierOffline); err != nil {
		t.Fatalf("RegisterDownload gone: %v", err)
	}
	pf, err = svc.Prepare("/数学类/线代.pdf")
	if err != nil {
		t.Fatalf("Prepare gone file: %v, want nil error", err)
	}
	if pf.Downloaded {
		t.Fatalf("Prepare gone file downloaded=true, want false: %+v", pf)
	}
	if pf.LocalPath != gone || pf.SizeBytes != 9 {
		t.Fatalf("Prepare gone file = %+v, want localPath/sizeBytes from the row", pf)
	}

	// Malformed path: error.
	if _, err := svc.Prepare(""); err == nil {
		t.Fatal("Prepare(\"\") = nil error, want an error")
	}
	if _, err := svc.Prepare("a/../b.pdf"); err == nil {
		t.Fatal("Prepare traversal = nil error, want an error")
	}
}
