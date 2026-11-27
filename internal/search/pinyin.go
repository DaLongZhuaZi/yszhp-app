// Package search is the M1 search service: local FTS5 (trigram) + LIKE
// short-word search over the fs_nodes index, with remote OpenList search
// as fallback (plan §4 Search row, §5 search_page + search_service row).
//
// Pinyin index keys (plan §5 pinyin_utils row) are generated here, in Go,
// with github.com/mozillazg/go-pinyin (pure Go, no cgo, zero dependencies,
// so it builds for android/amd64 and amd64 alike). BuildPinyinKeys is the
// Go port of Flutter's buildPinyinKeys (pinyin_utils.dart): full pinyin +
// first-letter abbreviation, lowercase, letters and digits only. The one
// deliberate difference from go-pinyin's defaults: its default Fallback
// drops runes without pinyin, while Flutter's PinyinHelper keeps latin
// letters and digits, so this package installs a Fallback that keeps the
// rune itself and lets normalizeAlnum strip the rest.
package search

import (
	"strings"

	"github.com/mozillazg/go-pinyin"
)

// PinyinKeys is the pair of index keys written to fs_nodes_fts
// (pinyin_full / pinyin_abbr).
type PinyinKeys struct {
	Full string `json:"full"`
	Abbr string `json:"abbr"`
}

// BuildPinyinKeys generates the full-pinyin + first-letter keys for input,
// mirroring Flutter's buildPinyinKeys:
//
//   - empty / blank input yields empty keys;
//   - each Chinese character contributes its first pronunciation
//     (Heteronym off, Normal style = no tones), matching Flutter's
//     PinyinHelper.getPinyin(..., WITHOUT_TONE) / getShortPinyin defaults;
//   - latin letters and digits are kept as-is (Flutter keeps them too);
//   - the result is lowercased with everything except [a-z0-9] stripped.
func BuildPinyinKeys(input string) PinyinKeys {
	if strings.TrimSpace(input) == "" {
		return PinyinKeys{}
	}
	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	args.Heteronym = false
	args.Fallback = func(r rune, a pinyin.Args) []string {
		return []string{string(r)}
	}
	syllables := pinyin.LazyPinyin(input, args)
	var full, abbr strings.Builder
	for _, s := range syllables {
		full.WriteString(s)
		if s != "" {
			abbr.WriteRune([]rune(s)[0])
		}
	}
	return PinyinKeys{Full: normalizeAlnum(full.String()), Abbr: normalizeAlnum(abbr.String())}
}

// normalizeAlnum is the Go port of Flutter's _normalizeAlnum:
// lowercase, keep only [a-z0-9].
func normalizeAlnum(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range strings.ToLower(raw) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}
