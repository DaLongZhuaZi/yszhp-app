// Package apiclient is the Go-side client for the sz1 API
// (S1 skeleton, design §API contract): the cloud-library server's
// own account/upload API. Base URL:
//
//	https://sz1.superterra.online:7443/api/v1
//
// Auth is per-endpoint: register/login send no credential, uploads
// send `Authorization: Bearer <JWT>`, and the L2 preview-token
// endpoint (S4) sends `X-App-Key`. The App Key and JWTs are held
// only in this Go process — they are never exposed to the TS
// frontend, never written to logs, and never persisted by this
// package (token storage stays with internal/securestore in S2).
//
// Errors are uniform: every failure body is
// `{"error": "<code>", "message": "<中文说明>"}` and surfaces as
// *APIError carrying the HTTP status, the code, and the message, so
// callers can branch on the code (e.g. "email_unverified",
// "rate_limited") instead of parsing message text.
//
// The server was not ready at S1 time, so this package is verified
// against httptest mocks only; it makes no call to the real sz1 API.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the sz1 API base (design: base address, all
// /api/v1 endpoints). The download fallback chain (dl → h1 → us1 →
// sz1) is a different thing: writes and account calls go to sz1
// only, never through the chain.
const DefaultBaseURL = "https://sz1.superterra.online:7443/api/v1"

// defaultTimeout bounds one API call (no streaming here: the largest
// body is a few hundred bytes of JSON).
const defaultTimeout = 30 * time.Second

// maxErrorBytes caps an error body read.
const maxErrorBytes = 1 << 20

// APIError is one failed sz1 API call. Code is the machine-readable
// `error` field ("" when the body was not the standard error shape);
// Message is the human-readable `message` field (or the raw body /
// status text as fallback). Use errors.As to reach it.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("apiclient: HTTP %d %s: %s", e.StatusCode, e.Code, e.Message)
	}
	return fmt.Sprintf("apiclient: HTTP %d: %s", e.StatusCode, e.Message)
}

// IsCode reports whether the error carries the given server error code.
func (e *APIError) IsCode(code string) bool {
	return e.Code == code
}

// authKind selects the credential sent on one request.
type authKind int

const (
	authNone authKind = iota
	// authAppKey sends X-App-Key (config.AppKey): the L2 preview-token
	// endpoint and any other app-key endpoint.
	authAppKey
	// authBearer sends Authorization: Bearer <JWT>: all logged-in
	// endpoints (uploads, favorites, ...).
	authBearer
)

// Client is a sz1 API client. It is safe for concurrent use; SetJWT
// swaps the bearer token for the login/refresh flow (S2).
type Client struct {
	baseURL string
	http    *http.Client
	appKey  string

	mu  sync.Mutex
	jwt string
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API base (tests point it at httptest).
func WithBaseURL(u string) Option {
	return func(c *Client) {
		if u != "" {
			c.baseURL = strings.TrimSuffix(u, "/")
		}
	}
}

// WithHTTPClient overrides the HTTP client (tests inject httptest).
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// WithAppKey sets the X-App-Key sent on authAppKey requests.
func WithAppKey(key string) Option {
	return func(c *Client) { c.appKey = key }
}

// WithJWT sets the initial bearer token (empty = logged out).
func WithJWT(jwt string) Option {
	return func(c *Client) { c.jwt = jwt }
}

// NewClient builds a Client over DefaultBaseURL (or WithBaseURL).
func NewClient(opts ...Option) *Client {
	c := &Client{
		baseURL: DefaultBaseURL,
		http:    &http.Client{Timeout: defaultTimeout},
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// SetJWT replaces the bearer token (login stores the new pair,
// logout clears it with ""). The old token is never logged.
func (c *Client) SetJWT(jwt string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.jwt = jwt
}

// jwtNow returns the current bearer token.
func (c *Client) jwtNow() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.jwt
}

// do performs one JSON request and decodes a 2xx JSON body into out
// (nil out = discard). Non-2xx becomes *APIError parsed from the
// standard {"error","message"} body.
func (c *Client) do(ctx context.Context, method, path string, body any, auth authKind, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return fmt.Errorf("apiclient: encode %s %s: %w", method, path, err)
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, &buf)
	if err != nil {
		return fmt.Errorf("apiclient: %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch auth {
	case authAppKey:
		if c.appKey != "" {
			req.Header.Set("X-App-Key", c.appKey)
		}
	case authBearer:
		if tok := c.jwtNow(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("apiclient: %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return c.parseError(resp)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("apiclient: %s %s: JSON 解析失败: %w", method, path, err)
	}
	return nil
}

// parseError reads a non-2xx body into an *APIError. The standard
// {"error","message"} shape is preferred; anything else falls back
// to the raw body (truncated) or the status text.
func (c *Client) parseError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
	apiErr := &APIError{StatusCode: resp.StatusCode}
	var shape struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &shape) == nil && (shape.Error != "" || shape.Message != "") {
		apiErr.Code = shape.Error
		apiErr.Message = shape.Message
		if apiErr.Message == "" {
			apiErr.Message = apiErr.Code
		}
		return apiErr
	}
	msg := strings.TrimSpace(string(raw))
	if msg == "" {
		msg = resp.Status
	}
	apiErr.Message = msg
	return apiErr
}

// --- account (design: POST /auth/register, POST /auth/login) ---

// RegisterResponse is POST /auth/register 201.
type RegisterResponse struct {
	UserID                    string `json:"user_id"`
	EmailVerificationRequired bool   `json:"email_verification_required"`
}

// Register creates an account: email + password (server enforces
// ≥8 chars with letters and digits, bcrypt-hashed server-side).
// 201 → RegisterResponse; 409 → *APIError (email already exists).
func (c *Client) Register(ctx context.Context, email, password string) (*RegisterResponse, error) {
	if strings.TrimSpace(email) == "" || password == "" {
		return nil, errors.New("apiclient: Register requires a non-empty email and password")
	}
	var out RegisterResponse
	if err := c.do(ctx, http.MethodPost, "/auth/register",
		map[string]string{"email": email, "password": password}, authNone, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LoginResponse is POST /auth/login 200. ExpiresIn is seconds (7200).
type LoginResponse struct {
	Token        string `json:"token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

// Login signs in and returns the access JWT + refresh token pair.
// 401 → *APIError (wrong password); 403 → banned account. The
// caller stores the pair (securestore, S2); this package keeps only
// the in-memory bearer token via SetJWT.
func (c *Client) Login(ctx context.Context, email, password string) (*LoginResponse, error) {
	if strings.TrimSpace(email) == "" || password == "" {
		return nil, errors.New("apiclient: Login requires a non-empty email and password")
	}
	var out LoginResponse
	if err := c.do(ctx, http.MethodPost, "/auth/login",
		map[string]string{"email": email, "password": password}, authNone, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// --- uploads (design: POST /uploads, requires login) ---

// CreateUploadResponse is POST /uploads 201. ChunkSize is fixed
// 4MiB (4194304) server-side.
type CreateUploadResponse struct {
	UploadID  string `json:"upload_id"`
	ChunkSize int64  `json:"chunk_size"`
}

// CreateUpload opens an upload session: filename (as uploaded),
// size in bytes, ext without a dot ("pdf"). Requires a bearer token
// (SetJWT first); without one it fails client-side before any
// request. 201 → CreateUploadResponse; 403 error "email_unverified"
// when the account's email is not verified; 429 when rate-limited.
func (c *Client) CreateUpload(ctx context.Context, filename string, size int64, ext string) (*CreateUploadResponse, error) {
	if strings.TrimSpace(filename) == "" {
		return nil, errors.New("apiclient: CreateUpload requires a non-empty filename")
	}
	if size <= 0 {
		return nil, errors.New("apiclient: CreateUpload requires size > 0")
	}
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if ext == "" {
		return nil, errors.New("apiclient: CreateUpload requires a non-empty ext")
	}
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: CreateUpload requires login (no bearer token)")
	}
	var out CreateUploadResponse
	if err := c.do(ctx, http.MethodPost, "/uploads",
		map[string]any{"filename": filename, "size": size, "ext": ext}, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
