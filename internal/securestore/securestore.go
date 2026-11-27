// Package securestore is a native module: the Auth token store backed by
// the platform's secure storage, implemented in Kotlin in kotlin/.
//
// Design (rewrite-plan.md C-B3a, §5 login row): the JWT token, username,
// password hash and OpenList base URL live in the Android Keystore, at the
// same level as the Flutter build's flutter_secure_storage — never in
// Preferences plaintext, never in Go-side encrypted storage (rejected:
// a Go-side key has nowhere safe to live).
//
// Scheme (hand-rolled; EncryptedSharedPreferences is deprecated and is
// not used): one AES-256-GCM key in the Android Keystore (alias
// yszhp_securestore_key, generated on first use, never leaves the
// Keystore). Each value is encrypted with a fresh random 12-byte IV;
// IV || ciphertext+tag is Base64'd into a private SharedPreferences file
// (yszhp_securestore). The preferences file holds ciphertext only.
//
// Failure semantics, mirroring MemoryTokenStore's contract (a missing key
// reads as "" with nil error):
//   - a stored entry that no longer decrypts (tampered/truncated blob,
//     or a key permanently invalidated by a lock-screen change) is
//     deleted and reads as missing, so Auth falls back to guest mode and
//     the next login restores it — a dead entry never wedges the app;
//   - a failure of the Keystore/provider itself surfaces as
//     ErrUnavailable, so callers see it instead of silently losing
//     credentials.
//
// On a platform without an implementation (Linux/macOS/Windows, and
// `go test`), NewStore returns errors.ErrUnsupported and NewTokenStore
// falls back to the memory store.
package securestore

import (
	"github.com/egoist/mygo/native"

	"yszhp-mygo-spike/internal/auth"
)

// Store is the platform secure store: one encrypted slot per key. The
// slot names are auth's key names (yszhp_jwt_token etc.); the values are
// stored encrypted, never in plaintext.
//
//mygo:native
type Store interface {
	// Get returns the stored value, or "" with nil error when the key
	// has never been set or its entry was dropped as undecryptable.
	Get(key string) (string, error)
	// Set encrypts and stores value. An empty value deletes the key.
	Set(key, value string) error
	// Delete removes the stored value, if any.
	Delete(key string) error
	// Clear removes all stored values (the Keystore key itself stays,
	// for future writes).
	Clear() error
}

var (
	// ErrUnavailable is returned when the platform's secure storage
	// itself fails (Keystore/provider error). Callers must surface it,
	// not silently fall back to an insecure store mid-session.
	ErrUnavailable = native.NewError("unavailable")
)

// NewTokenStore returns the Auth TokenStore: the native secure store
// when the platform has one, else the memory store. The second result
// reports whether the store is native — i.e. whether tokens survive an
// app restart. The memory fallback applies only when the native store
// is unavailable at construction; a later native failure is an error,
// never a silent downgrade.
func NewTokenStore() (auth.TokenStore, bool) {
	s, err := NewStore()
	if err != nil {
		return auth.NewMemoryTokenStore(), false
	}
	return s, true
}
