package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/store"
)

// seedStore builds a memory store with a small local index:
// root has two subjects (dir) + one file; /中文类 has a dir and files.
func seedStore(t *testing.T) *store.MemoryStore {
	t.Helper()
	mem := store.NewMemoryStore()
	ctx := t.Context()
	nodes := []store.FsNode{
		{Path: "/中文类", ParentPath: "/", Name: "中文类", IsDir: true, Subject: "中文类"},
		{Path: "/数学类", ParentPath: "/", Name: "数学类", IsDir: true, Subject: "数学类"},
		{Path: "/根文件.pdf", ParentPath: "/", Name: "根文件.pdf", Size: 5, Subject: "", Ext: "pdf"},
		{Path: "/中文类/复习资料", ParentPath: "/中文类", Name: "复习资料", IsDir: true, Subject: "中文类"},
		{Path: "/中文类/语言学概论.pdf", ParentPath: "/中文类", Name: "语言学概论.pdf", Size: 380042, Subject: "中文类", Ext: "pdf"},
		{Path: "/中文类/现代汉语.pdf", ParentPath: "/中文类", Name: "现代汉语.pdf", Size: 123, Subject: "中文类", Ext: "pdf"},
	}
	if err := mem.UpsertNodes(ctx, nodes); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return mem
}

func newService(mem *store.MemoryStore, opts ...Option) *Service {
	authSvc := auth.NewService(auth.NewMemoryTokenStore())
	all := append([]Option{WithStore(mem)}, opts...)
	return NewService(authSvc, all...)
}

func names(items []FsItem) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Name)
	}
	return out
}

func TestListDirectoryFromLocalStore(t *testing.T) {
	svc := newService(seedStore(t))

	// Root: directories first, then by name.
	res, err := svc.ListDirectory(t.Context(), "/", 1, 0)
	if err != nil {
		t.Fatalf("ListDirectory: %v", err)
	}
	if res.Total != 3 {
		t.Fatalf("total = %d, want 3", res.Total)
	}
	want := []string{"中文类", "数学类", "根文件.pdf"}
	got := names(res.Items)
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("root items = %v, want %v (dirs first, name order)", got, want)
		}
	}
	if !res.Items[0].IsDir || res.Items[2].IsDir {
		t.Fatalf("dir/file flags wrong: %+v", res.Items)
	}
	if res.Items[2].ParentPath != "/" {
		t.Fatalf("ParentPath = %q, want /", res.Items[2].ParentPath)
	}

	// Subdirectory: dir first, then files by name.
	res, err = svc.ListDirectory(t.Context(), "/中文类", 1, 0)
	if err != nil {
		t.Fatalf("ListDirectory(/中文类): %v", err)
	}
	want = []string{"复习资料", "现代汉语.pdf", "语言学概论.pdf"}
	got = names(res.Items)
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("/中文类 items = %v, want %v", got, want)
		}
	}
	if res.Items[1].Size != 123 {
		t.Fatalf("现代汉语.pdf size = %d, want 123", res.Items[1].Size)
	}
}

func TestListDirectoryPagination(t *testing.T) {
	svc := newService(seedStore(t))
	res, err := svc.ListDirectory(t.Context(), "/", 1, 2)
	if err != nil || len(res.Items) != 2 || res.Total != 3 {
		t.Fatalf("page 1 = %v total %d, %v; want 2 items / total 3", names(res.Items), res.Total, err)
	}
	res, err = svc.ListDirectory(t.Context(), "/", 2, 2)
	if err != nil || len(res.Items) != 1 || res.Items[0].Name != "根文件.pdf" {
		t.Fatalf("page 2 = %v, %v; want [根文件.pdf]", names(res.Items), err)
	}
	res, err = svc.ListDirectory(t.Context(), "/", 3, 2)
	if err != nil || len(res.Items) != 0 || res.Total != 3 {
		t.Fatalf("page 3 = %v total %d, %v; want 0 items / total 3", names(res.Items), res.Total, err)
	}
}

func TestListDirectoryEmptyStoreIsEmptyState(t *testing.T) {
	svc := newService(store.NewMemoryStore())
	res, err := svc.ListDirectory(t.Context(), "/", 1, 0)
	if err != nil {
		t.Fatalf("empty store ListDirectory must not error: %v", err)
	}
	if len(res.Items) != 0 || res.Total != 0 {
		t.Fatalf("empty store = %+v, want 0 items", res)
	}
}

func TestListDirectoryWithoutStore(t *testing.T) {
	authSvc := auth.NewService(auth.NewMemoryTokenStore())
	svc := NewService(authSvc)
	if _, err := svc.ListDirectory(t.Context(), "/", 1, 0); err == nil {
		t.Fatal("ListDirectory without a store must fail")
	}
}

func TestListDirectoryRejectsTraversal(t *testing.T) {
	svc := newService(seedStore(t))
	for _, bad := range []string{"..", "/a/../b"} {
		if _, err := svc.ListDirectory(t.Context(), bad, 1, 0); err == nil {
			t.Errorf("ListDirectory(%q) must reject traversal", bad)
		}
	}
}

func TestSearchRemoteUnavailable(t *testing.T) {
	svc := newService(seedStore(t))
	_, err := svc.SearchRemote(t.Context(), "语言学概论", "/", 0, 1, 50)
	if !errors.Is(err, ErrRemoteSearchUnavailable) {
		t.Fatalf("SearchRemote = %v, want ErrRemoteSearchUnavailable", err)
	}
	if err == nil || err.Error() != "远程搜索不可用" {
		t.Fatalf("SearchRemote error = %v, want exactly 远程搜索不可用", err)
	}
}

func TestRefreshDirectoryWithoutHook(t *testing.T) {
	svc := newService(seedStore(t))
	_, err := svc.RefreshDirectory(t.Context(), "/中文类", 1, 0)
	if !errors.Is(err, ErrIndexRefreshUnavailable) {
		t.Fatalf("RefreshDirectory without hook = %v, want ErrIndexRefreshUnavailable", err)
	}
}

func TestRefreshDirectoryWithHook(t *testing.T) {
	mem := seedStore(t)
	called := 0
	svc := newService(mem, WithIndexRefresh(func(ctx context.Context) error {
		called++
		// Simulate an index sync adding one file.
		return mem.UpsertNodes(ctx, []store.FsNode{
			{Path: "/中文类/新文件.pdf", ParentPath: "/中文类", Name: "新文件.pdf", Size: 7, Subject: "中文类", Ext: "pdf"},
		})
	}))
	res, err := svc.RefreshDirectory(t.Context(), "/中文类", 1, 0)
	if err != nil {
		t.Fatalf("RefreshDirectory with hook: %v", err)
	}
	if called != 1 {
		t.Fatalf("index refresh hook called %d times, want 1", called)
	}
	if res.Total != 4 {
		t.Fatalf("total after refresh = %d, want 4", res.Total)
	}
}

func TestRefreshDirectoryWithoutStore(t *testing.T) {
	authSvc := auth.NewService(auth.NewMemoryTokenStore())
	svc := NewService(authSvc)
	if _, err := svc.RefreshDirectory(t.Context(), "/", 1, 0); err == nil {
		t.Fatal("RefreshDirectory without a store must fail")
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
