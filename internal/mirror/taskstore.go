package mirror

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/egoist/mygo/plugins/sqlite"

	"yszhp-mygo-spike/internal/store"
)

// taskStore is the persistence backend for DownloadTask rows. The SQLite
// implementation is used when the store is a DBProvider; otherwise tasks
// live in memory only (and Persistent() reports false).
type taskStore interface {
	Create(ctx context.Context, t *DownloadTask) error
	Update(ctx context.Context, t *DownloadTask) error
	Get(ctx context.Context, id string) (DownloadTask, error)
	// List returns all tasks ordered by priority ASC, createdAt ASC.
	List(ctx context.Context) ([]DownloadTask, error)
}

// newTaskStore picks the backend: SQLite (download_tasks table, created
// here — internal/store is untouched) when st is a DBProvider, memory
// otherwise.
func newTaskStore(st store.Store) (taskStore, error) {
	if p, ok := st.(store.DBProvider); ok {
		s := &sqliteTaskStore{db: p.DB()}
		if err := s.ensureSchema(context.Background()); err != nil {
			return nil, err
		}
		return s, nil
	}
	return newMemoryTaskStore(), nil
}

// ---------------------------------------------------------------------------
// SQLite backend
// ---------------------------------------------------------------------------

// schemaDownloadTasks is the plan §4 DDL for download_tasks. `modified`
// (TEXT) is kept for DDL fidelity; M2 always stores "" there.
const schemaDownloadTasks = `CREATE TABLE IF NOT EXISTS download_tasks (
  id TEXT NOT NULL PRIMARY KEY, remote_path TEXT NOT NULL, file_name TEXT NOT NULL,
  subject TEXT NOT NULL DEFAULT '', tier TEXT NOT NULL,
  status TEXT NOT NULL,
  priority INTEGER NOT NULL DEFAULT 1,
  expected_size INTEGER NOT NULL DEFAULT 0, downloaded_bytes INTEGER NOT NULL DEFAULT 0,
  etag TEXT, modified TEXT, local_path TEXT NOT NULL, part_path TEXT NOT NULL,
  active_mirror TEXT NOT NULL DEFAULT '', retry_count INTEGER NOT NULL DEFAULT 0,
  error_message TEXT, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL)`

const schemaIdxDownloadTasks = `CREATE INDEX IF NOT EXISTS idx_download_tasks_status ON download_tasks(status, priority, created_at)`

const downloadTaskColumns = `id, remote_path, file_name, subject, tier, status, priority, expected_size, downloaded_bytes, etag, modified, local_path, part_path, active_mirror, retry_count, error_message, created_at, updated_at`

type sqliteTaskStore struct {
	db *sqlite.DB
}

func (s *sqliteTaskStore) ensureSchema(ctx context.Context) error {
	for _, ddl := range []string{schemaDownloadTasks, schemaIdxDownloadTasks} {
		if _, err := s.db.Execute(ctx, ddl); err != nil {
			return fmt.Errorf("mirror: download_tasks schema: %w", err)
		}
	}
	return nil
}

func taskArgs(t *DownloadTask) []any {
	return []any{
		t.ID, t.RemotePath, t.FileName, t.Subject, t.Tier, t.Status,
		t.Priority, t.ExpectedSize, t.DownloadedBytes, t.ETag, "",
		t.LocalPath, t.PartPath, t.ActiveMirror, t.RetryCount,
		t.ErrorMessage, t.CreatedAt, t.UpdatedAt,
	}
}

func (s *sqliteTaskStore) Create(ctx context.Context, t *DownloadTask) error {
	_, err := s.db.Execute(ctx,
		`INSERT INTO download_tasks(`+downloadTaskColumns+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		taskArgs(t)...)
	return err
}

func (s *sqliteTaskStore) Update(ctx context.Context, t *DownloadTask) error {
	_, err := s.db.Execute(ctx,
		`UPDATE download_tasks SET remote_path=?, file_name=?, subject=?, tier=?, status=?, priority=?, expected_size=?, downloaded_bytes=?, etag=?, modified=?, local_path=?, part_path=?, active_mirror=?, retry_count=?, error_message=?, created_at=?, updated_at=? WHERE id=?`,
		t.RemotePath, t.FileName, t.Subject, t.Tier, t.Status, t.Priority,
		t.ExpectedSize, t.DownloadedBytes, t.ETag, "", t.LocalPath, t.PartPath,
		t.ActiveMirror, t.RetryCount, t.ErrorMessage, t.CreatedAt, t.UpdatedAt, t.ID)
	return err
}

func (s *sqliteTaskStore) Get(ctx context.Context, id string) (DownloadTask, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+downloadTaskColumns+` FROM download_tasks WHERE id=?`, id)
	if err != nil {
		return DownloadTask{}, err
	}
	if len(rows.Values) == 0 {
		return DownloadTask{}, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	return parseDownloadTaskRow(rows.Values[0])
}

func (s *sqliteTaskStore) List(ctx context.Context) ([]DownloadTask, error) {
	rows, err := s.db.Query(ctx,
		`SELECT `+downloadTaskColumns+` FROM download_tasks ORDER BY priority ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	out := make([]DownloadTask, 0, len(rows.Values))
	for _, r := range rows.Values {
		t, err := parseDownloadTaskRow(r)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func parseDownloadTaskRow(row []any) (DownloadTask, error) {
	if len(row) != 18 {
		return DownloadTask{}, fmt.Errorf("mirror: download_tasks row has %d columns, want 18", len(row))
	}
	str := func(v any) string {
		switch t := v.(type) {
		case string:
			return t
		case []byte:
			return string(t)
		default:
			return ""
		}
	}
	num := func(v any) int64 {
		if n, ok := v.(int64); ok {
			return n
		}
		return 0
	}
	return DownloadTask{
		ID: str(row[0]), RemotePath: str(row[1]), FileName: str(row[2]),
		Subject: str(row[3]), Tier: str(row[4]), Status: str(row[5]),
		Priority: int(num(row[6])), ExpectedSize: num(row[7]),
		DownloadedBytes: num(row[8]), ETag: str(row[9]),
		LocalPath: str(row[11]), PartPath: str(row[12]),
		ActiveMirror: str(row[13]), RetryCount: int(num(row[14])),
		ErrorMessage: str(row[15]), CreatedAt: num(row[16]),
		UpdatedAt: num(row[17]),
	}, nil
}

// ---------------------------------------------------------------------------
// Memory backend (store is not a DBProvider)
// ---------------------------------------------------------------------------

type memoryTaskStore struct {
	mu    sync.RWMutex
	tasks map[string]DownloadTask
}

func newMemoryTaskStore() *memoryTaskStore {
	return &memoryTaskStore{tasks: make(map[string]DownloadTask)}
}

func (s *memoryTaskStore) Create(_ context.Context, t *DownloadTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[t.ID] = *t
	return nil
}

func (s *memoryTaskStore) Update(_ context.Context, t *DownloadTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tasks[t.ID]; !ok {
		return fmt.Errorf("%w: %s", ErrTaskNotFound, t.ID)
	}
	s.tasks[t.ID] = *t
	return nil
}

func (s *memoryTaskStore) Get(_ context.Context, id string) (DownloadTask, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, ok := s.tasks[id]
	if !ok {
		return DownloadTask{}, fmt.Errorf("%w: %s", ErrTaskNotFound, id)
	}
	return t, nil
}

func (s *memoryTaskStore) List(_ context.Context) ([]DownloadTask, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]DownloadTask, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority < out[j].Priority
		}
		return out[i].CreatedAt < out[j].CreatedAt
	})
	return out, nil
}
