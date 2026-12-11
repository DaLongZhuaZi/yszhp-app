package search

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"

	"yszhp-mygo-spike/internal/catalog"
	"yszhp-mygo-spike/internal/store"
)

// ---- M0.5 searchers, reused verbatim ----
//
// The searcher interface, ftsSearcher, likeSearcher, searchLocal and
// collectPaths below are copied unchanged from M0.5's smoke.go (the
// verified code: FTS5 trigram MATCH for >=3-rune terms, LIKE over
// name/path/pinyin_full/pinyin_abbr for 1-2-rune terms). Do not edit
// their SQL or routing: M0.5's TestM05Search pins the behaviour
// (高等数学 -> FTS 1 row; 高数/线代/gs -> LIKE 1/1/2 rows).

// searcher is the M1 search interface: the tokenizer behind it is
// replaceable (FTS5 trigram now, LIKE + pinyin fields as fallback).
type searcher interface {
	Search(ctx context.Context, db *sqlite.DB, q string) ([]string, error)
}

type ftsSearcher struct{}

func (ftsSearcher) Search(ctx context.Context, db *sqlite.DB, q string) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT path FROM fs_nodes_fts WHERE fs_nodes_fts MATCH ?`, q)
	if err != nil {
		return nil, err
	}
	return collectPaths(rows)
}

type likeSearcher struct{}

func (likeSearcher) Search(ctx context.Context, db *sqlite.DB, q string) ([]string, error) {
	rows, err := db.Query(ctx,
		`SELECT path FROM fs_nodes WHERE name LIKE ? OR path LIKE ? OR pinyin_full LIKE ? OR pinyin_abbr LIKE ?`,
		"%"+q+"%", "%"+q+"%", "%"+q+"%", "%"+q+"%")
	if err != nil {
		return nil, err
	}
	return collectPaths(rows)
}

// searchLocal routes like the plan's Search service: >=3 runes go to FTS
// MATCH, 1-2 runes go to LIKE + pinyin fields.
func searchLocal(ctx context.Context, db *sqlite.DB, q string) ([]string, string, error) {
	if len([]rune(q)) >= 3 {
		rows, err := ftsSearcher{}.Search(ctx, db, q)
		return rows, "fts", err
	}
	rows, err := likeSearcher{}.Search(ctx, db, q)
	return rows, "like", err
}

func collectPaths(rows sqlite.Rows) ([]string, error) {
	var out []string
	for _, v := range rows.Values {
		if len(v) == 0 {
			continue
		}
		s, ok := v[0].(string)
		if !ok {
			return out, fmt.Errorf("expected string path, got %T", v[0])
		}
		out = append(out, s)
	}
	return out, nil
}

// ---- Search service ----

// SearchResultItem is one local search hit. Via records which route
// produced it ("fts" | "like" | "mixed"); Source is always "local"
// in M2 (remote search is dead).
type SearchResultItem struct {
	CompanionAvailable bool   `json:"companionAvailable"`
	Path               string `json:"path"`
	Name               string `json:"name"`
	Subject            string `json:"subject"`
	IsDir              bool   `json:"isDir"`
	Size               int64  `json:"size"`
	Via                string `json:"via"`
	Source             string `json:"source"`
}

// RemoteSearcher is retained only so NewService keeps its M1
// signature (main.go passes the catalog service). It is never called:
// SearchRemote always returns "远程搜索不可用".
type RemoteSearcher interface {
	SearchRemote(ctx context.Context, keywords, parent string, scope, page, perPage int) ([]catalog.FsItem, error)
}

// Service is the M2 search service (plan §4): local FTS + LIKE search
// over the store's SQLite index only. Remote search is dead with the
// source station: SearchRemote always returns "远程搜索不可用".
// The remote parameter of NewService is retained for signature
// compatibility (main.go passes the catalog service); it is never
// called.
type Service struct {
	store  store.Store
	remote RemoteSearcher
}

// NewService builds a search service over st (must be a DBProvider, i.e.
// the SQLite store, for SearchLocal) and remote (retained for signature
// compatibility; never called).
func NewService(st store.Store, remote RemoteSearcher) *Service {
	return &Service{store: st, remote: remote}
}

// SearchLocal runs the plan's local search: whitespace-split tokens
// combined with AND, each token routed by searchLocal (>=3 runes FTS
// MATCH, 1-2 runes LIKE + pinyin fields), subjectFilter and onlyOffline
// filtering, limit default 100, ordered is_dir ASC, LENGTH(path) ASC,
// name ASC (plan §4 Search row; mirrors Flutter search_service.dart
// searchLocal, minus the cached_files join which is an M3 table).
//
// An empty query with no filters returns no rows. An empty query with a
// filter returns the filtered rows.
func (s *Service) SearchLocal(ctx context.Context, query, subjectFilter string, onlyOffline bool, limit int) ([]SearchResultItem, error) {
	if limit <= 0 {
		limit = 100
	}
	tokens := strings.Fields(query)
	if len(tokens) == 0 && subjectFilter == "" && !onlyOffline {
		return []SearchResultItem{}, nil
	}
	if s.store == nil {
		return nil, errors.New("search: no store attached")
	}
	provider, ok := s.store.(store.DBProvider)
	if !ok {
		return nil, errors.New("search: store has no SQLite database (local search needs the SQLite store)")
	}
	db := provider.DB()

	// Per-token candidate paths, intersected (AND). A token that routes
	// to FTS is passed as a quoted phrase (Flutter's _escapeFtsLiteral):
	// the SQL stays M0.5's verbatim `MATCH ?`, but a bare token
	// containing FTS5 syntax (e.g. `-`, `"`, `OR`) would otherwise be
	// parsed as an operator instead of a literal.
	var candidates map[string]bool
	via := ""
	for _, token := range tokens {
		q := token
		if len([]rune(token)) >= 3 {
			q = escapeFtsLiteral(token)
		}
		paths, r, err := searchLocal(ctx, db, q)
		if err != nil {
			return nil, err
		}
		if via == "" {
			via = r
		} else if via != r {
			via = "mixed"
		}
		set := make(map[string]bool, len(paths))
		for _, p := range paths {
			set[p] = true
		}
		if candidates == nil {
			candidates = set
		} else {
			for p := range candidates {
				if !set[p] {
					delete(candidates, p)
				}
			}
		}
		if len(candidates) == 0 {
			return []SearchResultItem{}, nil
		}
	}

	// onlyOffline needs the cached_files table (M3): if the table does
	// not exist yet, nothing can be cached offline, so the answer is
	// empty. If it exists, only rows with an offline cache entry match.
	if onlyOffline {
		exists, err := tableExists(ctx, db, "cached_files")
		if err != nil {
			return nil, err
		}
		if !exists {
			return []SearchResultItem{}, nil
		}
	}

	var (
		where []string
		args  []any
	)
	if candidates != nil {
		placeholders := make([]string, 0, len(candidates))
		for p := range candidates {
			placeholders = append(placeholders, "?")
			args = append(args, p)
		}
		where = append(where, "path IN ("+strings.Join(placeholders, ",")+")")
	}
	if subjectFilter != "" {
		where = append(where, "subject = ?")
		args = append(args, subjectFilter)
	}
	if onlyOffline {
		where = append(where, `EXISTS (SELECT 1 FROM cached_files cf WHERE cf.remote_path = fs_nodes.path AND cf.tier = 'offline')`)
	}
	sql := `SELECT path, name, subject, is_dir, size, (companion_has=1 OR coalesce(companion_pdf_path, '')<>'') FROM fs_nodes`
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	sql += ` ORDER BY is_dir ASC, LENGTH(path) ASC, name ASC LIMIT ?`
	args = append(args, limit)
	rows, err := db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return rowsToItems(rows, via, "local")
}

// SearchRemote is dead with the source station: remote search is
// unavailable. It always returns an explicit error — never a silent
// empty result, never a hang, and it never touches the (retained
// for signature compatibility) remote catalog.
func (s *Service) SearchRemote(ctx context.Context, query, parent string, page, perPage int) ([]SearchResultItem, error) {
	return nil, errors.New("远程搜索不可用")
}

// escapeFtsLiteral is Flutter's _escapeFtsLiteral: wrap the term in
// double quotes, doubling embedded quotes, so FTS5 treats it as one
// literal phrase.
func escapeFtsLiteral(term string) string {
	return `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
}

// tableExists reports whether a table of that name exists in the DB.
func tableExists(ctx context.Context, db *sqlite.DB, name string) (bool, error) {
	rows, err := db.Query(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, name)
	if err != nil {
		return false, err
	}
	if len(rows.Values) == 0 || len(rows.Values[0]) == 0 {
		return false, nil
	}
	n, ok := rows.Values[0][0].(int64)
	return ok && n > 0, nil
}

func rowsToItems(rows sqlite.Rows, via, source string) ([]SearchResultItem, error) {
	out := make([]SearchResultItem, 0, len(rows.Values))
	for _, r := range rows.Values {
		if len(r) != 6 {
			return nil, fmt.Errorf("search: row has %d columns, want 6", len(r))
		}
		path, _ := r[0].(string)
		name, _ := r[1].(string)
		subject, _ := r[2].(string)
		var isDir bool
		if n, ok := r[3].(int64); ok {
			isDir = n != 0
		}
		var size int64
		if n, ok := r[4].(int64); ok {
			size = n
		}
		companion, _ := r[5].(int64)
		out = append(out, SearchResultItem{
			CompanionAvailable: companion != 0,
			Path:               path, Name: name, Subject: subject,
			IsDir: isDir, Size: size, Via: via, Source: source,
		})
	}
	return out, nil
}
