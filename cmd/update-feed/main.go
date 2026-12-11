// update-feed produces a signed manifest from an existing signed release.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"yszhp-mygo-spike/internal/updater"
)

func main() {
	file := flag.String("package", "", "APK or Windows installer")
	address := flag.String("url", "", "published HTTPS package URL")
	version := flag.String("version", "", "app version")
	notes := flag.String("notes", "", "short release notes")
	keyFile := flag.String("key-file", "", "existing base64 Ed25519 private key file")
	flag.Parse()
	if *file == "" || *address == "" || *version == "" || *keyFile == "" {
		flag.Usage()
		os.Exit(2)
	}
	code, err := updater.VersionCodeFor(*version)
	if err != nil {
		log.Fatal(err)
	}
	u, err := url.Parse(*address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "7443" ||
		!strings.EqualFold(filepath.Ext(*file), filepath.Ext(u.Path)) {
		log.Fatal("use an HTTPS release URL with the matching package extension")
	}
	f, err := os.Open(*file)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(f, (512<<20)+1))
	if err != nil || size == 0 || size > 512<<20 {
		log.Fatal("unreadable or oversized package")
	}
	encoded, err := os.ReadFile(*keyFile)
	if err != nil {
		log.Fatal("cannot read signing key")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(encoded)))
	if err != nil {
		log.Fatal("invalid signing key encoding")
	}
	if len(raw) == ed25519.SeedSize {
		raw = ed25519.NewKeyFromSeed(raw)
	}
	if len(raw) != ed25519.PrivateKeySize {
		log.Fatal("invalid signing key length")
	}
	key := ed25519.PrivateKey(raw)
	digest := hash.Sum(nil)
	feed := updater.Feed{
		Version: *version, VersionCode: code, Size: size,
		SHA256: hex.EncodeToString(digest), Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, digest)),
		Changelog: *notes, PublishedAt: time.Now().UTC().Format(time.RFC3339),
	}
	switch strings.ToLower(filepath.Ext(*file)) {
	case ".apk":
		feed.APKURL = *address
	case ".exe":
		feed.InstallerURL = *address
	default:
		log.Fatal("unsupported release file extension")
	}
	if err := feed.Validate(); err != nil {
		log.Fatal(err)
	}
	feed.ManifestSignature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, feed.ManifestPayload()))
	w := json.NewEncoder(os.Stdout)
	w.SetIndent("", "  ")
	if err := w.Encode(feed); err != nil {
		log.Fatal(err)
	}
}
