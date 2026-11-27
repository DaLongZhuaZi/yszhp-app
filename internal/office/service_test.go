package office

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"yszhp-mygo-spike/internal/library"
	"yszhp-mygo-spike/internal/store"
)

// Tests never touch the network or the real vault: the DB is a temp
// SQLite store (same createSchema as production, via
// store.OpenSQLiteStore) and the vault is a TempDir.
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
	svc, err := NewService(st, st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return svc, libSvc, vault
}

func TestNewServiceNilArgs(t *testing.T) {
	ctx := context.Background()
	st, err := store.OpenSQLiteStore(ctx, filepath.Join(t.TempDir(), "t.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := NewService(nil, st.DB()); err == nil {
		t.Fatal("NewService(nil store) = nil error, want an error")
	}
	if _, err := NewService(st, nil); err == nil {
		t.Fatal("NewService(nil db) = nil error, want an error")
	}
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	svc, libSvc, vault := openTestService(t)
	companion := "/中文类/foo.pdf"
	// Seed the index with an Office node carrying a companion PDF.
	st := svc.st
	if err := st.UpsertNodes(ctx, []store.FsNode{
		{Path: "/中文类/foo.docx", ParentPath: "/中文类", Name: "foo.docx", Size: 1234, Subject: "中文类", Ext: "docx", CompanionPDFPath: &companion},
		{Path: "/中文类/foo.pdf", ParentPath: "/中文类", Name: "foo.pdf", Size: 5678, Subject: "中文类", Ext: "pdf"},
		{Path: "/中文类/bar.docx", ParentPath: "/中文类", Name: "bar.docx", Size: 99, Subject: "中文类", Ext: "docx"},
	}); err != nil {
		t.Fatal(err)
	}
	// Download both files into the vault so cached_files has rows.
	docxPath := filepath.Join(vault, "中文类", "foo.docx")
	pdfPath := filepath.Join(vault, "中文类", "foo.pdf")
	for _, p := range []string{docxPath, pdfPath} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := libSvc.RegisterDownload("/中文类/foo.docx", docxPath, "中文类", 1, "", library.TierOffline); err != nil {
		t.Fatal(err)
	}
	if err := libSvc.RegisterDownload("/中文类/foo.pdf", pdfPath, "中文类", 1, "", library.TierOffline); err != nil {
		t.Fatal(err)
	}

	r, err := svc.Resolve("/中文类/foo.docx")
	if err != nil {
		t.Fatalf("Resolve = %v, want nil", err)
	}
	if r.Node.Name != "foo.docx" || r.Node.CompanionPDFPath == nil || *r.Node.CompanionPDFPath != companion {
		t.Fatalf("Resolve node = %+v, want foo.docx with companion %s", r.Node, companion)
	}
	if r.LocalPath != docxPath {
		t.Fatalf("Resolve localPath = %q, want %q", r.LocalPath, docxPath)
	}
	if r.CompanionLocalPath != pdfPath {
		t.Fatalf("Resolve companionLocalPath = %q, want %q", r.CompanionLocalPath, pdfPath)
	}

	// Without a leading slash: same result.
	r2, err := svc.Resolve("中文类/foo.docx")
	if err != nil {
		t.Fatalf("Resolve (no slash) = %v, want nil", err)
	}
	if r2.LocalPath != docxPath || r2.CompanionLocalPath != pdfPath {
		t.Fatalf("Resolve (no slash) = %+v, want same paths as slashed", r2)
	}

	// Node exists but never downloaded: empty local paths, no error.
	r3, err := svc.Resolve("/中文类/bar.docx")
	if err != nil {
		t.Fatalf("Resolve bar = %v, want nil", err)
	}
	if r3.LocalPath != "" || r3.CompanionLocalPath != "" {
		t.Fatalf("Resolve bar local paths = %q/%q, want both empty", r3.LocalPath, r3.CompanionLocalPath)
	}
	if r3.Node.CompanionPDFPath != nil {
		t.Fatalf("Resolve bar companion = %v, want nil", r3.Node.CompanionPDFPath)
	}

	// Unknown path: ErrNodeNotFound.
	if _, err := svc.Resolve("/中文类/nope.docx"); !errors.Is(err, store.ErrNodeNotFound) {
		t.Fatalf("Resolve unknown = %v, want ErrNodeNotFound", err)
	}
	// Malformed paths: errors, not panics.
	for _, bad := range []string{"", "/a/../b", "a//b"} {
		if _, err := svc.Resolve(bad); err == nil {
			t.Fatalf("Resolve(%q) = nil error, want an error", bad)
		}
	}
}
