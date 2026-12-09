package mirror

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// hostStub is a RoundTripper that pretends to be all four mirror
// nodes: the us1 host serves the file (200), the dl/h1/sz1 hosts
// refuse (403). It records every host hit in order, so tests can
// prove which node an attempt tried first — with no network and no
// real credentials.
type hostStub struct {
	mu   sync.Mutex
	hits []string
}

func (h *hostStub) RoundTrip(req *http.Request) (*http.Response, error) {
	h.mu.Lock()
	h.hits = append(h.hits, req.URL.Host)
	h.mu.Unlock()
	if strings.HasPrefix(req.URL.Host, "us1.") {
		body := "preferred-node-ok"
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(strings.NewReader(body)),
			ContentLength: int64(len(body)),
			Request:       req,
		}, nil
	}
	return &http.Response{
		StatusCode:    http.StatusForbidden,
		Header:        make(http.Header),
		Body:          io.NopCloser(strings.NewReader("")),
		ContentLength: 0,
		Request:       req,
	}, nil
}

func (h *hostStub) hitHosts() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.hits...)
}

func (h *hostStub) reset() {
	h.mu.Lock()
	h.hits = nil
	h.mu.Unlock()
}

func sameOrder(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("node order = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("node order = %v, want %v", got, want)
		}
	}
}

func TestNodeBaseAcceptsAllNodes(t *testing.T) {
	// S1 1-1: h1 and sz1 are legal node ids in the chain (they were
	// unknown before S1); nodeBase maps each id to its base URL.
	for id, want := range map[string]string{
		NodeGateway: GatewayNode,
		NodeDL:      PrimaryNode,
		NodeH1:      H1Node,
		NodeUS1:     FallbackNode,
		NodeSZ1:     SZ1Node,
	} {
		got, ok := nodeBase(id)
		if !ok || got != want {
			t.Errorf("nodeBase(%q) = %q, %v; want %q, true", id, got, ok, want)
		}
	}
	for _, bad := range []string{"", "DL", "us2", "dl.superterra.online:7443"} {
		if _, ok := nodeBase(bad); ok {
			t.Errorf("nodeBase(%q) must be unknown", bad)
		}
	}
}

func TestSetPreferredNodeOrder(t *testing.T) {
	svc, _ := newTestService(t, nil, WithNodes(PrimaryNode, H1Node, FallbackNode, SZ1Node))
	sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, H1Node, FallbackNode, SZ1Node})

	// Prefer us1: h1 stays glued right after dl.
	if err := svc.SetPreferredNode("us1"); err != nil {
		t.Fatalf("SetPreferredNode(us1): %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{FallbackNode, PrimaryNode, H1Node, SZ1Node})

	// Idempotent: preferring us1 again keeps the order.
	if err := svc.SetPreferredNode("us1"); err != nil {
		t.Fatalf("SetPreferredNode(us1) again: %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{FallbackNode, PrimaryNode, H1Node, SZ1Node})

	if err := svc.SetPreferredNode("dl"); err != nil {
		t.Fatalf("SetPreferredNode(dl): %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, H1Node, FallbackNode, SZ1Node})

	// Prefer h1 (user approved 2026-12-09 22:06): h1 first, the rest
	// keep the authoritative chain order.
	if err := svc.SetPreferredNode("h1"); err != nil {
		t.Fatalf("SetPreferredNode(h1): %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{H1Node, PrimaryNode, FallbackNode, SZ1Node})

	// Back to dl restores the authoritative order.
	if err := svc.SetPreferredNode("dl"); err != nil {
		t.Fatalf("SetPreferredNode(dl): %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, H1Node, FallbackNode, SZ1Node})

	// Only dl/h1/us1 may be preferred: sz1 (slowest node) is
	// rejected as a preference, as are unknown ids, and the order is
	// unchanged.
	for _, bad := range []string{"", "sz1", "DL", "us2", "dl.superterra.online:7443"} {
		if err := svc.SetPreferredNode(bad); err == nil {
			t.Errorf("SetPreferredNode(%q) returned nil error", bad)
		}
		sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, H1Node, FallbackNode, SZ1Node})
	}
}

func TestFourNodeDefaultOrderFallsThroughToUS1(t *testing.T) {
	stub := &hostStub{}
	client := &http.Client{Transport: stub}
	// No WithNodes: the service must default to gateway → dl → h1 → us1 → sz1.
	svc, _ := newTestService(t, nil, WithHTTPClient(client))
	sameOrder(t, svc.nodeOrder(), []string{GatewayNode, PrimaryNode, H1Node, FallbackNode, SZ1Node})

	const gwHost = "api.superterra.online:7443"
	const dlHost = "dl.superterra.online:7443"
	const h1Host = "h1.superterra.online:7443"
	const us1Host = "us1.superterra.online:7443"

	// Default order: gateway 403s, dl 403s, h1 403s, us1 serves; sz1 is never tried.
	id, err := svc.Download("x/y.bin")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	if task.ActiveMirror != FallbackNode {
		t.Errorf("ActiveMirror = %q, want %q", task.ActiveMirror, FallbackNode)
	}
	sameOrder(t, stub.hitHosts(), []string{gwHost, dlHost, h1Host, us1Host})

	// Prefer us1: the next download goes straight to us1, one hit only.
	if err := svc.SetPreferredNode("us1"); err != nil {
		t.Fatal(err)
	}
	stub.reset()
	id2, err := svc.Download("x/z.bin")
	if err != nil {
		t.Fatal(err)
	}
	task2 := waitTaskStatus(t, svc, id2, StatusCompleted)
	if task2.ActiveMirror != FallbackNode {
		t.Errorf("ActiveMirror = %q, want %q", task2.ActiveMirror, FallbackNode)
	}
	sameOrder(t, stub.hitHosts(), []string{us1Host})
}

func TestSetPreferredNodeAffectsDownload(t *testing.T) {
	stub := &hostStub{}
	client := &http.Client{Transport: stub}
	svc, _ := newTestService(t, nil,
		WithNodes(PrimaryNode, FallbackNode), WithHTTPClient(client))

	const dlHost = "dl.superterra.online:7443"
	const us1Host = "us1.superterra.online:7443"

	// Default order is dl first: dl 403s, the attempt falls back to us1.
	id, err := svc.Download("x/y.bin")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusCompleted)
	if task.ActiveMirror != FallbackNode {
		t.Errorf("ActiveMirror = %q, want %q", task.ActiveMirror, FallbackNode)
	}
	sameOrder(t, stub.hitHosts(), []string{dlHost, us1Host})

	// Prefer us1: the next download goes straight to us1, one hit only.
	if err := svc.SetPreferredNode("us1"); err != nil {
		t.Fatal(err)
	}
	stub.reset()
	id2, err := svc.Download("x/z.bin")
	if err != nil {
		t.Fatal(err)
	}
	task2 := waitTaskStatus(t, svc, id2, StatusCompleted)
	if task2.ActiveMirror != FallbackNode {
		t.Errorf("ActiveMirror = %q, want %q", task2.ActiveMirror, FallbackNode)
	}
	sameOrder(t, stub.hitHosts(), []string{us1Host})

	// Back to dl: dl is tried first again (403, then us1).
	if err := svc.SetPreferredNode("dl"); err != nil {
		t.Fatal(err)
	}
	stub.reset()
	id3, err := svc.Download("x/w.bin")
	if err != nil {
		t.Fatal(err)
	}
	task3 := waitTaskStatus(t, svc, id3, StatusCompleted)
	if task3.ActiveMirror != FallbackNode {
		t.Errorf("ActiveMirror = %q, want %q", task3.ActiveMirror, FallbackNode)
	}
	sameOrder(t, stub.hitHosts(), []string{dlHost, us1Host})
}

func TestGateway404TerminatesWithoutFallbackAnd5xxFallsBack(t *testing.T) {
	gw404 := statusServer(t, http.StatusNotFound)
	var directHits sync.Mutex
	var count int
	directOK := &http.Server{}
	_ = directOK
	stub := &funcRT{fn: func(req *http.Request) (*http.Response, error) {
		directHits.Lock()
		count++
		directHits.Unlock()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("ok")),
			Request:    req,
		}, nil
	}}
	_ = stub
	directSrv := statusServer(t, http.StatusOK)
	svc, _ := newTestService(t, nil, WithNodes(gw404.URL, directSrv.URL), WithGatewayNode(gw404.URL))
	id, err := svc.Download("x/missing.pdf")
	if err != nil {
		t.Fatal(err)
	}
	task := waitTaskStatus(t, svc, id, StatusFailed)
	if task.ErrorMessage != NotFoundMessage {
		t.Fatalf("gateway 404 ErrorMessage = %q, want %q", task.ErrorMessage, NotFoundMessage)
	}

	gw500 := statusServer(t, http.StatusBadGateway)
	svc2, _ := newTestService(t, nil, WithNodes(gw500.URL, directSrv.URL), WithGatewayNode(gw500.URL))
	id2, err := svc2.Download("x/ok.pdf")
	if err != nil {
		t.Fatal(err)
	}
	task2 := waitTaskStatus(t, svc2, id2, StatusCompleted)
	if task2.ActiveMirror != directSrv.URL {
		t.Fatalf("expected fallback to direct node on gateway 502, got %q", task2.ActiveMirror)
	}
}

type funcRT struct{ fn func(*http.Request) (*http.Response, error) }

func (f *funcRT) RoundTrip(r *http.Request) (*http.Response, error) { return f.fn(r) }

func TestCommunitySourceUsesCommunityDownloadPrefix(t *testing.T) {
	var gotPath string
	rt := &funcRT{fn: func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.Path
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        make(http.Header),
			Body:          io.NopCloser(strings.NewReader("comm-bytes")),
			ContentLength: 10,
			Request:       req,
		}, nil
	}}
	svc, _ := newTestService(t, nil,
		WithNodes("https://api.superterra.online:7443"),
		WithHTTPClient(&http.Client{Transport: rt}),
		WithSourceLookup(func(p string) string {
			if strings.Contains(p, "notes.docx") {
				return "community"
			}
			return "mirror"
		}),
	)
	id, err := svc.Download("高数/notes.docx")
	if err != nil {
		t.Fatal(err)
	}
	waitTaskStatus(t, svc, id, StatusCompleted)
	if gotPath != "/dl/community/高数/notes.docx" {
		t.Fatalf("community request path = %q, want /dl/community/高数/notes.docx", gotPath)
	}
}
