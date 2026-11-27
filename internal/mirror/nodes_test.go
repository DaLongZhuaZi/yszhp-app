package mirror

import (
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// hostStub is a RoundTripper that pretends to be both mirror nodes: the
// us1 host serves the file (200), the dl host refuses (403). It records
// every host hit in order, so tests can prove which node an attempt
// tried first — with no network and no real credentials.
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

func TestSetPreferredNodeOrder(t *testing.T) {
	svc, _ := newTestService(t, nil, WithNodes(PrimaryNode, FallbackNode))
	sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, FallbackNode})

	if err := svc.SetPreferredNode("us1"); err != nil {
		t.Fatalf("SetPreferredNode(us1): %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{FallbackNode, PrimaryNode})

	// Idempotent: preferring us1 again keeps the order.
	if err := svc.SetPreferredNode("us1"); err != nil {
		t.Fatalf("SetPreferredNode(us1) again: %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{FallbackNode, PrimaryNode})

	if err := svc.SetPreferredNode("dl"); err != nil {
		t.Fatalf("SetPreferredNode(dl): %v", err)
	}
	sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, FallbackNode})

	// Unknown ids are rejected and the order is unchanged.
	for _, bad := range []string{"", "h1", "DL", "us2", "dl.superterra.online:7443"} {
		if err := svc.SetPreferredNode(bad); err == nil {
			t.Errorf("SetPreferredNode(%q) returned nil error", bad)
		}
		sameOrder(t, svc.nodeOrder(), []string{PrimaryNode, FallbackNode})
	}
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
