// Package reader is the M4 PDF reader's Go side (rewrite plan §4/§5,
// pdf_reader_page): it serves already-downloaded vault files to the
// pdf.js frontend over a custom scheme, and resolves a remote path to
// the file's local state.
//
// The frontend runs on mygo://localhost; pdf.js fetches the PDF from
// yszhp-files:///<per-segment-escaped relative path>. The scheme is
// served by mygo.FileServer (http.FileServerFS underneath), so Range
// requests (206 + Content-Range) work out of the box and pdf.js keeps
// its default progressive loading — no disableAutoFetch/disableStream.
//
// Wiring (coordinator, main.go — this package does NOT touch main.go):
//
//	reader.RegisterFileScheme(vaultDir) // before mygo.App.Run/NewWindow
//	readerSvc, err := reader.NewService(p.DB())
//	mygo.BindAs("Reader", readerSvc)
//
// `mygo generate` then produces the Reader binding (reader.prepare /
// reader.fileUrl) in src/mygo.ts. The vault directory is
// mirror.DefaultDownloadDir() (M2 already resolves it in main.go).
package reader

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
)

// Scheme is the custom scheme pdf.js fetches vault files from. It was
// verified by the M0.5 smoke code (smoke.go PdfPrepare): register the
// scheme, serve a directory with mygo.FileServer, fetch
// yszhp-files:///smoke.pdf.
const Scheme = "yszhp-files"

var (
	registerOnce sync.Once
	registerErr  error
)

// RegisterFileScheme registers the yszhp-files scheme once, serving
// vaultDir with mygo.FileServer. It must be called before the window
// is created (main.go, before mygo.App.Run / NewWindow). The vault
// directory must already exist: a missing directory is an error and
// the directory is never created here (creating it would mask a
// misconfigured download dir). A second call is a no-op returning nil
// — the first registration wins — so it is safe to call from tests and
// from main.go's degrade-gracefully path alike.
func RegisterFileScheme(vaultDir string) error {
	fi, err := os.Stat(vaultDir)
	if err != nil {
		return fmt.Errorf("reader: vault dir %s: %w", vaultDir, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("reader: vault dir %s is not a directory", vaultDir)
	}
	registerOnce.Do(func() {
		registerErr = mygo.Protocol.Handle(Scheme, mygo.FileServer(os.DirFS(vaultDir)))
	})
	return registerErr
}

// PreparedFile is what Prepare returns for one remote path. It is the
// JSON shape the Reader binding exposes to the frontend.
type PreparedFile struct {
	// LocalPath is the vault path from cached_files ("" when the file
	// was never downloaded).
	LocalPath string `json:"localPath"`
	// FileURL is the yszhp-files:// URL pdf.js fetches (always built,
	// even when the file is not downloaded yet).
	FileURL string `json:"fileUrl"`
	// SizeBytes is the on-disk size when downloaded, else the size
	// recorded in cached_files (0 when there is no row at all).
	SizeBytes int64 `json:"sizeBytes"`
	// Downloaded reports whether the file is on disk right now.
	Downloaded bool `json:"downloaded"`
}

// Service is the Reader binding. It only reads cached_files (owned by
// internal/library); it never writes the registry.
type Service struct {
	db *sqlite.DB
}

// NewService builds a Reader service on db, normally obtained from a
// store.DBProvider (store.OpenSQLiteStore) — the same way main.go
// builds the Library service: library.NewService(p.DB()).
func NewService(db *sqlite.DB) (*Service, error) {
	if db == nil {
		return nil, errors.New("reader: nil db")
	}
	return &Service{db: db}, nil
}

// normalizeRemotePath strips a leading "/" (and surrounding
// whitespace) and rejects empty paths and "." / ".." / empty segments
// — the same rule mirror.normalizeRemotePath applies to downloads, so
// a path accepted here is a path the download engine could have
// produced. The returned path never starts with "/".
func normalizeRemotePath(p string) (string, error) {
	p = strings.Trim(p, " \t\n/")
	if p == "" {
		return "", errors.New("reader: empty remote path")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("reader: invalid path segment %q in %q", seg, p)
		}
	}
	return p, nil
}

// FileURL builds the yszhp-files:// URL for a remote path without
// touching the database: slashes are preserved, each segment is
// PathEscape'd (the same per-segment rule as
// mirror.mirrorURL). The vault-relative path is the remote path
// without its leading "/".
func FileURL(remotePath string) (string, error) {
	rel, err := normalizeRemotePath(remotePath)
	if err != nil {
		return "", err
	}
	segs := strings.Split(rel, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return Scheme + ":///" + strings.Join(segs, "/"), nil
}

// FileURL is the binding method form of the package-level FileURL.
func (s *Service) FileURL(remotePath string) (string, error) {
	return FileURL(remotePath)
}

// Prepare resolves remotePath against cached_files and returns the
// file's local state. A file that was never downloaded (no row, or a
// row whose local file is gone from disk) returns Downloaded=false
// with no error — the frontend shows the not-downloaded state and
// offers a download instead of failing. Only a malformed remote path
// or a database error is an error.
func (s *Service) Prepare(remotePath string) (PreparedFile, error) {
	rel, err := normalizeRemotePath(remotePath)
	if err != nil {
		return PreparedFile{}, err
	}
	fileURL, err := FileURL(remotePath)
	if err != nil {
		return PreparedFile{}, err
	}
	out := PreparedFile{FileURL: fileURL}
	// Rows are written both ways across milestones: Mirror stores the
	// normalized path without a leading "/" (Download normalizes it),
	// while the M3 library tests / some callers store it with one.
	// Try the stored form first, then the normalized form.
	for _, cand := range []string{"/" + rel, rel} {
		rows, qerr := s.db.Query(context.Background(),
			`SELECT local_path, size_bytes FROM cached_files WHERE remote_path=?`, cand)
		if qerr != nil {
			return PreparedFile{}, qerr
		}
		if len(rows.Values) == 0 {
			continue
		}
		r := rows.Values[0]
		if len(r) != 2 {
			return PreparedFile{}, fmt.Errorf("reader: cached_files row has %d columns, want 2", len(r))
		}
		localPath, _ := r[0].(string)
		size, _ := r[1].(int64)
		out.LocalPath = localPath
		out.SizeBytes = size
		if fi, serr := os.Stat(localPath); serr == nil && !fi.IsDir() {
			out.Downloaded = true
			out.SizeBytes = fi.Size()
		}
		return out, nil
	}
	return out, nil
}
