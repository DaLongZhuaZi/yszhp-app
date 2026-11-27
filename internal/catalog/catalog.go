package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"yszhp-mygo-spike/internal/auth"
	"yszhp-mygo-spike/internal/store"
)

// FsItem is one OpenList fs entry (openlist_client.dart OpenListFsItem).
// Modified/Created are nil when the server omits them or they do not parse.
type FsItem struct {
	Name       string     `json:"name"`
	Size       int64      `json:"size"`
	IsDir      bool       `json:"isDir"`
	Modified   *time.Time `json:"modified,omitempty"`
	Created    *time.Time `json:"created,omitempty"`
	Sign       string     `json:"sign"`
	Thumb      string     `json:"thumb"`
	Type       int        `json:"type"`
	HashInfo   string     `json:"hashInfo"`
	RawURL     string     `json:"rawUrl,omitempty"`
	ParentPath string     `json:"parentPath,omitempty"`
}

// Fingerprint mirrors OpenListFsItem.fingerprint:
// "<size>|<modified UTC ISO-8601>|<hashInfo>" (store.ComputeFingerprint,
// the verbatim port of StorageManager.computeFingerprint).
func (it FsItem) Fingerprint() string {
	return store.ComputeFingerprint(it.Size, it.Modified, it.HashInfo)
}

// ListResult is one (possibly multi-page) directory listing.
type ListResult struct {
	Items  []FsItem `json:"items"`
	Total  int      `json:"total"`
	Readme string   `json:"readme"`
	Header string   `json:"header"`
}

// OpenListError is a non-200 OpenList business code.
type OpenListError struct {
	Code    int
	Message string
}

func (e *OpenListError) Error() string {
	return fmt.Sprintf("openlist: code=%d: %s", e.Code, e.Message)
}

// envelope is the OpenList {code, message, data} wrapper.
type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Service is the OpenList read-only client. Every metadata call goes
// through the rate limiter; every request carries the JWT via auth (with
// single-flight refresh + one retry on 401, handled inside auth.Do).
type Service struct {
	auth       *auth.Service
	httpClient *http.Client
	limiter    *RequestRateLimiter
	store      store.Store // optional: attached for RefreshDirectory caching
	// pinyinKeys generates the pinyin index keys for a node (input is
	// "$subject $name", or just the name for root-level children, mirroring
	// Flutter catalog_repository.dart _toCompanion). It is injected by the
	// caller (main.go wires search.BuildPinyinKeys) so this package does
	// not import the search package; nil leaves the keys empty.
	pinyinKeys func(input string) (full, abbr string)
}

// Option configures a Service.
type Option func(*Service)

// WithHTTPClient overrides the default HTTP client.
func WithHTTPClient(c *http.Client) Option {
	return func(s *Service) { s.httpClient = c }
}

// WithLimiter overrides the default rate limiter.
func WithLimiter(l *RequestRateLimiter) Option {
	return func(s *Service) { s.limiter = l }
}

// WithStore attaches the offline index store used by RefreshDirectory.
// Without it, RefreshDirectory returns an error; ListDirectory and
// SearchRemote work store-free.
func WithStore(st store.Store) Option {
	return func(s *Service) { s.store = st }
}

// WithPinyinKeys attaches the pinyin-key generator used by
// RefreshDirectory when writing nodes to the index. Without it the keys
// stay empty (the pre-search behaviour).
func WithPinyinKeys(fn func(input string) (full, abbr string)) Option {
	return func(s *Service) { s.pinyinKeys = fn }
}

// NewService builds a Catalog service bound to an Auth service (which owns
// the base URL and the token lifecycle).
func NewService(authSvc *auth.Service, opts ...Option) *Service {
	s := &Service{
		auth:       authSvc,
		httpClient: &http.Client{Timeout: 25 * time.Second},
		limiter:    NewRequestRateLimiter(DefaultMinInterval),
	}
	for _, o := range opts {
		o(s)
	}
	return s
}

// NormalizeLogicalPath mirrors mirror_path.dart normalizeLogicalPath: empty
// or "/" stays "/", duplicate slashes collapse, and "." / ".." segments
// are rejected (directory traversal).
func NormalizeLogicalPath(rawPath string) (string, error) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || trimmed == "/" {
		return "/", nil
	}
	var segments []string
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == "" {
			continue
		}
		if seg == "." || seg == ".." {
			return "", fmt.Errorf("catalog: path traversal is not allowed: %q", rawPath)
		}
		segments = append(segments, seg)
	}
	if len(segments) == 0 {
		return "/", nil
	}
	return "/" + strings.Join(segments, "/"), nil
}

// ListDirectory lists one directory level (openlist_client.dart
// listDirectory). perPage=0 means no pagination: a single request.
// Otherwise pages are fetched until all total items arrive.
func (s *Service) ListDirectory(ctx context.Context, path string, page, perPage int) (ListResult, error) {
	normalized, err := NormalizeLogicalPath(path)
	if err != nil {
		return ListResult{}, err
	}
	if page < 1 {
		page = 1
	}
	var (
		allItems []FsItem
		total    int
		readme   string
		header   string
	)
	currentPage := page
	for {
		var data struct {
			Content []json.RawMessage `json:"content"`
			Total   int               `json:"total"`
			Readme  string            `json:"readme"`
			Header  string            `json:"header"`
		}
		if err := s.postJSON(ctx, "/api/fs/list", map[string]any{
			"path": normalized, "password": "",
			"page": currentPage, "per_page": perPage, "refresh": false,
		}, &data); err != nil {
			return ListResult{}, err
		}
		total = data.Total
		readme = data.Readme
		header = data.Header
		if len(data.Content) == 0 {
			break
		}
		for _, raw := range data.Content {
			item, err := parseFsItem(raw, normalized)
			if err != nil {
				return ListResult{}, err
			}
			allItems = append(allItems, item)
		}
		if perPage == 0 || len(allItems) >= total {
			break
		}
		currentPage++
	}
	if total == 0 {
		total = len(allItems)
	}
	return ListResult{Items: allItems, Total: total, Readme: readme, Header: header}, nil
}

// RefreshDirectory is the SWR single-layer refresh: list the directory
// remotely, then atomically replace its cached children in the store
// (store.ReplaceDirectoryChildren, which also refreshes the FTS rows).
// Pinyin keys come from the injected generator (search.BuildPinyinKeys
// via WithPinyinKeys); without one they stay empty.
func (s *Service) RefreshDirectory(ctx context.Context, path string, page, perPage int) (ListResult, error) {
	if s.store == nil {
		return ListResult{}, errors.New("catalog: no store attached")
	}
	res, err := s.ListDirectory(ctx, path, page, perPage)
	if err != nil {
		return ListResult{}, err
	}
	normalized, err := NormalizeLogicalPath(path)
	if err != nil {
		return ListResult{}, err
	}
	subject := ""
	if normalized != "/" {
		subject = strings.Split(strings.TrimPrefix(normalized, "/"), "/")[0]
	}
	nodes := make([]store.FsNode, 0, len(res.Items))
	for _, it := range res.Items {
		ext := ""
		if !it.IsDir {
			ext = strings.TrimPrefix(strings.ToLower(filepath.Ext(it.Name)), ".")
		}
		// Pinyin source mirrors Flutter catalog_repository.dart
		// _toCompanion: "$subject $name", except root-level children
		// (parentPath '/') which use just the name.
		var pinyinFull, pinyinAbbr string
		if s.pinyinKeys != nil {
			source := it.Name
			if subject != "" && normalized != "/" {
				source = subject + " " + it.Name
			}
			pinyinFull, pinyinAbbr = s.pinyinKeys(source)
		}
		nodes = append(nodes, store.FsNode{
			Path:        joinLogicalPath(normalized, it.Name),
			ParentPath:  normalized,
			Name:        it.Name,
			Size:        it.Size,
			Modified:    it.Modified,
			IsDir:       it.IsDir,
			Subject:     subject,
			Ext:         ext,
			Fingerprint: it.Fingerprint(),
			HashInfo:    it.HashInfo,
			PinyinFull:  pinyinFull,
			PinyinAbbr:  pinyinAbbr,
		})
	}
	if err := s.store.ReplaceDirectoryChildren(ctx, normalized, nodes); err != nil {
		return ListResult{}, err
	}
	return res, nil
}

// joinLogicalPath mirrors mirror_path.dart joinLogicalPath.
func joinLogicalPath(parentPath, childName string) string {
	if parentPath == "/" {
		return "/" + childName
	}
	return parentPath + "/" + childName
}

// SearchRemote runs a remote keyword search (openlist_client.dart
// searchRemote). Defaults: parent="/", scope=0, page=1, perPage=50.
func (s *Service) SearchRemote(ctx context.Context, keywords, parent string, scope, page, perPage int) ([]FsItem, error) {
	if parent == "" {
		parent = "/"
	}
	normalized, err := NormalizeLogicalPath(parent)
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 50
	}
	var data struct {
		Content []json.RawMessage `json:"content"`
	}
	if err := s.postJSON(ctx, "/api/fs/search", map[string]any{
		"parent": normalized, "keywords": keywords, "scope": scope,
		"page": page, "per_page": perPage, "password": "",
	}, &data); err != nil {
		return nil, err
	}
	items := make([]FsItem, 0, len(data.Content))
	for _, raw := range data.Content {
		item, err := parseFsItem(raw, "")
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// postJSON POSTs payload to an OpenList endpoint through the rate limiter
// and unwraps the {code, message, data} envelope into out.
func (s *Service) postJSON(ctx context.Context, endpoint string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = Schedule(s.limiter, ctx, func(ctx context.Context) (struct{}, error) {
		resp, err := s.auth.Do(ctx, http.MethodPost, s.auth.BaseURL()+endpoint, body)
		if err != nil {
			return struct{}{}, err
		}
		defer resp.Body.Close()
		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			return struct{}{}, err
		}
		var env envelope
		if err := json.Unmarshal(respBody, &env); err != nil {
			return struct{}{}, fmt.Errorf("catalog: %s 响应无法解析: %w", endpoint, err)
		}
		if env.Code != 200 {
			return struct{}{}, &OpenListError{Code: env.Code, Message: env.Message}
		}
		if out != nil {
			if err := json.Unmarshal(env.Data, out); err != nil {
				return struct{}{}, fmt.Errorf("catalog: %s 数据无法解析: %w", endpoint, err)
			}
		}
		return struct{}{}, nil
	})
	return err
}

// parseFsItem decodes one fs entry. hash_info mirrors the Flutter client:
// a JSON object is re-encoded compactly, otherwise the legacy `hashinfo`
// string is used, defaulting to "null".
func parseFsItem(raw json.RawMessage, parentPath string) (FsItem, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return FsItem{}, err
	}
	str := func(key string) string {
		var v string
		_ = json.Unmarshal(m[key], &v)
		return v
	}
	num := func(key string) int64 {
		var v float64
		_ = json.Unmarshal(m[key], &v)
		return int64(v)
	}
	boolean := func(key string) bool {
		var v bool
		_ = json.Unmarshal(m[key], &v)
		return v
	}
	hashInfo := "null"
	if rawHash, ok := m["hash_info"]; ok && string(rawHash) != "null" {
		var obj any
		if err := json.Unmarshal(rawHash, &obj); err == nil {
			if compact, err := json.Marshal(obj); err == nil {
				hashInfo = string(compact)
			}
		}
	} else if h, ok := m["hashinfo"]; ok {
		var v string
		if err := json.Unmarshal(h, &v); err == nil {
			hashInfo = v
		}
	}
	item := FsItem{
		Name:     str("name"),
		Size:     num("size"),
		IsDir:    boolean("is_dir"),
		Modified: parseOpenListTime(str("modified")),
		Created:  parseOpenListTime(str("created")),
		Sign:     str("sign"),
		Thumb:    str("thumb"),
		Type:     int(num("type")),
		HashInfo: hashInfo,
		RawURL:   str("raw_url"),
	}
	if parentPath != "" {
		item.ParentPath = parentPath
	} else if p := str("parent"); p != "" {
		item.ParentPath = p
	}
	return item, nil
}

// parseOpenListTime parses OpenList date strings. Zone-less values are
// read in local time, matching Dart DateTime.tryParse semantics.
func parseOpenListTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &t
		}
	}
	return nil
}
