// Package apiclient is the Go-side client for the cloud-library API
// (unified gateway: https://api.superterra.online:7443/api/v1).
//
// Auth is per-endpoint: register/login/verify/refresh send no
// bearer credential; account/upload/share/report/favorite/collection
// endpoints send `Authorization: Bearer <JWT>`, and the L2 preview-token
// endpoint sends `X-App-Key`. The App Key and JWTs are held only in
// this Go process — they are never exposed to the TS frontend, never
// written to logs, and persisted only via internal/securestore.
//
// Errors are uniform: every failure body is
// `{"error": "<code>", "message": "<中文说明>"}` and surfaces as
// *APIError carrying HTTP status, code, message, and optional
// RetryAfter / ExistingFileID / ExistingURL metadata.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the unified gateway API base (all /api/v1
// endpoints). API calls never fall back to direct node URLs.
const DefaultBaseURL = "https://api.superterra.online:7443/api/v1"

// defaultTimeout bounds one JSON API call; large chunk transfers use
// longer upload deadlines passed through ctx.
const defaultTimeout = 30 * time.Second

// maxErrorBytes caps an error body read.
const maxErrorBytes = 1 << 20

// APIError is one failed API call. Code is the machine-readable
// `error` field; Message is the human-readable `message` field.
type APIError struct {
	StatusCode     int
	Code           string
	Message        string
	RetryAfter     int
	ExistingFileID int64
	ExistingURL    string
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

// doRaw performs one HTTP request with an arbitrary raw body (used for chunk PUT).
func (c *Client) doRaw(ctx context.Context, method, path string, body io.Reader, contentLength int64, contentType string, auth authKind, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return fmt.Errorf("apiclient: %s %s: %w", method, path, err)
	}
	if contentLength >= 0 {
		req.ContentLength = contentLength
	}
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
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

// parseError reads a non-2xx body into an *APIError.
func (c *Client) parseError(resp *http.Response) error {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
	apiErr := &APIError{StatusCode: resp.StatusCode}
	if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
		if sec, err := strconv.Atoi(ra); err == nil && sec > 0 {
			apiErr.RetryAfter = sec
		}
	}
	var shape struct {
		Error          string `json:"error"`
		Message        string `json:"message"`
		ExistingFileID int64  `json:"existing_file_id"`
		ExistingURL    string `json:"existing_url"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &shape) == nil && (shape.Error != "" || shape.Message != "") {
		apiErr.Code = shape.Error
		apiErr.Message = shape.Message
		apiErr.ExistingFileID = shape.ExistingFileID
		apiErr.ExistingURL = shape.ExistingURL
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

// FlexID accepts either a JSON string ("u-1") or JSON number (123).
type FlexID string

func (f *FlexID) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = ""
		return nil
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = FlexID(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return err
	}
	*f = FlexID(n.String())
	return nil
}

// RegisterResponse is POST /auth/register 201.
type RegisterResponse struct {
	UserID                    FlexID `json:"user_id"`
	EmailVerificationRequired bool   `json:"email_verification_required"`
}

// Register creates an account: email + password (server enforces
// ≥8 chars with letters and digits, bcrypt-hashed server-side).
// 201 → RegisterResponse; 409 → *APIError (email already exists).
func (c *Client) Register(ctx context.Context, email, password string, token ...string) (*RegisterResponse, error) {
	if strings.TrimSpace(email) == "" || password == "" {
		return nil, errors.New("apiclient: Register requires a non-empty email and password")
	}
	var out RegisterResponse
	if err := c.do(ctx, http.MethodPost, "/auth/register",
		authCredentials(email, password, token), authNone, &out); err != nil {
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
func (c *Client) Login(ctx context.Context, email, password string, token ...string) (*LoginResponse, error) {
	if strings.TrimSpace(email) == "" || password == "" {
		return nil, errors.New("apiclient: Login requires a non-empty email and password")
	}
	var out LoginResponse
	if err := c.do(ctx, http.MethodPost, "/auth/login",
		authCredentials(email, password, token), authNone, &out); err != nil {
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

// Verify verifies a registered email with a 6-digit code.
func (c *Client) Verify(ctx context.Context, email, code string) error {
	if strings.TrimSpace(email) == "" || strings.TrimSpace(code) == "" {
		return errors.New("apiclient: Verify requires email and code")
	}
	return c.do(ctx, http.MethodPost, "/auth/verify",
		map[string]string{"email": email, "code": code}, authNone, nil)
}

// VerifyResend requests resending the email verification code.
func (c *Client) VerifyResend(ctx context.Context, email string) error {
	if strings.TrimSpace(email) == "" {
		return errors.New("apiclient: VerifyResend requires email")
	}
	return c.do(ctx, http.MethodPost, "/auth/verify-resend",
		map[string]string{"email": email}, authNone, nil)
}

// Refresh exchanges a refresh token for a new access+refresh token pair.
func (c *Client) Refresh(ctx context.Context, refreshToken string) (*LoginResponse, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return nil, errors.New("apiclient: Refresh requires refresh_token")
	}
	var out LoginResponse
	if err := c.do(ctx, http.MethodPost, "/auth/refresh",
		map[string]string{"refresh_token": refreshToken}, authNone, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Logout revokes the current refresh token on the server.
func (c *Client) Logout(ctx context.Context, refreshToken string) error {
	if c.jwtNow() == "" {
		return errors.New("apiclient: Logout requires login (no bearer token)")
	}
	return c.do(ctx, http.MethodPost, "/auth/logout",
		map[string]string{"refresh_token": refreshToken}, authBearer, nil)
}

// ChangePassword updates the current user's password.
func (c *Client) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	if c.jwtNow() == "" {
		return errors.New("apiclient: ChangePassword requires login (no bearer token)")
	}
	return c.do(ctx, http.MethodPost, "/auth/change-password",
		map[string]string{"old_password": oldPassword, "new_password": newPassword}, authBearer, nil)
}

// UserProfile is GET /auth/me 200.
type UserProfile struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

// Me returns the signed-in user's profile.
func (c *Client) Me(ctx context.Context) (*UserProfile, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: Me requires login (no bearer token)")
	}
	var out UserProfile
	if err := c.do(ctx, http.MethodGet, "/auth/me", nil, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PutUploadChunk uploads one raw chunk for an upload session.
func (c *Client) PutUploadChunk(ctx context.Context, uploadID string, chunkIndex int, chunk []byte) (int, error) {
	if c.jwtNow() == "" {
		return 0, errors.New("apiclient: PutUploadChunk requires login (no bearer token)")
	}
	if uploadID == "" || chunkIndex < 0 {
		return 0, errors.New("apiclient: PutUploadChunk invalid upload_id or chunk index")
	}
	var out struct {
		Received int `json:"received"`
	}
	path := fmt.Sprintf("/uploads/%s/chunks/%d", url.PathEscape(uploadID), chunkIndex)
	if err := c.doRaw(ctx, http.MethodPut, path, bytes.NewReader(chunk), int64(len(chunk)), "application/octet-stream", authBearer, &out); err != nil {
		return 0, err
	}
	return out.Received, nil
}

// UploadSessionStatus is GET /uploads/{id} 200.
type UploadSessionStatus struct {
	ReceivedChunks []int `json:"received_chunks"`
	TotalChunks    int   `json:"total_chunks"`
}

// GetUpload fetches received chunk indices for resuming an upload session.
func (c *Client) GetUpload(ctx context.Context, uploadID string) (*UploadSessionStatus, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: GetUpload requires login (no bearer token)")
	}
	if uploadID == "" {
		return nil, errors.New("apiclient: GetUpload requires upload_id")
	}
	var out UploadSessionStatus
	path := fmt.Sprintf("/uploads/%s", url.PathEscape(uploadID))
	if err := c.do(ctx, http.MethodGet, path, nil, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CompleteUploadResponse is POST /uploads/{id}/complete 201.
type CompleteUploadResponse struct {
	FileID int64  `json:"file_id"`
	Status string `json:"status"`
}

// CompleteUpload finishes an upload session (no companion_upload_id:
// companion PDFs are generated server-side).
func (c *Client) CompleteUpload(ctx context.Context, uploadID, sha256Hex string) (*CompleteUploadResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: CompleteUpload requires login (no bearer token)")
	}
	if uploadID == "" || sha256Hex == "" {
		return nil, errors.New("apiclient: CompleteUpload requires upload_id and sha256")
	}
	var out CompleteUploadResponse
	path := fmt.Sprintf("/uploads/%s/complete", url.PathEscape(uploadID))
	if err := c.do(ctx, http.MethodPost, path,
		map[string]string{"sha256": strings.ToLower(strings.TrimSpace(sha256Hex))}, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OwnUpload is one item from GET /uploads/mine.
type OwnUpload struct {
	FileID       int64  `json:"file_id"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	RejectReason string `json:"reject_reason"`
	CreatedAt    int64  `json:"created_at"`
}

// OwnUploadsResponse is GET /uploads/mine 200.
type OwnUploadsResponse struct {
	Items    []OwnUpload `json:"items"`
	Total    int         `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

// ListOwnUploads fetches the signed-in user's uploads (with reject_reason).
func (c *Client) ListOwnUploads(ctx context.Context, page, pageSize int) (*OwnUploadsResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: ListOwnUploads requires login (no bearer token)")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	var out OwnUploadsResponse
	path := fmt.Sprintf("/uploads/mine?page=%d&page_size=%d", page, pageSize)
	if err := c.do(ctx, http.MethodGet, path, nil, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CatalogVersion is one file version in GET /files/{id}.
type CatalogVersion struct {
	Version   int     `json:"version"`
	SHA256    string  `json:"blob_sha256"`
	Note      *string `json:"note"`
	CreatedAt int64   `json:"created_at"`
}

// CatalogDetail is GET /files/{id} 200.
type CatalogDetail struct {
	ID        int64            `json:"id"`
	Title     string           `json:"title"`
	Subject   *string          `json:"subject"`
	Tags      []string         `json:"tags"`
	Size      int64            `json:"size"`
	Ext       string           `json:"ext"`
	Source    string           `json:"source"`
	Version   int              `json:"version"`
	CreatedAt int64            `json:"created_at"`
	Status    string           `json:"status"`
	UpdatedAt int64            `json:"updated_at"`
	Versions  []CatalogVersion `json:"versions"`
}

// GetFile fetches public metadata and versions for fileID.
func (c *Client) GetFile(ctx context.Context, fileID int64) (*CatalogDetail, error) {
	if fileID <= 0 {
		return nil, errors.New("apiclient: GetFile requires positive fileID")
	}
	var out CatalogDetail
	path := fmt.Sprintf("/files/%d", fileID)
	if err := c.do(ctx, http.MethodGet, path, nil, authNone, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CapabilityResponse is returned by POST /files/{id}/share and POST /tokens/preview.
type CapabilityResponse struct {
	URL       string `json:"url"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// ShareFile creates a share capability token for fileID.
func (c *Client) ShareFile(ctx context.Context, fileID int64, ttlMinutes *int64) (*CapabilityResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: ShareFile requires login (no bearer token)")
	}
	if fileID <= 0 {
		return nil, errors.New("apiclient: ShareFile requires positive fileID")
	}
	req := map[string]any{"purpose": "share"}
	if ttlMinutes != nil && *ttlMinutes > 0 {
		req["ttl_minutes"] = *ttlMinutes
	}
	var out CapabilityResponse
	path := fmt.Sprintf("/files/%d/share", fileID)
	if err := c.do(ctx, http.MethodPost, path, req, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ReportResponse is POST /files/{id}/report 201.
type ReportResponse struct {
	ReportID int64 `json:"report_id"`
}

// ReportFile submits an abuse/copyright report on fileID.
func (c *Client) ReportFile(ctx context.Context, fileID int64, reason string) (*ReportResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: ReportFile requires login (no bearer token)")
	}
	if fileID <= 0 || strings.TrimSpace(reason) == "" {
		return nil, errors.New("apiclient: ReportFile requires positive fileID and reason")
	}
	var out ReportResponse
	path := fmt.Sprintf("/files/%d/report", fileID)
	if err := c.do(ctx, http.MethodPost, path, map[string]string{"reason": reason}, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RequestPreviewToken issues an L2 companion PDF preview capability (requires X-App-Key).
func (c *Client) RequestPreviewToken(ctx context.Context, fileID int64, ttlMinutes *int64) (*CapabilityResponse, error) {
	if fileID <= 0 {
		return nil, errors.New("apiclient: RequestPreviewToken requires positive fileID")
	}
	req := map[string]any{"file_id": fileID}
	if ttlMinutes != nil && *ttlMinutes > 0 {
		req["ttl_minutes"] = *ttlMinutes
	}
	var out CapabilityResponse
	if err := c.do(ctx, http.MethodPost, "/tokens/preview", req, authAppKey, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FavoriteActionResponse is POST /favorites/{id} 201.
type FavoriteActionResponse struct {
	FileID    int64 `json:"file_id"`
	CreatedAt int64 `json:"created_at"`
}

// AddFavorite adds fileID to the user's server favorites.
func (c *Client) AddFavorite(ctx context.Context, fileID int64) (*FavoriteActionResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: AddFavorite requires login (no bearer token)")
	}
	var out FavoriteActionResponse
	path := fmt.Sprintf("/favorites/%d", fileID)
	if err := c.do(ctx, http.MethodPost, path, nil, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RemoveFavorite removes fileID from the user's server favorites.
func (c *Client) RemoveFavorite(ctx context.Context, fileID int64) error {
	if c.jwtNow() == "" {
		return errors.New("apiclient: RemoveFavorite requires login (no bearer token)")
	}
	path := fmt.Sprintf("/favorites/%d", fileID)
	return c.do(ctx, http.MethodDelete, path, nil, authBearer, nil)
}

// FavoriteItem is one item in GET /favorites.
type FavoriteItem struct {
	ID        int64    `json:"id"`
	Title     string   `json:"title"`
	Subject   *string  `json:"subject"`
	Tags      []string `json:"tags"`
	Size      int64    `json:"size"`
	Ext       string   `json:"ext"`
	Source    string   `json:"source"`
	Version   int      `json:"version"`
	CreatedAt int64    `json:"created_at"`
}

// FavoritesResponse is GET /favorites 200.
type FavoritesResponse struct {
	Items    []FavoriteItem `json:"items"`
	Total    int            `json:"total"`
	Page     int            `json:"page"`
	PageSize int            `json:"page_size"`
}

// ListFavorites returns the signed-in user's favorites.
func (c *Client) ListFavorites(ctx context.Context, page, pageSize int) (*FavoritesResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: ListFavorites requires login (no bearer token)")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	var out FavoritesResponse
	path := fmt.Sprintf("/favorites?page=%d&page_size=%d", page, pageSize)
	if err := c.do(ctx, http.MethodGet, path, nil, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateCollectionResponse is POST /collections 201.
type CreateCollectionResponse struct {
	CollectionID int64 `json:"collection_id"`
}

// CreateCollection creates a user collection.
func (c *Client) CreateCollection(ctx context.Context, title string) (*CreateCollectionResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: CreateCollection requires login (no bearer token)")
	}
	if strings.TrimSpace(title) == "" {
		return nil, errors.New("apiclient: CreateCollection requires title")
	}
	var out CreateCollectionResponse
	if err := c.do(ctx, http.MethodPost, "/collections", map[string]string{"title": title}, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddCollectionItem adds fileID to collectionID.
func (c *Client) AddCollectionItem(ctx context.Context, collectionID, fileID int64) error {
	if c.jwtNow() == "" {
		return errors.New("apiclient: AddCollectionItem requires login (no bearer token)")
	}
	path := fmt.Sprintf("/collections/%d/items", collectionID)
	return c.do(ctx, http.MethodPost, path, map[string]int64{"file_id": fileID}, authBearer, nil)
}

// CollectionSummary is one item in GET /collections/mine.
type CollectionSummary struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"created_at"`
}

// CollectionsResponse is GET /collections/mine 200.
type CollectionsResponse struct {
	Items    []CollectionSummary `json:"items"`
	Total    int                 `json:"total"`
	Page     int                 `json:"page"`
	PageSize int                 `json:"page_size"`
}

// ListMyCollections lists the signed-in user's collections.
func (c *Client) ListMyCollections(ctx context.Context, page, pageSize int) (*CollectionsResponse, error) {
	if c.jwtNow() == "" {
		return nil, errors.New("apiclient: ListMyCollections requires login (no bearer token)")
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	var out CollectionsResponse
	path := fmt.Sprintf("/collections/mine?page=%d&page_size=%d", page, pageSize)
	if err := c.do(ctx, http.MethodGet, path, nil, authBearer, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func authCredentials(email, password string, token []string) map[string]string {
	body := map[string]string{"email": email, "password": password}
	if len(token) > 0 {
		body["turnstile_token"] = token[0]
	}
	return body
}

func (c *Client) ForgotPassword(ctx context.Context, email string) error {
	return c.do(ctx, http.MethodPost, "/auth/forgot-password", map[string]string{"email": email}, authNone, nil)
}

func (c *Client) ResetPassword(ctx context.Context, email, code, password string) error {
	return c.do(ctx, http.MethodPost, "/auth/reset-password", map[string]string{"email": email, "code": code, "new_password": password}, authNone, nil)
}
