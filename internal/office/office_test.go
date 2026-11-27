package office

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

// The expected outputs below were hand-computed outside Go (base64 CLI
// + Python urllib.parse.quote, which agree) and pasted as literals:
// the test must fail if the formula drifts, not re-derive the answer
// from the same code it checks.
func TestBuildKkFileViewURL(t *testing.T) {
	cases := []struct {
		name    string
		fileURL string
		base    string
		want    string
	}{
		{
			// Base64 contains '+', '/' and a trailing '=' padding here,
			// so this vector also pins the URL-encoding of all three.
			name:    "chinese path with sign",
			fileURL: "https://yszhp.gyrs.xyz/p/中文类/复习资料/foo.docx?sign=abc123",
			base:    "https://kkfile.gyrs.xyz",
			want:    "https://kkfile.gyrs.xyz/onlinePreview?url=aHR0cHM6Ly95c3pocC5neXJzLnh5ei9wL%2BS4reaWh%2Bexuy%2FlpI3kuaDotYTmlpkvZm9vLmRvY3g%2Fc2lnbj1hYmMxMjM%3D",
		},
		{
			name:    "plain ascii url",
			fileURL: "https://example.com/a.docx?x=1",
			base:    "https://kkfile.gyrs.xyz",
			want:    "https://kkfile.gyrs.xyz/onlinePreview?url=aHR0cHM6Ly9leGFtcGxlLmNvbS9hLmRvY3g%2FeD0x",
		},
		{
			name:    "base with trailing slash",
			fileURL: "https://yszhp.gyrs.xyz/p/a.pptx?sign=zz",
			base:    "https://kkfile.gyrs.xyz/",
			want:    "https://kkfile.gyrs.xyz/onlinePreview?url=aHR0cHM6Ly95c3pocC5neXJzLnh5ei9wL2EucHB0eD9zaWduPXp6",
		},
		{
			name:    "base with whitespace and slashes",
			fileURL: "https://yszhp.gyrs.xyz/p/a.pptx?sign=zz",
			base:    "  https://kkfile.gyrs.xyz/// ",
			want:    "https://kkfile.gyrs.xyz/onlinePreview?url=aHR0cHM6Ly95c3pocC5neXJzLnh5ei9wL2EucHB0eD9zaWduPXp6",
		},
		{
			name:    "empty base falls back to default",
			fileURL: "https://yszhp.gyrs.xyz/p/a.pptx?sign=zz",
			base:    "",
			want:    "https://kkfile.gyrs.xyz/onlinePreview?url=aHR0cHM6Ly95c3pocC5neXJzLnh5ei9wL2EucHB0eD9zaWduPXp6",
		},
		{
			name:    "whitespace-only base falls back to default",
			fileURL: "https://yszhp.gyrs.xyz/p/a.pptx?sign=zz",
			base:    "   ",
			want:    "https://kkfile.gyrs.xyz/onlinePreview?url=aHR0cHM6Ly95c3pocC5neXJzLnh5ei9wL2EucHB0eD9zaWduPXp6",
		},
	}
	for _, tc := range cases {
		got := BuildKkFileViewURL(tc.fileURL, tc.base)
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The constructed URL must round-trip: parse it, take the url query
// value, URL-unescape, base64-decode, and the original file URL comes
// back byte for byte (this is what kkFileView's server would decode).
func TestBuildKkFileViewURLRoundTrip(t *testing.T) {
	inputs := []string{
		"https://yszhp.gyrs.xyz/p/中文类/复习资料/foo.docx?sign=abc123",
		"https://example.com/a.docx?x=1&y=2",
		"https://yszhp.gyrs.xyz/p/a b+c/d.pptx?sign=zz",
	}
	for _, in := range inputs {
		built, err := url.Parse(BuildKkFileViewURL(in, ""))
		if err != nil {
			t.Fatalf("parse built URL for %q: %v", in, err)
		}
		if built.Host != "kkfile.gyrs.xyz" || built.Path != "/onlinePreview" {
			t.Fatalf("built URL = %q, want kkfile.gyrs.xyz/onlinePreview", built.String())
		}
		enc := built.Query().Get("url")
		if enc == "" {
			t.Fatalf("built URL %q has no url param", built.String())
		}
		raw, err := base64.StdEncoding.DecodeString(enc)
		if err != nil {
			t.Fatalf("base64 decode %q: %v", enc, err)
		}
		if string(raw) != in {
			t.Errorf("round-trip = %q, want %q", raw, in)
		}
	}
}

func TestIsOfficeDocument(t *testing.T) {
	// Every extension in Flutter's _officeExtensions, plus the
	// case-insensitivity Flutter gets from extractExtension's
	// lowercasing.
	for _, ext := range []string{
		"doc", "docx", "ppt", "pptx", "xls", "xlsx", "xlsm",
		"wps", "dps", "et", "odt", "odp", "ods", "rtf",
	} {
		for _, name := range []string{"file." + ext, "FILE." + strings.ToUpper(ext), "a.b." + ext} {
			if !IsOfficeDocument(name) {
				t.Errorf("IsOfficeDocument(%q) = false, want true", name)
			}
		}
	}
	for _, name := range []string{
		"file.pdf", "file.txt", "file.zip", "file.png", "file.mp4",
		"file", "file.", "docx", "file.docx ",
	} {
		if IsOfficeDocument(name) {
			t.Errorf("IsOfficeDocument(%q) = true, want false", name)
		}
	}
	// ".docx" is an Office document in both implementations: Dart's
	// extractExtension only rejects idx < 0 or a trailing dot, and
	// idx == 0 yields "docx".
	if !IsOfficeDocument(".docx") {
		t.Error(`IsOfficeDocument(".docx") = false, want true`)
	}
}

func TestExtOfAndStripExtension(t *testing.T) {
	if got := ExtOf("Report.DOCX"); got != "docx" {
		t.Errorf("ExtOf(Report.DOCX) = %q, want docx", got)
	}
	if got := ExtOf("noext"); got != "" {
		t.Errorf("ExtOf(noext) = %q, want empty", got)
	}
	if got := ExtOf("trailing."); got != "" {
		t.Errorf("ExtOf(trailing.) = %q, want empty", got)
	}
	if got := StripExtension("foo.docx"); got != "foo" {
		t.Errorf("StripExtension(foo.docx) = %q, want foo", got)
	}
	if got := StripExtension("a.b.docx"); got != "a.b" {
		t.Errorf("StripExtension(a.b.docx) = %q, want a.b", got)
	}
	if got := StripExtension(".docx"); got != ".docx" {
		t.Errorf("StripExtension(.docx) = %q, want .docx (Dart: idx <= 0 keeps name)", got)
	}
	if got := StripExtension("nodot"); got != "nodot" {
		t.Errorf("StripExtension(nodot) = %q, want nodot", got)
	}
}
