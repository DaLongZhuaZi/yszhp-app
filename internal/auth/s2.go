package auth

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"yszhp-mygo-spike/internal/apiclient"
)

// S2 token storage keys in TokenStore.
const (
	KeyV2AccessToken  = "yszhp_v2_access_token"
	KeyV2RefreshToken = "yszhp_v2_refresh_token"
	KeyV2IssuedAt     = "yszhp_v2_issued_at"
	KeyV2ExpiresAt    = "yszhp_v2_expires_at"
	KeyV2Email        = "yszhp_v2_email"
)

// MaxRefreshAge enforces the server-side 90-day ceiling counted from the
// initial login timestamp.
const MaxRefreshAge = 90 * 24 * time.Hour

// WithAPIClient wires the unified gateway apiclient for S2 auth.
func WithAPIClient(c *apiclient.Client) Option {
	return func(s *Service) { s.api = c }
}

// ClearLegacyOpenListTokens removes old OpenList JWT keys so they are
// never carried into the new gateway endpoints.
func (s *Service) ClearLegacyOpenListTokens() {
	if s.store == nil {
		return
	}
	_ = s.store.Delete(KeyToken)
	_ = s.store.Delete(KeyUsername)
	_ = s.store.Delete(KeyPasswordHash)
	_ = s.store.Delete(KeyOpenListBase)
}

func (s *Service) clearV2Credentials() {
	_ = s.store.Delete(KeyV2AccessToken)
	_ = s.store.Delete(KeyV2RefreshToken)
	_ = s.store.Delete(KeyV2IssuedAt)
	_ = s.store.Delete(KeyV2ExpiresAt)
	_ = s.store.Delete(KeyV2Email)
	if s.api != nil {
		s.api.SetJWT("")
	}
}

// RestoreV2Session loads persisted S2 tokens into the apiclient (if valid
// and within the 90-day ceiling) and drops legacy OpenList credentials.
func (s *Service) RestoreV2Session() {
	s.ClearLegacyOpenListTokens()
	if s.api == nil {
		return
	}
	if s.isV2CeilingExceeded() {
		s.clearV2Credentials()
		return
	}
	tok, err := s.store.Get(KeyV2AccessToken)
	if err == nil && strings.TrimSpace(tok) != "" {
		s.api.SetJWT(strings.TrimSpace(tok))
	}
}

func (s *Service) isV2CeilingExceeded() bool {
	raw, err := s.store.Get(KeyV2IssuedAt)
	if err != nil || strings.TrimSpace(raw) == "" {
		return false
	}
	sec, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || sec <= 0 {
		return true
	}
	issuedAt := time.Unix(sec, 0).UTC()
	return !s.now().UTC().Before(issuedAt.Add(MaxRefreshAge))
}

func (s *Service) saveV2Pair(email string, resp *apiclient.LoginResponse, preserveIssuedAt bool) error {
	now := s.now().UTC()
	if err := s.store.Set(KeyV2AccessToken, resp.Token); err != nil {
		return err
	}
	if err := s.store.Set(KeyV2RefreshToken, resp.RefreshToken); err != nil {
		return err
	}
	exp := now.Add(time.Duration(resp.ExpiresIn) * time.Second)
	if resp.ExpiresIn <= 0 {
		if parsed, ok := decodeJWTExpiry(resp.Token); ok {
			exp = parsed
		} else {
			exp = now.Add(2 * time.Hour)
		}
	}
	if err := s.store.Set(KeyV2ExpiresAt, strconv.FormatInt(exp.Unix(), 10)); err != nil {
		return err
	}
	if !preserveIssuedAt {
		if err := s.store.Set(KeyV2IssuedAt, strconv.FormatInt(now.Unix(), 10)); err != nil {
			return err
		}
	}
	if email != "" {
		if err := s.store.Set(KeyV2Email, email); err != nil {
			return err
		}
	}
	if s.api != nil {
		s.api.SetJWT(resp.Token)
	}
	return nil
}

// RegisterV2 registers a new account via POST /auth/register.
func (s *Service) RegisterV2(ctx context.Context, email, password string, token ...string) (*apiclient.RegisterResponse, error) {
	if s.api == nil {
		return nil, ErrLoginUnavailable
	}
	return s.api.Register(ctx, strings.TrimSpace(email), password, token...)
}

// VerifyV2 confirms an email address using the 6-digit verification code.
func (s *Service) VerifyV2(ctx context.Context, email, code string) error {
	if s.api == nil {
		return ErrLoginUnavailable
	}
	return s.api.Verify(ctx, strings.TrimSpace(email), strings.TrimSpace(code))
}

// VerifyResendV2 requests another verification email.
func (s *Service) VerifyResendV2(ctx context.Context, email string) error {
	if s.api == nil {
		return ErrLoginUnavailable
	}
	return s.api.VerifyResend(ctx, strings.TrimSpace(email))
}

// LoginV2 authenticates against the unified gateway API and persists the session.
func (s *Service) LoginV2(ctx context.Context, email, password string, token ...string) (AuthState, error) {
	if s.api == nil {
		return AuthState{}, ErrLoginUnavailable
	}
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return AuthState{}, errors.New("auth: 邮箱和密码不能为空")
	}
	s.ClearLegacyOpenListTokens()
	resp, err := s.api.Login(ctx, email, password, token...)
	if err != nil {
		return AuthState{}, err
	}
	if err := s.saveV2Pair(email, resp, false); err != nil {
		return AuthState{}, err
	}
	s.mu.Lock()
	s.consecutiveFailures = 0
	s.circuitOpen = false
	s.mu.Unlock()
	return s.StatusV2()
}

// LogoutV2 revokes the server refresh token (best-effort) and clears local credentials.
func (s *Service) LogoutV2(ctx context.Context) error {
	if s.api != nil {
		if ref, err := s.store.Get(KeyV2RefreshToken); err == nil && strings.TrimSpace(ref) != "" {
			if tok, err := s.store.Get(KeyV2AccessToken); err == nil && strings.TrimSpace(tok) != "" {
				s.api.SetJWT(strings.TrimSpace(tok))
				_ = s.api.Logout(ctx, strings.TrimSpace(ref))
			}
		}
	}
	s.clearV2Credentials()
	s.ClearLegacyOpenListTokens()
	s.mu.Lock()
	s.consecutiveFailures = 0
	s.circuitOpen = false
	s.mu.Unlock()
	return nil
}

// ChangePasswordV2 updates the signed-in user's password.
func (s *Service) ChangePasswordV2(ctx context.Context, oldPassword, newPassword string) error {
	if s.api == nil {
		return ErrLoginUnavailable
	}
	if err := s.EnsureFreshTokenV2(ctx); err != nil {
		return err
	}
	return s.api.ChangePassword(ctx, oldPassword, newPassword)
}

// StatusV2 returns the current S2 session snapshot without touching the network.
func (s *Service) StatusV2() (AuthState, error) {
	if s.isV2CeilingExceeded() {
		s.clearV2Credentials()
		return AuthState{Mode: "guest", Username: "guest"}, nil
	}
	tok, err := s.store.Get(KeyV2AccessToken)
	if err != nil {
		return AuthState{}, err
	}
	if strings.TrimSpace(tok) == "" {
		s.mu.Lock()
		open := s.circuitOpen
		s.mu.Unlock()
		mode := "guest"
		if open {
			mode = "circuit_open"
		}
		return AuthState{Mode: mode, Username: "guest"}, nil
	}
	email, _ := s.store.Get(KeyV2Email)
	if email == "" {
		email = "user"
	}
	var expUnix int64
	if raw, err := s.store.Get(KeyV2ExpiresAt); err == nil && raw != "" {
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
			expUnix = v
		}
	}
	if expUnix == 0 {
		if exp, ok := decodeJWTExpiry(tok); ok {
			expUnix = exp.Unix()
		}
	}
	return AuthState{
		Mode:          "authenticated",
		Username:      email,
		ExpiresAtUnix: expUnix,
	}, nil
}

// EnsureFreshTokenV2 refreshes the S2 access token if within the pre-refresh window.
func (s *Service) EnsureFreshTokenV2(ctx context.Context) error {
	if s.api == nil {
		return nil
	}
	tok, err := s.store.Get(KeyV2AccessToken)
	if err != nil {
		return err
	}
	if strings.TrimSpace(tok) == "" {
		return nil
	}
	if s.isV2CeilingExceeded() {
		s.clearV2Credentials()
		return ErrNeedsLogin
	}
	var expUnix int64
	if raw, err := s.store.Get(KeyV2ExpiresAt); err == nil && raw != "" {
		expUnix, _ = strconv.ParseInt(raw, 10, 64)
	}
	window := s.preRefreshWindow
	if window > 5*time.Minute {
		window = 5 * time.Minute
	}
	expiring := expUnix == 0 || !time.Unix(expUnix, 0).UTC().After(s.now().UTC().Add(window))
	if expiring {
		_, err := s.RefreshV2(ctx, tok)
		return err
	}
	s.api.SetJWT(strings.TrimSpace(tok))
	return nil
}

// RefreshV2 exchanges the stored refresh token with single-flight deduplication,
// enforcing the 90-day ceiling from initial login.
func (s *Service) RefreshV2(ctx context.Context, failedToken string) (string, error) {
	if s.api == nil {
		return "", ErrLoginUnavailable
	}
	if s.isV2CeilingExceeded() {
		s.clearV2Credentials()
		return "", ErrNeedsLogin
	}

	s.mu.Lock()
	if failedToken != "" {
		if cur, err := s.store.Get(KeyV2AccessToken); err == nil && cur != "" && cur != failedToken {
			s.mu.Unlock()
			s.api.SetJWT(cur)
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

	ref, rerr := s.store.Get(KeyV2RefreshToken)
	var newTok string
	var err error
	if rerr != nil {
		err = rerr
	} else if strings.TrimSpace(ref) == "" {
		err = ErrNoStoredCredentials
	} else {
		var resp *apiclient.LoginResponse
		resp, err = s.api.Refresh(ctx, strings.TrimSpace(ref))
		if err == nil {
			err = s.saveV2Pair("", resp, true)
			if err == nil {
				newTok = resp.Token
			}
		} else {
			var apiErr *apiclient.APIError
			if errors.As(err, &apiErr) && (apiErr.StatusCode == 401 || apiErr.StatusCode == 403) {
				s.clearV2Credentials()
				err = ErrNeedsLogin
			}
		}
	}

	s.mu.Lock()
	if err == nil {
		s.consecutiveFailures = 0
		s.circuitOpen = false
	} else if errors.Is(err, ErrNeedsLogin) {
		s.circuitOpen = true
	}
	call.token, call.err = newTok, err
	s.inFlight = nil
	close(call.done)
	s.mu.Unlock()
	return newTok, err
}

// MeV2 fetches the user profile via GET /auth/me.
func (s *Service) MeV2(ctx context.Context) (*apiclient.UserProfile, error) {
	if s.api == nil {
		return nil, ErrLoginUnavailable
	}
	if err := s.EnsureFreshTokenV2(ctx); err != nil {
		return nil, err
	}
	me, err := s.api.Me(ctx)
	if err != nil {
		var apiErr *apiclient.APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 401 {
			if tok, _ := s.store.Get(KeyV2AccessToken); tok != "" {
				if _, rerr := s.RefreshV2(ctx, tok); rerr == nil {
					return s.api.Me(ctx)
				}
			}
		}
		return nil, err
	}
	return me, nil
}
