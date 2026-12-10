package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/apiclient"
	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/index"
	"yszhp-mygo-spike/internal/store"
)

func TestHarnessUploadResumeRetryAndDeduplicate(t *testing.T) {
	var chunkMu sync.Mutex
	chunksPut := map[int][]byte{}
	var chunk0Attempts atomic.Int32
	var refreshCalls atomic.Int32
	var pollCount atomic.Int32
	var duplicateMode atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "tok-1", "expires_in": 7200, "refresh_token": "ref-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/refresh":
			refreshCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "tok-2", "expires_in": 7200, "refresh_token": "ref-2"})
		case r.Method == http.MethodPost && r.URL.Path == "/uploads":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"upload_id": "up-1", "chunk_size": 1024})
		case r.Method == http.MethodGet && r.URL.Path == "/uploads/up-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"received_chunks": []int{0}, "total_chunks": 3})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/uploads/up-1/chunks/"):
			idxStr := strings.TrimPrefix(r.URL.Path, "/uploads/up-1/chunks/")
			idx, _ := strconv.Atoi(idxStr)
			if idx == 0 {
				attempt := chunk0Attempts.Add(1)
				if attempt == 1 {
					w.WriteHeader(http.StatusUnauthorized)
					_ = json.NewEncoder(w).Encode(map[string]any{"error": "unauthorized", "message": "expired"})
					return
				}
				if attempt == 2 {
					w.Header().Set("Retry-After", "1")
					w.WriteHeader(http.StatusTooManyRequests)
					_ = json.NewEncoder(w).Encode(map[string]any{"error": "rate_limited", "message": "slow down"})
					return
				}
			}
			body, _ := io.ReadAll(r.Body)
			chunkMu.Lock()
			chunksPut[idx] = body
			chunkMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]int{"received": len(chunksPut)})
		case r.Method == http.MethodPost && r.URL.Path == "/uploads/up-1/complete":
			if duplicateMode.Load() {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": "duplicate_content", "message": "相同内容已发布",
					"existing_file_id": 55, "existing_url": "/api/v1/files/55",
				})
				return
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"file_id": 88, "status": "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/uploads/mine":
			status := "pending"
			reason := ""
			if pollCount.Add(1) >= 2 {
				status = "rejected"
				reason = "缺少正文页"
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items": []map[string]any{
					{"file_id": 88, "title": "notes.pdf", "status": status, "reject_reason": reason, "created_at": 1700000000},
				},
				"total": 1, "page": 1, "page_size": 50,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	// Create a 2500-byte file (3 chunks of 1024 with small test chunk size).
	data := bytes.Repeat([]byte("A"), 2500)
	localFile := filepath.Join(t.TempDir(), "notes.pdf")
	if err := os.WriteFile(localFile, data, 0o600); err != nil {
		t.Fatal(err)
	}

	client := apiclient.NewClient(apiclient.WithBaseURL(srv.URL))
	authSvc := auth.NewService(auth.NewMemoryTokenStore(), auth.WithAPIClient(client))
	st := store.NewMemoryStore()
	var events []UploadProgress
	var evMu sync.Mutex
	h := NewService(client, authSvc, st, nil,
		WithSleep(func(context.Context, time.Duration) error { return nil }),
		withEmitter(func(p UploadProgress) {
			evMu.Lock()
			events = append(events, p)
			evMu.Unlock()
		}),
	)

	ctx := context.Background()
	if _, err := h.Login(ctx, "a@test.com", "Pass1234", "fixture-turnstile"); err != nil {
		t.Fatal(err)
	}
	res, err := h.UploadFile(ctx, localFile, UploadOptions{PollIntervalMs: 1, PollTimeoutSeconds: 5})
	if err != nil {
		t.Fatalf("UploadFile failed: %v", err)
	}
	if res.FileID != 88 || res.Status != "rejected" || res.RejectReason != "缺少正文页" {
		t.Fatalf("unexpected UploadResult: %+v", res)
	}
	if refreshCalls.Load() != 1 || len(chunksPut) != 3 {
		t.Fatalf("refreshCalls=%d chunks=%d, want 1/3", refreshCalls.Load(), len(chunksPut))
	}
	sum := sha256.Sum256(data)
	_ = hex.EncodeToString(sum[:])

	// Resume existing session skips chunk 0 and hits 409 duplicate_content cleanly.
	duplicateMode.Store(true)
	resDup, err := h.UploadFile(ctx, localFile, UploadOptions{ResumeUploadID: "up-1", PollIntervalMs: 1, PollTimeoutSeconds: 5})
	if err != nil {
		t.Fatalf("resumed duplicate UploadFile failed: %v", err)
	}
	if !resDup.Duplicate || resDup.FileID != 55 {
		t.Fatalf("expected duplicate result id=55, got %+v", resDup)
	}
	if len(events) < 4 {
		t.Fatalf("expected progress events, got %d", len(events))
	}
}

func TestHarnessPreviewGatingAndInteractions(t *testing.T) {
	var previewReqCount atomic.Int32
	var favMap sync.Map

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "tok-1", "expires_in": 7200, "refresh_token": "ref-1"})
		case r.Method == http.MethodPost && r.URL.Path == "/tokens/preview":
			previewReqCount.Add(1)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"url": "https://api.superterra.online:7443/dl/community/_preview/10/1.pdf?token=ptok", "token": "ptok", "expires_at": 1800000000})
		case r.Method == http.MethodPost && r.URL.Path == "/files/10/share":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"url": "https://api.superterra.online:7443/dl/a?token=stok", "token": "stok", "expires_at": 1800000000})
		case r.Method == http.MethodPost && r.URL.Path == "/files/10/report":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"report_id": 7})
		case r.Method == http.MethodGet && r.URL.Path == "/favorites":
			items := make([]map[string]any, 0)
			if _, ok := favMap.Load(int64(10)); ok {
				items = append(items, map[string]any{"id": 10, "title": "slides.pptx", "ext": "pptx", "source": "community"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": len(items), "page": 1, "page_size": 100})
		case r.Method == http.MethodPost && r.URL.Path == "/favorites/10":
			favMap.Store(int64(10), true)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"file_id": 10, "created_at": 1700000000})
		case r.Method == http.MethodDelete && r.URL.Path == "/favorites/10":
			favMap.Delete(int64(10))
			_ = json.NewEncoder(w).Encode(map[string]bool{"deleted": true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	st := store.NewMemoryStore()
	_ = st.ReplaceAll(context.Background(), []store.FsNode{
		{Path: "/高数/with.pptx", ParentPath: "/高数", Name: "with.pptx", FileID: 10, Source: "community", CompanionHas: true, CompanionPublicPath: "/dl/community/_preview/10/1.pdf"},
		{Path: "/高数/without.docx", ParentPath: "/高数", Name: "without.docx", FileID: 11, Source: "community", CompanionHas: false},
	})

	client := apiclient.NewClient(apiclient.WithBaseURL(srv.URL), apiclient.WithAppKey("app-k"))
	authSvc := auth.NewService(auth.NewMemoryTokenStore(), auth.WithAPIClient(client))
	idx := index.NewService(st)
	h := NewService(client, authSvc, st, idx)

	ctx := context.Background()
	if _, err := h.Login(ctx, "a@test.com", "Pass1234", "fixture-turnstile"); err != nil {
		t.Fatal(err)
	}

	// File 11 has no companion PDF -> ErrNoCompanionPDF without calling /tokens/preview.
	if _, err := h.PreviewFile(ctx, 11); !errors.Is(err, ErrNoCompanionPDF) {
		t.Fatalf("expected ErrNoCompanionPDF, got %v", err)
	}
	if previewReqCount.Load() != 0 {
		t.Fatal("PreviewFile must not request token when companion is absent")
	}

	// File 10 has companion PDF -> succeeds.
	prev, err := h.PreviewFile(ctx, 10)
	if err != nil || prev.Token != "ptok" || previewReqCount.Load() != 1 {
		t.Fatalf("PreviewFile 10: %+v err=%v", prev, err)
	}

	if sh, err := h.ShareFile(ctx, 10, 60); err != nil || sh.Token != "stok" {
		t.Fatalf("ShareFile: %+v %v", sh, err)
	}
	if rp, err := h.ReportFile(ctx, 10, "内容错误"); err != nil || rp.ReportID != 7 {
		t.Fatalf("ReportFile: %+v %v", rp, err)
	}
	t1, err := h.ToggleFavorite(ctx, 10)
	if err != nil || !t1.Favorited {
		t.Fatalf("ToggleFavorite on: %+v %v", t1, err)
	}
	t2, err := h.ToggleFavorite(ctx, 10)
	if err != nil || t2.Favorited {
		t.Fatalf("ToggleFavorite off: %+v %v", t2, err)
	}
	nodes, err := h.GetFileList(ctx, false)
	if err != nil || len(nodes) != 2 {
		t.Fatalf("GetFileList: len=%d err=%v", len(nodes), err)
	}
}
