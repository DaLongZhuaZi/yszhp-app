// Office.Resolve binding (M4 coordinator wiring): resolves one remote
// path to its index node + local download state for the office viewer
// page (src/pages/office-viewer.ts). It performs no download and no
// network call; a missing cached_files row is an empty LocalPath /
// CompanionLocalPath, not an error.
package office

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"

	"yszhp-mygo-spike/internal/store"
)

// Service is the Office binding. It reads fs_nodes (through the Store
// interface) and cached_files (raw SQL on the same *sqlite.DB).
type Service struct {
	st store.Store
	db *sqlite.DB
}

// NewService builds an Office service. st resolves index nodes, db
// resolves cached_files local paths; both normally come from the same
// SQLite store main.go opens (store.DBProvider).
func NewService(st store.Store, db *sqlite.DB) (*Service, error) {
	if st == nil {
		return nil, errors.New("office: nil store")
	}
	if db == nil {
		return nil, errors.New("office: nil db")
	}
	return &Service{st: st, db: db}, nil
}

// normalizeRemotePath strips a leading "/" (and surrounding
// whitespace) and rejects empty paths and "." / ".." / empty segments
// — the same rule reader.normalizeRemotePath applies, so a path
// accepted here is a path the download engine could have produced.
func normalizeRemotePath(p string) (string, error) {
	p = strings.Trim(p, " \t\n/")
	if p == "" {
		return "", errors.New("office: empty remote path")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("office: invalid path segment %q in %q", seg, p)
		}
	}
	return p, nil
}

// Resolve returns the index node for remotePath plus the local paths
// of the file and its companion PDF ("" when never downloaded). Only
// a malformed path, a database error, or an unknown path
// (store.ErrNodeNotFound, wrapped) is an error.
func (s *Service) Resolve(remotePath string) (Resolution, error) {
	rel, err := normalizeRemotePath(remotePath)
	if err != nil {
		return Resolution{}, err
	}
	var node store.FsNode
	var gerr error
	// Rows are written both ways across milestones (see
	// reader.Prepare): try the leading-slash form first, then the
	// normalized form.
	for _, cand := range []string{"/" + rel, rel} {
		node, gerr = s.st.GetNode(context.Background(), cand)
		if gerr == nil {
			break
		}
		if !errors.Is(gerr, store.ErrNodeNotFound) {
			return Resolution{}, gerr
		}
	}
	if gerr != nil {
		return Resolution{}, gerr
	}
	out := Resolution{Node: node}
	out.LocalPath, err = s.localPath(rel)
	if err != nil {
		return Resolution{}, err
	}
	if node.CompanionPDFPath != nil && *node.CompanionPDFPath != "" {
		if crel, nerr := normalizeRemotePath(*node.CompanionPDFPath); nerr == nil {
			out.CompanionLocalPath, err = s.localPath(crel)
			if err != nil {
				return Resolution{}, err
			}
		}
	}
	return out, nil
}

// localPath returns cached_files.local_path for rel (tried with and
// without a leading "/", mirroring reader.Prepare), or "" when the
// file was never downloaded.
func (s *Service) localPath(rel string) (string, error) {
	for _, cand := range []string{"/" + rel, rel} {
		rows, err := s.db.Query(context.Background(),
			`SELECT local_path FROM cached_files WHERE remote_path=?`, cand)
		if err != nil {
			return "", err
		}
		if len(rows.Values) == 0 {
			continue
		}
		if lp, ok := rows.Values[0][0].(string); ok {
			return lp, nil
		}
		return "", nil
	}
	return "", nil
}
