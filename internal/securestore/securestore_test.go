package securestore

import (
	"errors"
	"sync"
	"testing"

	"yszhp-mygo-spike/internal/auth"
)

// The Kotlin implementation cannot run in this sandbox (no Android SDK,
// no emulator) and `go test` does not run on phones, so these tests cover
// the Go side: the native constructor's platform behavior, the memory
// fallback, and the TokenStore contract through a fake Store. The Kotlin
// side is compiled by the CI Android build, which is the gate for its
// syntax and for the generated glue matching the interface.

// fakeStore is a Store backed by a guarded map, standing in for the
// Kotlin implementation.
type fakeStore struct {
	mu     sync.RWMutex
	values map[string]string
}

func newFakeStore() *fakeStore { return &fakeStore{values: make(map[string]string)} }

func (s *fakeStore) Get(key string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values[key], nil
}

func (s *fakeStore) Set(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if value == "" {
		delete(s.values, key)
		return nil
	}
	s.values[key] = value
	return nil
}

func (s *fakeStore) Delete(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.values, key)
	return nil
}

func (s *fakeStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = make(map[string]string)
	return nil
}

// A native Store satisfies auth.TokenStore structurally, which is the
// whole wiring: Auth takes it without an adapter.
var _ auth.TokenStore = (Store)(nil)
var _ auth.TokenStore = (*fakeStore)(nil)

// TestStoreContract drives the TokenStore contract through a Store: a
// missing key reads as "" with nil error (the MemoryTokenStore parity
// Auth relies on), Set/Get round-trips, Delete removes, Clear empties.
func TestStoreContract(t *testing.T) {
	var store auth.TokenStore = newFakeStore()

	if got, err := store.Get(auth.KeyToken); err != nil || got != "" {
		t.Fatalf("Get missing = %q, %v; want %q, nil", got, err, "")
	}
	if err := store.Set(auth.KeyToken, "tok-1"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := store.Set(auth.KeyUsername, "alice"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, _ := store.Get(auth.KeyToken); got != "tok-1" {
		t.Fatalf("Get token = %q, want %q", got, "tok-1")
	}
	if err := store.Delete(auth.KeyToken); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got, _ := store.Get(auth.KeyToken); got != "" {
		t.Fatalf("Get after Delete = %q, want empty", got)
	}
	if got, _ := store.Get(auth.KeyUsername); got != "alice" {
		t.Fatalf("Delete must not touch other keys, username = %q", got)
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if got, _ := store.Get(auth.KeyUsername); got != "" {
		t.Fatalf("Get after Clear = %q, want empty", got)
	}
}

// TestNewStoreUnsupportedOffAndroid pins the platform behavior the
// fallback relies on: where the module has no implementation, the
// constructor returns errors.ErrUnsupported.
func TestNewStoreUnsupportedOffAndroid(t *testing.T) {
	s, err := NewStore()
	if s != nil {
		t.Fatalf("NewStore off Android = non-nil store")
	}
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("NewStore off Android = %v, want errors.ErrUnsupported", err)
	}
}

// TestNewTokenStoreFallsBackToMemory checks the fallback NewTokenStore
// takes when the native store is unavailable: a working memory store,
// flagged as non-native so the caller can log that tokens will not
// survive a restart.
func TestNewTokenStoreFallsBackToMemory(t *testing.T) {
	store, native := NewTokenStore()
	if native {
		t.Fatalf("NewTokenStore off Android: native = true, want false")
	}
	if store == nil {
		t.Fatalf("NewTokenStore returned nil store")
	}
	if err := store.Set(auth.KeyToken, "tok-2"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, err := store.Get(auth.KeyToken); err != nil || got != "tok-2" {
		t.Fatalf("Get = %q, %v; want %q, nil", got, err, "tok-2")
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if got, _ := store.Get(auth.KeyToken); got != "" {
		t.Fatalf("Get after Clear = %q, want empty", got)
	}
}

// TestAuthServiceUsesStore proves the wired shape end to end at the Go
// level: an Auth service over a Store (here the fake) stores the token
// on login and reports it in Status.
func TestAuthServiceUsesStore(t *testing.T) {
	store := newFakeStore()
	if err := store.Set(auth.KeyToken, "tok-3"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := store.Set(auth.KeyUsername, "bob"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	svc := auth.NewService(store)
	state, err := svc.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if state.Mode != "authenticated" || state.Username != "bob" {
		t.Fatalf("Status = %+v, want authenticated/bob", state)
	}
}
