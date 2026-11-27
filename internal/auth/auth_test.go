package auth

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// makeTestJWT builds an unsigned JWT with the given exp (unix seconds).
// Only the payload is ever parsed, so no signature is needed.
func makeTestJWT(expUnix int64) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, expUnix)))
	return header + "." + payload + ".sig"
}

func writeEnvelope(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := json.Marshal(map[string]any{"code": code, "message": "ok", "data": data})
	_, _ = w.Write(body)
}

// mockOpenList serves /api/auth/login/hash and /api/me. loginHits counts
// login calls; loginToken is the token returned; loginDelay stalls logins.
type mockOpenList struct {
	server     *httptest.Server
	loginHits  atomic.Int32
	loginToken string
	loginDelay time.Duration
	loginCode  int // 200 = success
	meBody     map[string]any
	meStatus   int
	meEnvelope bool // if false, /api/me returns a raw 401 status

	mu             sync.Mutex
	seenAuthHeader []string
}

func newMockOpenList(t *testing.T, token string) *mockOpenList {
	t.Helper()
	m := &mockOpenList{loginToken: token, loginCode: 200, meEnvelope: true}
	m.meBody = map[string]any{
		"id": 3, "username": "reader", "base_path": "/", "role": 0,
		"disabled": false, "permission": 0,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login/hash", func(w http.ResponseWriter, r *http.Request) {
		m.loginHits.Add(1)
		if m.loginDelay > 0 {
			time.Sleep(m.loginDelay)
		}
		var raw map[string]string
		_ = json.NewDecoder(r.Body).Decode(&raw)
		username, passwordHash := raw["username"], raw["password"]
		if username == "" || passwordHash == "" {
			writeEnvelope(w, 400, nil)
			return
		}
		if m.loginCode != 200 {
			writeEnvelope(w, m.loginCode, nil)
			return
		}
		writeEnvelope(w, 200, map[string]string{"token": m.loginToken})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.seenAuthHeader = append(m.seenAuthHeader, r.Header.Get("Authorization"))
		m.mu.Unlock()
		if !m.meEnvelope {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(m.meStatus)
		if m.meStatus == 0 || m.meStatus == 200 {
			writeEnvelope(w, 200, m.meBody)
		} else {
			writeEnvelope(w, m.meStatus, nil)
		}
	})
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func TestHashPasswordVector(t *testing.T) {
	// sha256("test-password-123" + "-https://github.com/alist-org/alist"),
	// computed with sha256sum, not with the code under test.
	const want = "187a3efb7288e10ef71edc4b7c7626e2e5de706f1491bd75ddab1bfe5edb3f76"
	if got := HashPassword("test-password-123"); got != want {
		t.Fatalf("HashPassword = %s, want %s", got, want)
	}
	// The hash never equals the plaintext and differs per password.
	if HashPassword("a") == HashPassword("b") {
		t.Fatal("different passwords hashed identically")
	}
}

func TestIsTokenExpiringSoon(t *testing.T) {
	now := time.Now()
	far := makeTestJWT(now.Add(48 * time.Hour).Unix())
	soon := makeTestJWT(now.Add(30 * time.Minute).Unix())
	past := makeTestJWT(now.Add(-time.Hour).Unix())

	if IsTokenExpiringSoon("", 2*time.Hour, now) {
		t.Error("empty token (guest) must not count as expiring")
	}
	if IsTokenExpiringSoon(far, 2*time.Hour, now) {
		t.Error("token expiring in 48h must not count as expiring soon")
	}
	if !IsTokenExpiringSoon(soon, 2*time.Hour, now) {
		t.Error("token expiring in 30m must count as expiring soon")
	}
	if !IsTokenExpiringSoon(past, 2*time.Hour, now) {
		t.Error("expired token must count as expiring soon")
	}
	if !IsTokenExpiringSoon("not-a-jwt", 2*time.Hour, now) {
		t.Error("malformed non-empty token must count as expiring soon")
	}
}

func TestLoginStoresHashNotPlaintext(t *testing.T) {
	token := makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	mock := newMockOpenList(t, token)
	store := NewMemoryTokenStore()
	svc := NewService(store, WithBaseURL(mock.server.URL))

	state, err := svc.Login(t.Context(), "reader", "test-password-123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if state.Mode != "authenticated" || state.Username != "reader" {
		t.Fatalf("unexpected state: %+v", state)
	}
	if got, _ := store.Get(KeyToken); got != token {
		t.Fatalf("stored token mismatch")
	}
	if got, _ := store.Get(KeyPasswordHash); got != HashPassword("test-password-123") {
		t.Fatalf("stored hash is not the salted SHA-256")
	}
	// The plaintext password must not appear anywhere in the store.
	for _, k := range []string{KeyToken, KeyUsername, KeyPasswordHash, KeyOpenListBase} {
		v, _ := store.Get(k)
		if strings.Contains(v, "test-password-123") {
			t.Fatalf("plaintext password leaked into store key %s", k)
		}
	}
	// /api/me was called with the bare token (no Bearer prefix).
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if len(mock.seenAuthHeader) == 0 || mock.seenAuthHeader[0] != token {
		t.Fatalf("Authorization header = %v, want bare token", mock.seenAuthHeader)
	}
}

func TestLoginFailure(t *testing.T) {
	mock := newMockOpenList(t, "unused")
	mock.loginCode = 403
	svc := NewService(NewMemoryTokenStore(), WithBaseURL(mock.server.URL))
	if _, err := svc.Login(t.Context(), "reader", "wrong"); err == nil {
		t.Fatal("Login with a 403 server must fail")
	} else {
		var ole *OpenListError
		if !errors.As(err, &ole) || ole.Code != 403 {
			t.Fatalf("want OpenListError 403, got %v", err)
		}
	}
}

func TestRefreshSingleFlight(t *testing.T) {
	oldToken := makeTestJWT(time.Now().Add(30 * time.Minute).Unix()) // expiring soon
	newToken := makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	mock := newMockOpenList(t, newToken)
	mock.loginDelay = 200 * time.Millisecond
	store := NewMemoryTokenStore()
	_ = store.Set(KeyToken, oldToken)
	_ = store.Set(KeyUsername, "reader")
	_ = store.Set(KeyPasswordHash, HashPassword("test-password-123"))
	svc := NewService(store, WithBaseURL(mock.server.URL))

	const callers = 8
	results := make([]string, callers)
	errs := make([]error, callers)
	var wg sync.WaitGroup
	for i := range callers {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = svc.Refresh(t.Context(), oldToken)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("caller %d: %v", i, err)
		}
		if results[i] != newToken {
			t.Fatalf("caller %d got wrong token", i)
		}
	}
	if got := mock.loginHits.Load(); got != 1 {
		t.Fatalf("login endpoint hit %d times, want exactly 1 (single-flight)", got)
	}
}

func TestRefreshAlreadyRefreshed(t *testing.T) {
	// A second caller whose failedToken is stale gets the current token
	// without a new login request.
	newToken := makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	mock := newMockOpenList(t, newToken)
	store := NewMemoryTokenStore()
	_ = store.Set(KeyToken, newToken)
	_ = store.Set(KeyUsername, "reader")
	_ = store.Set(KeyPasswordHash, HashPassword("test-password-123"))
	svc := NewService(store, WithBaseURL(mock.server.URL))

	got, err := svc.Refresh(t.Context(), "stale-token")
	if err != nil || got != newToken {
		t.Fatalf("Refresh = %q, %v; want current token, no error", got, err)
	}
	if hits := mock.loginHits.Load(); hits != 0 {
		t.Fatalf("login endpoint hit %d times, want 0", hits)
	}
}

func TestCircuitBreakerClearsCredentials(t *testing.T) {
	mock := newMockOpenList(t, "unused")
	mock.loginCode = 500 // every refresh fails
	store := NewMemoryTokenStore()
	_ = store.Set(KeyToken, makeTestJWT(time.Now().Add(30*time.Minute).Unix()))
	_ = store.Set(KeyUsername, "reader")
	_ = store.Set(KeyPasswordHash, HashPassword("test-password-123"))
	svc := NewService(store, WithBaseURL(mock.server.URL))

	// First failure: counted, raw error, credentials kept.
	if _, err := svc.Refresh(t.Context(), ""); err == nil {
		t.Fatal("first refresh must fail")
	} else if errors.Is(err, ErrNeedsLogin) {
		t.Fatal("first failure must not trip the circuit yet")
	}
	if got, _ := store.Get(KeyToken); got == "" {
		t.Fatal("credentials cleared too early (after 1 failure)")
	}

	// Second consecutive failure: circuit trips, credentials cleared.
	if _, err := svc.Refresh(t.Context(), ""); !errors.Is(err, ErrNeedsLogin) {
		t.Fatalf("second refresh must return ErrNeedsLogin, got %v", err)
	}
	for _, k := range []string{KeyToken, KeyUsername, KeyPasswordHash} {
		if got, _ := store.Get(k); got != "" {
			t.Fatalf("store key %s not cleared after trip", k)
		}
	}
	hitsAfterTrip := mock.loginHits.Load()

	// Further refreshes fail fast without touching the network.
	if _, err := svc.Refresh(t.Context(), ""); !errors.Is(err, ErrNeedsLogin) {
		t.Fatalf("post-trip refresh must return ErrNeedsLogin, got %v", err)
	}
	if got := mock.loginHits.Load(); got != hitsAfterTrip {
		t.Fatalf("post-trip refresh hit the network (%d -> %d)", hitsAfterTrip, got)
	}

	// A fresh login resets the circuit.
	mock.loginCode = 200
	mock.loginToken = makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	if _, err := svc.Login(t.Context(), "reader", "test-password-123"); err != nil {
		t.Fatalf("Login after trip: %v", err)
	}
	if got, _ := store.Get(KeyToken); got != mock.loginToken {
		t.Fatal("token not stored after re-login")
	}
}

func TestEnsureFreshToken(t *testing.T) {
	// Expiring-soon token triggers a refresh; a fresh token does not.
	expiring := makeTestJWT(time.Now().Add(30 * time.Minute).Unix())
	fresh := makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	newToken := makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	mock := newMockOpenList(t, newToken)
	store := NewMemoryTokenStore()
	_ = store.Set(KeyUsername, "reader")
	_ = store.Set(KeyPasswordHash, HashPassword("test-password-123"))
	svc := NewService(store, WithBaseURL(mock.server.URL))

	_ = store.Set(KeyToken, expiring)
	if err := svc.EnsureFreshToken(t.Context()); err != nil {
		t.Fatalf("EnsureFreshToken (expiring): %v", err)
	}
	if got, _ := store.Get(KeyToken); got != newToken {
		t.Fatal("expiring token was not refreshed")
	}
	hits := mock.loginHits.Load()

	_ = store.Set(KeyToken, fresh)
	if err := svc.EnsureFreshToken(t.Context()); err != nil {
		t.Fatalf("EnsureFreshToken (fresh): %v", err)
	}
	if got := mock.loginHits.Load(); got != hits {
		t.Fatalf("fresh token triggered a refresh (%d -> %d)", hits, got)
	}

	// Guest mode (no token) is a no-op.
	_ = store.Delete(KeyToken)
	if err := svc.EnsureFreshToken(t.Context()); err != nil {
		t.Fatalf("EnsureFreshToken (guest): %v", err)
	}
}

func TestGetMeAndDo401Retry(t *testing.T) {
	// /api/me answers 401 once, then 200 after the single-flight refresh.
	oldToken := makeTestJWT(time.Now().Add(48 * time.Hour).Unix())
	newToken := makeTestJWT(time.Now().Add(49 * time.Hour).Unix())
	mock := newMockOpenList(t, newToken)
	var meCalls atomic.Int32
	// Wrap: first /api/me call returns HTTP 401, later ones succeed.
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/login/hash", func(w http.ResponseWriter, r *http.Request) {
		mock.loginHits.Add(1)
		writeEnvelope(w, 200, map[string]string{"token": newToken})
	})
	mux.HandleFunc("/api/me", func(w http.ResponseWriter, r *http.Request) {
		if meCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeEnvelope(w, 200, mock.meBody)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	store := NewMemoryTokenStore()
	_ = store.Set(KeyToken, oldToken)
	_ = store.Set(KeyUsername, "reader")
	_ = store.Set(KeyPasswordHash, HashPassword("test-password-123"))
	svc := NewService(store, WithBaseURL(srv.URL))

	me, err := svc.GetMe(t.Context())
	if err != nil {
		t.Fatalf("GetMe after 401 retry: %v", err)
	}
	if me.Username != "reader" {
		t.Fatalf("GetMe username = %q", me.Username)
	}
	if got, _ := store.Get(KeyToken); got != newToken {
		t.Fatal("token was not refreshed after 401")
	}
	if mock.loginHits.Load() != 1 {
		t.Fatalf("login hits = %d, want 1", mock.loginHits.Load())
	}
	if meCalls.Load() != 2 {
		t.Fatalf("/api/me calls = %d, want 2 (one retry)", meCalls.Load())
	}
}

func TestLogoutAndStatus(t *testing.T) {
	store := NewMemoryTokenStore()
	_ = store.Set(KeyToken, makeTestJWT(time.Now().Add(48*time.Hour).Unix()))
	_ = store.Set(KeyUsername, "reader")
	svc := NewService(store)

	st, err := svc.Status()
	if err != nil || st.Mode != "authenticated" || st.Username != "reader" {
		t.Fatalf("Status = %+v, %v", st, err)
	}
	if st.ExpiresAtUnix == 0 {
		t.Fatal("Status must report the token expiry")
	}
	if err := svc.Logout(); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	st, _ = svc.Status()
	if st.Mode != "guest" {
		t.Fatalf("Status after logout = %+v", st)
	}
	if got, _ := store.Get(KeyToken); got != "" {
		t.Fatal("token not cleared by logout")
	}
}

func TestMemoryTokenStore(t *testing.T) {
	s := NewMemoryTokenStore()
	if err := s.Set("k", "v"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get("k"); got != "v" {
		t.Fatalf("Get = %q", got)
	}
	if err := s.Delete("k"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get("k"); got != "" {
		t.Fatalf("Get after Delete = %q", got)
	}
	_ = s.Set("a", "1")
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get("a"); got != "" {
		t.Fatal("Clear did not empty the store")
	}
}

// --- M2 login gate ---

// TestAPILoginUnavailable pins the M2 gate: the frontend-facing
// Login refuses immediately with "主站已停服，登录不可用" and makes
// no network request at all (the mock server would count a hit).
func TestAPILoginUnavailable(t *testing.T) {
	mock := newMockOpenList(t, "unused")
	svc := NewService(NewMemoryTokenStore(), WithBaseURL(mock.server.URL))
	api := NewAPI(svc)
	if _, err := api.Login(t.Context(), "reader", "test-password-123"); !errors.Is(err, ErrLoginUnavailable) {
		t.Fatalf("API.Login = %v, want ErrLoginUnavailable", err)
	}
	if got := mock.loginHits.Load(); got != 0 {
		t.Fatalf("login endpoint hit %d times, want 0 (no request on unavailable login)", got)
	}
}

// TestStatusGuestDoesNotBlock: with no stored token, Status returns
// guest mode without touching the network (startup never waits on
// login). No server is involved at all.
func TestStatusGuestDoesNotBlock(t *testing.T) {
	svc := NewService(NewMemoryTokenStore())
	st, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Mode != "guest" || st.Username != "guest" {
		t.Fatalf("Status = %+v, want guest mode", st)
	}
}

// TestEnsureFreshTokenGuestSilent: with no stored token,
// EnsureFreshToken is a silent no-op — no error, no login attempt.
func TestEnsureFreshTokenGuestSilent(t *testing.T) {
	mock := newMockOpenList(t, "unused")
	svc := NewService(NewMemoryTokenStore(), WithBaseURL(mock.server.URL))
	if err := svc.EnsureFreshToken(t.Context()); err != nil {
		t.Fatalf("EnsureFreshToken (guest): %v", err)
	}
	if got := mock.loginHits.Load(); got != 0 {
		t.Fatalf("login endpoint hit %d times, want 0 (guest must stay silent)", got)
	}
}
