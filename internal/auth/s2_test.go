package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"yszhp-mygo-spike/internal/apiclient"
)

func TestS2AuthLifecycleAnd90DayCeiling(t *testing.T) {
	now := time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC)
	var refreshCalls atomic.Int32
	var logoutCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/auth/register":
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"user_id": 1, "email_verification_required": true})
		case "/auth/verify":
			_ = json.NewEncoder(w).Encode(map[string]bool{"verified": true})
		case "/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "acc-1", "expires_in": 7200, "refresh_token": "ref-1",
			})
		case "/auth/refresh":
			n := refreshCalls.Add(1)
			if n >= 3 {
				w.WriteHeader(http.StatusUnauthorized)
				_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_token", "message": "refresh expired"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "acc-2", "expires_in": 7200, "refresh_token": "ref-2",
			})
		case "/auth/logout":
			logoutCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]bool{"ok": true})
		}
	}))
	defer srv.Close()

	st := NewMemoryTokenStore()
	// Seed legacy OpenList JWT to ensure startup migration cleans it.
	_ = st.Set(KeyToken, "old-openlist-jwt")
	_ = st.Set(KeyPasswordHash, "old-hash")

	client := apiclient.NewClient(apiclient.WithBaseURL(srv.URL))
	svc := NewService(st, WithAPIClient(client), WithNow(func() time.Time { return now }))

	if legacy, _ := st.Get(KeyToken); legacy != "" {
		t.Fatalf("legacy OpenList token was not cleared: %q", legacy)
	}

	ctx := context.Background()
	if _, err := svc.RegisterV2(ctx, "u@test.com", "Pass1234"); err != nil {
		t.Fatal(err)
	}
	if err := svc.VerifyV2(ctx, "u@test.com", "123456"); err != nil {
		t.Fatal(err)
	}

	apiFacade := NewAPI(svc)
	state, err := apiFacade.Login(ctx, "u@test.com", "Pass1234")
	if err != nil || state.Mode != "authenticated" || state.Username != "u@test.com" {
		t.Fatalf("LoginV2 state = %+v, err = %v", state, err)
	}

	// Single-flight concurrent refresh when token enters 5m pre-refresh window (116m elapsed out of 120m).
	now = now.Add(116 * time.Minute)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := apiFacade.EnsureFreshToken(ctx); err != nil {
				t.Errorf("concurrent EnsureFreshToken: %v", err)
			}
		}()
	}
	wg.Wait()
	if refreshCalls.Load() != 1 {
		t.Fatalf("expected 1 single-flight refresh, got %d", refreshCalls.Load())
	}

	// Ensure initial issued_at was preserved across refresh.
	issuedStr, _ := st.Get(KeyV2IssuedAt)
	issuedSec, _ := strconv.ParseInt(issuedStr, 10, 64)
	if time.Unix(issuedSec, 0).UTC() != time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC) {
		t.Fatalf("issued_at mutated on refresh: %s", issuedStr)
	}

	// Logout clears credentials and notifies server.
	if err := apiFacade.Logout(); err != nil {
		t.Fatal(err)
	}
	if logoutCalls.Load() != 1 {
		t.Fatalf("expected 1 logout API call, got %d", logoutCalls.Load())
	}
	stAfter, _ := apiFacade.Status()
	if stAfter.Mode != "guest" {
		t.Fatalf("expected guest after logout, got %+v", stAfter)
	}

	// Login again and test 90-day hard ceiling.
	_, err = apiFacade.Login(ctx, "u@test.com", "Pass1234")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(MaxRefreshAge + time.Second)
	if err := apiFacade.EnsureFreshToken(ctx); !errors.Is(err, ErrNeedsLogin) {
		t.Fatalf("expected ErrNeedsLogin past 90d ceiling, got %v", err)
	}
}
