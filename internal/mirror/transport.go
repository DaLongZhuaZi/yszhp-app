package mirror

import (
	"context"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// downloadAttempt runs one attempt for a task: try each node in order
// until one serves the file. Returns nil on completion (the completed row
// is persisted here), errPaused/errCanceled when Pause/Cancel cut it
// short, or an error (wrapping errRetryable) when all nodes failed.
//
// Status handling (design prep §3):
//   - 206: Content-Range start must equal the .part offset, else drop
//     .part and restart from 0.
//   - 200: server ignores Range; truncate .part and write from 0.
//   - 416: .part already holds the whole file (size matches) -> promote
//     to finished; otherwise drop .part and retry.
//   - 403/5xx (and transport errors): try the next node.
//   - 404: try the next node too, but remember it — when every node
//     answers 404 the attempt returns errNotFound (terminal, no
//     retry backoff) instead of errRetryable.
func (s *Service) downloadAttempt(t *DownloadTask) error {
	ctx, cancel, done := s.registerAttempt(t.ID, context.Background())
	defer done()
	defer cancel()

	var lastErr error
	// allNotFound stays true only when every node answered 404: the
	// file was taken down or never existed, so there is nothing a
	// retry could fix (S1 1-5). Any other failure (403, 5xx,
	// transport error) clears it and the attempt stays retryable.
	allNotFound := true
	// Snapshot the node order: SetPreferredNode may reorder it while
	// an attempt is starting; the attempt keeps one consistent order.
	nodes := s.nodeOrder()
	if generatedPreviewID(t) > 0 {
		nodes = []string{s.gatewayNode}
	}
	for _, node := range nodes {
		err := s.tryNode(ctx, t, node)
		switch {
		case err == nil:
			return nil
		case errors.Is(err, errPaused) || errors.Is(err, errCanceled):
			return err
		case errors.Is(err, errNodeFailed):
			if s.gatewayNode != "" && strings.TrimSuffix(node, "/") == s.gatewayNode && errors.Is(err, errNotFound) {
				// Gateway 404 is terminal: do not fall back to direct mirror nodes.
				return fmt.Errorf("%w: %v", errNotFound, err)
			}
			if !errors.Is(err, errNotFound) {
				allNotFound = false
			}
			// Try the next node; remember the failure for the message.
			lastErr = err
			continue
		default:
			allNotFound = false
			lastErr = err
			continue
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no nodes configured")
	}
	if allNotFound {
		// Terminal: no backoff retries, no requeue. runTask fails
		// the task at once with the taken-down message.
		return fmt.Errorf("%w: %v", errNotFound, lastErr)
	}
	return fmt.Errorf("%w: %v", errRetryable, lastErr)
}

// errNodeFailed marks one node as unusable for this attempt (HTTP error
// status or transport failure); the caller moves to the next node.
var errNodeFailed = errors.New("mirror: node failed")

// errNotFound marks a 404 answer: the file does not exist on that
// node. When every node in the chain answers 404, downloadAttempt
// returns this (not errRetryable) so the task fails at once instead
// of burning the 1s/3s/9s retry backoff.
var errNotFound = errors.New("mirror: file not found (404)")

// NotFoundMessage is the user-facing failure message for a task that
// ended on all-node 404. downloads.ts shows the task ErrorMessage
// verbatim next to the failed status, so this wording is what the
// user reads — not the generic download-failure text.
const NotFoundMessage = "文件已下架或不存在（可能被举报下架）"

// tryNode performs a single-node download: at most two requests per node
// (one restart after a Content-Range mismatch / 416-with-bad-part).
func (s *Service) tryNode(ctx context.Context, t *DownloadTask, node string) error {
	for restart := 0; restart < 2; restart++ {
		offset, err := partSize(t.PartPath)
		if err != nil {
			offset = 0
		}
		t.ActiveMirror = node
		resp, err := s.doRequest(ctx, t, node, offset)
		if err != nil {
			if errors.Is(err, errPaused) || errors.Is(err, errCanceled) {
				return err
			}
			return fmt.Errorf("%w: %s: %w", errNodeFailed, node, err)
		}
		outcome, err := s.handleResponse(ctx, t, node, resp, offset)
		switch outcome {
		case outcomeDone:
			return nil
		case outcomeNodeFailed:
			// %w on err keeps inner sentinels (e.g. errNotFound
			// for a 404) visible to downloadAttempt via errors.Is.
			return fmt.Errorf("%w: %s: %w", errNodeFailed, node, err)
		case outcomeRestart:
			continue // re-request on the same node (offset reset to 0)
		case outcomePaused:
			return errPaused
		case outcomeCanceled:
			return errCanceled
		}
	}
	return fmt.Errorf("%w: %s: too many restarts", errNodeFailed, node)
}

type responseOutcome int

const (
	outcomeDone responseOutcome = iota
	outcomeNodeFailed
	outcomeRestart
	outcomePaused
	outcomeCanceled
)

func generatedPreviewID(t *DownloadTask) int64 {
	parts := strings.Split(t.RemotePath, "/")
	if t.Tier != "preview" || len(parts) != 5 || strings.Join(parts[:3], "/") != "dl/community/_preview" || !strings.HasSuffix(parts[4], ".pdf") {
		return 0
	}
	id, _ := strconv.ParseInt(parts[3], 10, 64)
	version, _ := strconv.ParseInt(strings.TrimSuffix(parts[4], ".pdf"), 10, 64)
	if version > 0 && id > 0 {
		return id
	}
	return 0
}

// doRequest builds one mirror request: X-App-Key when configured (never
// Referer), Range + If-Range when resuming.
func (s *Service) doRequest(ctx context.Context, t *DownloadTask, node string, offset int64) (*http.Response, error) {
	reqPath := t.RemotePath
	if s.sourceLookup != nil && s.sourceLookup(t.RemotePath) == "community" && !strings.HasPrefix(reqPath, "community/") {
		reqPath = "community/" + reqPath
	}
	target := mirrorURL(node, reqPath)
	if previewID := generatedPreviewID(t); previewID > 0 {
		if s.previewURL == nil {
			return nil, errors.New("preview service unavailable")
		}
		value, err := s.previewURL(ctx, previewID)
		if err != nil {
			return nil, err
		}
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Host != "api.superterra.online:7443" ||
			u.Path != "/"+t.RemotePath || u.Query().Get("token") == "" {
			return nil, errors.New("preview capability does not match the file")
		}
		target = u.String()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	if s.appKey != "" && generatedPreviewID(t) == 0 {
		req.Header.Set("X-App-Key", s.appKey)
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		if t.ETag != "" {
			req.Header.Set("If-Range", t.ETag)
		}
	}
	client := s.http
	if generatedPreviewID(t) > 0 {
		// Do not forward capability tokens on redirects or include them in errors.
		copy := *client
		copy.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
		client = &copy
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, s.contextErr(t.ID)
		}
		if generatedPreviewID(t) > 0 {
			return nil, errors.New("preview download request failed")
		}
		return nil, err
	}
	return resp, nil
}

// contextErr maps a canceled attempt context to the pause/cancel reason
// recorded by Pause/Cancel (default: paused, since a bare context cancel
// only ever comes from those two).
func (s *Service) contextErr(taskID string) error {
	if kind := s.cancelKindOf(taskID); kind != nil {
		return kind
	}
	return errPaused
}

// handleResponse dispatches on the status code and streams the body when
// the server is serving the file. It closes resp.Body in all paths.
func (s *Service) handleResponse(ctx context.Context, t *DownloadTask, node string, resp *http.Response, offset int64) (responseOutcome, error) {
	defer resp.Body.Close()

	// Wait for the previous response to release the part file before
	// truncating, appending or renaming it. Do not serialize HTTP itself.
	guard := &s.fileLocks[crc32.ChecksumIEEE([]byte(t.PartPath))%uint32(len(s.fileLocks))]
	guard.Lock()
	defer guard.Unlock()
	if ctx.Err() != nil {
		return s.outcomeForCanceled(t), s.contextErr(t.ID)
	}
	if offset > 0 && (resp.StatusCode == http.StatusPartialContent || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable) {
		if current, _ := partSize(t.PartPath); current != offset {
			return outcomeRestart, nil
		}
	}

	// Remember the ETag for If-Range on the next resume.
	if etag := resp.Header.Get("ETag"); etag != "" {
		t.ETag = etag
	}

	switch resp.StatusCode {
	case http.StatusPartialContent: // 206
		start, total, err := parseContentRange(resp.Header.Get("Content-Range"))
		if err != nil {
			return outcomeNodeFailed, fmt.Errorf("bad Content-Range %q: %v", resp.Header.Get("Content-Range"), err)
		}
		if start != offset {
			// Server resumed from somewhere else: drop .part, restart.
			_ = os.Remove(t.PartPath)
			t.DownloadedBytes = 0
			return outcomeRestart, nil
		}
		if total > 0 {
			t.ExpectedSize = total
		} else if resp.ContentLength > 0 {
			t.ExpectedSize = offset + resp.ContentLength
		}
		return s.streamBody(ctx, t, resp.Body, offset, false)
	case http.StatusOK: // 200: no Range support (or full re-fetch); restart from 0.
		t.DownloadedBytes = 0
		if resp.ContentLength > 0 {
			t.ExpectedSize = resp.ContentLength
		}
		return s.streamBody(ctx, t, resp.Body, 0, true)
	case http.StatusRequestedRangeNotSatisfiable: // 416
		if offset > 0 && t.ExpectedSize > 0 && offset == t.ExpectedSize {
			// Already fully downloaded: promote .part to the finished file.
			return s.promotePart(t)
		}
		_ = os.Remove(t.PartPath)
		t.DownloadedBytes = 0
		return outcomeRestart, nil
	case http.StatusForbidden:
		return outcomeNodeFailed, fmt.Errorf("HTTP %d from %s", resp.StatusCode, node)
	case http.StatusNotFound:
		// 404 is tracked separately (errNotFound): when every node
		// answers 404 the file is gone and the task must fail at
		// once instead of retrying (see downloadAttempt).
		return outcomeNodeFailed, fmt.Errorf("%w: HTTP 404 from %s", errNotFound, node)
	default:
		if resp.StatusCode >= 500 {
			return outcomeNodeFailed, fmt.Errorf("HTTP %d from %s", resp.StatusCode, node)
		}
		return outcomeNodeFailed, fmt.Errorf("unexpected HTTP %d from %s", resp.StatusCode, node)
	}
}

// streamBody appends resp body to .part (truncating first when truncate
// is set), throttles progress (250ms) and persists progress on the same
// cadence. Returns outcomeDone on a clean EOF, outcomePaused/Canceled
// when the attempt context ends.
func (s *Service) streamBody(ctx context.Context, t *DownloadTask, body io.Reader, offset int64, truncate bool) (responseOutcome, error) {
	if err := os.MkdirAll(filepath.Dir(t.LocalPath), 0o755); err != nil {
		return outcomeNodeFailed, fmt.Errorf("mkdir download dir: %w", err)
	}
	flag := os.O_CREATE | os.O_WRONLY
	if truncate {
		flag |= os.O_TRUNC
	} else {
		flag |= os.O_APPEND
	}
	f, err := os.OpenFile(t.PartPath, flag, 0o644)
	if err != nil {
		return outcomeNodeFailed, fmt.Errorf("open .part: %w", err)
	}
	defer f.Close()

	if truncate {
		offset = 0
	}
	t.DownloadedBytes = offset
	s.emitProgress(t, true) // first frame immediately (seq 1)

	buf := make([]byte, 32*1024)
	for {
		select {
		case <-ctx.Done():
			return s.outcomeForCanceled(t), s.contextErr(t.ID)
		default:
		}
		n, rerr := body.Read(buf)
		if ctx.Err() != nil {
			return s.outcomeForCanceled(t), s.contextErr(t.ID)
		}
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return outcomeNodeFailed, fmt.Errorf("write .part: %w", werr)
			}
			t.DownloadedBytes += int64(n)
			// Persist progress on the same 250ms cadence as the event:
			// emitProgress reports whether a frame actually went out.
			if s.emitProgress(t, false) {
				s.persistProgress(t)
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				if err := f.Sync(); err != nil {
					return outcomeNodeFailed, fmt.Errorf("sync .part: %w", err)
				}
				// Close before promoting: finishDownload renames
				// .part onto the final path, and on Windows a
				// rename of an open file fails ("The process
				// cannot access the file because it is being
				// used by another process"), so every download
				// that reached EOF failed to complete there.
				// The deferred f.Close below then runs a second
				// time; that close is a harmless no-op.
				if err := f.Close(); err != nil {
					return outcomeNodeFailed, fmt.Errorf("close .part: %w", err)
				}
				// Finished: promote .part to the final file.
				if err := s.finishDownload(t); err != nil {
					return outcomeNodeFailed, err
				}
				return outcomeDone, nil
			}
			if ctx.Err() != nil {
				return s.outcomeForCanceled(t), s.contextErr(t.ID)
			}
			return outcomeNodeFailed, fmt.Errorf("read body: %w", rerr)
		}
	}
}

// outcomeForCanceled maps the recorded cancel kind to its outcome.
func (s *Service) outcomeForCanceled(t *DownloadTask) responseOutcome {
	if kind := s.cancelKindOf(t.ID); errors.Is(kind, errCanceled) {
		return outcomeCanceled
	}
	return outcomePaused
}

// promotePart renames .part to the final path and persists the completed
// row (used by the 416-already-complete path).
func (s *Service) promotePart(t *DownloadTask) (responseOutcome, error) {
	if err := s.finishDownload(t); err != nil {
		return outcomeNodeFailed, err
	}
	return outcomeDone, nil
}

// finishDownload renames .part to the final file (fsyncing the directory
// entry is best-effort) and persists status completed with a final
// progress frame. The caller must have closed the .part handle first:
// on Windows a rename of an open file fails.
func (s *Service) finishDownload(t *DownloadTask) error {
	if err := os.MkdirAll(filepath.Dir(t.LocalPath), 0o755); err != nil {
		return fmt.Errorf("mkdir download dir: %w", err)
	}
	// Windows also refuses to rename over an existing file: a
	// re-download of an already-completed file must clear the old
	// target first. The target is never open here (the .part handle
	// was closed by the caller, and the 416 path never opened it).
	if _, err := os.Stat(t.LocalPath); err == nil {
		if err := os.Remove(t.LocalPath); err != nil {
			return fmt.Errorf("promote .part: remove existing %s: %w", t.LocalPath, err)
		}
	}
	if err := os.Rename(t.PartPath, t.LocalPath); err != nil {
		return fmt.Errorf("promote .part: %w", err)
	}
	if size, err := partSize(t.LocalPath); err == nil {
		t.DownloadedBytes = size
		if t.ExpectedSize == 0 {
			t.ExpectedSize = size
		}
	}
	t.Status = StatusCompleted
	t.UpdatedAt = time.Now().UnixMilli()
	s.stateMu.Lock()
	err := s.tasks.Update(context.Background(), t)
	s.stateMu.Unlock()
	if err != nil {
		return fmt.Errorf("persist completed: %w", err)
	}
	s.emitProgress(t, true)
	return nil
}

// parseContentRange parses "bytes <start>-<end>/<total>" (total may be
// "*"). Returns start, total (0 when "*"/unparsable total).
func parseContentRange(h string) (start, total int64, err error) {
	h = strings.TrimSpace(h)
	if !strings.HasPrefix(h, "bytes ") {
		return 0, 0, fmt.Errorf("not a bytes range: %q", h)
	}
	rest := strings.TrimPrefix(h, "bytes ")
	slash := strings.IndexByte(rest, '/')
	if slash < 0 {
		return 0, 0, fmt.Errorf("no / in Content-Range: %q", h)
	}
	rangePart, totalPart := rest[:slash], rest[slash+1:]
	dash := strings.IndexByte(rangePart, '-')
	if dash < 0 {
		return 0, 0, fmt.Errorf("no - in Content-Range: %q", h)
	}
	start, err = strconv.ParseInt(rangePart[:dash], 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("bad start in Content-Range %q: %w", h, err)
	}
	if totalPart != "*" {
		total, err = strconv.ParseInt(totalPart, 10, 64)
		if err != nil {
			return 0, 0, fmt.Errorf("bad total in Content-Range %q: %w", h, err)
		}
	}
	return start, total, nil
}

// defaultHTTPClient is the production client: environment proxy, 30s
// dial + TLS handshake, 30s response-header timeout, no overall timeout
// (large files stream for a long time; Pause/Cancel stop them via ctx).
func defaultHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
		},
	}
}
