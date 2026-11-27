// X-App-Key for the yszhp mirror (/dl/ auth), injected at build time.
//
// Mechanism (decided in M1, see .github/workflows/android.yml): mygo v0.10.0
// reads MYGO_LDFLAGS and appends it after its own -ldflags, so
// `-X yszhp-mygo-spike/internal/config.AppKey=<key>` wins. CI sets
// MYGO_LDFLAGS from the MIRROR_APP_KEY secret; an empty secret assigns an
// empty key and the build still succeeds. The key is never logged.
// main.go imports this package and reads AppKey at startup so the linker
// keeps the variable (and its -X injected value) in the binary.
package config

// AppKey is the X-App-Key request header value. Empty means: do not send
// the header (same behaviour as the Flutter build's mirrorAuthHeaders).
var AppKey string
