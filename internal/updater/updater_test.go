package updater

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewServiceEmptyVersion(t *testing.T) {
	// Dev runs and `mygo generate` have no injected version; the
	// service must still construct (as 0.0.0) so the binding registers.
	svc, err := NewService("", WithDownloadDir(t.TempDir()))
	if err != nil {
		t.Fatalf("NewService(\"\"): %v", err)
	}
	st, err := svc.GetStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.CurrentVersion != "0.0.0" || st.CurrentVersionCode != 0 {
		t.Errorf("empty version status = %s/%d, want 0.0.0/0", st.CurrentVersion, st.CurrentVersionCode)
	}
}

func TestVersionCodeFor(t *testing.T) {
	cases := []struct {
		version string
		want    int
	}{
		{"0.0.6", 6},
		{"0.0.1", 1},
		{"1.2.3", 10203},
		{"v1.2.3", 10203},
		{"1.2.3-beta.1", 10203},
		{"1.2.3+build.5", 10203},
		{"10.20.30", 102030},
	}
	for _, c := range cases {
		got, err := VersionCodeFor(c.version)
		if err != nil {
			t.Errorf("VersionCodeFor(%q): unexpected error: %v", c.version, err)
			continue
		}
		if got != c.want {
			t.Errorf("VersionCodeFor(%q) = %d, want %d", c.version, got, c.want)
		}
	}
	for _, bad := range []string{"", "1.2", "1.2.3.4", "a.b.c", "1.-2.3", "1.2.x"} {
		if _, err := VersionCodeFor(bad); err == nil {
			t.Errorf("VersionCodeFor(%q): want error, got nil", bad)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.0.6", "0.0.7", -1},
		{"0.0.7", "0.0.6", 1},
		{"0.0.6", "0.0.6", 0},
		{"1.0.0-beta.1", "1.0.0", -1},
		{"1.0.0", "1.0.0-beta.1", 1},
		{"1.0.0-beta.2", "1.0.0-beta.10", -1},
		{"1.0.0-beta.10", "1.0.0-beta.2", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"v1.2.3", "1.2.3", 0},
		{"2.0.0", "10.0.0", -1},
		{"1.10.0", "1.9.0", 1},
		{"1.0.0+build.1", "1.0.0+build.2", 0},
	}
	for _, c := range cases {
		if got := CompareVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestFeedValidate(t *testing.T) {
	good := Feed{
		Version: "0.0.7", VersionCode: 7,
		APKURL: "https://dl.superterra.online:7443/dl/updates/android/yszhp-0.0.7-arm64.apk",
		SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Size:   12345, Changelog: "fix",
	}
	if err := good.Validate(); err != nil {
		t.Fatalf("good feed: %v", err)
	}
	bads := []Feed{
		{Version: "0.0", VersionCode: 7, APKURL: good.APKURL, SHA256: good.SHA256},
		{Version: "0.0.7", VersionCode: 0, APKURL: good.APKURL, SHA256: good.SHA256},
		{Version: "0.0.7", VersionCode: 7, APKURL: "http://example.com/a.apk", SHA256: good.SHA256},
		{Version: "0.0.7", VersionCode: 7, APKURL: good.APKURL, SHA256: "xyz"},
		{Version: "0.0.7", VersionCode: 7, APKURL: good.APKURL, SHA256: good.SHA256, Size: -1},
		{Version: "0.0.7", VersionCode: 7, APKURL: good.APKURL, SHA256: good.SHA256, Signature: "!!!"},
	}
	for i, f := range bads {
		if err := f.Validate(); err == nil {
			t.Errorf("bad feed %d: want error, got nil", i)
		}
	}
}

// testServer serves a feed JSON (read from *feed at request time, so the
// caller can set APKURL after the server URL is known) and an APK body.
// A TLS server is used so the feed's https apkUrl passes Feed.Validate;
// the service under test gets srv.Client() via WithHTTPClient.
type testServer struct {
	srv  *httptest.Server
	feed *Feed
	apk  []byte
	pub  string // base64 public key, "" when unsigned
}

func newTestServer(t *testing.T, feed *Feed, apk []byte, sign bool) *testServer {
	t.Helper()
	ts := &testServer{feed: feed, apk: apk}
	if sign {
		sum := sha256.Sum256(apk)
		pub, priv, err := ed25519.GenerateKey(nil)
		if err != nil {
			t.Fatal(err)
		}
		feed.SHA256 = hex.EncodeToString(sum[:])
		feed.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sum[:]))
		feed.Size = int64(len(apk))
		ts.pub = base64.StdEncoding.EncodeToString(pub)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/feed.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ts.feed)
	})
	mux.HandleFunc("/app.apk", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(ts.apk)
	})
	ts.srv = httptest.NewTLSServer(mux)
	feed.APKURL = ts.srv.URL + "/app.apk"
	return ts
}

func (ts *testServer) close() { ts.srv.Close() }

func (ts *testServer) newService(t *testing.T, currentVersion string) *Service {
	t.Helper()
	svc, err := NewService(currentVersion,
		WithFeedURLs(ts.srv.URL+"/feed.json"),
		WithHTTPClient(ts.srv.Client()),
		WithDownloadDir(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestCheckForUpdate(t *testing.T) {
	ts := newTestServer(t,
		&Feed{Version: "0.0.7", VersionCode: 7, Changelog: "new stuff"},
		[]byte("fake-apk-bytes-for-0.0.7"), true)
	defer ts.close()

	svc := ts.newService(t, "0.0.6")
	info, err := svc.CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if info == nil {
		t.Fatal("want update 0.0.7, got up-to-date")
	}
	if info.Version != "0.0.7" || info.VersionCode != 7 {
		t.Errorf("info = %+v, want version 0.0.7 code 7", info)
	}
	if info.CurrentVersion != "0.0.6" || info.CurrentVersionCode != 6 {
		t.Errorf("info current = %s/%d, want 0.0.6/6", info.CurrentVersion, info.CurrentVersionCode)
	}

	// Same version: up to date.
	if info, err := ts.newService(t, "0.0.7").CheckForUpdate(); err != nil || info != nil {
		t.Errorf("same version: info=%v err=%v, want (nil, nil)", info, err)
	}
	// Newer installed version: up to date, never a downgrade.
	if info, err := ts.newService(t, "0.0.8").CheckForUpdate(); err != nil || info != nil {
		t.Errorf("newer installed: info=%v err=%v, want (nil, nil)", info, err)
	}
}

func TestCheckForUpdateForced(t *testing.T) {
	ts := newTestServer(t,
		&Feed{Version: "0.0.7", VersionCode: 7, MinVersionCode: 7, Changelog: "forced"},
		[]byte("apk"), true)
	defer ts.close()
	info, err := ts.newService(t, "0.0.6").CheckForUpdate()
	if err != nil {
		t.Fatalf("forced CheckForUpdate: %v", err)
	}
	if info == nil || !info.Force {
		t.Errorf("forced update: info=%+v, want Force=true", info)
	}
	// A running version at/above MinVersionCode is not forced.
	info, err = ts.newService(t, "0.0.7").CheckForUpdate()
	if err != nil {
		t.Fatalf("CheckForUpdate 0.0.7: %v", err)
	}
	if info != nil {
		t.Errorf("0.0.7 against forced feed: info=%+v, want nil (up to date)", info)
	}
}

func TestCheckForUpdateFallbackURL(t *testing.T) {
	ts := newTestServer(t,
		&Feed{Version: "0.0.7", VersionCode: 7, Changelog: "x"},
		[]byte("apk"), true)
	defer ts.close()
	svc, err := NewService("0.0.6",
		WithFeedURLs(ts.srv.URL+"/missing.json", ts.srv.URL+"/feed.json"),
		WithHTTPClient(ts.srv.Client()),
		WithDownloadDir(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	info, err := svc.CheckForUpdate()
	if err != nil {
		t.Fatalf("fallback check: %v", err)
	}
	if info == nil || info.Version != "0.0.7" {
		t.Errorf("fallback check: info=%v", info)
	}
}

func TestCheckForUpdateAllFeedsDown(t *testing.T) {
	svc, _ := NewService("0.0.6",
		WithFeedURLs("http://127.0.0.1:1/feed.json"),
		WithDownloadDir(t.TempDir()))
	if _, err := svc.CheckForUpdate(); err == nil {
		t.Error("want error when all feeds are unreachable, got nil")
	}
}

func TestDownloadUpdate(t *testing.T) {
	apk := []byte("fake-apk-bytes-for-0.0.7-download")
	ts := newTestServer(t,
		&Feed{Version: "0.0.7", VersionCode: 7, Changelog: "new stuff"},
		apk, true)
	defer ts.close()

	oldKey := PublicKey
	PublicKey = ts.pub
	defer func() { PublicKey = oldKey }()

	svc := ts.newService(t, "0.0.6")
	path, err := svc.DownloadUpdate()
	if err != nil {
		t.Fatalf("DownloadUpdate: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(apk) {
		t.Errorf("downloaded APK %d bytes, want %d", len(got), len(apk))
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Errorf("stale .part file left behind: %v", err)
	}

	st, err := svc.GetStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.DownloadedPath != path {
		t.Errorf("status DownloadedPath = %q, want %q", st.DownloadedPath, path)
	}
	if st.LastUpdateVersion != "0.0.7" {
		t.Errorf("status LastUpdateVersion = %q, want 0.0.7", st.LastUpdateVersion)
	}
	if st.CurrentVersion != "0.0.6" || st.CurrentVersionCode != 6 {
		t.Errorf("status current = %s/%d, want 0.0.6/6", st.CurrentVersion, st.CurrentVersionCode)
	}
	if st.LastCheckAt == "" {
		t.Error("status LastCheckAt is empty after a check")
	}
}

func TestDownloadUpdateRefusesWithoutPublicKey(t *testing.T) {
	ts := newTestServer(t,
		&Feed{Version: "0.0.7", VersionCode: 7, Changelog: "x"},
		[]byte("apk"), true)
	defer ts.close()

	oldKey := PublicKey
	PublicKey = ""
	defer func() { PublicKey = oldKey }()

	dir := t.TempDir()
	svc, err := NewService("0.0.6",
		WithFeedURLs(ts.srv.URL+"/feed.json"),
		WithHTTPClient(ts.srv.Client()),
		WithDownloadDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DownloadUpdate(); !errors.Is(err, ErrUpdateKeyNotConfigured) {
		t.Errorf("DownloadUpdate without key: err=%v, want ErrUpdateKeyNotConfigured", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("refused download left %d files behind", len(entries))
	}
}

func TestDownloadUpdateNoUpdate(t *testing.T) {
	ts := newTestServer(t,
		&Feed{Version: "0.0.6", VersionCode: 6, Changelog: "x"},
		[]byte("apk"), true)
	defer ts.close()
	svc := ts.newService(t, "0.0.6")
	if _, err := svc.DownloadUpdate(); !errors.Is(err, ErrNoUpdate) {
		t.Errorf("DownloadUpdate up-to-date: err=%v, want ErrNoUpdate", err)
	}
}

func TestDownloadUpdateBadSHALeavesNothing(t *testing.T) {
	apk := []byte("apk-with-wrong-hash-in-feed")
	ts := newTestServer(t,
		&Feed{Version: "0.0.7", VersionCode: 7, Changelog: "x"},
		apk, true)
	defer ts.close()
	// Corrupt the feed's sha256 after signing: the download must fail
	// verification and leave no file behind.
	otherSum := sha256.Sum256([]byte("something-else"))
	ts.feed.SHA256 = hex.EncodeToString(otherSum[:])

	oldKey := PublicKey
	PublicKey = ts.pub
	defer func() { PublicKey = oldKey }()

	dir := t.TempDir()
	svc, err := NewService("0.0.6",
		WithFeedURLs(ts.srv.URL+"/feed.json"),
		WithHTTPClient(ts.srv.Client()),
		WithDownloadDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DownloadUpdate(); err == nil {
		t.Error("DownloadUpdate with bad sha256: want error, got nil")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Errorf("failed download left %d files behind", len(entries))
	}
}

func TestVerifyFile(t *testing.T) {
	apk := []byte("verify-me-apk-bytes")
	sum := sha256.Sum256(apk)
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	sig := ed25519.Sign(priv, sum[:])
	feed := &Feed{
		Version: "0.0.7", VersionCode: 7,
		SHA256:    hex.EncodeToString(sum[:]),
		Signature: base64.StdEncoding.EncodeToString(sig),
		Size:      int64(len(apk)),
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "a.apk")
	if err := os.WriteFile(path, apk, 0o644); err != nil {
		t.Fatal(err)
	}

	oldKey := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	defer func() { PublicKey = oldKey }()
	if err := VerifyFile(path, feed); err != nil {
		t.Errorf("VerifyFile good: %v", err)
	}

	// Wrong sha256.
	badSHA := *feed
	otherSum := sha256.Sum256([]byte("other"))
	badSHA.SHA256 = hex.EncodeToString(otherSum[:])
	if err := VerifyFile(path, &badSHA); err == nil {
		t.Error("VerifyFile wrong sha256: want error, got nil")
	}
	// Wrong signature (signed by another key).
	_, priv2, _ := ed25519.GenerateKey(nil)
	badSig := *feed
	badSig.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(priv2, sum[:]))
	if err := VerifyFile(path, &badSig); err == nil {
		t.Error("VerifyFile wrong signature: want error, got nil")
	}
	// Wrong size.
	badSize := *feed
	badSize.Size = int64(len(apk)) + 1
	if err := VerifyFile(path, &badSize); err == nil {
		t.Error("VerifyFile wrong size: want error, got nil")
	}
	// No public key: fail closed.
	PublicKey = ""
	if err := VerifyFile(path, feed); !errors.Is(err, ErrUpdateKeyNotConfigured) {
		t.Errorf("VerifyFile without key: err=%v, want ErrUpdateKeyNotConfigured", err)
	}
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	// Missing signature in feed.
	noSig := *feed
	noSig.Signature = ""
	if err := VerifyFile(path, &noSig); err == nil {
		t.Error("VerifyFile missing signature: want error, got nil")
	}
}

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSignedReleaseChannels(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	original := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { PublicKey = original })
	for _, spec := range []struct{ platform, arch, ext string }{
		{"android", "arm64", ".apk"}, {"windows", "amd64", ".exe"},
	} {
		t.Run(spec.platform, func(t *testing.T) {
			pkg := []byte("test package for " + spec.platform)
			sum := sha256.Sum256(pkg)
			feed := Feed{
				Version: "0.0.13", VersionCode: 13, Size: int64(len(pkg)),
				SHA256:    hex.EncodeToString(sum[:]),
				Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, sum[:])),
			}
			packagePath := "/app-updates/" + spec.platform + "/test" + spec.ext
			address := "https://lib.superterra.online:7443" + packagePath
			if spec.platform == "windows" {
				feed.InstallerURL = address
			} else {
				feed.APKURL = address
			}
			feed.ManifestSignature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, feed.ManifestPayload()))
			client := &http.Client{Transport: releaseTransport(func(req *http.Request) (*http.Response, error) {
				if req.URL.Hostname() != "lib.superterra.online" {
					return &http.Response{StatusCode: 404, Body: http.NoBody, Header: make(http.Header)}, nil
				}
				if req.Header.Get("X-App-Key") != "" {
					t.Fatal("unexpected App Key on public update host")
				}
				data := pkg
				if req.URL.Path != packagePath {
					data, _ = json.Marshal(feed)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
			})}
			svc, err := NewService("0.0.12", WithPlatform(spec.platform, spec.arch), WithHTTPClient(client),
				WithAppKey("fixture-key"), WithDownloadDir(t.TempDir()))
			if err != nil {
				t.Fatal(err)
			}
			path, err := svc.DownloadUpdate()
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Ext(path) != spec.ext {
				t.Fatalf("unexpected package path %s", path)
			}
			want, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(want, pkg) {
				t.Fatalf("saved package differs: %v", err)
			}
			feed.Version = "0.0.14"
			if _, err := svc.CheckForUpdate(); err == nil {
				t.Fatal("altered manifest was accepted")
			}
			if err := svc.ShareDownloadedAPK(filepath.Join(t.TempDir(), "other"+spec.ext)); err == nil {
				t.Fatal("unverified path was accepted")
			}
		})
	}
}
