package apiclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// mockServer serves canned responses per method+path and records the
// last request it saw (headers + decoded JSON body) for assertions.
// Credentials below are test-only fakes, never real values.
func mockServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *Client) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv, NewClient(WithBaseURL(srv.URL))
}

func readJSONBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("body is not JSON (%q): %v", raw, err)
	}
	return body
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, v any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}

func TestRegisterSuccess(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/register" {
			t.Errorf("request = %s %s, want POST /auth/register", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("register must not send Authorization, got %q", got)
		}
		body := readJSONBody(t, r)
		if body["email"] != "a@example.com" || body["password"] != "test-pass-123" {
			t.Errorf("register body = %v", body)
		}
		writeJSON(t, w, http.StatusCreated, map[string]any{
			"user_id": "u-1", "email_verification_required": true,
		})
	})
	out, err := c.Register(context.Background(), "a@example.com", "test-pass-123")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if out.UserID != "u-1" || !out.EmailVerificationRequired {
		t.Fatalf("Register response = %+v", out)
	}
}

func TestRegisterConflictParsesErrorBody(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusConflict, map[string]any{
			"error": "email_exists", "message": "该邮箱已被注册",
		})
	})
	_, err := c.Register(context.Background(), "a@example.com", "test-pass-123")
	if err == nil {
		t.Fatal("Register must fail on 409")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.StatusCode != 409 || apiErr.Code != "email_exists" || apiErr.Message != "该邮箱已被注册" {
		t.Fatalf("APIError = %+v", apiErr)
	}
	if !apiErr.IsCode("email_exists") {
		t.Error("IsCode(email_exists) must be true")
	}
}

func TestLoginSuccess(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/auth/login" {
			t.Errorf("request = %s %s, want POST /auth/login", r.Method, r.URL.Path)
		}
		body := readJSONBody(t, r)
		if body["email"] != "a@example.com" || body["password"] != "test-pass-123" {
			t.Errorf("login body = %v", body)
		}
		writeJSON(t, w, http.StatusOK, map[string]any{
			"token": "tok-abc", "expires_in": 7200, "refresh_token": "ref-xyz",
		})
	})
	out, err := c.Login(context.Background(), "a@example.com", "test-pass-123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if out.Token != "tok-abc" || out.ExpiresIn != 7200 || out.RefreshToken != "ref-xyz" {
		t.Fatalf("Login response = %+v", out)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusUnauthorized, map[string]any{
			"error": "invalid_request", "message": "密码错误",
		})
	})
	_, err := c.Login(context.Background(), "a@example.com", "wrong-pass")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.StatusCode != 401 || apiErr.Code != "invalid_request" {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestCreateUploadSuccessSendsBearer(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/uploads" {
			t.Errorf("request = %s %s, want POST /uploads", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok-abc" {
			t.Errorf("Authorization = %q, want %q", got, "Bearer tok-abc")
		}
		body := readJSONBody(t, r)
		if body["filename"] != "高等数学.pdf" || body["ext"] != "pdf" {
			t.Errorf("upload body = %v", body)
		}
		if body["size"] != float64(380042) {
			t.Errorf("upload size = %v, want 380042", body["size"])
		}
		writeJSON(t, w, http.StatusCreated, map[string]any{
			"upload_id": "up-1", "chunk_size": 4194304,
		})
	})
	c.SetJWT("tok-abc")
	out, err := c.CreateUpload(context.Background(), "高等数学.pdf", 380042, ".PDF")
	if err != nil {
		t.Fatalf("CreateUpload: %v", err)
	}
	if out.UploadID != "up-1" || out.ChunkSize != 4194304 {
		t.Fatalf("CreateUpload response = %+v", out)
	}
}

func TestCreateUploadRequiresLogin(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("CreateUpload without a token must not send a request")
	})
	if _, err := c.CreateUpload(context.Background(), "x.pdf", 100, "pdf"); err == nil {
		t.Fatal("CreateUpload without JWT must fail client-side")
	}
}

func TestCreateUploadEmailUnverified(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, http.StatusForbidden, map[string]any{
			"error": "email_unverified", "message": "请先验证邮箱",
		})
	})
	c.SetJWT("tok-abc")
	_, err := c.CreateUpload(context.Background(), "x.pdf", 100, "pdf")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || !apiErr.IsCode("email_unverified") {
		t.Fatalf("error = %v, want email_unverified APIError", err)
	}
}

func TestAppKeyAuthSendsHeader(t *testing.T) {
	// The S4 preview-token endpoint uses X-App-Key; verify the
	// plumbing now through do() so S4 only has to add the method.
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-App-Key"); got != "test-fake-key" {
			t.Errorf("X-App-Key = %q, want %q", got, "test-fake-key")
		}
		writeJSON(t, w, http.StatusOK, map[string]any{"ok": true})
	})
	c.appKey = "test-fake-key"
	var out map[string]any
	if err := c.do(context.Background(), http.MethodGet, "/ping", nil, authAppKey, &out); err != nil {
		t.Fatalf("do with app key: %v", err)
	}
}

func TestNonJSONErrorBodyFallsBackToRaw(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	})
	_, err := c.Login(context.Background(), "a@example.com", "test-pass-123")
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T %v, want *APIError", err, err)
	}
	if apiErr.StatusCode != 500 || apiErr.Code != "" || !strings.Contains(apiErr.Message, "boom") {
		t.Fatalf("APIError = %+v", apiErr)
	}
}

func TestClientValidationRejectsEmptyInput(t *testing.T) {
	c := NewClient()
	if _, err := c.Register(context.Background(), "", "x"); err == nil {
		t.Error("Register with empty email must fail")
	}
	if _, err := c.Login(context.Background(), "a@example.com", ""); err == nil {
		t.Error("Login with empty password must fail")
	}
	c.SetJWT("tok")
	if _, err := c.CreateUpload(context.Background(), "", 100, "pdf"); err == nil {
		t.Error("CreateUpload with empty filename must fail")
	}
	if _, err := c.CreateUpload(context.Background(), "x.pdf", 0, "pdf"); err == nil {
		t.Error("CreateUpload with size 0 must fail")
	}
	if _, err := c.CreateUpload(context.Background(), "x.pdf", 100, ""); err == nil {
		t.Error("CreateUpload with empty ext must fail")
	}
}

func TestDefaultBaseURLIsUnifiedGateway(t *testing.T) {
	if DefaultBaseURL != "https://api.superterra.online:7443/api/v1" {
		t.Fatalf("DefaultBaseURL = %q, want unified gateway", DefaultBaseURL)
	}
}

func TestRetryAfterAndDuplicateContentParsing(t *testing.T) {
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/uploads":
			w.Header().Set("Retry-After", "42")
			writeJSON(t, w, http.StatusTooManyRequests, map[string]any{
				"error": "rate_limited", "message": "请求过于频繁",
			})
		case "/uploads/up-1/complete":
			writeJSON(t, w, http.StatusConflict, map[string]any{
				"error":            "duplicate_content",
				"message":          "相同内容已发布",
				"existing_file_id": 88,
				"existing_url":     "/api/v1/files/88",
			})
		}
	})
	c.SetJWT("tok")
	_, err := c.CreateUpload(context.Background(), "a.pdf", 10, "pdf")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 429 || apiErr.RetryAfter != 42 {
		t.Fatalf("429 error = %+v, want RetryAfter=42", apiErr)
	}
	_, err = c.CompleteUpload(context.Background(), "up-1", strings.Repeat("a", 64))
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 409 || apiErr.ExistingFileID != 88 || apiErr.ExistingURL != "/api/v1/files/88" {
		t.Fatalf("409 error = %+v, want existing_file_id=88", apiErr)
	}
}

func TestExtendedAPIEndpoints(t *testing.T) {
	ctx := context.Background()
	_, c := mockServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/auth/register":
			writeJSON(t, w, http.StatusCreated, map[string]any{"user_id": 42, "email_verification_required": true})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/verify":
			writeJSON(t, w, http.StatusOK, map[string]bool{"verified": true})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/verify-resend":
			writeJSON(t, w, http.StatusOK, map[string]bool{"ok": true})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/refresh":
			writeJSON(t, w, http.StatusOK, map[string]any{"token": "tok-2", "expires_in": 7200, "refresh_token": "ref-2"})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/logout":
			writeJSON(t, w, http.StatusOK, map[string]bool{"ok": true})
		case r.Method == http.MethodPost && r.URL.Path == "/auth/change-password":
			writeJSON(t, w, http.StatusOK, map[string]bool{"ok": true})
		case r.Method == http.MethodGet && r.URL.Path == "/auth/me":
			writeJSON(t, w, http.StatusOK, map[string]any{"user_id": 42, "email": "u@test", "status": "active"})
		case r.Method == http.MethodPut && r.URL.Path == "/uploads/up-1/chunks/0":
			b, _ := io.ReadAll(r.Body)
			if string(b) != "chunk0" {
				t.Errorf("chunk body = %q", string(b))
			}
			writeJSON(t, w, http.StatusOK, map[string]int{"received": 1})
		case r.Method == http.MethodGet && r.URL.Path == "/uploads/up-1":
			writeJSON(t, w, http.StatusOK, map[string]any{"received_chunks": []int{0}, "total_chunks": 2})
		case r.Method == http.MethodPost && r.URL.Path == "/uploads/up-1/complete":
			body := readJSONBody(t, r)
			if _, hasComp := body["companion_upload_id"]; hasComp {
				t.Errorf("complete must not send companion_upload_id: %v", body)
			}
			writeJSON(t, w, http.StatusCreated, map[string]any{"file_id": 77, "status": "pending"})
		case r.Method == http.MethodGet && r.URL.Path == "/uploads/mine":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"items": []map[string]any{{"file_id": 77, "title": "note.pdf", "status": "rejected", "reject_reason": "格式不符", "created_at": 1700000000}},
				"total": 1, "page": 1, "page_size": 20,
			})
		case r.Method == http.MethodPost && r.URL.Path == "/files/77/share":
			body := readJSONBody(t, r)
			if body["purpose"] != "share" {
				t.Errorf("share purpose = %v", body)
			}
			writeJSON(t, w, http.StatusCreated, map[string]any{"url": "https://api.superterra.online:7443/dl/a?token=t", "token": "t", "expires_at": 1800000000})
		case r.Method == http.MethodPost && r.URL.Path == "/files/77/report":
			writeJSON(t, w, http.StatusCreated, map[string]any{"report_id": 9})
		case r.Method == http.MethodPost && r.URL.Path == "/tokens/preview":
			if r.Header.Get("X-App-Key") != "app-k" {
				t.Errorf("missing X-App-Key on /tokens/preview")
			}
			writeJSON(t, w, http.StatusCreated, map[string]any{"url": "https://api.superterra.online:7443/dl/community/_preview/77/1.pdf?token=p", "token": "p", "expires_at": 1800000000})
		case r.Method == http.MethodPost && r.URL.Path == "/favorites/77":
			writeJSON(t, w, http.StatusCreated, map[string]any{"file_id": 77, "created_at": 1700000000})
		case r.Method == http.MethodGet && r.URL.Path == "/favorites":
			writeJSON(t, w, http.StatusOK, map[string]any{"items": []map[string]any{{"id": 77, "title": "note.pdf", "ext": "pdf", "source": "community"}}, "total": 1, "page": 1, "page_size": 20})
		case r.Method == http.MethodDelete && r.URL.Path == "/favorites/77":
			writeJSON(t, w, http.StatusOK, map[string]bool{"deleted": true})
		case r.Method == http.MethodPost && r.URL.Path == "/collections":
			writeJSON(t, w, http.StatusCreated, map[string]any{"collection_id": 5})
		case r.Method == http.MethodPost && r.URL.Path == "/collections/5/items":
			writeJSON(t, w, http.StatusCreated, map[string]any{"collection_id": 5, "file_id": 77, "created_at": 1700000000})
		case r.Method == http.MethodGet && r.URL.Path == "/collections/mine":
			writeJSON(t, w, http.StatusOK, map[string]any{"items": []map[string]any{{"id": 5, "title": "高数复习"}}, "total": 1, "page": 1, "page_size": 20})
		case r.Method == http.MethodGet && r.URL.Path == "/files/77":
			writeJSON(t, w, http.StatusOK, map[string]any{"id": 77, "title": "note.pdf", "status": "approved", "ext": "pdf", "source": "community"})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	c.appKey = "app-k"
	reg, err := c.Register(ctx, "u@test", "Pass1234")
	if err != nil || reg.UserID != "42" {
		t.Fatalf("Register numeric user_id: %+v %v", reg, err)
	}
	if err := c.Verify(ctx, "u@test", "123456"); err != nil {
		t.Fatal(err)
	}
	if err := c.VerifyResend(ctx, "u@test"); err != nil {
		t.Fatal(err)
	}
	toks, err := c.Refresh(ctx, "ref-1")
	if err != nil || toks.Token != "tok-2" {
		t.Fatalf("Refresh: %+v %v", toks, err)
	}
	c.SetJWT(toks.Token)
	if me, err := c.Me(ctx); err != nil || me.UserID != 42 {
		t.Fatalf("Me: %+v %v", me, err)
	}
	if err := c.ChangePassword(ctx, "old", "new"); err != nil {
		t.Fatal(err)
	}
	if n, err := c.PutUploadChunk(ctx, "up-1", 0, []byte("chunk0")); err != nil || n != 1 {
		t.Fatalf("PutUploadChunk: %d %v", n, err)
	}
	if st, err := c.GetUpload(ctx, "up-1"); err != nil || st.TotalChunks != 2 {
		t.Fatalf("GetUpload: %+v %v", st, err)
	}
	if comp, err := c.CompleteUpload(ctx, "up-1", strings.Repeat("a", 64)); err != nil || comp.FileID != 77 {
		t.Fatalf("CompleteUpload: %+v %v", comp, err)
	}
	mine, err := c.ListOwnUploads(ctx, 1, 20)
	if err != nil || len(mine.Items) != 1 || mine.Items[0].RejectReason != "格式不符" {
		t.Fatalf("ListOwnUploads: %+v %v", mine, err)
	}
	if _, err := c.GetFile(ctx, 77); err != nil {
		t.Fatal(err)
	}
	if sh, err := c.ShareFile(ctx, 77, nil); err != nil || sh.Token != "t" {
		t.Fatalf("ShareFile: %+v %v", sh, err)
	}
	if rp, err := c.ReportFile(ctx, 77, "违规内容"); err != nil || rp.ReportID != 9 {
		t.Fatalf("ReportFile: %+v %v", rp, err)
	}
	if pv, err := c.RequestPreviewToken(ctx, 77, nil); err != nil || pv.Token != "p" {
		t.Fatalf("RequestPreviewToken: %+v %v", pv, err)
	}
	if _, err := c.AddFavorite(ctx, 77); err != nil {
		t.Fatal(err)
	}
	if favs, err := c.ListFavorites(ctx, 1, 20); err != nil || favs.Total != 1 {
		t.Fatalf("ListFavorites: %+v %v", favs, err)
	}
	if err := c.RemoveFavorite(ctx, 77); err != nil {
		t.Fatal(err)
	}
	if col, err := c.CreateCollection(ctx, "高数复习"); err != nil || col.CollectionID != 5 {
		t.Fatalf("CreateCollection: %+v %v", col, err)
	}
	if err := c.AddCollectionItem(ctx, 5, 77); err != nil {
		t.Fatal(err)
	}
	if cols, err := c.ListMyCollections(ctx, 1, 20); err != nil || cols.Total != 1 {
		t.Fatalf("ListMyCollections: %+v %v", cols, err)
	}
	if err := c.Logout(ctx, "ref-2"); err != nil {
		t.Fatal(err)
	}
}
