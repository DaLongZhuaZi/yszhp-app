package index

import (
	"strings"

	"yszhp-mygo-spike/internal/office"
	"yszhp-mygo-spike/internal/store"
)

// LinkCompanionPDFs links companion PDFs for Office documents in an
// entry set, mirroring Flutter's CatalogNodeInput.linkCompanionPdfs
// (app/lib/features/catalog/catalog_source.dart:306-...):
//
//   - PDFs are indexed by (parentPath, lowercased file name) -> path,
//     directories excluded.
//   - For each non-directory Office document (office.IsOfficeDocument)
//     with no companion already set, try "<lowercased full name>.pdf"
//     first (e.g. "foo.docx.pdf"), then "<lowercased stem>.pdf" (e.g.
//     "foo.pdf"); the first hit wins.
//   - Directories, non-Office files, PDFs themselves, and nodes that
//     already carry a companion are left untouched.
//
// Matching is case-insensitive on names and scoped to the same
// directory: a PDF in another directory never matches. The input slice
// is not mutated; a copy with the links applied is returned.
//
// index.json itself has no companion field: this linking is computed
// locally at ingest (IngestIndex, before ReplaceAll) and stored in
// fs_nodes.companion_pdf_path. Rows already in the store are re-linked
// on the next full rebuild; a skipped ingest (same generated_at) does
// not re-link.
func LinkCompanionPDFs(nodes []store.FsNode) []store.FsNode {
	pdfByParent := make(map[string]map[string]string)
	for _, n := range nodes {
		if n.IsDir || !strings.EqualFold(n.Ext, "pdf") {
			continue
		}
		byName := pdfByParent[n.ParentPath]
		if byName == nil {
			byName = make(map[string]string)
			pdfByParent[n.ParentPath] = byName
		}
		byName[strings.ToLower(n.Name)] = n.Path
	}

	out := make([]store.FsNode, len(nodes))
	copy(out, nodes)
	for i := range out {
		n := &out[i]
		if n.IsDir || !office.IsOfficeDocument(n.Name) {
			continue
		}
		if n.CompanionPDFPath != nil && *n.CompanionPDFPath != "" {
			continue
		}
		siblings := pdfByParent[n.ParentPath]
		if len(siblings) == 0 {
			continue
		}
		exact := strings.ToLower(n.Name) + ".pdf"
		stem := strings.ToLower(office.StripExtension(n.Name)) + ".pdf"
		match, ok := siblings[exact]
		if !ok {
			match, ok = siblings[stem]
		}
		if ok {
			m := match
			n.CompanionPDFPath = &m
		}
	}
	return out
}
