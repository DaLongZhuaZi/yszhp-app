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
