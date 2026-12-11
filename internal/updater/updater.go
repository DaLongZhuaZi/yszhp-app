// Package updater checks release feeds and downloads verified native packages.
package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"yszhp-mygo-spike/internal/config"
)

// PublicKey is the base64 Ed25519 public key that signs update APKs (the
// contents of mygo-update.pub from `mygo keygen`). Empty until the release
// keypair exists; while empty, installs are refused (fail closed, see
// ErrUpdateKeyNotConfigured). It is public by definition and safe to
// commit; the private key never enters this repository.
var PublicKey string

// Feed is one update feed document. Fields version, versionCode, apkUrl,
// sha256 and changelog are the M6c minimum; signature/size/publishedAt/
// minVersionCode are the authenticity and rollout fields.
type Feed struct {
	Version           string `json:"version"`
	VersionCode       int    `json:"versionCode"`
	APKURL            string `json:"apkUrl,omitempty"`
	InstallerURL      string `json:"installerUrl,omitempty"`
	Available         *bool  `json:"available,omitempty"`
	SHA256            string `json:"sha256"`
	Signature         string `json:"signature"`
	ManifestSignature string `json:"manifestSignature,omitempty"`
	Size              int64  `json:"size"`
	Changelog         string `json:"changelog"`
	PublishedAt       string `json:"publishedAt,omitempty"`
	MinVersionCode    int    `json:"minVersionCode,omitempty"`
}

// UpdateInfo is what CheckForUpdate returns for a newer version.
type UpdateInfo struct {
	Feed
	// Force is true when the running version is below the feed's
	// MinVersionCode: the old version will stop working (e.g. after an
	// AppKey rotation) and the user must update.
	Force bool `json:"force"`
	// CurrentVersion / CurrentVersionCode are what the feed was compared
	// against, for the UI to show "0.0.6 -> 0.0.7".
	CurrentVersion     string `json:"currentVersion"`
	CurrentVersionCode int    `json:"currentVersionCode"`
}

// Status is the updater state the settings page shows.
type Status struct {
	CurrentVersion     string `json:"currentVersion"`
	CurrentVersionCode int    `json:"currentVersionCode"`
	LastCheckAt        string `json:"lastCheckAt"`
	LastUpdateVersion  string `json:"lastUpdateVersion"`
	DownloadedPath     string `json:"downloadedPath"`
}

// Progress is the update-progress event payload (download-progress style).
type Progress struct {
	DownloadedBytes int64 `json:"downloadedBytes"`
	TotalBytes      int64 `json:"totalBytes"`
}

// ProgressEvent is the Go-side progress event. Declared at package level
// so `mygo generate` includes it (same pattern as Mirror's
// DownloadProgressEvent); the frontend subscribes with
// events.updateProgress.on(...).
var ProgressEvent = mygo.NewEvent[Progress]("update-progress")

var (
	// ErrNoUpdate is returned by DownloadUpdate when the app is already
	// on the newest version.
	ErrNoUpdate = errors.New("updater: no update available")
	// ErrUpdateKeyNotConfigured is returned when an install is attempted
	// while PublicKey is empty: without the public key the APK signature
	// cannot be checked, so the download is refused (fail closed).
	ErrUpdateKeyNotConfigured = errors.New("updater: update signing key not configured; refusing install")
	// ErrFeedInvalid is returned when a feed document fails validation.
	ErrFeedInvalid = errors.New("updater: invalid update feed")
)

// FeedURL returns the feed URL for arch on the primary mirror node.
func FeedURL(node, arch string) string {
	return "https://" + node + ".superterra.online:7443/dl/updates/android/feed-" + arch + ".json"
}

// DefaultFeedURLs is the feed URL list in try order: dl first, us1 as
// fallback (same node order as the Mirror download engine).
func DefaultFeedURLs() []string {
	arch := runtime.GOARCH
	return []string{FeedURL("dl", arch), FeedURL("us1", arch)}
}

// VersionCodeFor derives the Android versionCode from a semver version
// with mygo's own default rule (cmd/mygo/config.go: versionCode defaults
// to major*10000 + minor*100 + patch). mygo.config.ts pins versionCode
// explicitly to the same value, so the two agree; the updater only ever
// needs the version string.
func VersionCodeFor(version string) (int, error) {
	major, minor, patch, _, err := parseSemver(version)
	if err != nil {
		return 0, err
	}
	return major*10000 + minor*100 + patch, nil
}

// parseSemver parses "1.2.3", "v1.2.3", "1.2.3-beta.1" and "1.2.3+build";
// it returns major, minor, patch and the prerelease part ("" for a
// release). Anything else is an error.
func parseSemver(v string) (major, minor, patch int, prerelease string, err error) {
	v = strings.TrimSpace(strings.TrimPrefix(v, "v"))
	if v == "" {
		return 0, 0, 0, "", fmt.Errorf("empty version")
	}
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	if i := strings.IndexByte(v, '-'); i >= 0 {
		prerelease = v[i+1:]
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return 0, 0, 0, "", fmt.Errorf("version %q is not major.minor.patch", v)
	}
	nums := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p == "" {
			return 0, 0, 0, "", fmt.Errorf("version %q has a non-numeric part %q", v, p)
		}
		nums[i] = n
	}
	return nums[0], nums[1], nums[2], prerelease, nil
}

// CompareVersions compares two semver versions the way mygo's
// internal/update.Compare does: numeric fields numerically, a prerelease
// sorts before its release, prerelease fields numerically when both are
// numbers, else lexically. Returns -1, 0 or 1.
func CompareVersions(a, b string) int {
	amaj, amin, apatch, apre, aerr := parseSemver(a)
	bmaj, bmin, bpatch, bpre, berr := parseSemver(b)
	if aerr != nil || berr != nil {
		// Unparseable versions are only equal to themselves.
		if a == b {
			return 0
		}
		if aerr != nil {
			return -1
		}
		return 1
	}
	for _, c := range []struct{ x, y int }{{amaj, bmaj}, {amin, bmin}, {apatch, bpatch}} {
		if c.x != c.y {
			if c.x < c.y {
				return -1
			}
			return 1
		}
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return comparePrerelease(apre, bpre)
}

func comparePrerelease(a, b string) int {
	af, bf := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(af) || i < len(bf); i++ {
		if i >= len(af) {
			return -1
		}
		if i >= len(bf) {
			return 1
		}
		an, aerr := strconv.Atoi(af[i])
		bn, berr := strconv.Atoi(bf[i])
		if aerr == nil && berr == nil {
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
			continue
		}
		if af[i] != bf[i] {
			if af[i] < bf[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// Validate checks a parsed feed document. A feed with a bad version, a
// non-positive versionCode, a non-HTTPS apkUrl, a malformed sha256 or a
// negative size is rejected outright; a missing signature is allowed at
// parse time (the install step refuses it) so that CheckForUpdate can
// still report "a new version exists" before the keypair exists.
func (f *Feed) packageURL() string {
	if f.InstallerURL != "" {
		return f.InstallerURL
	}
	return f.APKURL
}

// ManifestPayload binds a package to its version, size, URL and release notes.
func (f *Feed) ManifestPayload() []byte {
	var message strings.Builder
	for _, field := range []string{"yszhp-client-update-v1", f.Version, strconv.Itoa(f.VersionCode),
		f.packageURL(), f.SHA256, strconv.FormatInt(f.Size, 10), f.Signature,
		f.PublishedAt, strconv.Itoa(f.MinVersionCode), f.Changelog} {
		fmt.Fprintf(&message, "%d:%s\n", len(field), field)
	}
	return []byte(message.String())
}

func (f *Feed) verifyManifest() error {
	if PublicKey == "" {
		return ErrUpdateKeyNotConfigured
	}
	pub, err := parsePublicKey(PublicKey)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(f.ManifestSignature)
	if err != nil || !ed25519.Verify(pub, f.ManifestPayload(), sig) {
		return fmt.Errorf("%w: manifest signature mismatch", ErrFeedInvalid)
	}
	return nil
}

func (f *Feed) Validate() error {
	if f.Available != nil && !*f.Available {
		return nil
	}
	if _, _, _, _, err := parseSemver(f.Version); err != nil {
		return fmt.Errorf("%w: version %q: %v", ErrFeedInvalid, f.Version, err)
	}
	if f.VersionCode <= 0 {
		return fmt.Errorf("%w: versionCode %d is not positive", ErrFeedInvalid, f.VersionCode)
	}
	u, err := url.Parse(f.packageURL())
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: apkUrl %q is not an https URL", ErrFeedInvalid, f.packageURL())
	}
	if len(f.SHA256) != 64 {
		return fmt.Errorf("%w: sha256 %q is not 64 hex characters", ErrFeedInvalid, f.SHA256)
	}
	if _, err := hex.DecodeString(f.SHA256); err != nil {
		return fmt.Errorf("%w: sha256 %q is not hex: %v", ErrFeedInvalid, f.SHA256, err)
	}
	if f.Size < 0 {
		return fmt.Errorf("%w: size %d is negative", ErrFeedInvalid, f.Size)
	}
	if f.Signature != "" {
		if _, err := base64.StdEncoding.DecodeString(f.Signature); err != nil {
			return fmt.Errorf("%w: signature is not base64: %v", ErrFeedInvalid, err)
		}
	}
	if f.MinVersionCode < 0 {
		return fmt.Errorf("%w: minVersionCode %d is negative", ErrFeedInvalid, f.MinVersionCode)
	}
	return nil
}

// Service is the Updater binding. It is safe for concurrent use.
type Service struct {
	currentVersion string
	currentCode    int
	feedURLs       []string
	http           *http.Client
	appKey         string
	downloadDir    string
	platform       string
	arch           string
	downloadMu     sync.Mutex
	downloadedFeed *Feed

	mu             sync.Mutex
	lastCheckAt    time.Time
	lastUpdate     *UpdateInfo
	lastDownloaded string
}

// Option configures a Service.
type Option func(*Service)

// WithPlatform selects the public update channel for the packaged runtime.
func WithPlatform(platform, arch string) Option {
	return func(s *Service) {
		s.platform, s.arch = platform, arch
		s.feedURLs = []string{"https://lib.superterra.online:7443/app-updates/" + platform + "/feed-" + arch + ".json"}
		if platform == "android" {
			s.feedURLs = append(s.feedURLs, DefaultFeedURLs()...)
		}
		s.http.CheckRedirect = func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 || !releaseHost(req.URL) {
				return http.ErrUseLastResponse
			}
			return nil
		}
	}
}

func releaseHost(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.Port() != "7443" || u.User != nil {
		return false
	}
	switch u.Hostname() {
	case "lib.superterra.online", "api.superterra.online", "dl.superterra.online", "us1.superterra.online":
		return true
	}
	return false
}

// WithFeedURLs overrides the feed URL list (tests point at httptest
// servers; production uses DefaultFeedURLs).
func WithFeedURLs(urls ...string) Option {
	return func(s *Service) { s.feedURLs = append([]string(nil), urls...) }
}

// WithHTTPClient overrides the HTTP client (tests inject the httptest
// client's transport through the default client instead; this is for
// callers that need custom timeouts).
func WithHTTPClient(c *http.Client) Option {
	return func(s *Service) { s.http = c }
}

// WithAppKey sets the X-App-Key sent when fetching the feed and the APK
// (same header as Mirror downloads; empty sends no header).
func WithAppKey(key string) Option {
	return func(s *Service) { s.appKey = key }
}

// WithDownloadDir overrides where verified APKs are written (tests use a
// temp dir; production resolves mygo.PathDocuments lazily).
func WithDownloadDir(dir string) Option {
	return func(s *Service) { s.downloadDir = dir }
}

// NewService builds the Updater service for the running app version.
// currentVersion is mygo.App.Version() (the version in mygo.config.ts);
// the versionCode is derived from it with VersionCodeFor.
//
// An empty currentVersion (dev runs and `mygo generate`, where the
// binary is built by plain `go run` without mygo's -X packageVersion
// ldflag — see packageFlags in cmd/mygo/build.go) falls back to "0.0.0"
// so the binding still registers and `mygo generate` still sees it; on
// a packaged build the real version is always injected. A dev build
// therefore reports itself as 0.0.0 and any feed looks newer — that is
// correct for a build that has no version.
func NewService(currentVersion string, opts ...Option) (*Service, error) {
	if strings.TrimSpace(currentVersion) == "" {
		currentVersion = "0.0.0"
	}
	code, err := VersionCodeFor(currentVersion)
	if err != nil {
		return nil, fmt.Errorf("updater: current version %q: %w", currentVersion, err)
	}
	s := &Service{
		currentVersion: currentVersion,
		currentCode:    code,
		feedURLs:       DefaultFeedURLs(),
		http:           &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ResponseHeaderTimeout: 20 * time.Second}},
		appKey:         config.AppKey,
		arch:           runtime.GOARCH,
	}
	for _, o := range opts {
		o(s)
	}
	if len(s.feedURLs) == 0 {
		return nil, fmt.Errorf("updater: no feed URL configured")
	}
	return s, nil
}

// CheckForUpdate fetches the feed (primary node, then fallback) and
// returns the newer version, or (nil, nil) when the app is up to date.
// A feed versionCode at or below the running one is never an update:
// that rule also blocks downgrades from a tampered or stale feed.
func (s *Service) CheckForUpdate() (*UpdateInfo, error) {
	feed, err := s.fetchFeed()
	if err != nil {
		return nil, err
	}
	info := &UpdateInfo{
		Feed:               *feed,
		CurrentVersion:     s.currentVersion,
		CurrentVersionCode: s.currentCode,
	}
	if feed.Available != nil && !*feed.Available {
		s.mu.Lock()
		s.lastCheckAt = time.Now()
		s.lastUpdate = nil
		s.mu.Unlock()
		return nil, nil
	}
	if feed.MinVersionCode > 0 && s.currentCode < feed.MinVersionCode {
		info.Force = true
	}
	s.mu.Lock()
	s.lastCheckAt = time.Now()
	if feed.VersionCode > s.currentCode {
		s.lastUpdate = info
	} else {
		s.lastUpdate = nil
	}
	s.mu.Unlock()
	if feed.VersionCode <= s.currentCode || CompareVersions(feed.Version, s.currentVersion) <= 0 {
		return nil, nil
	}
	return info, nil
}

// GetStatus reports the updater state for the settings page.
func (s *Service) GetStatus() (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{
		CurrentVersion:     s.currentVersion,
		CurrentVersionCode: s.currentCode,
		DownloadedPath:     s.lastDownloaded,
	}
	if !s.lastCheckAt.IsZero() {
		st.LastCheckAt = s.lastCheckAt.Format(time.RFC3339)
	}
	if s.lastUpdate != nil {
		st.LastUpdateVersion = s.lastUpdate.Version
	}
	if st.DownloadedPath != "" {
		if _, err := os.Stat(st.DownloadedPath); err != nil {
			st.DownloadedPath = ""
		}
	}
	return st, nil
}

func (s *Service) fetchFeed() (*Feed, error) {
	var lastErr error
	for _, feedURL := range s.feedURLs {
		feed, err := s.fetchOneFeed(feedURL)
		if err == nil {
			return feed, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("updater: all feed URLs failed (last: %w)", lastErr)
}

func (s *Service) fetchOneFeed(feedURL string) (*Feed, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	if s.appKey != "" && (s.platform == "" || req.URL.Hostname() != "lib.superterra.online") {
		req.Header.Set("X-App-Key", s.appKey)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", feedURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", feedURL, resp.Status)
	}
	// Same 1 MiB cap mygo puts on update manifests (MaxManifestSize).
	var feed Feed
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&feed); err != nil {
		return nil, fmt.Errorf("GET %s: bad feed JSON: %w", feedURL, err)
	}
	if err := feed.Validate(); err != nil {
		return nil, err
	}
	if s.platform != "" && (feed.Available == nil || *feed.Available) {
		artifact, _ := url.Parse(feed.packageURL())
		want := ".apk"
		if s.platform == "windows" {
			want = ".exe"
		}
		if err := feed.verifyManifest(); err != nil {
			return nil, err
		}
		if !releaseHost(artifact) || !strings.HasSuffix(strings.ToLower(artifact.Path), want) ||
			feed.Size <= 0 || feed.Size > 512<<20 {
			return nil, fmt.Errorf("%w: invalid package for %s", ErrFeedInvalid, s.platform)
		}
	}
	return &feed, nil
}

// DownloadUpdate checks the feed and downloads the newer APK, verifying
// size, sha256 and the Ed25519 signature before the file is left in
// place. It returns the absolute path of the verified APK, or
// ErrNoUpdate when the app is up to date. Installation itself is a
// user-confirmed sideload (see package doc): there is no mygo API that
// fires the package installer, so the settings page shows this path and
// the tap-to-install steps; ShareDownloadedAPK opens the system share
// sheet for the file as a convenience.
//
// A failed or refused download never leaves a partial or unverified file
// behind: the download goes to a .part file and is renamed only after
// every check passes.
func (s *Service) DownloadUpdate() (string, error) {
	s.downloadMu.Lock()
	defer s.downloadMu.Unlock()
	info, err := s.CheckForUpdate()
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", ErrNoUpdate
	}
	if PublicKey == "" {
		return "", ErrUpdateKeyNotConfigured
	}
	dir, err := s.resolveDownloadDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("updater: cannot create %s: %w", dir, err)
	}
	ext := ".apk"
	if s.platform == "windows" {
		ext = ".exe"
	}
	name := fmt.Sprintf("yszhp-%s-%s%s", info.Version, s.arch, ext)
	final := filepath.Join(dir, name)
	if VerifyFile(final, &info.Feed) == nil {
		s.mu.Lock()
		s.lastDownloaded = final
		s.downloadedFeed = &info.Feed
		s.mu.Unlock()
		return final, nil
	}
	part := final + ".part"
	if err := s.downloadFile(info, part); err != nil {
		os.Remove(part)
		return "", err
	}
	if err := VerifyFile(part, &info.Feed); err != nil {
		os.Remove(part)
		return "", err
	}
	if err := os.Rename(part, final); err != nil {
		os.Remove(part)
		return "", fmt.Errorf("updater: cannot place %s: %w", final, err)
	}
	s.mu.Lock()
	s.lastDownloaded = final
	s.downloadedFeed = &info.Feed
	s.mu.Unlock()
	return final, nil
}

// ShareDownloadedAPK opens the system share sheet for a verified APK
// (mygo.Shell.OpenPath; on Android this is an ACTION_SEND share, not an
// install intent — the user still taps the APK in a file manager to
// install it). The path must be a file DownloadUpdate returned.
func (s *Service) ShareDownloadedAPK(path string) error {
	s.mu.Lock()
	last, feed := s.lastDownloaded, s.downloadedFeed
	s.mu.Unlock()
	if path == "" || path != last || feed == nil {
		return errors.New("updater: file was not downloaded and verified in this session")
	}
	if err := VerifyFile(path, feed); err != nil {
		return err
	}
	if s.platform == "windows" {
		return mygo.Shell.OpenPath(filepath.Dir(path))
	}
	return mygo.Shell.OpenPath(path)
}

func (s *Service) resolveDownloadDir() (string, error) {
	if s.downloadDir != "" {
		return s.downloadDir, nil
	}
	// PathDocuments on Android is getExternalFilesDir: visible to file
	// managers at Android/data/<package>/files, unlike the app-private
	// user-data dir. That visibility is what makes the manual install
	// step possible at all.
	docs, err := mygo.App.Path(mygo.PathDocuments)
	if err != nil {
		return "", fmt.Errorf("updater: cannot resolve documents dir: %w", err)
	}
	return filepath.Join(docs, "updates"), nil
}

func (s *Service) downloadFile(info *UpdateInfo, dest string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.packageURL(), nil)
	if err != nil {
		return err
	}
	if s.appKey != "" && (s.platform == "" || req.URL.Hostname() != "lib.superterra.online") {
		req.Header.Set("X-App-Key", s.appKey)
	}
	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", info.packageURL(), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", info.packageURL(), resp.Status)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	written, err := s.downloadStream(resp.Body, f, sum, info.Size)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_ = written
	return nil
}

// downloadStream copies r to f while hashing, enforcing the feed's size
// exactly (like mygo's updater download: n != size is an error) and
// broadcasting progress at most every 250ms (Mirror's throttle). It
// returns the bytes written.
func (s *Service) downloadStream(r io.Reader, f *os.File, sum io.Writer, total int64) (int64, error) {
	var written int64
	lastEmit := time.Now()
	buf := make([]byte, 256*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return written, werr
			}
			if _, werr := sum.Write(buf[:n]); werr != nil {
				return written, werr
			}
			written += int64(n)
			if total > 0 && written > total {
				return written, fmt.Errorf("updater: download exceeded feed size %d", total)
			}
			if time.Since(lastEmit) >= 250*time.Millisecond {
				_ = ProgressEvent.Broadcast(Progress{DownloadedBytes: written, TotalBytes: total})
				lastEmit = time.Now()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return written, fmt.Errorf("updater: download failed after %d bytes: %w", written, err)
		}
	}
	_ = ProgressEvent.Broadcast(Progress{DownloadedBytes: written, TotalBytes: total})
	if total > 0 && written != total {
		return written, fmt.Errorf("updater: downloaded %d bytes, want %d", written, total)
	}
	return written, nil
}

// VerifyFile checks a downloaded APK against the feed: size (when the
// feed names one), sha256, then the Ed25519 signature over the SHA-256
// digest — mygo's exact scheme (internal/update: the signature is the
// base64 Ed25519 signature of the archive's SHA-256 digest). PublicKey
// must be set; an empty key refuses the file (fail closed).
func VerifyFile(path string, feed *Feed) error {
	if feed == nil {
		return fmt.Errorf("updater: no feed to verify against")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	n, err := io.Copy(sum, f)
	if err != nil {
		return fmt.Errorf("updater: hashing %s: %w", path, err)
	}
	if feed.Size > 0 && n != feed.Size {
		return fmt.Errorf("updater: %s is %d bytes, want %d", path, n, feed.Size)
	}
	digest := sum.Sum(nil)
	if hex.EncodeToString(digest) != strings.ToLower(feed.SHA256) {
		return fmt.Errorf("updater: %s sha256 mismatch: feed says %s", path, feed.SHA256)
	}
	if PublicKey == "" {
		return ErrUpdateKeyNotConfigured
	}
	pub, err := parsePublicKey(PublicKey)
	if err != nil {
		return fmt.Errorf("updater: bad update public key: %w", err)
	}
	if feed.Signature == "" {
		return fmt.Errorf("updater: feed has no signature for version %s", feed.Version)
	}
	sig, err := base64.StdEncoding.DecodeString(feed.Signature)
	if err != nil {
		return fmt.Errorf("updater: feed signature is not base64: %w", err)
	}
	if !ed25519.Verify(pub, digest, sig) {
		return fmt.Errorf("updater: signature mismatch for version %s", feed.Version)
	}
	return nil
}

// parsePublicKey decodes a base64 Ed25519 public key (the contents of
// mygo-update.pub, as mygo's internal/update.ParsePublicKey does).
func parsePublicKey(s string) (ed25519.PublicKey, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	if len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key is %d bytes, want %d", len(b), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}
