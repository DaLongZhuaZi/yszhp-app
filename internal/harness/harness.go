// Package harness provides the high-level client orchestration layer
// matching the Web TS Harness (src/web/harness.ts) in method names and
// semantics. Multi-step workflows (4MB concurrent chunked upload with
// resume/401/429/409/polling, index refresh, L2 companion gating, etc.)
// live here on top of internal/apiclient, internal/auth, and internal/store.
package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/apiclient"
	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/index"
	"yszhp-mygo-spike/internal/library"
	"yszhp-mygo-spike/internal/store"
)

const DefaultChunkSize = 4 * 1024 * 1024 // 4 MiB

// ErrNoCompanionPDF is returned by PreviewFile when the file has no
// server-generated companion PDF, preventing a guaranteed-403 token request.
var ErrNoCompanionPDF = errors.New("harness: 该文件暂无伴生 PDF 在线预览，请下载查看")

// UploadProgress is emitted on the "upload-progress" mygo event channel.
type UploadProgress struct {
	SessionKey    string `json:"sessionKey"`
	UploadID      string `json:"uploadId"`
	Filename      string `json:"filename"`
	UploadedBytes int64  `json:"uploadedBytes"`
	TotalBytes    int64  `json:"totalBytes"`
	Completed     int    `json:"completedChunks"`
	TotalChunks   int    `json:"totalChunks"`
	Phase         string `json:"phase"` // "hashing" | "uploading" | "completing" | "polling" | "done"
}

var UploadProgressEvent = mygo.NewEvent[UploadProgress]("upload-progress")

// UploadOptions configures UploadFile.
type UploadOptions struct {
	Filename           string `json:"filename,omitempty"`
	Concurrency        int    `json:"concurrency,omitempty"`
	PollIntervalMs     int    `json:"pollIntervalMs,omitempty"`
	PollTimeoutSeconds int    `json:"pollTimeoutSeconds,omitempty"`
	ResumeUploadID     string `json:"resumeUploadId,omitempty"`
}

// UploadResult summarizes a completed or deduplicated upload.
type UploadResult struct {
	FileID       int64  `json:"fileId"`
	Status       string `json:"status"`
	RejectReason string `json:"rejectReason,omitempty"`
	Duplicate    bool   `json:"duplicate,omitempty"`
	ExistingURL  string `json:"existingUrl,omitempty"`
	Message      string `json:"message,omitempty"`
}

// PreviewResult is returned by PreviewFile when a companion PDF is ready.
type PreviewResult struct {
	FileID     int64  `json:"fileId"`
	URL        string `json:"url"`
	Token      string `json:"token"`
	ExpiresAt  int64  `json:"expiresAt"`
	PublicPath string `json:"publicPath,omitempty"`
}

// ToggleFavoriteResult reports the resulting favorite state for fileID.
type ToggleFavoriteResult struct {
	FileID    int64 `json:"fileId"`
	Favorited bool  `json:"favorited"`
}

// Option configures Service.
type Option func(*Service)

// Service orchestrates client operations above apiclient/auth/store.
type Service struct {
	api   *apiclient.Client
	auth  *auth.Service
	store store.Store
	index *index.Service
	lib   *library.Service

	sleep       func(context.Context, time.Duration) error
	emit        func(UploadProgress)
	resumeMu    sync.Mutex
	resumeCache map[string]string // "<absPath>|<size>|<sha256>" -> upload_id
}

func WithSleep(fn func(context.Context, time.Duration) error) Option {
	return func(s *Service) { s.sleep = fn }
}

func withEmitter(fn func(UploadProgress)) Option {
	return func(s *Service) { s.emit = fn }
}

func WithLibrary(lib *library.Service) Option {
	return func(s *Service) { s.lib = lib }
}

// NewService constructs a Harness service.
func NewService(api *apiclient.Client, authSvc *auth.Service, st store.Store, idx *index.Service, opts ...Option) *Service {
	s := &Service{
		api:         api,
		auth:        authSvc,
		store:       st,
		index:       idx,
		sleep:       sleepWithContext,
		emit:        func(p UploadProgress) { _ = UploadProgressEvent.Broadcast(p) },
		resumeCache: make(map[string]string),
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ---- Auth ----

func (s *Service) Register(ctx context.Context, email, password, turnstileToken string) (*apiclient.RegisterResponse, error) {
	return s.auth.RegisterV2(ctx, email, password, turnstileToken)
}

func (s *Service) Verify(ctx context.Context, email, code string) error {
	return s.auth.VerifyV2(ctx, email, code)
}

func (s *Service) VerifyResend(ctx context.Context, email string) error {
	return s.auth.VerifyResendV2(ctx, email)
}

func (s *Service) Login(ctx context.Context, email, password, turnstileToken string) (auth.AuthState, error) {
	return s.auth.LoginV2(ctx, email, password, turnstileToken)
}

func (s *Service) Logout(ctx context.Context) error {
	return s.auth.LogoutV2(ctx)
}

func (s *Service) Refresh(ctx context.Context) (auth.AuthState, error) {
	tok, err := s.storeGetAccess()
	if err != nil {
		return auth.AuthState{}, err
	}
	if _, err := s.auth.RefreshV2(ctx, tok); err != nil {
		return auth.AuthState{}, err
	}
	return s.auth.StatusV2()
}

func (s *Service) GetSession(_ context.Context) (auth.AuthState, error) {
	return s.auth.StatusV2()
}

func (s *Service) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	return s.auth.ChangePasswordV2(ctx, oldPassword, newPassword)
}

func (s *Service) storeGetAccess() (string, error) {
	st, err := s.auth.StatusV2()
	if err != nil {
		return "", err
	}
	if st.Mode != "authenticated" {
		return "", auth.ErrNeedsLogin
	}
	return "", nil
}

// withAuthRetry runs fn once after EnsureFreshTokenV2; on 401 it forces one
// single-flight RefreshV2 and retries fn. On 429 it honors Retry-After up to 2 times.
func (s *Service) withAuthRetry(ctx context.Context, fn func() error) error {
	if s.auth != nil {
		if err := s.auth.EnsureFreshTokenV2(ctx); err != nil {
			return err
		}
	}
	refreshed := false
	rateRetries := 0
	for {
		err := fn()
		if err == nil {
			return nil
		}
		var apiErr *apiclient.APIError
		if errors.As(err, &apiErr) {
			if apiErr.StatusCode == 401 && !refreshed && s.auth != nil {
				refreshed = true
				if _, rerr := s.auth.RefreshV2(ctx, ""); rerr != nil {
					return rerr
				}
				continue
			}
			if apiErr.StatusCode == 429 && rateRetries < 2 {
				rateRetries++
				wait := time.Duration(apiErr.RetryAfter) * time.Second
				if wait <= 0 {
					wait = time.Second
				}
				if serr := s.sleep(ctx, wait); serr != nil {
					return serr
				}
				continue
			}
		}
		return err
	}
}

// ---- Catalog / Index ----

func (s *Service) GetFileList(ctx context.Context, forceRefresh bool) ([]store.FsNode, error) {
	if forceRefresh && s.index != nil {
		if err := s.index.Refresh(ctx); err != nil {
			return nil, err
		}
	} else if s.store != nil && s.index != nil {
		if n, err := s.store.CountIndexedNodes(ctx); err == nil && n == 0 {
			_ = s.index.Refresh(ctx)
		}
	}
	if s.store == nil {
		return nil, errors.New("harness: no local store")
	}
	return s.store.ListAllNodes(ctx)
}

// ---- Uploads ----

func (s *Service) UploadFile(ctx context.Context, localPath string, opts UploadOptions) (*UploadResult, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	absPath, err := filepath.Abs(localPath)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("harness: stat %s: %w", absPath, err)
	}
	if info.IsDir() || info.Size() <= 0 {
		return nil, errors.New("harness: upload requires a non-empty regular file")
	}
	filename := strings.TrimSpace(opts.Filename)
	if filename == "" {
		filename = filepath.Base(absPath)
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(filename), "."))
	if ext == "" {
		return nil, errors.New("harness: file extension is required")
	}

	s.emit(UploadProgress{SessionKey: absPath, Filename: filename, TotalBytes: info.Size(), Phase: "hashing"})
	digestHex, err := hashFileSHA256(absPath)
	if err != nil {
		return nil, err
	}

	cacheKey := fmt.Sprintf("%s|%d|%s", absPath, info.Size(), digestHex)
	uploadID := strings.TrimSpace(opts.ResumeUploadID)
	if uploadID == "" {
		s.resumeMu.Lock()
		uploadID = s.resumeCache[cacheKey]
		s.resumeMu.Unlock()
	}

	var chunkSize int64 = DefaultChunkSize
	totalChunks := int((info.Size()-1)/chunkSize + 1)
	received := make(map[int]bool)

	if uploadID != "" {
		var st *apiclient.UploadSessionStatus
		err := s.withAuthRetry(ctx, func() error {
			var e error
			st, e = s.api.GetUpload(ctx, uploadID)
			return e
		})
		if err == nil && st != nil && st.TotalChunks == totalChunks {
			for _, idx := range st.ReceivedChunks {
				received[idx] = true
			}
		} else {
			uploadID = ""
		}
	}

	if uploadID == "" {
		var created *apiclient.CreateUploadResponse
		if err := s.withAuthRetry(ctx, func() error {
			var e error
			created, e = s.api.CreateUpload(ctx, filename, info.Size(), ext)
			return e
		}); err != nil {
			return nil, err
		}
		uploadID = created.UploadID
		if created.ChunkSize > 0 {
			chunkSize = created.ChunkSize
			totalChunks = int((info.Size()-1)/chunkSize + 1)
		}
		s.resumeMu.Lock()
		s.resumeCache[cacheKey] = uploadID
		s.resumeMu.Unlock()
	}

	// Calculate already-uploaded bytes for resumed progress reporting.
	var uploadedBytes atomic.Int64
	var completedChunks atomic.Int32
	pending := make([]int, 0, totalChunks)
	for i := 0; i < totalChunks; i++ {
		cLen := chunkLen(info.Size(), chunkSize, i)
		if received[i] {
			uploadedBytes.Add(cLen)
			completedChunks.Add(1)
		} else {
			pending = append(pending, i)
		}
	}

	s.emit(UploadProgress{
		SessionKey:    absPath,
		UploadID:      uploadID,
		Filename:      filename,
		UploadedBytes: uploadedBytes.Load(),
		TotalBytes:    info.Size(),
		Completed:     int(completedChunks.Load()),
		TotalChunks:   totalChunks,
		Phase:         "uploading",
	})

	workers := opts.Concurrency
	if workers <= 0 {
		workers = 3
	}
	if workers > len(pending) && len(pending) > 0 {
		workers = len(pending)
	}
	if len(pending) > 0 {
		f, err := os.Open(absPath)
		if err != nil {
			return nil, err
		}
		defer f.Close()

		jobs := make(chan int, len(pending))
		for _, idx := range pending {
			jobs <- idx
		}
		close(jobs)

		uploadCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		var firstErr error
		var errOnce sync.Once
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					if uploadCtx.Err() != nil {
						return
					}
					cLen := chunkLen(info.Size(), chunkSize, idx)
					buf := make([]byte, cLen)
					if _, rerr := f.ReadAt(buf, int64(idx)*chunkSize); rerr != nil && !errors.Is(rerr, io.EOF) {
						errOnce.Do(func() { firstErr = rerr; cancel() })
						return
					}
					if cerr := s.withAuthRetry(uploadCtx, func() error {
						_, e := s.api.PutUploadChunk(uploadCtx, uploadID, idx, buf)
						return e
					}); cerr != nil {
						errOnce.Do(func() { firstErr = cerr; cancel() })
						return
					}
					newBytes := uploadedBytes.Add(cLen)
					newCount := int(completedChunks.Add(1))
					s.emit(UploadProgress{
						SessionKey:    absPath,
						UploadID:      uploadID,
						Filename:      filename,
						UploadedBytes: newBytes,
						TotalBytes:    info.Size(),
						Completed:     newCount,
						TotalChunks:   totalChunks,
						Phase:         "uploading",
					})
				}
			}()
		}
		wg.Wait()
		if firstErr != nil {
			return nil, firstErr
		}
	}

	s.emit(UploadProgress{
		SessionKey:    absPath,
		UploadID:      uploadID,
		Filename:      filename,
		UploadedBytes: info.Size(),
		TotalBytes:    info.Size(),
		Completed:     totalChunks,
		TotalChunks:   totalChunks,
		Phase:         "completing",
	})

	var completed *apiclient.CompleteUploadResponse
	err = s.withAuthRetry(ctx, func() error {
		var e error
		completed, e = s.api.CompleteUpload(ctx, uploadID, digestHex)
		return e
	})
	if err != nil {
		var apiErr *apiclient.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 409 && apiErr.IsCode("duplicate_content") {
			s.clearResumeKey(cacheKey)
			s.emit(UploadProgress{SessionKey: absPath, UploadID: uploadID, Filename: filename, UploadedBytes: info.Size(), TotalBytes: info.Size(), Completed: totalChunks, TotalChunks: totalChunks, Phase: "done"})
			return &UploadResult{
				FileID:      apiErr.ExistingFileID,
				Status:      "duplicate",
				Duplicate:   true,
				ExistingURL: apiErr.ExistingURL,
				Message:     apiErr.Message,
			}, nil
		}
		return nil, err
	}
	s.clearResumeKey(cacheKey)

	pollTimeout := time.Duration(opts.PollTimeoutSeconds) * time.Second
	if pollTimeout <= 0 {
		pollTimeout = 30 * time.Second
	}
	pollInterval := time.Duration(opts.PollIntervalMs) * time.Millisecond
	if pollInterval <= 0 {
		pollInterval = 1500 * time.Millisecond
	}

	s.emit(UploadProgress{
		SessionKey:    absPath,
		UploadID:      uploadID,
		Filename:      filename,
		UploadedBytes: info.Size(),
		TotalBytes:    info.Size(),
		Completed:     totalChunks,
		TotalChunks:   totalChunks,
		Phase:         "polling",
	})

	result := &UploadResult{FileID: completed.FileID, Status: completed.Status}
	deadline := time.Now().Add(pollTimeout)
	for time.Now().Before(deadline) {
		mine, merr := s.GetMyUploads(ctx, 1, 50)
		if merr == nil && mine != nil {
			for _, item := range mine.Items {
				if item.FileID == completed.FileID {
					result.Status = item.Status
					result.RejectReason = item.RejectReason
					if item.Status != "pending" {
						s.emit(UploadProgress{SessionKey: absPath, UploadID: uploadID, Filename: filename, UploadedBytes: info.Size(), TotalBytes: info.Size(), Completed: totalChunks, TotalChunks: totalChunks, Phase: "done"})
						return result, nil
					}
					break
				}
			}
		}
		if serr := s.sleep(ctx, pollInterval); serr != nil {
			return result, nil
		}
	}
	s.emit(UploadProgress{SessionKey: absPath, UploadID: uploadID, Filename: filename, UploadedBytes: info.Size(), TotalBytes: info.Size(), Completed: totalChunks, TotalChunks: totalChunks, Phase: "done"})
	return result, nil
}

func (s *Service) clearResumeKey(key string) {
	s.resumeMu.Lock()
	delete(s.resumeCache, key)
	s.resumeMu.Unlock()
}

func chunkLen(totalSize, chunkSize int64, idx int) int64 {
	start := int64(idx) * chunkSize
	rem := totalSize - start
	if rem > chunkSize {
		return chunkSize
	}
	return rem
}

func hashFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Service) GetMyUploads(ctx context.Context, page, pageSize int) (*apiclient.OwnUploadsResponse, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	var out *apiclient.OwnUploadsResponse
	err := s.withAuthRetry(ctx, func() error {
		var e error
		out, e = s.api.ListOwnUploads(ctx, page, pageSize)
		return e
	})
	return out, err
}

// ---- Interactions (S4) ----

func (s *Service) ShareFile(ctx context.Context, fileID int64, ttlMinutes int64) (*apiclient.CapabilityResponse, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	var ttlPtr *int64
	if ttlMinutes > 0 {
		ttlPtr = &ttlMinutes
	}
	var out *apiclient.CapabilityResponse
	err := s.withAuthRetry(ctx, func() error {
		var e error
		out, e = s.api.ShareFile(ctx, fileID, ttlPtr)
		return e
	})
	return out, err
}

func (s *Service) ReportFile(ctx context.Context, fileID int64, reason string) (*apiclient.ReportResponse, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	var out *apiclient.ReportResponse
	err := s.withAuthRetry(ctx, func() error {
		var e error
		out, e = s.api.ReportFile(ctx, fileID, reason)
		return e
	})
	return out, err
}

func (s *Service) PreviewFile(ctx context.Context, fileID int64) (*PreviewResult, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	if fileID <= 0 {
		return nil, errors.New("harness: invalid file_id")
	}
	var publicPath string
	if s.store != nil {
		if node, err := s.store.GetNodeByFileID(ctx, fileID); err == nil {
			if !node.CompanionHas {
				return nil, ErrNoCompanionPDF
			}
			publicPath = node.CompanionPublicPath
		}
	}
	capResp, err := s.api.RequestPreviewToken(ctx, fileID, nil)
	if err != nil {
		return nil, err
	}
	return &PreviewResult{
		FileID:     fileID,
		URL:        capResp.URL,
		Token:      capResp.Token,
		ExpiresAt:  capResp.ExpiresAt,
		PublicPath: publicPath,
	}, nil
}

func (s *Service) ToggleFavorite(ctx context.Context, fileID int64) (*ToggleFavoriteResult, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	if fileID <= 0 {
		return nil, errors.New("harness: invalid file_id")
	}
	favs, err := s.GetFavorites(ctx, 1, 100)
	if err != nil {
		return nil, err
	}
	already := false
	for _, it := range favs.Items {
		if it.ID == fileID {
			already = true
			break
		}
	}
	if already {
		if err := s.withAuthRetry(ctx, func() error { return s.api.RemoveFavorite(ctx, fileID) }); err != nil {
			return nil, err
		}
	} else {
		if err := s.withAuthRetry(ctx, func() error {
			_, e := s.api.AddFavorite(ctx, fileID)
			return e
		}); err != nil {
			return nil, err
		}
	}
	// Best-effort local SQLite favorite sync.
	if s.lib != nil && s.store != nil {
		if node, err := s.store.GetNodeByFileID(ctx, fileID); err == nil {
			isFavNow, _ := s.lib.IsFavorite(node.Path)
			if isFavNow == already {
				_, _ = s.lib.ToggleFavorite(node.Path, node.Name, node.IsDir, node.Subject, node.Size)
			}
		}
	}
	return &ToggleFavoriteResult{FileID: fileID, Favorited: !already}, nil
}

func (s *Service) GetFavorites(ctx context.Context, page, pageSize int) (*apiclient.FavoritesResponse, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	var out *apiclient.FavoritesResponse
	err := s.withAuthRetry(ctx, func() error {
		var e error
		out, e = s.api.ListFavorites(ctx, page, pageSize)
		return e
	})
	return out, err
}

func (s *Service) CreateCollection(ctx context.Context, title string) (*apiclient.CreateCollectionResponse, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	var out *apiclient.CreateCollectionResponse
	err := s.withAuthRetry(ctx, func() error {
		var e error
		out, e = s.api.CreateCollection(ctx, title)
		return e
	})
	return out, err
}

func (s *Service) AddCollectionItem(ctx context.Context, collectionID, fileID int64) error {
	if s.api == nil {
		return errors.New("harness: apiclient not configured")
	}
	return s.withAuthRetry(ctx, func() error {
		return s.api.AddCollectionItem(ctx, collectionID, fileID)
	})
}

func (s *Service) GetCollections(ctx context.Context, page, pageSize int) (*apiclient.CollectionsResponse, error) {
	if s.api == nil {
		return nil, errors.New("harness: apiclient not configured")
	}
	var out *apiclient.CollectionsResponse
	err := s.withAuthRetry(ctx, func() error {
		var e error
		out, e = s.api.ListMyCollections(ctx, page, pageSize)
		return e
	})
	return out, err
}

func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	return s.api.ForgotPassword(ctx, email)
}

func (s *Service) ResetPassword(ctx context.Context, email, code, password string) error {
	return s.api.ResetPassword(ctx, email, code, password)
}
