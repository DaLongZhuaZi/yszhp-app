// M0.5 plugin smoke checks. Each method is callable from the frontend
// (via `mygo generate`) and reports its result as plain JSON.
//
// Two methods are async by design: BackgroundSchedule and UpdaterSmoke
// start their work on a goroutine (their calls must not run on the main
// thread) and store the result; the frontend polls BackgroundStatus /
// UpdaterStatus for it. Everything else runs synchronously like the
// spike's existing DownloadSmoke.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/background"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/plugins/updater"
)

// appKey is the mirror X-App-Key, injected at link time in CI:
// MYGO_LDFLAGS="-X main.appKey=$MIRROR_APP_KEY". Empty in local builds.
var appKey string

// Smoke runs the M0.5 plugin smoke checks.
type Smoke struct{}

// ---- shared helpers ----

func userDataDir() (string, error) {
	return mygo.App.Path(mygo.PathUserData)
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// ---- 1. Fetch: the key the page needs for the X-App-Key header ----

// AppKey returns the mirror X-App-Key for the page's @mygo-plugins/fetch
// calls. The Fetch plugin is page-driven: the page sets the header, so
// the page needs the value. The key is already compiled into the APK, so
// handing it to the app's own page adds no exposure; M1's Go-side
// download engine will keep the key out of the page entirely.
func (Smoke) AppKey() string { return appKey }

// AppKeySet reports whether a key was injected at build time.
func (Smoke) AppKeySet() bool { return appKey != "" }

// ---- 2. SQLite + FTS5 trigram ----

// SQLiteResult is the outcome of the SQLite smoke check.
type SQLiteResult struct {
	Version     string         `json:"version"`
	FTS5        bool           `json:"fts5"`
	TrigramRows map[string]int `json:"trigramRows"`
	LikeRows    map[string]int `json:"likeRows"`
	Routed      map[string]string `json:"routed"`
	Error       string         `json:"error"`
}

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

// setupM05DB creates the M1 tables (subset) + FTS5 trigram virtual table
// and inserts the sample rows. Shared by SQLiteSmoke and its test.
func setupM05DB(ctx context.Context, db *sqlite.DB) error {
	if _, err := db.Execute(ctx, `CREATE TABLE IF NOT EXISTS fs_nodes (
		path TEXT NOT NULL PRIMARY KEY, name TEXT NOT NULL,
		subject TEXT NOT NULL DEFAULT '', pinyin_full TEXT NOT NULL DEFAULT '',
		pinyin_abbr TEXT NOT NULL DEFAULT '')`); err != nil {
		return err
	}
	if _, err := db.Execute(ctx, `CREATE VIRTUAL TABLE IF NOT EXISTS fs_nodes_fts
		USING fts5(path UNINDEXED, name, subject, pinyin_full, pinyin_abbr, tokenize='trigram')`); err != nil {
		return fmt.Errorf("fts5 create: %w", err)
	}
	sample := [][5]string{
		{"/数学类/高等数学.pdf", "高等数学", "数学类", "gaodengshuxue", "gdsx"},
		{"/数学类/线性代数.pdf", "线性代数", "数学类", "xianxingdaishu", "xxds"},
		{"/中文类/语言学概论.pdf", "语言学概论", "中文类", "yuyanxuegailun", "yyxg"},
		{"/数学类/高数习题集.pdf", "高数习题集", "数学类", "gaoshuxitiji", "gsxtj"},
		{"/数学类/线代笔记.pdf", "线代笔记", "数学类", "xiandabiji", "xdbj"},
	}
	for _, r := range sample {
		if _, err := db.Execute(ctx, `INSERT OR REPLACE INTO fs_nodes(path, name, subject, pinyin_full, pinyin_abbr) VALUES(?, ?, ?, ?, ?)`,
			r[0], r[1], r[2], r[3], r[4]); err != nil {
			return fmt.Errorf("insert: %w", err)
		}
	}
	if _, err := db.Execute(ctx, `INSERT OR REPLACE INTO fs_nodes_fts(path, name, subject, pinyin_full, pinyin_abbr)
		SELECT path, name, subject, pinyin_full, pinyin_abbr FROM fs_nodes`); err != nil {
		return fmt.Errorf("fts insert: %w", err)
	}
	return nil
}

// SQLiteSmoke creates the M1 tables (subset) + FTS5 trigram virtual table,
// inserts sample rows, and runs the plan's short-word cases:
// '高数' (LIKE), '线代' (LIKE), 'gs' (LIKE on pinyin), '高等数学' (FTS).
func (Smoke) SQLiteSmoke() SQLiteResult {
	ctx := context.Background()
	res := SQLiteResult{TrigramRows: map[string]int{}, LikeRows: map[string]int{}, Routed: map[string]string{}}
	dir, err := userDataDir()
	if err != nil {
		res.Error = err.Error()
		return res
	}
	path := filepath.Join(dir, "m05.sqlite")
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer db.Close()
	if err := setupM05DB(ctx, db); err != nil {
		res.Error = err.Error()
		return res
	}
	res.FTS5 = true
	rows, err := db.Query(ctx, `SELECT sqlite_version()`)
	if err == nil {
		if paths, err := collectPaths(rows); err == nil && len(paths) > 0 {
			res.Version = paths[0]
		}
	}
	// Raw FTS MATCH per query (reports what trigram actually does).
	for _, q := range []string{"高数", "线代", "gs", "高等数学", "数学"} {
		rows, err := ftsSearcher{}.Search(ctx, db, q)
		if err != nil {
			res.TrigramRows[q] = -1
			continue
		}
		res.TrigramRows[q] = len(rows)
	}
	// Raw LIKE per query (the fallback).
	for _, q := range []string{"高数", "线代", "gs"} {
		rows, err := likeSearcher{}.Search(ctx, db, q)
		if err != nil {
			res.LikeRows[q] = -1
			continue
		}
		res.LikeRows[q] = len(rows)
	}
	// Routed search, as M1 will call it.
	for _, q := range []string{"高数", "线代", "gs", "高等数学"} {
		rows, via, err := searchLocal(ctx, db, q)
		if err != nil {
			res.Routed[q] = via + ":error:" + err.Error()
			continue
		}
		res.Routed[q] = fmt.Sprintf("%s:%d", via, len(rows))
	}
	return res
}

// ---- 3. Preferences ----

// PrefResult is the outcome of the Preferences smoke check.
type PrefResult struct {
	RoundTrip bool   `json:"roundTrip"`
	KeysSeen  bool   `json:"keysSeen"`
	Deleted   bool   `json:"deleted"`
	Error     string `json:"error"`
}

// PreferencesSmoke round-trips a value through the Preferences plugin.
func (Smoke) PreferencesSmoke() PrefResult {
	key := "m05_probe"
	want := fmt.Sprintf("ok-%d", time.Now().UnixNano())
	if err := preferences.Set(key, want); err != nil {
		return PrefResult{Error: "set: " + err.Error()}
	}
	var got string
	if !preferences.Get(key, &got) || got != want {
		return PrefResult{Error: "get mismatch"}
	}
	seen := false
	for _, k := range preferences.Keys() {
		if k == key {
			seen = true
		}
	}
	if err := preferences.Delete(key); err != nil {
		return PrefResult{RoundTrip: true, KeysSeen: seen, Error: "delete: " + err.Error()}
	}
	var after string
	deleted := !preferences.Get(key, &after)
	return PrefResult{RoundTrip: true, KeysSeen: seen, Deleted: deleted}
}

// ---- 4. FileServer feeding pdf.js ----

var (
	pdfOnce       sync.Once
	pdfRangeCount atomic.Int64
)

// PdfResult is the outcome of preparing the PDF for pdf.js.
type PdfResult struct {
	URL   string `json:"url"`
	Bytes int    `json:"bytes"`
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// PdfPrepare downloads the smoke PDF into the app's user-data directory
// (once) and registers the yszhp-files:// protocol serving that directory
// via mygo.FileServer (Range-capable). The frontend loads it with pdf.js.
func (Smoke) PdfPrepare() PdfResult {
	dir, err := userDataDir()
	if err != nil {
		return PdfResult{Error: err.Error()}
	}
	const want = 380042
	pdfPath := filepath.Join(dir, "smoke.pdf")
	if info, err := os.Stat(pdfPath); err != nil || info.Size() != want {
		u := &url.URL{Scheme: "https", Host: "dl.superterra.online:7443",
			Path: "/dl/中文类/复习资料/语言学概论知识梳理(期末重点).pdf"}
		req, err := http.NewRequest("GET", u.String(), nil)
		if err != nil {
			return PdfResult{Error: err.Error()}
		}
		req.Header.Set("Referer", "https://yszhp.gyrs.xyz")
		client := &http.Client{Timeout: 60 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			return PdfResult{Error: err.Error()}
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return PdfResult{Error: err.Error()}
		}
		if resp.StatusCode != 200 || len(body) != want {
			return PdfResult{Error: fmt.Sprintf("HTTP %d, %d bytes (want %d)", resp.StatusCode, len(body), want)}
		}
		if err := os.WriteFile(pdfPath, body, 0o644); err != nil {
			return PdfResult{Error: err.Error()}
		}
	}
	var regErr error
	pdfOnce.Do(func() {
		counting := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				pdfRangeCount.Add(1)
			}
			mygo.FileServer(os.DirFS(dir)).ServeHTTP(w, r)
		})
		regErr = mygo.Protocol.Handle("yszhp-files", counting)
	})
	if regErr != nil {
		return PdfResult{Error: "protocol handle: " + regErr.Error()}
	}
	return PdfResult{URL: "yszhp-files:///smoke.pdf", Bytes: want, OK: true}
}

// PdfRangeRequests reports how many Range requests pdf.js made to the
// yszhp-files:// protocol handler (evidence of chunked page loading).
func (Smoke) PdfRangeRequests() int {
	return int(pdfRangeCount.Load())
}

// ---- 5. Background (WorkManager) ----

var bgState struct {
	sync.Mutex
	scheduled bool
	schedErr  string
}

// registerBackgroundHandler wires the M0.5 background task. Called from
// main() before App.Run.
func registerBackgroundHandler() {
	background.Handle("m05-sync", func(ctx context.Context) error {
		return preferences.Set("m05_bg_last_run", time.Now().UTC().Format(time.RFC3339))
	})
}

// BgResult is the outcome of scheduling the background task.
type BgResult struct {
	Accepted bool   `json:"accepted"`
	Error    string `json:"error"`
}

// BackgroundSchedule asks the system (WorkManager on Android) to run the
// m05-sync task once, after 15s. Schedule must run off the main goroutine,
// so this returns at once; poll BackgroundStatus for the outcome.
func (Smoke) BackgroundSchedule() BgResult {
	go func() {
		err := background.Schedule(context.Background(), "m05-sync",
			background.Options{Delay: 15 * time.Second})
		bgState.Lock()
		bgState.scheduled = err == nil
		bgState.schedErr = errStr(err)
		bgState.Unlock()
	}()
	return BgResult{Accepted: true}
}

// BgStatus is the polled state of the background smoke check.
type BgStatus struct {
	Scheduled bool   `json:"scheduled"`
	SchedErr  string `json:"schedErr"`
	Ran       bool   `json:"ran"`
	LastRun   string `json:"lastRun"`
}

// BackgroundStatus reports whether Schedule succeeded and whether the
// task has run (the handler records its run time in Preferences).
func (Smoke) BackgroundStatus() BgStatus {
	bgState.Lock()
	defer bgState.Unlock()
	var last string
	ran := preferences.Get("m05_bg_last_run", &last)
	return BgStatus{Scheduled: bgState.scheduled, SchedErr: bgState.schedErr, Ran: ran, LastRun: last}
}

// ---- 6. Watch ----

// WatchResult is the outcome of the Watch smoke check.
type WatchResult struct {
	Seen  bool   `json:"seen"`
	Op    string `json:"op"`
	Path  string `json:"path"`
	Error string `json:"error"`
}

// WatchSmoke watches a scratch directory, creates a file in it, and
// reports whether the change event arrived within 5s.
func (Smoke) WatchSmoke() WatchResult {
	dir, err := userDataDir()
	if err != nil {
		return WatchResult{Error: err.Error()}
	}
	watchDir := filepath.Join(dir, "m05watch")
	if err := os.MkdirAll(watchDir, 0o755); err != nil {
		return WatchResult{Error: err.Error()}
	}
	w, err := mygo.WatchFiles(context.Background(), watchDir, mygo.FileWatchOptions{})
	if err != nil {
		return WatchResult{Error: err.Error()}
	}
	defer w.Close()
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = os.WriteFile(filepath.Join(watchDir, "probe.txt"), []byte("m05 probe"), 0o644)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	events, err := w.Next(ctx)
	if err != nil {
		return WatchResult{Error: err.Error()}
	}
	for _, e := range events {
		if strings.Contains(e.Path, "probe.txt") {
			return WatchResult{Seen: true, Op: string(e.Op), Path: e.Path}
		}
	}
	return WatchResult{Error: fmt.Sprintf("no probe event in %d events", len(events))}
}

// ---- 7. Updater (mock feed) ----

//go:embed mock-feed/update-android-amd64.json
var mockManifest []byte

//go:embed mock-feed/mock-0.2.0.tar.gz
var mockArchive []byte

// mockFeed serves the embedded mock manifest/archive instead of the feed
// in mygo.config.ts. Only Check is exercised; Install is never called.
type mockFeed struct{}

func (mockFeed) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(mockManifest)), nil
}

func (mockFeed) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(mockArchive)), nil
}

var upState struct {
	sync.Mutex
	done    bool
	enabled bool
	version string
	err     string
}

// UpdaterSmoke starts an update check against the mock feed on a
// goroutine; poll UpdaterStatus for the outcome. The mock manifest
// advertises version 0.2.0 over the running 0.1.0.
func (Smoke) UpdaterSmoke() BgResult {
	go func() {
		up, err := mygo.Updater.Check(context.Background())
		upState.Lock()
		upState.done = true
		upState.enabled = mygo.Updater.Enabled()
		if err != nil {
			upState.err = err.Error()
		} else if up == nil {
			upState.err = "no update found"
		} else {
			upState.version = up.Version
		}
		upState.Unlock()
	}()
	return BgResult{Accepted: true}
}

// UpdaterStatus is the polled state of the updater smoke check.
type UpdaterStatus struct {
	Done    bool   `json:"done"`
	Enabled bool   `json:"enabled"`
	Version string `json:"version"`
	Error   string `json:"error"`
}

// UpdaterStatus reports whether the check finished and which version the
// mock feed offered.
func (Smoke) UpdaterStatus() UpdaterStatus {
	upState.Lock()
	defer upState.Unlock()
	return UpdaterStatus{Done: upState.done, Enabled: upState.enabled, Version: upState.version, Error: upState.err}
}

// Ensure the updater import is used even if the plugin registration moves.
var _ = updater.Plugin
