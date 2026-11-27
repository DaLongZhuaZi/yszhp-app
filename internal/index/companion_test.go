package index

import (
	"testing"

	"yszhp-mygo-spike/internal/store"
)

func strptr(s string) *string { return &s }

func node(path, parent, name, ext string, isDir bool) store.FsNode {
	return store.FsNode{Path: path, ParentPath: parent, Name: name, Ext: ext, IsDir: isDir}
}

func companionOf(nodes []store.FsNode, path string) (string, bool) {
	for _, n := range nodes {
		if n.Path == path {
			if n.CompanionPDFPath == nil {
				return "", false
			}
			return *n.CompanionPDFPath, true
		}
	}
	return "", false
}

func TestLinkCompanionPDFs(t *testing.T) {
	dir := "/中文类/复习资料"
	otherDir := "/数学类"
	nodes := []store.FsNode{
		node("/中文类/复习资料/foo.docx", dir, "foo.docx", "docx", false),
		node("/中文类/复习资料/foo.docx.pdf", dir, "foo.docx.pdf", "pdf", false),
		node("/中文类/复习资料/bar.pptx", dir, "bar.pptx", "pptx", false),
		node("/中文类/复习资料/bar.pdf", dir, "bar.pdf", "pdf", false),
		node("/中文类/复习资料/baz.docx", dir, "baz.docx", "docx", false),
		node("/中文类/复习资料/baz.docx.pdf", dir, "baz.docx.pdf", "pdf", false),
		node("/中文类/复习资料/baz.pdf", dir, "baz.pdf", "pdf", false),
		node("/中文类/复习资料/Qux.DOCX", dir, "Qux.DOCX", "docx", false),
		node("/中文类/复习资料/qux.pdf", dir, "qux.pdf", "pdf", false),
		node("/中文类/复习资料/lonely.xlsx", dir, "lonely.xlsx", "xlsx", false),
		node("/中文类/复习资料/notes.txt", dir, "notes.txt", "txt", false),
		node("/中文类/复习资料/notes.pdf", dir, "notes.pdf", "pdf", false),
		node("/中文类/复习资料/kept.docx", dir, "kept.docx", "docx", false),
		node("/中文类/复习资料/kept.pdf", dir, "kept.pdf", "pdf", false),
		node("/数学类/other.docx", otherDir, "other.docx", "docx", false),
		node("/中文类/复习资料", "/中文类", "复习资料", "", true),
		node("/中文类/复习资料/fake.docx", dir, "fake.docx", "docx", true),
	}
	// Pre-set companion: must not be overwritten even though kept.pdf
	// (stem hit) exists.
	for i := range nodes {
		if nodes[i].Path == "/中文类/复习资料/kept.docx" {
			nodes[i].CompanionPDFPath = strptr("/中文类/复习资料/manual.pdf")
		}
	}

	linked := LinkCompanionPDFs(nodes)

	// Input slice must not be mutated.
	if nodes[0].CompanionPDFPath != nil {
		t.Error("LinkCompanionPDFs mutated its input")
	}

	cases := []struct {
		path string
		want string // "" = no companion
	}{
		{"/中文类/复习资料/foo.docx", "/中文类/复习资料/foo.docx.pdf"}, // exact hit
		{"/中文类/复习资料/bar.pptx", "/中文类/复习资料/bar.pdf"},       // stem hit
		{"/中文类/复习资料/baz.docx", "/中文类/复习资料/baz.docx.pdf"}, // exact wins over stem
		{"/中文类/复习资料/Qux.DOCX", "/中文类/复习资料/qux.pdf"},     // case-insensitive
		{"/中文类/复习资料/lonely.xlsx", ""},                           // no sibling PDF
		{"/中文类/复习资料/notes.txt", ""},                             // non-Office untouched
		{"/中文类/复习资料/notes.pdf", ""},                             // PDF itself untouched
		{"/中文类/复习资料/kept.docx", "/中文类/复习资料/manual.pdf"},  // pre-set kept
		{"/数学类/other.docx", ""},                                     // PDF in another dir must not match
		{"/中文类/复习资料", ""},                                       // directory untouched
		{"/中文类/复习资料/fake.docx", ""},                             // dir named like Office untouched
	}
	for _, tc := range cases {
		got, ok := companionOf(linked, tc.path)
		if tc.want == "" {
			if ok {
				t.Errorf("%s: companion = %q, want none", tc.path, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Errorf("%s: companion = %q (present=%v), want %q", tc.path, got, ok, tc.want)
		}
	}
}

// IngestIndex must persist the links: after ingest, the stored rows
// carry companion_pdf_path, and a PDF row itself stays unlinked.
func TestIngestLinksCompanionPDFs(t *testing.T) {
	st := newTestStore(t)
	svc := NewService(st)
	doc := &Document{
		Format:      Format,
		Version:     Version,
		GeneratedAt: "2026-11-28T00:00:00Z",
		Count:       4,
		Entries: []Entry{
			{Path: "中文类/复习资料", Name: "复习资料", Parent: "中文类", Subject: "中文类", IsDir: true},
			{Path: "中文类/复习资料/foo.docx", Name: "foo.docx", Parent: "中文类/复习资料", Subject: "中文类", Ext: "docx", Size: 1234},
			{Path: "中文类/复习资料/foo.pdf", Name: "foo.pdf", Parent: "中文类/复习资料", Subject: "中文类", Ext: "pdf", Size: 5678},
			{Path: "中文类/复习资料/solo.pptx", Name: "solo.pptx", Parent: "中文类/复习资料", Subject: "中文类", Ext: "pptx", Size: 999},
		},
	}
	if err := svc.IngestIndex(t.Context(), doc); err != nil {
		t.Fatalf("IngestIndex: %v", err)
	}
	docx, err := st.GetNode(t.Context(), "/中文类/复习资料/foo.docx")
	if err != nil {
		t.Fatal(err)
	}
	if docx.CompanionPDFPath == nil || *docx.CompanionPDFPath != "/中文类/复习资料/foo.pdf" {
		t.Fatalf("foo.docx companion = %v, want /中文类/复习资料/foo.pdf", docx.CompanionPDFPath)
	}
	pdf, err := st.GetNode(t.Context(), "/中文类/复习资料/foo.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if pdf.CompanionPDFPath != nil {
		t.Fatalf("foo.pdf companion = %v, want nil", pdf.CompanionPDFPath)
	}
	solo, err := st.GetNode(t.Context(), "/中文类/复习资料/solo.pptx")
	if err != nil {
		t.Fatal(err)
	}
	if solo.CompanionPDFPath != nil {
		t.Fatalf("solo.pptx companion = %v, want nil", solo.CompanionPDFPath)
	}
}
