package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/plugins/sqlite"
)

// M0.5: verifies the exact SQL the app's SQLite smoke runs — FTS5 trigram
// creation, MATCH behavior on Chinese short words, and the LIKE fallback —
// against the plugin's bundled SQLite engine on Linux.
func TestM05Search(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "m05.sqlite"), sqlite.OpenOptions{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := setupM05DB(ctx, db); err != nil {
		t.Fatalf("setup: %v", err)
	}

	// FTS5 trigram: a 4-char word matches its document.
	if rows, err := (ftsSearcher{}).Search(ctx, db, "高等数学"); err != nil || len(rows) != 1 {
		t.Errorf("MATCH 高等数学 = %v, err=%v (want 1 row)", rows, err)
	}
	// A 2-char word matches nothing in MATCH: the trigram tokenizer
	// ignores phrases of fewer than 3 characters (observed: 0 rows,
	// no error) — that is why the plan routes short words to LIKE.
	if rows, err := (ftsSearcher{}).Search(ctx, db, "高数"); err != nil || len(rows) != 0 {
		t.Errorf("MATCH 高数 = %v, err=%v (want 0 rows)", rows, err)
	}
	// '线代' is NOT contiguous in '线性代数', so trigram FTS misses it —
	// that is why the plan routes short words to LIKE.
	if rows, err := (ftsSearcher{}).Search(ctx, db, "线代"); err != nil || len(rows) != 0 {
		t.Errorf("MATCH 线代 = %v, err=%v (want 0 rows)", rows, err)
	}
	// A 2-byte pinyin abbr cannot form a trigram; MATCH returns 0 rows
	// (no error). The LIKE path must cover it.
	if rows, err := (ftsSearcher{}).Search(ctx, db, "gs"); err != nil || len(rows) != 0 {
		t.Errorf("MATCH gs = %v, err=%v (want 0 rows)", rows, err)
	}

	// LIKE fallback covers all three short-word cases. 'gs' hits 2 rows:
	// 高数习题集 (abbr gsxtj) and 高等数学 (pinyin_full gaodengshuxue
	// contains 'gs' as a substring) — LIKE on pinyin_full is broad, but
	// the target is always included.
	for _, tc := range []struct {
		q    string
		want int
	}{
		{"高数", 1}, {"线代", 1}, {"gs", 2},
	} {
		if rows, err := (likeSearcher{}).Search(ctx, db, tc.q); err != nil || len(rows) != tc.want {
			t.Errorf("LIKE %s = %v, err=%v (want %d rows)", tc.q, rows, err, tc.want)
		}
	}

	// Routing: short words go LIKE, long words go FTS.
	for _, tc := range []struct {
		q    string
		want string
		n    int
	}{
		{"高数", "like", 1}, {"线代", "like", 1}, {"gs", "like", 2}, {"高等数学", "fts", 1},
	} {
		rows, route, err := searchLocal(ctx, db, tc.q)
		if err != nil || route != tc.want || len(rows) != tc.n {
			t.Errorf("searchLocal %q = %s:%v, err=%v (want %s:%d)", tc.q, route, rows, err, tc.want, tc.n)
		}
	}
}
