// Package mirror is the M2 download engine (design prep §3, adapted from
// rewrite plan §4/§5): Go-side net/http transfer against the four
// mirror nodes, Range resume, node fallback, retry backoff, throttled
// progress events and cold-start reconciliation.
//
// Nodes, in try order (S1, design dl → h1 → us1 → sz1): primary
// https://dl.superterra.online:7443 (Huawei), h1 same Huawei box,
// https://us1.superterra.online:7443 (ECS), and
// https://sz1.superterra.online:7443 (Tencent Shenzhen, write-primary
// and last fallback; its 7443 was not open at S1 time, so it only
// ever costs one failed attempt at the tail of the chain). Auth is
// X-App-Key only (config.AppKey, ldflags-injected); when empty the
// header is omitted and there is NO Referer fallback. The dead origin
// (yszhp.gyrs.xyz) is never contacted.
//
// Tasks persist in the download_tasks table (plan §4 DDL), managed here
// through the store's DBProvider interface — internal/store is untouched.
// When the store is not a DBProvider (memory fallback) tasks live only in
// memory.
//
// Progress is emitted with mygo.NewEvent ("download-progress", payload
// {taskId, downloadedBytes, expectedSize, seq}, seq monotonically
// increasing per task), throttled to 250ms per task. The frontend also
// polls ListTasks, so a missed event can never strand the UI.
//
// Wiring (coordinator, main.go): mirror.NewService(store,
// mirror.WithAppKey(config.AppKey)), then svc.Initialize(ctx), then
// mygo.BindAs("Mirror", svc). `mygo generate` then produces the Mirror
// binding plus events.downloadProgress in src/mygo.ts.
package mirror

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/config"
	"yszhp-mygo-spike/internal/store"
)

// Node bases, in try order: unified gateway first, then direct fallback
// nodes dl → h1 → us1 → sz1.
const (
	// GatewayNode is the unified Huawei Nginx gateway.
	GatewayNode = "https://api.superterra.online:7443"
	// PrimaryNode is the Huawei mirror.
	PrimaryNode = "https://dl.superterra.online:7443"
	// H1Node is the Huawei mirror's second hostname (same box as dl).
	H1Node = "https://h1.superterra.online:7443"
	// FallbackNode is the ECS mirror.
	FallbackNode = "https://us1.superterra.online:7443"
	// SZ1Node is the Tencent Shenzhen node (last fallback).
	SZ1Node = "https://sz1.superterra.online:7443"
)

// DefaultNodes is the authoritative node try-order.
var DefaultNodes = []string{GatewayNode, PrimaryNode, H1Node, FallbackNode, SZ1Node}

// DefaultRetryDelays is the backoff between attempts after all nodes
// failed (design prep §3): retry 1 after 1s, retry 2 after 3s, retry 3
// after 9s; after the third retry the task stays failed.
var DefaultRetryDelays = []time.Duration{time.Second, 3 * time.Second, 9 * time.Second}

// DefaultMaxConcurrent is the download concurrency cap (plan §5):
// 3 tasks, one connection per file.
const DefaultMaxConcurrent = 3

// DefaultProgressInterval is the progress-emit (and progress-persist)
// throttle (design prep §3).
const DefaultProgressInterval = 250 * time.Millisecond

// Task status values (plan §4 DDL).
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusPaused    = "paused"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCanceled  = "canceled"
)

// DownloadTask is one row of download_tasks (plan §4 DDL). CreatedAt /
// UpdatedAt are unix-millis so the type stays JSON-safe for the binding.
type DownloadTask struct {
	ID              string `json:"id"`
	RemotePath      string `json:"remotePath"`
	FileName        string `json:"fileName"`
	Subject         string `json:"subject"`
	Tier            string `json:"tier"`
	Status          string `json:"status"`
	Priority        int    `json:"priority"`
	ExpectedSize    int64  `json:"expectedSize"`
	DownloadedBytes int64  `json:"downloadedBytes"`
	ETag            string `json:"etag"`
	LocalPath       string `json:"localPath"`
	PartPath        string `json:"partPath"`
	ActiveMirror    string `json:"activeMirror"`
	RetryCount      int    `json:"retryCount"`
	ErrorMessage    string `json:"errorMessage"`
	CreatedAt       int64  `json:"createdAt"`
	UpdatedAt       int64  `json:"updatedAt"`
}

// DownloadProgress is the download-progress event payload (design prep
// §3). Seq is monotonically increasing per task within a process run.
type DownloadProgress struct {
	TaskID          string `json:"taskId"`
	DownloadedBytes int64  `json:"downloadedBytes"`
	ExpectedSize    int64  `json:"expectedSize"`
	Seq             int64  `json:"seq"`
}

// DownloadProgressEvent is the Go-side progress event. The generated TS
// client exposes it as events.downloadProgress (mygo eventKey:
// "download-progress" -> "downloadProgress"); subscribe with
// events.downloadProgress.on(listener). Declared at package level so
// `mygo generate` includes it.
var DownloadProgressEvent = mygo.NewEvent[DownloadProgress]("download-progress")

// ErrTaskNotFound is returned by GetTask/Pause/Resume/Cancel for an
// unknown task id.
var ErrTaskNotFound = errors.New("mirror: task not found")

// errPaused / errCanceled are internal sentinels: the attempt was cut
// short by Pause/Cancel (context canceled on purpose).
var errPaused = errors.New("mirror: paused")
var errCanceled = errors.New("mirror: canceled")

// errRetryable means all nodes failed for this attempt; the caller
// applies the retry backoff.
var errRetryable = errors.New("mirror: all nodes failed")

// Service is the Mirror binding. All methods are safe for concurrent use.
type Service struct {
	tasks        taskStore
	store        store.Store
	http         *http.Client
	nodes        []string
	gatewayNode  string
	sourceLookup func(string) string
	previewURL   func(context.Context, int64) (string, error)
	appKey       string
	dir          string

	maxConcurrent    int
	retryDelays      []time.Duration
	progressInterval time.Duration
	now              func() time.Time
	emit             func(DownloadProgress)

	// OnCompleted, when set, is called after a task completes (M3 hook:
	// register the finished file in cached_files). It runs in the worker
	// goroutine; keep it short and never blocking. M2 leaves it unset.
	OnCompleted func(*DownloadTask)

	mu         sync.Mutex
	stateMu    sync.Mutex     // serializes task state checks + epoch guards + DB row transitions (lock order: schedMu -> stateMu -> mu)
	fileLocks  [64]sync.Mutex // serialize writes for tasks sharing the same part path
	schedMu    sync.Mutex     // serializes schedule(): two concurrent calls must not pick the same queued task
	sem        chan struct{}
	running    map[string]context.CancelFunc // taskID -> attempt cancel
	cancelKind map[string]error              // taskID -> errPaused/errCanceled, set before canceling
	timers     map[string]*time.Timer        // taskID -> pending backoff retry timer
	seq        map[string]int64              // taskID -> last emitted progress seq
	lastEmit   map[string]time.Time          // taskID -> last progress emit time
	// attemptEpoch records the epoch of the currently running attempt
	// per task (bumped by schedule() before it marks a task Running);
	// epochSeq is the monotonic source. A stale attempt (paused, then
	// resumed by a newer attempt) must not clobber the newer state
	// when it unwinds — runTask checks ownsTask() before persisting
	// any terminal outcome. Guarded by mu.
	attemptEpoch map[string]int64
	epochSeq     int64
	reconciled   sync.Once
}

// Option configures a Service.
type Option func(*Service)

// WithNodes overrides the node try-order.
func WithNodes(nodes ...string) Option {
	return func(s *Service) { s.nodes = append([]string(nil), nodes...) }
}

// WithGatewayNode sets the unified gateway base URL whose 404 terminates immediately.
func WithGatewayNode(node string) Option {
	return func(s *Service) { s.gatewayNode = strings.TrimSuffix(strings.TrimSpace(node), "/") }
}

// WithSourceLookup overrides how remotePath's source ("mirror" / "community") is resolved.
func WithSourceLookup(fn func(string) string) Option {
	return func(s *Service) { s.sourceLookup = fn }
}

// WithAppKey overrides the X-App-Key header value (default
// config.AppKey). Empty means the header is omitted.
func WithAppKey(key string) Option {
	return func(s *Service) { s.appKey = key }
}

// WithPreviewURL issues a short-lived capability URL for a generated companion.
func WithPreviewURL(fn func(context.Context, int64) (string, error)) Option {
	return func(s *Service) { s.previewURL = fn }
}

// WithHTTPClient overrides the HTTP client (default: a client with a
// 30s response-header timeout; no overall timeout so large files can
// stream).
func WithHTTPClient(c *http.Client) Option {
	return func(s *Service) { s.http = c }
}

// WithDownloadDir overrides the download directory (default:
// <user-data>/downloads).
func WithDownloadDir(dir string) Option {
	return func(s *Service) { s.dir = dir }
}

// WithMaxConcurrent overrides the concurrency cap (default 3).
func WithMaxConcurrent(n int) Option {
	return func(s *Service) { s.maxConcurrent = n }
}

// WithRetryDelays overrides the backoff delays (default 1s/3s/9s).
func WithRetryDelays(d []time.Duration) Option {
	return func(s *Service) { s.retryDelays = append([]time.Duration(nil), d...) }
}

// WithProgressInterval overrides the progress throttle (default 250ms).
func WithProgressInterval(d time.Duration) Option {
	return func(s *Service) { s.progressInterval = d }
}

// withClock / withEmitter are test hooks (not exported: tests live in this
// package).
func withClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}
func withEmitter(emit func(DownloadProgress)) Option {
	return func(s *Service) { s.emit = emit }
}

// DefaultDownloadDir returns <user-data>/downloads.
func DefaultDownloadDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "downloads"), nil
}

// NewService builds a Mirror service. The task store is SQLite-backed
// (download_tasks table, created here) when st implements
// store.DBProvider, otherwise in-memory only (see newTaskStore).
func NewService(st store.Store, opts ...Option) (*Service, error) {
	ts, err := newTaskStore(st)
	if err != nil {
		return nil, err
	}
	s := &Service{
		tasks:            ts,
		store:            st,
		nodes:            append([]string(nil), DefaultNodes...),
		gatewayNode:      GatewayNode,
		appKey:           config.AppKey,
		maxConcurrent:    DefaultMaxConcurrent,
		retryDelays:      append([]time.Duration(nil), DefaultRetryDelays...),
		progressInterval: DefaultProgressInterval,
		now:              time.Now,
		running:          make(map[string]context.CancelFunc),
		cancelKind:       make(map[string]error),
		timers:           make(map[string]*time.Timer),
		seq:              make(map[string]int64),
		lastEmit:         make(map[string]time.Time),
		attemptEpoch:     make(map[string]int64),
	}
	if st != nil {
		s.sourceLookup = func(remotePath string) string {
			rel := strings.TrimPrefix(remotePath, "/")
			if n, err := st.GetNode(context.Background(), "/"+rel); err == nil {
				return n.Source
			}
			return ""
		}
	}
	s.emit = func(p DownloadProgress) { _ = DownloadProgressEvent.Broadcast(p) }
	for _, o := range opts {
		o(s)
	}
	if s.http == nil {
		s.http = defaultHTTPClient()
	}
	if s.dir == "" {
		dir, err := DefaultDownloadDir()
		if err != nil {
			return nil, fmt.Errorf("mirror: download dir: %w", err)
		}
		s.dir = dir
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("mirror: mkdir download dir: %w", err)
	}
	s.sem = make(chan struct{}, s.maxConcurrent)
	return s, nil
}

// Persistent reports whether tasks survive a restart (true when the
// store is SQLite-backed, false for the memory fallback).
func (s *Service) Persistent() bool {
	_, ok := s.tasks.(*sqliteTaskStore)
	return ok
}

// Initialize runs the cold-start reconciliation (design prep §3): any
// task left "running" is set to "paused", and downloadedBytes is
// corrected against the .part file on disk (missing .part -> 0; .part
// larger than the known expected size -> corrupt, delete it and reset
// to 0). Completed tasks are not touched. It runs at most once per
// service (guarded by sync.Once, shared with the lazy trigger below):
// a second reconcile after workers have started would mistake a
// legitimately running task for a crash leftover and pause it.
func (s *Service) Initialize(ctx context.Context) error {
	var err error
	s.reconciled.Do(func() {
		err = s.reconcile(ctx)
	})
	return err
}

func (s *Service) reconcile(ctx context.Context) error {
	tasks, err := s.tasks.List(ctx)
	if err != nil {
		return err
	}
	for _, t := range tasks {
		changed := false
		if t.Status == StatusRunning {
			t.Status = StatusPaused
			changed = true
		}
		if t.Status == StatusPaused || t.Status == StatusQueued || t.Status == StatusFailed {
			size, statErr := partSize(t.PartPath)
			switch {
			case statErr != nil:
				// No .part: nothing downloaded yet.
				if t.DownloadedBytes != 0 {
					t.DownloadedBytes = 0
					changed = true
				}
			case t.ExpectedSize > 0 && size > t.ExpectedSize:
				// Corrupt .part (bigger than the file itself): drop it.
				_ = os.Remove(t.PartPath)
				if t.DownloadedBytes != 0 {
					t.DownloadedBytes = 0
					changed = true
				}
			case size != t.DownloadedBytes:
				t.DownloadedBytes = size
				changed = true
			}
		}
		if changed {
			t.UpdatedAt = time.Now().UnixMilli()
			if err := s.tasks.Update(ctx, &t); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) ensureReconciled() {
	s.reconciled.Do(func() {
		if err := s.reconcile(context.Background()); err != nil {
			log.Printf("mirror: cold-start reconcile failed: %v", err)
		}
	})
}

// Download enqueues a download of remotePath (e.g.
// "中文类/复习资料/语言学概论知识梳理(期末重点).pdf", with or without a
// leading "/") and returns the new task id. The file registers in the
// offline tier (L3, never auto-evicted) on completion. The task starts
// as soon as a worker slot is free.
func (s *Service) Download(remotePath string) (string, error) {
	return s.download(remotePath, "offline")
}

// DownloadPreview is Download for transient render artifacts (M5: the
// companion PDF an Office document previews through, plan L1). The
// transport, resume, retry and node fallback are identical; only the
// tier differs, so the file registers in the preview tier (L2,
// LRU-evictable) on completion and never appears in the offline
// library. Use it for files the user did not ask to keep.
func (s *Service) DownloadPreview(remotePath string) (string, error) {
	return s.download(remotePath, "preview")
}

func (s *Service) download(remotePath, tier string) (string, error) {
	s.ensureReconciled()
	path, err := normalizeRemotePath(remotePath)
	if err != nil {
		return "", err
	}
	now := time.Now().UnixMilli()
	t := &DownloadTask{
		ID:         newTaskID(),
		RemotePath: path,
		FileName:   filepath.Base(filepath.FromSlash(path)),
		Subject:    subjectOf(path),
		Tier:       tier,
		Status:     StatusQueued,
		Priority:   1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	t.LocalPath = filepath.Join(s.dir, filepath.FromSlash(path))
	t.PartPath = t.LocalPath + ".part"
	if err := s.tasks.Create(context.Background(), t); err != nil {
		return "", err
	}
	s.schedule()
	return t.ID, nil
}

// Pause pauses a task: a running attempt is canceled (the .part file is
// kept for resume), a queued/failed task is held. Completed/canceled
// tasks cannot be paused.
func (s *Service) Pause(taskID string) error {
	s.ensureReconciled()
	s.stateMu.Lock()
	s.mu.Lock()
	if timer, ok := s.timers[taskID]; ok {
		timer.Stop()
		delete(s.timers, taskID)
	}
	cancel, running := s.running[taskID]
	if running {
		s.cancelKind[taskID] = errPaused
	}
	s.mu.Unlock()

	t, err := s.tasks.Get(context.Background(), taskID)
	if err != nil {
		s.stateMu.Unlock()
		return err
	}
	switch t.Status {
	case StatusCompleted, StatusCanceled:
		s.stateMu.Unlock()
		return fmt.Errorf("mirror: cannot pause %s task %s", t.Status, taskID)
	case StatusPaused:
		s.stateMu.Unlock()
		return nil
	}
	if running {
		// The worker persists "paused" when the attempt unwinds; set it
		// here too so ListTasks shows it immediately.
		t.Status = StatusPaused
		t.UpdatedAt = time.Now().UnixMilli()
		_ = s.tasks.Update(context.Background(), &t)
		s.stateMu.Unlock()
		cancel()
		return nil
	}
	t.Status = StatusPaused
	t.UpdatedAt = time.Now().UnixMilli()
	err = s.tasks.Update(context.Background(), &t)
	s.stateMu.Unlock()
	return err
}

// PauseAll pauses every task that can still be paused (queued,
// running, failed): a running attempt is canceled with the .part file
// kept for resume, a queued/failed task is held (a pending retry timer
// is stopped). Completed/canceled tasks are untouched. It returns the
// number of tasks moved to paused.
//
// M5 storage-full handling (plan §5 "存储满——暂停队列并提示清理
// 缓存"): the storage page calls this when the vault volume's free
// space drops below the storage-full threshold (library's
// minFreeBytes, 100 MiB — the same threshold at which
// Library.RegisterDownload refuses new files). A task that completes
// between the list and its Pause is skipped, not counted and not an
// error, so PauseAll never reports a half-paused queue.
func (s *Service) PauseAll() (int, error) {
	s.ensureReconciled()
	tasks, err := s.tasks.List(context.Background())
	if err != nil {
		return 0, err
	}
	paused := 0
	for _, t := range tasks {
		switch t.Status {
		case StatusQueued, StatusRunning, StatusFailed:
		default:
			continue
		}
		if err := s.Pause(t.ID); err != nil {
			// Raced with completion/cancel: re-read; a terminal or
			// already-paused row is a skip, anything else is real.
			cur, getErr := s.tasks.Get(context.Background(), t.ID)
			if getErr == nil && (cur.Status == StatusCompleted || cur.Status == StatusCanceled || cur.Status == StatusPaused) {
				continue
			}
			return paused, err
		}
		paused++
	}
	return paused, nil
}

// Resume re-queues a paused or failed task (retry count reset). Running,
// queued and completed tasks are a no-op; canceled tasks cannot resume.
func (s *Service) Resume(taskID string) error {
	s.ensureReconciled()
	s.stateMu.Lock()
	t, err := s.tasks.Get(context.Background(), taskID)
	if err != nil {
		s.stateMu.Unlock()
		return err
	}
	switch t.Status {
	case StatusCanceled:
		s.stateMu.Unlock()
		return fmt.Errorf("mirror: cannot resume canceled task %s", taskID)
	case StatusCompleted, StatusRunning, StatusQueued:
		s.stateMu.Unlock()
		return nil
	}
	t.Status = StatusQueued
	t.RetryCount = 0
	t.ErrorMessage = ""
	t.UpdatedAt = time.Now().UnixMilli()
	if err := s.tasks.Update(context.Background(), &t); err != nil {
		s.stateMu.Unlock()
		return err
	}
	s.stateMu.Unlock()
	s.schedule()
	return nil
}

// Cancel cancels a task and deletes its .part file. Completed tasks
// cannot be canceled; already-canceled is a no-op.
func (s *Service) Cancel(taskID string) error {
	s.ensureReconciled()
	s.stateMu.Lock()
	s.mu.Lock()
	if timer, ok := s.timers[taskID]; ok {
		timer.Stop()
		delete(s.timers, taskID)
	}
	cancel, running := s.running[taskID]
	if running {
		s.cancelKind[taskID] = errCanceled
	}
	s.mu.Unlock()

	t, err := s.tasks.Get(context.Background(), taskID)
	if err != nil {
		s.stateMu.Unlock()
		return err
	}
	switch t.Status {
	case StatusCompleted:
		s.stateMu.Unlock()
		return fmt.Errorf("mirror: cannot cancel completed task %s", taskID)
	case StatusCanceled:
		s.stateMu.Unlock()
		return nil
	}
	_ = os.Remove(t.PartPath)
	t.Status = StatusCanceled
	t.DownloadedBytes = 0
	t.UpdatedAt = time.Now().UnixMilli()
	if err := s.tasks.Update(context.Background(), &t); err != nil {
		s.stateMu.Unlock()
		return err
	}
	s.stateMu.Unlock()
	if running {
		cancel()
	}
	return nil
}

// ListTasks returns all tasks ordered by priority ASC, createdAt ASC
// (the queue order, plan §5).
func (s *Service) ListTasks() ([]DownloadTask, error) {
	s.ensureReconciled()
	return s.tasks.List(context.Background())
}

// GetTask returns one task by id.
func (s *Service) GetTask(taskID string) (DownloadTask, error) {
	s.ensureReconciled()
	return s.tasks.Get(context.Background(), taskID)
}

// schedule starts queued tasks while a worker slot is free. Called after
// Download/Resume and whenever a worker finishes. Serialized: two
// concurrent calls must not pick the same queued task.
func (s *Service) schedule() {
	s.schedMu.Lock()
	defer s.schedMu.Unlock()
	for {
		s.mu.Lock()
		select {
		case s.sem <- struct{}{}:
			// Slot taken; find a queued task below.
		default:
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()

		s.stateMu.Lock()
		t, ok := s.nextQueued()
		if !ok {
			s.stateMu.Unlock()
			<-s.sem
			return
		}
		// The epoch is bumped BEFORE the row is marked Running: a
		// stale attempt that unwinds later must see a different epoch
		// (ownsTask) and never clobber the newer attempt's state.
		epoch := s.nextEpoch(t.ID)
		t.Status = StatusRunning
		t.UpdatedAt = time.Now().UnixMilli()
		err := s.tasks.Update(context.Background(), &t)
		s.stateMu.Unlock()
		if err != nil {
			<-s.sem
			log.Printf("mirror: mark running %s: %v", t.ID, err)
			return
		}
		go s.runTask(t, epoch)
	}
}

// nextQueued returns the highest-priority queued task (priority ASC,
// createdAt ASC), or false when the queue is empty.
func (s *Service) nextQueued() (DownloadTask, bool) {
	tasks, err := s.tasks.List(context.Background())
	if err != nil {
		log.Printf("mirror: list tasks: %v", err)
		return DownloadTask{}, false
	}
	for _, t := range tasks {
		if t.Status == StatusQueued {
			return t, true
		}
	}
	return DownloadTask{}, false
}

// nextEpoch assigns a fresh attempt epoch to a task. Called by
// schedule() before it marks the task Running, so the epoch bump
// always precedes the row's transition to Running.
func (s *Service) nextEpoch(taskID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epochSeq++
	s.attemptEpoch[taskID] = s.epochSeq
	return s.epochSeq
}

// ownsTask re-reads the task row and reports whether this attempt
// still owns it: the row must still be Running and the recorded
// attempt epoch must match the epoch schedule() assigned to this run.
// It returns the fresh row for the caller to mutate. A stale attempt
// (paused, then resumed by a newer attempt that already completed the
// file) fails this check, so its post-attempt persist can never flip
// the newer state back to paused/failed. Used by the retry path, where
// a paused/canceled row must never be flipped back to failed or
// re-queued; the pause/cancel unwind path uses ownsUnwind instead.
func (s *Service) ownsTask(taskID string, epoch int64) (DownloadTask, bool) {
	cur, err := s.tasks.Get(context.Background(), taskID)
	if err != nil {
		log.Printf("mirror: ownsTask %s: %v", taskID, err)
		return DownloadTask{}, false
	}
	if cur.Status != StatusRunning {
		return DownloadTask{}, false
	}
	s.mu.Lock()
	owned := s.attemptEpoch[taskID] == epoch
	s.mu.Unlock()
	return cur, owned
}

// ownsUnwind re-reads the task row and reports whether this attempt's
// unwind may persist its terminal outcome: the recorded attempt epoch
// must still match (no newer attempt has started since), and the row
// must still be Running or already in the status this unwind is
// recording. Pause/Cancel flip the row to Paused/Canceled *before*
// canceling the attempt context, so by unwind time the row is usually
// no longer Running — requiring Running here (as ownsTask does) would
// skip the reconcile that makes the row match the .part file on disk,
// leaving downloadedBytes behind the bytes actually written (the
// progress persist runs on a 250ms throttle). A stale attempt fails
// the epoch check, so it can never clobber a newer attempt's state.
func (s *Service) ownsUnwind(taskID string, epoch int64, status string) (DownloadTask, bool) {
	cur, err := s.tasks.Get(context.Background(), taskID)
	if err != nil {
		log.Printf("mirror: ownsUnwind %s: %v", taskID, err)
		return DownloadTask{}, false
	}
	s.mu.Lock()
	owned := s.attemptEpoch[taskID] == epoch
	s.mu.Unlock()
	if !owned {
		return DownloadTask{}, false
	}
	if cur.Status == StatusRunning || cur.Status == status {
		return cur, true
	}
	return DownloadTask{}, false
}

// runTask executes one task to a terminal state (completed / paused /
// canceled / failed-after-retries), then frees its slot and schedules
// the next queued task. epoch is the attempt epoch schedule() assigned
// to this run; terminal persists go through ownsTask so a stale run
// can never overwrite a newer attempt's state.
func (s *Service) runTask(t DownloadTask, epoch int64) {
	defer func() {
		<-s.sem
		s.schedule()
	}()
	for {
		// Fresh copy each attempt: Resume/Pause may have changed the row.
		s.stateMu.Lock()
		cur, ok := s.ownsTask(t.ID, epoch)
		s.stateMu.Unlock()
		if !ok {
			// Paused/canceled or superseded before this attempt began.
			return
		}
		t = cur
		err := s.downloadAttempt(&t)
		switch {
		case err == nil:
			// downloadAttempt persisted the completed row.
			if s.OnCompleted != nil {
				cp := t
				s.OnCompleted(&cp)
			}
			return
		case errors.Is(err, errPaused):
			s.stateMu.Lock()
			if cur, ok := s.ownsUnwind(t.ID, epoch, StatusPaused); ok {
				s.persistStatus(&cur, StatusPaused, "")
			}
			s.stateMu.Unlock()
			return
		case errors.Is(err, errCanceled):
			s.stateMu.Lock()
			if cur, ok := s.ownsUnwind(t.ID, epoch, StatusCanceled); ok {
				// The .part handle is closed by now
				// (downloadAttempt has returned). Cancel's own
				// Remove ran while the worker still held the
				// file open, which fails on Windows, so delete
				// it here; otherwise the .part survives the
				// cancel on Windows.
				_ = os.Remove(cur.PartPath)
				s.persistStatus(&cur, StatusCanceled, "")
			}
			s.stateMu.Unlock()
			return
		case errors.Is(err, errNotFound):
			// All nodes answered 404: the file was taken down or
			// never existed. Fail at once with the taken-down
			// message — no backoff retries, no requeue.
			s.stateMu.Lock()
			if cur, ok := s.ownsUnwind(t.ID, epoch, StatusFailed); ok {
				s.persistStatus(&cur, StatusFailed, NotFoundMessage)
			}
			s.stateMu.Unlock()
			return
		default: // errRetryable (or unexpected): all nodes failed.
			// Re-read on the fresh row: this attempt may have been
			// superseded (paused then resumed) while it was failing;
			// only the attempt that still owns the row may schedule
			// a retry, or it would clobber the newer state.
			s.stateMu.Lock()
			cur, ok := s.ownsTask(t.ID, epoch)
			if !ok {
				s.stateMu.Unlock()
				return
			}
			cur.RetryCount++
			cur.ErrorMessage = err.Error()
			if cur.RetryCount > len(s.retryDelays) {
				s.persistStatus(&cur, StatusFailed, err.Error())
				s.stateMu.Unlock()
				return
			}
			s.persistStatus(&cur, StatusFailed, err.Error())
			delay := s.retryDelays[cur.RetryCount-1]
			timer := time.AfterFunc(delay, func() {
				s.stateMu.Lock()
				s.mu.Lock()
				delete(s.timers, t.ID)
				s.mu.Unlock()
				cur, err := s.tasks.Get(context.Background(), t.ID)
				if err != nil || cur.Status != StatusFailed {
					s.stateMu.Unlock()
					return // paused/canceled/resumed meanwhile
				}
				cur.Status = StatusQueued
				cur.UpdatedAt = time.Now().UnixMilli()
				err = s.tasks.Update(context.Background(), &cur)
				s.stateMu.Unlock()
				if err != nil {
					log.Printf("mirror: requeue %s: %v", t.ID, err)
					return
				}
				s.schedule()
			})
			s.mu.Lock()
			s.timers[t.ID] = timer
			s.mu.Unlock()
			s.stateMu.Unlock()
			return
		}
	}
}

func (s *Service) persistStatus(t *DownloadTask, status, errMsg string) {
	t.Status = status
	if errMsg != "" {
		t.ErrorMessage = errMsg
	}
	if status == StatusCanceled {
		// The .part is gone (deleted by the caller on the cancel
		// path); a canceled task never reports stale bytes.
		t.DownloadedBytes = 0
	} else if size, err := partSize(t.PartPath); err == nil {
		// downloadedBytes is re-read from the .part file so the row matches
		// disk even if the attempt died mid-write.
		t.DownloadedBytes = size
	}
	t.UpdatedAt = time.Now().UnixMilli()
	if err := s.tasks.Update(context.Background(), t); err != nil {
		log.Printf("mirror: persist %s -> %s: %v", t.ID, status, err)
	}
}

// emitProgress sends a throttled progress event (250ms per task; force
// bypasses the throttle for terminal updates) and reports whether an
// event was actually emitted. Seq increases monotonically per task
// within a process run.
func (s *Service) emitProgress(t *DownloadTask, force bool) bool {
	s.mu.Lock()
	now := s.now()
	if !force {
		if last, ok := s.lastEmit[t.ID]; ok && now.Sub(last) < s.progressInterval {
			s.mu.Unlock()
			return false
		}
	}
	s.lastEmit[t.ID] = now
	s.seq[t.ID]++
	seq := s.seq[t.ID]
	s.mu.Unlock()
	s.emit(DownloadProgress{
		TaskID:          t.ID,
		DownloadedBytes: t.DownloadedBytes,
		ExpectedSize:    t.ExpectedSize,
		Seq:             seq,
	})
	return true
}

// persistProgress writes downloadedBytes/expectedSize/etag to the row.
// Called on the same 250ms throttle as the event (persistProgress is
// only invoked from the throttled path in transport).
func (s *Service) persistProgress(t *DownloadTask) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	s.mu.Lock()
	canceled := s.cancelKind[t.ID] != nil
	s.mu.Unlock()
	if canceled {
		return
	}
	if cur, err := s.tasks.Get(context.Background(), t.ID); err != nil || cur.Status != StatusRunning {
		return
	}
	t.UpdatedAt = time.Now().UnixMilli()
	if err := s.tasks.Update(context.Background(), t); err != nil {
		log.Printf("mirror: persist progress %s: %v", t.ID, err)
	}
}

// registerAttempt records the cancel func for a running attempt so
// Pause/Cancel can stop it. Returns the child context and a done func
// that unregisters.
func (s *Service) registerAttempt(taskID string, ctx context.Context) (context.Context, context.CancelFunc, func()) {
	ctx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	epoch := s.attemptEpoch[taskID]
	s.running[taskID] = cancel
	delete(s.cancelKind, taskID)
	s.mu.Unlock()
	return ctx, cancel, func() {
		s.mu.Lock()
		if s.attemptEpoch[taskID] == epoch {
			delete(s.running, taskID)
			delete(s.cancelKind, taskID)
		}
		s.mu.Unlock()
	}
}

// cancelKindOf returns the pause/cancel reason recorded for a task, if
// Pause/Cancel cut its attempt short.
func (s *Service) cancelKindOf(taskID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cancelKind[taskID]
}

func normalizeRemotePath(p string) (string, error) {
	p = strings.Trim(p, " \t\n/")
	if p == "" {
		return "", errors.New("mirror: empty remote path")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("mirror: invalid path segment %q in %q", seg, p)
		}
	}
	return p, nil
}

func subjectOf(remotePath string) string {
	if i := strings.IndexByte(remotePath, '/'); i >= 0 {
		return remotePath[:i]
	}
	return ""
}

// mirrorURL builds {base}/dl/{per-segment PathEscape(path)}: slashes are
// preserved, each segment is escaped (design prep §3).
func mirrorURL(base, remotePath string) string {
	segs := strings.Split(remotePath, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	return strings.TrimSuffix(base, "/") + "/dl/" + strings.Join(segs, "/")
}

func partSize(partPath string) (int64, error) {
	fi, err := os.Stat(partPath)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func newTaskID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Fallback: time-based (still unique enough for a task id).
		return fmt.Sprintf("t%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
