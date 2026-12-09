package mirror

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/store"
)

// fakeAppKey is the X-App-Key the fake mirrors expect. It is a test-only
// constant, never a real credential.
const fakeAppKey = "test-fake-key"

type progressRecorder struct {
	mu     sync.Mutex
	events []DownloadProgress
}

func (r *progressRecorder) emit(p DownloadProgress) {
	r.mu.Lock()
	r.events = append(r.events, p)
	r.mu.Unlock()
}

func (r *progressRecorder) all() []DownloadProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]DownloadProgress(nil), r.events...)
}

func newTestService(t *testing.T, srv *httptest.Server, opts ...Option) (*Service, *progressRecorder) {
	t.Helper()
	rec := &progressRecorder{}
	base := []Option{
		WithDownloadDir(t.TempDir()),
		WithAppKey(fakeAppKey),
		WithRetryDelays([]time.Duration{5 * time.Millisecond, 10 * time.Millisecond, 15 * time.Millisecond}),
		withEmitter(rec.emit),
	}
	if srv != nil {
		base = append(base, WithNodes(srv.URL))
	}
	base = append(base, opts...)
	svc, err := NewService(store.NewMemoryStore(), base...)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return svc, rec
}

// waitFor polls cond until it is true or the deadline passes.
func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitTaskStatus(t *testing.T, svc *Service, id, status string) DownloadTask {
	t.Helper()
	var got DownloadTask
	waitFor(t, 10*time.Second, "task "+id+" -> "+status, func() bool {
		task, err := svc.GetTask(id)
		if err != nil {
			return false
		}
		got = task
		return task.Status == status
	})
	return got
}

// fullFileServer serves content for any path: 200 full body, or 206
// partial content when a valid Range header is present.
func fullFileServer(t *testing.T, content []byte, etag string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-App-Key"); got != fakeAppKey {
			t.Errorf("X-App-Key = %q, want %q", got, fakeAppKey)
		}
		if etag != "" {
			w.Header().Set("ETag", etag)
		}
		w.Header().Set("Accept-Ranges", "bytes")
		if rg := r.Header.Get("Range"); rg != "" {
			var start int64
			if _, err := fmt.Sscanf(rg, "bytes=%d-", &start); err != nil || start < 0 || start >= int64(len(content)) {
				w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
				return
			}
			w.Header().Set("Content-Range",
				fmt.Sprintf("bytes %d-%d/%d", start, len(content)-1, len(content)))
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(content)-int(start)))
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(content[start:])
			return
		}
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(content)))
		_, _ = w.Write(content)
	}))
}

func TestDownloadFull200(t *testing.T) {
	content := []byte("hello mirror world")
	srv := fullFileServer(t, content, `"v1"`)
	defer srv.Close()
	svc, rec := newTestService(t, srv)

	id, err := svc.Download("中文类/复习资料/test.pdf")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	if task.DownloadedBytes != int64(len(content)) {
		t.Errorf("DownloadedBytes = %d, want %d", task.DownloadedBytes, len(content))
	}
	if task.ExpectedSize != int64(len(content)) {
		t.Errorf("ExpectedSize = %d, want %d", task.ExpectedSize, len(content))
	}
	if task.ETag != `"v1"` {
		t.Errorf("ETag = %q, want %q", task.ETag, `"v1"`)
	}
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatalf("read finished file: %v", err)
	}
	if string(data) != string(content) {
		t.Errorf("finished file = %q, want %q", data, content)
	}
	if _, err := os.Stat(task.PartPath); !os.IsNotExist(err) {
		t.Errorf(".part still exists after completion")
	}
	// Progress events: seq strictly increasing, final frame complete.
	events := rec.all()
	if len(events) == 0 {
		t.Fatalf("no progress events emitted")
	}
	var prev int64
	for _, e := range events {
		if e.Seq <= prev {
			t.Errorf("seq not increasing: %d after %d", e.Seq, prev)
		}
		prev = e.Seq
		if e.TaskID != id {
			t.Errorf("event taskId = %q, want %q", e.TaskID, id)
		}
	}
	last := events[len(events)-1]
	if last.DownloadedBytes != int64(len(content)) || last.ExpectedSize != int64(len(content)) {
		t.Errorf("last event = %+v, want downloaded=expected=%d", last, len(content))
	}
}

func TestDownloadPreviewTier(t *testing.T) {
	content := []byte("companion pdf bytes")
	srv := fullFileServer(t, content, `"v1"`)
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	id, err := svc.DownloadPreview("中文类/复习资料/comp.pdf")
	if err != nil {
		t.Fatalf("DownloadPreview: %v", err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	if task.Tier != "preview" {
		t.Errorf("task Tier = %q, want %q", task.Tier, "preview")
	}
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatalf("read finished file: %v", err)
	}
	if string(data) != string(content) {
		t.Errorf("finished file = %q, want %q", data, content)
	}
	if _, err := os.Stat(task.PartPath); !os.IsNotExist(err) {
		t.Errorf(".part still exists after completion")
	}
}

func TestResume206(t *testing.T) {
	content := []byte("0123456789")
	srv := fullFileServer(t, content, `"v1"`)
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	// Pre-seed .part with the first 5 bytes, as a previous attempt left it.
	dir := svc.dir
	partPath := filepath.Join(dir, "a", "b.bin.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, content[:5], 0o644); err != nil {
		t.Fatal(err)
	}
	// Task with a known ETag: the resume request must carry If-Range.
	var ifRangeSeen atomic.Value
	_ = ifRangeSeen
	id, err := svc.Download("a/b.bin")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("resumed file = %q, want %q", data, content)
	}
}

func TestResume206WithIfRange(t *testing.T) {
	content := []byte("0123456789")
	var gotRange, gotIfRange string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotRange, gotIfRange = r.Header.Get("Range"), r.Header.Get("If-Range")
		w.Header().Set("ETag", `"v1"`)
		if gotRange != "bytes=5-" || gotIfRange != `"v1"` {
			t.Errorf("Range = %q, If-Range = %q, want bytes=5- / \"v1\"", gotRange, gotIfRange)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Range", "bytes 5-9/10")
		w.Header().Set("Content-Length", "5")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(content[5:])
	}))
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	// Seed the task row directly (in-package): known ETag + 5 bytes on disk.
	now := time.Now().UnixMilli()
	partPath := filepath.Join(svc.dir, "a", "b.bin.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, content[:5], 0o644); err != nil {
		t.Fatal(err)
	}
	seed := &DownloadTask{
		ID: "seed-ifrange", RemotePath: "a/b.bin", FileName: "b.bin",
		Subject: "a", Tier: "offline", Status: StatusQueued, Priority: 1,
		ExpectedSize: 10, DownloadedBytes: 5, ETag: `"v1"`,
		LocalPath: filepath.Join(svc.dir, "a", "b.bin"), PartPath: partPath,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := svc.tasks.Create(context.Background(), seed); err != nil {
		t.Fatal(err)
	}
	if err := svc.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc.schedule()
	task := waitTaskStatus(t, svc, seed.ID, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("resumed file = %q, want %q", data, content)
	}
}

func TestRangeMismatchRestarts(t *testing.T) {
	content := []byte("0123456789")
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := requests.Add(1)
		if n == 1 {
			// Lie: claim the range starts at 0 despite Range: bytes=5-.
			if r.Header.Get("Range") != "bytes=5-" {
				t.Errorf("request 1 Range = %q, want bytes=5-", r.Header.Get("Range"))
			}
			w.Header().Set("Content-Range", "bytes 0-9/10")
			w.Header().Set("Content-Length", "10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(content)
			return
		}
		// Restart: no Range, full 200.
		if r.Header.Get("Range") != "" {
			t.Errorf("request 2 Range = %q, want empty (restart from 0)", r.Header.Get("Range"))
		}
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write(content)
	}))
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	partPath := filepath.Join(svc.dir, "a", "b.bin.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, content[:5], 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := svc.Download("a/b.bin")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("file = %q, want %q", data, content)
	}
	if requests.Load() != 2 {
		t.Errorf("requests = %d, want 2", requests.Load())
	}
}

func Test416PromotesCompletePart(t *testing.T) {
	content := []byte("0123456789")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// .part already holds everything: server says 416.
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
	}))
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	now := time.Now().UnixMilli()
	partPath := filepath.Join(svc.dir, "a", "b.bin.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	seed := &DownloadTask{
		ID: "seed-416", RemotePath: "a/b.bin", FileName: "b.bin",
		Subject: "a", Tier: "offline", Status: StatusQueued, Priority: 1,
		ExpectedSize: 10, DownloadedBytes: 10,
		LocalPath: filepath.Join(svc.dir, "a", "b.bin"), PartPath: partPath,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := svc.tasks.Create(context.Background(), seed); err != nil {
		t.Fatal(err)
	}
	if err := svc.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc.schedule()
	task := waitTaskStatus(t, svc, seed.ID, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("promoted file = %q, want %q", data, content)
	}
}

func Test416BadPartRestarts(t *testing.T) {
	content := []byte("0123456789")
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write(content)
	}))
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	partPath := filepath.Join(svc.dir, "a", "b.bin.part")
	if err := os.MkdirAll(filepath.Dir(partPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(partPath, content[:5], 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := svc.Download("a/b.bin")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("file = %q, want %q", data, content)
	}
	if requests.Load() != 2 {
		t.Errorf("requests = %d, want 2", requests.Load())
	}
}

func TestNodeFallback403Then200(t *testing.T) {
	content := []byte("fallback ok")
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer bad.Close()
	good := fullFileServer(t, content, "")
	defer good.Close()
	svc, _ := newTestService(t, nil, WithNodes(bad.URL, good.URL))

	id, err := svc.Download("x/y.bin")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	if task.ActiveMirror != good.URL {
		t.Errorf("ActiveMirror = %q, want %q", task.ActiveMirror, good.URL)
	}
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("file = %q, want %q", data, content)
	}
}

func TestBothNodesFailBackoff(t *testing.T) {
	var hits atomic.Int32
	dead := func(code int) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(code)
		}))
	}
	s1 := dead(http.StatusForbidden)
	defer s1.Close()
	s2 := dead(http.StatusInternalServerError)
	defer s2.Close()
	svc, _ := newTestService(t, nil, WithNodes(s1.URL, s2.URL))

	id, err := svc.Download("x/y.bin")
	if err != nil {
		t.Fatal(err)
	}
	// 1 initial attempt + 3 retries = 4 attempts, 2 nodes each = 8 hits,
	// then the task stays failed with retryCount 4.
	task := waitTaskStatus(t, svc, id, StatusFailed)
	waitFor(t, 5*time.Second, "retryCount 4", func() bool {
		task, _ := svc.GetTask(id)
		return task.RetryCount == 4
	})
	task, _ = svc.GetTask(id)
	if task.RetryCount != 4 {
		t.Errorf("RetryCount = %d, want 4", task.RetryCount)
	}
	if task.ErrorMessage == "" {
		t.Errorf("ErrorMessage empty after both-nodes failure")
	}
	if hits.Load() != 8 {
		t.Errorf("node hits = %d, want 8 (4 attempts x 2 nodes)", hits.Load())
	}
}

func TestProgressThrottling(t *testing.T) {
	fakeNow := time.Now()
	svc, rec := newTestService(t, nil, withClock(func() time.Time { return fakeNow }))
	task := &DownloadTask{ID: "throttle-1", DownloadedBytes: 1, ExpectedSize: 100}

	// Burst within the 250ms window: only the first frame goes out.
	for i := 0; i < 10; i++ {
		task.DownloadedBytes = int64(i + 1)
		svc.emitProgress(task, false)
	}
	if got := len(rec.all()); got != 1 {
		t.Fatalf("events after burst = %d, want 1", got)
	}
	// +100ms: still throttled.
	fakeNow = fakeNow.Add(100 * time.Millisecond)
	task.DownloadedBytes = 50
	svc.emitProgress(task, false)
	if got := len(rec.all()); got != 1 {
		t.Fatalf("events at +100ms = %d, want 1", got)
	}
	// +250ms from the first frame: second frame goes out, seq 2.
	fakeNow = fakeNow.Add(150 * time.Millisecond)
	task.DownloadedBytes = 60
	svc.emitProgress(task, false)
	events := rec.all()
	if len(events) != 2 {
		t.Fatalf("events at +250ms = %d, want 2", len(events))
	}
	if events[1].Seq != 2 || events[1].DownloadedBytes != 60 {
		t.Errorf("second event = %+v, want seq=2 downloadedBytes=60", events[1])
	}
	// Forced emit bypasses the throttle.
	task.DownloadedBytes = 100
	svc.emitProgress(task, true)
	if events := rec.all(); len(events) != 3 || events[2].Seq != 3 {
		t.Errorf("forced event missing: %+v", events)
	}
}

func TestColdStartReconcile(t *testing.T) {
	svc, _ := newTestService(t, nil)
	ctx := context.Background()
	now := time.Now().UnixMilli()

	// Running task, stale downloadedBytes (3) vs .part on disk (7).
	part1 := filepath.Join(svc.dir, "a", "one.bin.part")
	_ = os.MkdirAll(filepath.Dir(part1), 0o755)
	_ = os.WriteFile(part1, []byte("1234567"), 0o644)
	running := &DownloadTask{ID: "r1", RemotePath: "a/one.bin", FileName: "one.bin",
		Status: StatusRunning, Priority: 1, DownloadedBytes: 3, ExpectedSize: 10,
		LocalPath: filepath.Join(svc.dir, "a", "one.bin"), PartPath: part1,
		CreatedAt: now, UpdatedAt: now}
	// Running task, no .part at all.
	missing := &DownloadTask{ID: "r2", RemotePath: "a/two.bin", FileName: "two.bin",
		Status: StatusRunning, Priority: 1, DownloadedBytes: 9, ExpectedSize: 10,
		LocalPath: filepath.Join(svc.dir, "a", "two.bin"),
		PartPath:  filepath.Join(svc.dir, "a", "two.bin.part"),
		CreatedAt: now, UpdatedAt: now}
	// Paused task whose .part grew past the expected size: corrupt, drop it.
	part3 := filepath.Join(svc.dir, "a", "three.bin.part")
	_ = os.WriteFile(part3, []byte("0123456789ABCDEF"), 0o644)
	corrupt := &DownloadTask{ID: "r3", RemotePath: "a/three.bin", FileName: "three.bin",
		Status: StatusPaused, Priority: 1, DownloadedBytes: 16, ExpectedSize: 10,
		LocalPath: filepath.Join(svc.dir, "a", "three.bin"), PartPath: part3,
		CreatedAt: now, UpdatedAt: now}
	// Completed task: untouched.
	done := &DownloadTask{ID: "r4", RemotePath: "a/four.bin", FileName: "four.bin",
		Status: StatusCompleted, Priority: 1, DownloadedBytes: 10, ExpectedSize: 10,
		LocalPath: filepath.Join(svc.dir, "a", "four.bin"),
		PartPath:  filepath.Join(svc.dir, "a", "four.bin.part"),
		CreatedAt: now, UpdatedAt: now}
	for _, tc := range []*DownloadTask{running, missing, corrupt, done} {
		if err := svc.tasks.Create(ctx, tc); err != nil {
			t.Fatal(err)
		}
	}

	if err := svc.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	got, _ := svc.GetTask("r1")
	if got.Status != StatusPaused || got.DownloadedBytes != 7 {
		t.Errorf("r1 = status %s downloaded %d, want paused/7", got.Status, got.DownloadedBytes)
	}
	got, _ = svc.GetTask("r2")
	if got.Status != StatusPaused || got.DownloadedBytes != 0 {
		t.Errorf("r2 = status %s downloaded %d, want paused/0", got.Status, got.DownloadedBytes)
	}
	got, _ = svc.GetTask("r3")
	if got.DownloadedBytes != 0 {
		t.Errorf("r3 downloaded = %d, want 0 (corrupt .part dropped)", got.DownloadedBytes)
	}
	if _, err := os.Stat(part3); !os.IsNotExist(err) {
		t.Errorf("r3 corrupt .part still on disk")
	}
	got, _ = svc.GetTask("r4")
	if got.Status != StatusCompleted || got.DownloadedBytes != 10 {
		t.Errorf("r4 changed by reconcile: %+v", got)
	}
}

// slowServer streams content in chunks with a delay between them.
func slowServer(t *testing.T, content []byte, chunk, delayMs int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(content)))
		fl, ok := w.(http.Flusher)
		if !ok {
			t.Error("no Flusher")
			return
		}
		for i := 0; i < len(content); i += chunk {
			end := i + chunk
			if end > len(content) {
				end = len(content)
			}
			_, _ = w.Write(content[i:end])
			fl.Flush()
			time.Sleep(time.Duration(delayMs) * time.Millisecond)
		}
	}))
}

func TestPauseResume(t *testing.T) {
	content := make([]byte, 10*1024)
	for i := range content {
		content[i] = byte(i % 251)
	}
	srv := slowServer(t, content, 1024, 50)
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	id, err := svc.Download("slow/file.bin")
	if err != nil {
		t.Fatal(err)
	}
	// Wait until some bytes landed, then pause.
	waitFor(t, 5*time.Second, "partial progress", func() bool {
		task, err := svc.GetTask(id)
		return err == nil && task.DownloadedBytes > 0
	})
	if err := svc.Pause(id); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	task := waitTaskStatus(t, svc, id, StatusPaused)
	if task.DownloadedBytes == 0 {
		t.Errorf("paused with 0 bytes downloaded")
	}
	// The worker reconciles downloadedBytes from the .part file as it
	// unwinds after the cancel lands; wait for that reconcile instead
	// of asserting on the first sighting of "paused" (Pause flips the
	// row before the worker unwinds, so the row can still lag the file
	// by one throttled progress frame).
	waitFor(t, 5*time.Second, ".part size == task downloaded", func() bool {
		task, err := svc.GetTask(id)
		if err != nil {
			return false
		}
		part, err := os.Stat(task.PartPath)
		return err == nil && part.Size() == task.DownloadedBytes
	})
	task, _ = svc.GetTask(id)
	part, err := os.Stat(task.PartPath)
	if err != nil || part.Size() != task.DownloadedBytes {
		t.Errorf(".part size = %v, task downloaded = %d", part, task.DownloadedBytes)
	}
	if err := svc.Resume(id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	task = waitTaskStatus(t, svc, id, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("resumed file differs from source (%d vs %d bytes)", len(data), len(content))
	}
}

func TestPauseAllQueued(t *testing.T) {
	srv := fullFileServer(t, []byte("x"), "")
	defer srv.Close()
	// MaxConcurrent 0: no worker slot ever opens, so every Download
	// stays queued — the queue PauseAll must drain.
	svc, _ := newTestService(t, srv, WithMaxConcurrent(0))
	ids := make([]string, 0, 3)
	for _, p := range []string{"a/one.bin", "a/two.bin", "a/three.bin"} {
		id, err := svc.Download(p)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	n, err := svc.PauseAll()
	if err != nil {
		t.Fatalf("PauseAll: %v", err)
	}
	if n != 3 {
		t.Fatalf("PauseAll = %d, want 3", n)
	}
	for _, id := range ids {
		task, err := svc.GetTask(id)
		if err != nil {
			t.Fatal(err)
		}
		if task.Status != StatusPaused {
			t.Fatalf("task %s status = %q, want paused", id, task.Status)
		}
	}
	// Second call: nothing left pausable.
	if n, err := svc.PauseAll(); err != nil || n != 0 {
		t.Fatalf("PauseAll again = (%d, %v), want (0, nil)", n, err)
	}
	// Paused tasks are still resumable (queued again, not stranded).
	if err := svc.Resume(ids[0]); err != nil {
		t.Fatalf("Resume after PauseAll: %v", err)
	}
	task, _ := svc.GetTask(ids[0])
	if task.Status != StatusQueued {
		t.Fatalf("resumed task status = %q, want queued", task.Status)
	}
}

func TestPauseAllRunningMixed(t *testing.T) {
	content := make([]byte, 10*1024)
	for i := range content {
		content[i] = byte(i % 251)
	}
	srv := slowServer(t, content, 1024, 50)
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	// One task completes first (fast content on the slow server still
	// finishes: 10 chunks x 50ms); the second is caught mid-flight.
	doneID, err := svc.Download("slow/done.bin")
	if err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, svc, doneID, StatusCompleted)
	runID, err := svc.Download("slow/run.bin")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "partial progress", func() bool {
		task, err := svc.GetTask(runID)
		return err == nil && task.DownloadedBytes > 0
	})
	// A canceled task must not be counted either: enqueue a third and
	// cancel it while queued... with a free slot it starts running, so
	// cancel it after it starts and wait for canceled.
	cancelID, err := svc.Download("slow/cancel.bin")
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(cancelID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	waitTaskStatus(t, svc, cancelID, StatusCanceled)

	n, err := svc.PauseAll()
	if err != nil {
		t.Fatalf("PauseAll: %v", err)
	}
	if n != 1 {
		t.Fatalf("PauseAll = %d, want 1 (only the running task)", n)
	}
	done, _ := svc.GetTask(doneID)
	if done.Status != StatusCompleted {
		t.Fatalf("completed task status = %q, want completed", done.Status)
	}
	canceled, _ := svc.GetTask(cancelID)
	if canceled.Status != StatusCanceled {
		t.Fatalf("canceled task status = %q, want canceled", canceled.Status)
	}
	run := waitTaskStatus(t, svc, runID, StatusPaused)
	if run.DownloadedBytes == 0 {
		t.Fatal("paused running task has 0 bytes downloaded")
	}
	// The .part file survives the pause, byte-identical to the row, so
	// the task can resume instead of restarting. Wait for the worker's
	// unwind reconcile (see TestPauseResume): the row can lag the file
	// by one throttled progress frame at the first sighting of
	// "paused".
	waitFor(t, 5*time.Second, ".part size == task downloaded", func() bool {
		task, err := svc.GetTask(runID)
		if err != nil {
			return false
		}
		part, err := os.Stat(task.PartPath)
		return err == nil && part.Size() == task.DownloadedBytes
	})
	run, _ = svc.GetTask(runID)
	part, err := os.Stat(run.PartPath)
	if err != nil || part.Size() != run.DownloadedBytes {
		t.Fatalf(".part size = %v, task downloaded = %d", part, run.DownloadedBytes)
	}
	if err := svc.Resume(runID); err != nil {
		t.Fatalf("Resume after PauseAll: %v", err)
	}
	task := waitTaskStatus(t, svc, runID, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Fatalf("resumed file differs from source (%d vs %d bytes)", len(data), len(content))
	}
}

func TestCancel(t *testing.T) {
	content := make([]byte, 10*1024)
	srv := slowServer(t, content, 1024, 50)
	defer srv.Close()
	svc, _ := newTestService(t, srv)

	id, err := svc.Download("slow/file.bin")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "partial progress", func() bool {
		task, err := svc.GetTask(id)
		return err == nil && task.DownloadedBytes > 0
	})
	if err := svc.Cancel(id); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	task := waitTaskStatus(t, svc, id, StatusCanceled)
	// The worker deletes the .part as it unwinds after the cancel
	// lands (Cancel's own Remove runs while the worker still holds
	// the file open, which fails on Windows); wait for that delete
	// instead of asserting on the first sighting of "canceled".
	waitFor(t, 5*time.Second, ".part removed after cancel", func() bool {
		_, err := os.Stat(task.PartPath)
		return os.IsNotExist(err)
	})
	if _, err := os.Stat(task.PartPath); !os.IsNotExist(err) {
		t.Errorf(".part still exists after cancel")
	}
	// Resume of a canceled task must fail.
	if err := svc.Resume(id); err == nil {
		t.Errorf("Resume(canceled) succeeded, want error")
	}
}

func TestConcurrencyCap(t *testing.T) {
	release := make(chan struct{})
	var firstStarted atomic.Int32
	var secondStarted atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "first") {
			firstStarted.Add(1)
			<-release // block until the test releases
			w.Header().Set("Content-Length", "3")
			_, _ = w.Write([]byte("one"))
			return
		}
		secondStarted.Add(1)
		w.Header().Set("Content-Length", "3")
		_, _ = w.Write([]byte("two"))
	}))
	defer srv.Close()
	svc, _ := newTestService(t, srv, WithMaxConcurrent(1))

	id1, err := svc.Download("q/first.bin")
	if err != nil {
		t.Fatal(err)
	}
	id2, err := svc.Download("q/second.bin")
	if err != nil {
		t.Fatal(err)
	}
	// First task runs; second must stay queued while the slot is busy.
	waitFor(t, 5*time.Second, "first running", func() bool {
		task, err := svc.GetTask(id1)
		return err == nil && task.Status == StatusRunning
	})
	time.Sleep(100 * time.Millisecond)
	task2, _ := svc.GetTask(id2)
	if task2.Status != StatusQueued {
		t.Fatalf("second task status = %s while slot busy, want queued", task2.Status)
	}
	if secondStarted.Load() != 0 {
		t.Fatalf("second download started despite cap")
	}
	close(release)
	waitTaskStatus(t, svc, id1, StatusCompleted)
	waitTaskStatus(t, svc, id2, StatusCompleted)
}

func TestNoAppKeyHeaderWhenEmpty(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h := r.Header.Get("X-App-Key"); h != "" {
			t.Errorf("X-App-Key = %q, want empty (no key configured)", h)
		}
		if h := r.Header.Get("Referer"); h != "" {
			t.Errorf("Referer = %q, want empty (never fall back to Referer)", h)
		}
		w.Header().Set("Content-Length", "2")
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	svc, _ := newTestService(t, srv, WithAppKey(""))
	id, err := svc.Download("x/y.bin")
	if err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, svc, id, StatusCompleted)
}

func TestMirrorURL(t *testing.T) {
	got := mirrorURL("https://dl.superterra.online:7443", "中文类/复习资料/a b(1).pdf")
	want := "https://dl.superterra.online:7443/dl/%E4%B8%AD%E6%96%87%E7%B1%BB/%E5%A4%8D%E4%B9%A0%E8%B5%84%E6%96%99/a%20b%281%29.pdf"
	if got != want {
		t.Errorf("mirrorURL = %q, want %q", got, want)
	}
	// Slashes are preserved, not escaped into %2F.
	if strings.Contains(got, "%2F") {
		t.Errorf("mirrorURL escaped '/': %q", got)
	}
}

func TestDownloadValidation(t *testing.T) {
	svc, _ := newTestService(t, nil)
	for _, bad := range []string{"", "/", "../escape.bin", "a/../../b.bin", "a//b.bin"} {
		if _, err := svc.Download(bad); err == nil {
			t.Errorf("Download(%q) succeeded, want error", bad)
		}
	}
	if _, err := svc.GetTask("no-such-id"); err == nil {
		t.Errorf("GetTask(unknown) succeeded, want error")
	}
	if err := svc.Pause("no-such-id"); err == nil {
		t.Errorf("Pause(unknown) succeeded, want error")
	}
}

func TestSQLiteBackendPersistence(t *testing.T) {
	content := []byte("sqlite persisted")
	srv := fullFileServer(t, content, "")
	defer srv.Close()

	dbPath := filepath.Join(t.TempDir(), "db", "yszhp.sqlite")
	st, err := store.OpenSQLiteStore(context.Background(), dbPath)
	if err != nil {
		t.Skipf("sqlite engine unavailable in this environment: %v", err)
	}
	// Close via Cleanup, not at the end of the body: if the test fails
	// mid-way (t.Fatalf skips the rest of the body), the DB must still
	// be closed before TempDir removal — on Windows an open SQLite
	// file cannot be deleted and the cleanup error masks the real
	// failure. Same pattern as index/library tests.
	t.Cleanup(func() { _ = st.Close() })
	svc, err := NewService(st, WithDownloadDir(t.TempDir()), WithAppKey(fakeAppKey), WithNodes(srv.URL))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	if !svc.Persistent() {
		t.Fatalf("Persistent() = false, want true for SQLite store")
	}
	id, err := svc.Download("s/persist.bin")
	if err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, svc, id, StatusCompleted)

	// Reopen the same DB with a fresh service: the task must still be there.
	st2, err := store.OpenSQLiteStore(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	t.Cleanup(func() { _ = st2.Close() })
	svc2, err := NewService(st2, WithDownloadDir(t.TempDir()), WithAppKey(fakeAppKey), WithNodes(srv.URL))
	if err != nil {
		t.Fatalf("NewService 2: %v", err)
	}
	task, err := svc2.GetTask(id)
	if err != nil {
		t.Fatalf("GetTask after reopen: %v", err)
	}
	if task.Status != StatusCompleted || task.DownloadedBytes != int64(len(content)) {
		t.Errorf("reopened task = %+v, want completed/%d", task, len(content))
	}
}

func TestMemoryBackendNotPersistent(t *testing.T) {
	svc, _ := newTestService(t, nil)
	if svc.Persistent() {
		t.Errorf("Persistent() = true for memory store, want false")
	}
}

// roundTripFunc adapts a function to http.RoundTripper (tests only).
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestStaleAttemptDoesNotClobberResume is a regression test for the
// pause/resume lost-update race (CI run 46060626178: TestPauseResume
// flaked with "timed out waiting for task -> completed"): a stale
// attempt that unwinds AFTER the resumed attempt has already completed
// the file must not flip the task back to paused.
//
// The first request's RoundTrip blocks on `release` and ignores the
// request context until released, so the stale attempt's unwind is
// delayed deterministically past the resumed attempt's completion. On
// release it surfaces the (canceled) context error, so the stale
// attempt ends with errPaused and exercises runTask's post-attempt
// persist.
func TestStaleAttemptDoesNotClobberResume(t *testing.T) {
	content := []byte("hello-m2-resume-race")
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	var reqs atomic.Int32
	tr := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if reqs.Add(1) == 1 {
			// First attempt: block until the test releases it.
			select {
			case started <- struct{}{}:
			default:
			}
			<-release
			// By now Pause has canceled this request's context: surface
			// that so the attempt ends with errPaused.
			if err := req.Context().Err(); err != nil {
				return nil, err
			}
			return nil, errors.New("unexpected: first request context not canceled")
		}
		// Resumed attempt: serve the whole file at once.
		return &http.Response{
			Status:        "200 OK",
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Length": []string{fmt.Sprintf("%d", len(content))}},
			Body:          io.NopCloser(bytes.NewReader(content)),
			ContentLength: int64(len(content)),
			Request:       req,
		}, nil
	})
	client := &http.Client{Transport: tr}
	svc, _ := newTestService(t, nil, WithHTTPClient(client), WithNodes("http://mirror.test"))

	id, err := svc.Download("race/file.bin")
	if err != nil {
		t.Fatal(err)
	}
	// Wait until the first attempt is in flight, then pause it. The
	// attempt stays blocked in RoundTrip (it ignores ctx until released).
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("first attempt never started")
	}
	if err := svc.Pause(id); err != nil {
		t.Fatalf("Pause: %v", err)
	}
	waitTaskStatus(t, svc, id, StatusPaused)
	// Resume: the new attempt serves the file at once and completes.
	if err := svc.Resume(id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	data, err := os.ReadFile(task.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(content) {
		t.Errorf("resumed file differs from source (%d vs %d bytes)", len(data), len(content))
	}
	// Now release the stale attempt and let it unwind: it must NOT flip
	// the task back to paused. Poll for 2s; any flip (or any other
	// status change) fails the test.
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cur, err := svc.GetTask(id)
		if err != nil {
			t.Fatalf("GetTask: %v", err)
		}
		if cur.Status != StatusCompleted {
			t.Fatalf("stale attempt clobbered status: got %s, want completed", cur.Status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// statusServer answers every request with the given status code.
func statusServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
}

// TestDownloadAll404FailsWithoutRetry (S1 1-5): when every node
// answers 404 the file was taken down or never existed, so the task
// must fail at once with the taken-down message — RetryCount stays 0
// (no 1s/3s/9s backoff, no requeue).
func TestDownloadAll404FailsWithoutRetry(t *testing.T) {
	srv := statusServer(t, http.StatusNotFound)
	svc, _ := newTestService(t, srv)
	id, err := svc.Download("x/gone.bin")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusFailed)
	if task.ErrorMessage != NotFoundMessage {
		t.Errorf("ErrorMessage = %q, want %q", task.ErrorMessage, NotFoundMessage)
	}
	if task.RetryCount != 0 {
		t.Errorf("RetryCount = %d, want 0 (all-404 must not retry)", task.RetryCount)
	}
	// Still failed and unretried after the backoff window has passed.
	time.Sleep(100 * time.Millisecond)
	again, err := svc.GetTask(id)
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != StatusFailed || again.RetryCount != 0 {
		t.Errorf("after 100ms: status=%s retries=%d, want failed/0", again.Status, again.RetryCount)
	}
}

// TestDownloadMixed404Retries: a 404 on one node plus a 500 on
// another is NOT an all-404 outcome — the attempt stays retryable
// and the retry counter advances.
func TestDownloadMixed404Retries(t *testing.T) {
	srv404 := statusServer(t, http.StatusNotFound)
	srv500 := statusServer(t, http.StatusInternalServerError)
	svc, _ := newTestService(t, nil, WithNodes(srv404.URL, srv500.URL))
	id, err := svc.Download("x/maybe.bin")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, 10*time.Second, "task to retry", func() bool {
		task, err := svc.GetTask(id)
		return err == nil && task.RetryCount >= 1
	})
	task, err := svc.GetTask(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.ErrorMessage == NotFoundMessage {
		t.Errorf("ErrorMessage must not be the taken-down message for a mixed 404/500 failure, got %q", task.ErrorMessage)
	}
}
