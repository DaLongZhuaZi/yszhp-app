// Package auth owns the OpenList JWT lifecycle for the mygo rewrite.
//
// M2 login gate: the source station is shut down, so API.Login (the
// frontend-facing facade) always returns ErrLoginUnavailable
// ("主站已停服，登录不可用") without touching the network, and
// EnsureFreshToken stays silent with no stored token. Browsing and
// downloading need no login. The Service-level Login/Refresh/
// single-flight/circuit-breaker logic below is retained unchanged
// for reuse if the source station ever returns, and a stored old
// token is ignored, never deleted.
//
// It mirrors the Flutter app's auth_service.dart / jwt_utils.dart /
// jwt_auth_interceptor.dart:
//
//   - Login sends only SHA-256(password + salt) to POST /api/auth/login/hash;
//     the plaintext password is never stored or transmitted.
//   - A token expiring within PreRefreshWindow (2h) is refreshed proactively.
//   - Concurrent refreshes are deduplicated (single-flight): only one login
//     request goes out, the rest wait for its result.
//   - After CircuitThreshold (2) consecutive refresh failures the circuit
//     opens: credentials are cleared and ErrNeedsLogin is returned instead
//     of silently retrying in a loop.
//
// Token storage goes through the TokenStore interface (key names identical
// to the Flutter build). Only a memory implementation ships here; the
// native Keystore/Keychain module plugs in later without changing Auth.
package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"yszhp-mygo-spike/internal/apiclient"
)

// Key names for stored credentials. Identical to the Flutter build
// (auth_service.dart) so a future native store can share the same slots.
const (
	KeyToken        = "yszhp_jwt_token"
	KeyUsername     = "yszhp_username"
	KeyPasswordHash = "yszhp_password_hash"
	KeyOpenListBase = "yszhp_openlist_base"
)

// DefaultBaseURL is the OpenList source-station base, same as the Flutter
// build (AppConfig.defaultOpenListBase).
const DefaultBaseURL = "https://yszhp.gyrs.xyz"

// DefaultPreRefreshWindow mirrors AppConfig.jwtPreRefreshWindow (2h): a
// token expiring within this window is refreshed proactively.
const DefaultPreRefreshWindow = 2 * time.Hour

// DefaultCircuitBreakerThreshold mirrors
// AppConfig.authCircuitBreakerThreshold (2): that many consecutive refresh
// failures trip the circuit.
const DefaultCircuitBreakerThreshold = 2

// passwordSalt is the fixed suffix appended before hashing, copied verbatim
// from jwt_utils.dart: '-https://github.com/alist-org/alist'.
const passwordSalt = "-https://github.com/alist-org/alist"

// ErrLoginUnavailable is returned by API.Login in M2: the source
// station (yszhp.gyrs.xyz) is shut down, so its login endpoint is
// dead. There is no fake login: browsing and downloading need no
// token, and the login page states this instead of taking credentials.
// Service.Login / Refresh below are retained untouched for the
// token lifecycle (and for reuse if the source station ever returns);
// only the frontend-facing facade refuses new logins.
var ErrLoginUnavailable = errors.New("主站已停服，登录不可用")

// ErrNeedsLogin is returned when the auth circuit is open: credentials were
// cleared after repeated refresh failures and the user must log in again.
var ErrNeedsLogin = errors.New("认证已熔断，请重新登录")

// ErrNoStoredCredentials is returned by refresh when there is nothing to
// refresh with (guest mode).
var ErrNoStoredCredentials = errors.New("当前为免登 Guest 模式，无可用持久化凭据")

// TokenStore abstracts credential persistence. The memory implementation
// ships now; the native Keystore/Keychain module replaces it later.
type TokenStore interface {
	Get(key string) (string, error)
	Set(key, value string) error
	Delete(key string) error
	Clear() error
}

// MemoryTokenStore is a TokenStore backed by a guarded map. It is the
// stop-gap until the native secure store lands; it holds the same keys.
type MemoryTokenStore struct {
	mu     sync.RWMutex
	values map[string]string
}

// NewMemoryTokenStore returns an empty in-memory token store.
func NewMemoryTokenStore() *MemoryTokenStore {
	return &MemoryTokenStore{values: make(map[string]string)}
}

func (s *MemoryTokenStore) Get(key string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values[key], nil
}

func (s *MemoryTokenStore) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values[key] = value
	return nil
}

func (s *MemoryTokenStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, key)
	return nil
}

func (s *MemoryTokenStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = make(map[string]string)
	return nil
}

// HashPassword returns the hex SHA-256 of password+salt, verbatim from
// jwt_utils.dart hashOpenListPassword. The plaintext password must never
// be stored or sent; callers hash immediately at the login boundary.
func HashPassword(password string) string {
	sum := sha256.Sum256([]byte(password + passwordSalt))
	return hex.EncodeToString(sum[:])
}

// decodeJWTExpiry parses the exp claim (UTC) out of a JWT. ok=false when
// the token is not a parseable JWT with a numeric exp.
func decodeJWTExpiry(token string) (exp time.Time, ok bool) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		// Tolerate padded base64url as well.
		payload, err = base64.URLEncoding.DecodeString(parts[1])
		if err != nil {
			return time.Time{}, false
		}
	}
	var claims struct {
		Exp *float64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp == nil {
		return time.Time{}, false
	}
	return time.Unix(int64(*claims.Exp), 0).UTC(), true
}

// IsTokenExpiringSoon mirrors jwt_utils.dart isTokenExpiringSoon: an empty
// token is guest mode (false); a non-empty unparseable token counts as
// expiring (true) so it gets validated by refresh.
func IsTokenExpiringSoon(token string, threshold time.Duration, now time.Time) bool {
	if strings.TrimSpace(token) == "" {
		return false
	}
	exp, ok := decodeJWTExpiry(token)
	if !ok {
		return true
	}
	return !exp.After(now.UTC().Add(threshold))
}

// AuthState is the JSON-safe auth snapshot exposed to the frontend.
type AuthState struct {
	Mode          string `json:"mode"` // "guest" | "authenticated" | "circuit_open"
	Username      string `json:"username"`
	ExpiresAtUnix int64  `json:"expiresAtUnix"` // 0 when unknown / guest
	Error         string `json:"error,omitempty"`
}

// UserInfo mirrors OpenList /api/me (openlist_client.dart OpenListUserInfo).
type UserInfo struct {
	ID         int    `json:"id"`
	Username   string `json:"username"`
	BasePath   string `json:"basePath"`
	Role       int    `json:"role"`
	Disabled   bool   `json:"disabled"`
	Permission int    `json:"permission"`
	IsGuest    bool   `json:"isGuest"`
}

// envelope is the OpenList {code, message, data} wrapper.
type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// OpenListError is a non-200 OpenList business code.
type OpenListError struct {
	Code    int
	Message string
}

func (e *OpenListError) Error() string {
	return fmt.Sprintf("openlist: code=%d: %s", e.Code, e.Message)
}

type refreshCall struct {
	done  chan struct{}
	token string
	err   error
}

// Service is the Go-side auth service. It is NOT bound to the frontend
// directly (its methods take *http.Request etc.); use API as the bindable
// facade so the token never becomes callable from TypeScript.
type Service struct {
	store            TokenStore
	api              *apiclient.Client
	httpClient       *http.Client
	now              func() time.Time
	preRefreshWindow time.Duration
	circuitThreshold int

	mu                  sync.Mutex
	baseURL             string
	inFlight            *refreshCall
	consecutiveFailures int
	circuitOpen         bool
}

// Option configures a Service.
type Option func(*Service)

// WithHTTPClient overrides the default HTTP client (tests inject httptest
// transport via a client).
func WithHTTPClient(c *http.Client) Option {
	return func(s *Service) { s.httpClient = c }
}

// WithBaseURL overrides the default OpenList base URL.
func WithBaseURL(u string) Option {
	return func(s *Service) { s.baseURL = strings.TrimRight(strings.TrimSpace(u), "/") }
}

// WithNow overrides the clock (tests).
func WithNow(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// WithPreRefreshWindow overrides DefaultPreRefreshWindow.
func WithPreRefreshWindow(d time.Duration) Option {
	return func(s *Service) { s.preRefreshWindow = d }
}

// WithCircuitThreshold overrides DefaultCircuitBreakerThreshold.
func WithCircuitThreshold(n int) Option {
	return func(s *Service) { s.circuitThreshold = n }
}

// NewService builds an Auth service. The stored base URL (if any) wins over
// the default; a stored token is left untouched until first use.
func NewService(store TokenStore, opts ...Option) *Service {
	s := &Service{
		store:            store,
		httpClient:       &http.Client{Timeout: 25 * time.Second},
		now:              time.Now,
		preRefreshWindow: DefaultPreRefreshWindow,
		circuitThreshold: DefaultCircuitBreakerThreshold,
		baseURL:          DefaultBaseURL,
	}
	for _, o := range opts {
		o(s)
	}
	if s.api != nil {
		s.RestoreV2Session()
	} else if saved, err := store.Get(KeyOpenListBase); err == nil && strings.TrimSpace(saved) != "" {
		s.baseURL = strings.TrimRight(strings.TrimSpace(saved), "/")
	}
	return s
}

// BaseURL returns the current OpenList base URL.
func (s *Service) BaseURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.baseURL
}

// SetBaseURL persists a new OpenList base URL and applies it.
func (s *Service) SetBaseURL(url string) error {
	trimmed := strings.TrimRight(strings.TrimSpace(url), "/")
	if trimmed == "" {
		return errors.New("auth: base URL 为空")
	}
	if err := s.store.Set(KeyOpenListBase, trimmed); err != nil {
		return err
	}
	s.mu.Lock()
	s.baseURL = trimmed
	s.mu.Unlock()
	return nil
}

// Status returns the current auth snapshot without touching the network.
func (s *Service) Status() (AuthState, error) {
	token, err := s.store.Get(KeyToken)
	if err != nil {
		return AuthState{}, err
	}
	if strings.TrimSpace(token) == "" {
		s.mu.Lock()
		open := s.circuitOpen
		s.mu.Unlock()
		mode := "guest"
		if open {
			mode = "circuit_open"
		}
		return AuthState{Mode: mode, Username: "guest"}, nil
	}
	username, _ := s.store.Get(KeyUsername)
	if username == "" {
		username = "user"
	}
	var expUnix int64
	if exp, ok := decodeJWTExpiry(token); ok {
		expUnix = exp.Unix()
	}
	return AuthState{Mode: "authenticated", Username: username, ExpiresAtUnix: expUnix}, nil
}

// Login hashes the plaintext password immediately, posts it to
// /api/auth/login/hash, stores token/username/hash, resets the circuit,
// then verifies with GET /api/me (a /api/me failure does not fail the
// login, same as Flutter's login()).
func (s *Service) Login(ctx context.Context, username, password string) (AuthState, error) {
	user := strings.TrimSpace(username)
	if user == "" || password == "" {
		return AuthState{}, errors.New("auth: 用户名和密码不能为空")
	}
	passwordHash := HashPassword(password)
	token, err := s.loginWithHash(ctx, user, passwordHash)
	if err != nil {
		return AuthState{}, err
	}
	if err := s.store.Set(KeyToken, token); err != nil {
		return AuthState{}, err
	}
	if err := s.store.Set(KeyUsername, user); err != nil {
		return AuthState{}, err
	}
	if err := s.store.Set(KeyPasswordHash, passwordHash); err != nil {
		return AuthState{}, err
	}
	s.mu.Lock()
	s.consecutiveFailures = 0
	s.circuitOpen = false
	s.mu.Unlock()

	state := AuthState{Mode: "authenticated", Username: user}
	if exp, ok := decodeJWTExpiry(token); ok {
		state.ExpiresAtUnix = exp.Unix()
	}
	if me, err := s.GetMe(ctx); err == nil {
		state.Username = me.Username
	}
	return state, nil
}

// Logout clears all stored credentials, resets the circuit and returns to
// guest mode (auth_service.dart logoutToGuest).
func (s *Service) Logout() error {
	if err := s.store.Delete(KeyToken); err != nil {
		return err
	}
	if err := s.store.Delete(KeyUsername); err != nil {
		return err
	}
	if err := s.store.Delete(KeyPasswordHash); err != nil {
		return err
	}
	s.mu.Lock()
	s.consecutiveFailures = 0
	s.circuitOpen = false
	s.mu.Unlock()
	return nil
}

// clearCredentialsLocked clears the token/username/hash. Caller holds s.mu
// only for the counters; the store itself is independently guarded.
func (s *Service) clearCredentials() {
	_ = s.store.Delete(KeyToken)
	_ = s.store.Delete(KeyUsername)
	_ = s.store.Delete(KeyPasswordHash)
}

// EnsureFreshToken refreshes the stored token when it expires within the
// pre-refresh window (bulk-download preflight, same as Flutter's
// ensureFreshTokenBeforeBatch). Guest mode (no token) is a no-op.
func (s *Service) EnsureFreshToken(ctx context.Context) error {
	token, err := s.store.Get(KeyToken)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) == "" {
		return nil
	}
	if IsTokenExpiringSoon(token, s.preRefreshWindow, s.now()) {
		_, err := s.Refresh(ctx, token)
		return err
	}
	return nil
}

// Refresh re-logs in with the stored username/password-hash. Concurrent
// callers share one in-flight request (single-flight, same as Flutter's
// refreshSingleFlight); if the stored token already differs from
// failedToken, another caller refreshed first and that token is returned
// without a new request.
func (s *Service) Refresh(ctx context.Context, failedToken string) (string, error) {
	s.mu.Lock()
	if s.circuitOpen {
		s.mu.Unlock()
		return "", ErrNeedsLogin
	}
	if failedToken != "" {
		if cur, err := s.store.Get(KeyToken); err == nil && cur != "" && cur != failedToken {
			s.mu.Unlock()
			return cur, nil
		}
	}
	if s.inFlight != nil {
		call := s.inFlight
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-call.done:
			return call.token, call.err
		}
	}
	call := &refreshCall{done: make(chan struct{})}
	s.inFlight = call
	s.mu.Unlock()

	token, err := s.refreshNow(ctx)

	s.mu.Lock()
	tripped := false
	if err != nil {
		s.consecutiveFailures++
		if s.consecutiveFailures >= s.circuitThreshold {
			s.circuitOpen = true
			tripped = true
		}
	} else {
		s.consecutiveFailures = 0
		s.circuitOpen = false
	}
	call.token, call.err = token, err
	s.inFlight = nil
	close(call.done)
	s.mu.Unlock()

	if tripped {
		// Circuit tripped: clear credentials (auth_service.dart
		// handleCircuitTripped) and report re-login instead of the raw
		// refresh error so callers never spin a silent retry loop.
		s.clearCredentials()
		return "", ErrNeedsLogin
	}
	return token, err
}

// refreshNow performs one re-login with stored credentials.
func (s *Service) refreshNow(ctx context.Context) (string, error) {
	user, err := s.store.Get(KeyUsername)
	if err != nil {
		return "", err
	}
	hash, err := s.store.Get(KeyPasswordHash)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(user) == "" || strings.TrimSpace(hash) == "" {
		return "", ErrNoStoredCredentials
	}
	token, err := s.loginWithHash(ctx, user, hash)
	if err != nil {
		return "", err
	}
	if err := s.store.Set(KeyToken, token); err != nil {
		return "", err
	}
	return token, nil
}

// CurrentToken returns the stored token, refreshing first when it expires
// within the pre-refresh window. "" means guest mode (no token, no error).
func (s *Service) CurrentToken(ctx context.Context) (string, error) {
	token, err := s.store.Get(KeyToken)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(token) == "" {
		return "", nil
	}
	if IsTokenExpiringSoon(token, s.preRefreshWindow, s.now()) {
		return s.Refresh(ctx, token)
	}
	return token, nil
}

// GetMe calls GET /api/me and parses the user info. Network errors
// propagate; callers that only verify permissions should tolerate them
// (verifyRemotePermissionsQuietly semantics).
func (s *Service) GetMe(ctx context.Context) (UserInfo, error) {
	resp, err := s.Do(ctx, http.MethodGet, s.BaseURL()+"/api/me", nil)
	if err != nil {
		return UserInfo{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return UserInfo{}, err
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return UserInfo{}, fmt.Errorf("auth: /api/me 响应无法解析: %w", err)
	}
	if env.Code != 200 {
		return UserInfo{}, &OpenListError{Code: env.Code, Message: env.Message}
	}
	var raw struct {
		ID         int    `json:"id"`
		Username   string `json:"username"`
		BasePath   string `json:"base_path"`
		Role       int    `json:"role"`
		Disabled   bool   `json:"disabled"`
		Permission int    `json:"permission"`
	}
	if err := json.Unmarshal(env.Data, &raw); err != nil {
		return UserInfo{}, fmt.Errorf("auth: /api/me 数据无法解析: %w", err)
	}
	info := UserInfo{
		ID: raw.ID, Username: raw.Username, BasePath: raw.BasePath,
		Role: raw.Role, Disabled: raw.Disabled, Permission: raw.Permission,
	}
	if info.BasePath == "" {
		info.BasePath = "/"
	}
	info.IsGuest = info.Username == "guest" || (info.ID == 2 && info.Username == "")
	return info, nil
}

// Do performs an authenticated request: the stored token is sent as a bare
// `Authorization` header (no `Bearer ` prefix, same as Flutter). On HTTP
// 401 or an envelope code 401 it refreshes once (single-flight) and retries
// the request exactly once. The returned response body is fully buffered so
// callers can read it after the 401 check.
func (s *Service) Do(ctx context.Context, method, url string, body []byte) (*http.Response, error) {
	token, err := s.CurrentToken(ctx)
	if err != nil {
		return nil, err
	}
	resp, respBody, err := s.doOnce(ctx, method, url, body, token)
	if err != nil {
		return nil, err
	}
	if !isUnauthorized(resp, respBody) || strings.TrimSpace(token) == "" {
		// Guest mode has no credentials to refresh with: return the
		// response as-is so the caller surfaces the 401 itself.
		return &http.Response{
			Status: resp.Status, StatusCode: resp.StatusCode,
			Header: resp.Header, Body: io.NopCloser(bytes.NewReader(respBody)),
		}, nil
	}
	// One single-flight refresh + one retry, then whatever comes back stands.
	newToken, err := s.Refresh(ctx, token)
	if err != nil {
		return nil, err
	}
	resp2, respBody2, err := s.doOnce(ctx, method, url, body, newToken)
	if err != nil {
		return nil, err
	}
	return &http.Response{
		Status: resp2.Status, StatusCode: resp2.StatusCode,
		Header: resp2.Header, Body: io.NopCloser(bytes.NewReader(respBody2)),
	}, nil
}

func (s *Service) doOnce(ctx context.Context, method, url string, body []byte, token string) (*http.Response, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", token)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	return resp, respBody, nil
}

// isUnauthorized mirrors JwtAuthInterceptor._isBusinessUnauthorized: HTTP
// 401, or HTTP 200 with a JSON envelope code 401.
func isUnauthorized(resp *http.Response, body []byte) bool {
	if resp.StatusCode == http.StatusUnauthorized {
		return true
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return false
	}
	return env.Code == http.StatusUnauthorized
}

// loginWithHash POSTs {username, passwordHash} to /api/auth/login/hash and
// unwraps the token. No interceptor runs here (same as Flutter's authDio).
func (s *Service) loginWithHash(ctx context.Context, username, passwordHash string) (string, error) {
	payload, err := json.Marshal(map[string]string{
		"username": username,
		"password": passwordHash,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.BaseURL()+"/api/auth/login/hash", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return "", fmt.Errorf("auth: 登录响应无法解析: %w", err)
	}
	if env.Code != 200 {
		return "", &OpenListError{Code: env.Code, Message: env.Message}
	}
	var data struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || strings.TrimSpace(data.Token) == "" {
		return "", errors.New("auth: 登录响应缺少 token")
	}
	return strings.TrimSpace(data.Token), nil
}

// API is the bindable frontend facade over Service. Only JSON-safe methods
// live here, so the token itself is never callable from TypeScript.
type API struct {
	svc *Service
}

// NewAPI wraps svc for mygo.Bind.
func NewAPI(svc *Service) *API { return &API{svc: svc} }

// Login runs S2 login when apiclient is wired, else rejects new OpenList logins.
func (a *API) Login(ctx context.Context, username, password string) (AuthState, error) {
	if a.svc.api != nil {
		return a.svc.LoginV2(ctx, username, password)
	}
	return AuthState{}, ErrLoginUnavailable
}

// Logout clears credentials and returns to guest mode.
func (a *API) Logout() error {
	if a.svc.api != nil {
		return a.svc.LogoutV2(context.Background())
	}
	return a.svc.Logout()
}

// Status returns the current auth snapshot.
func (a *API) Status() (AuthState, error) {
	if a.svc.api != nil {
		return a.svc.StatusV2()
	}
	return a.svc.Status()
}

// EnsureFreshToken refreshes the token when it expires within 2h.
func (a *API) EnsureFreshToken(ctx context.Context) error {
	if a.svc.api != nil {
		return a.svc.EnsureFreshTokenV2(ctx)
	}
	return a.svc.EnsureFreshToken(ctx)
}

// GetMe returns the /api/me user info.
func (a *API) GetMe(ctx context.Context) (UserInfo, error) {
	return a.svc.GetMe(ctx)
}
