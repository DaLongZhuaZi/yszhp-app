// Node preference for the Mirror service (M5 settings, key
// mirror_node): which mirror node a new download tries first. The
// other node stays as the fallback inside the same attempt; only the
// try-order changes, never the retry/backoff rules.
//
// Only the two live nodes are offered ("dl" = Huawei PrimaryNode,
// "us1" = ECS FallbackNode). There is no live health data behind the
// choice, so the settings page shows no health numbers.
package mirror

import "fmt"

// Node IDs for the mirror_node setting.
const (
	NodeDL  = "dl"
	NodeUS1 = "us1"
)

// nodeBase maps a node id to its base URL.
func nodeBase(node string) (string, bool) {
	switch node {
	case NodeDL:
		return PrimaryNode, true
	case NodeUS1:
		return FallbackNode, true
	default:
		return "", false
	}
}

// SetPreferredNode reorders the node try-order so the named node is
// tried first by every download attempt started afterwards; attempts
// already running keep the order they started with. An unknown node
// id is rejected and the order is left unchanged. The choice itself
// is persisted by the caller (Preferences key mirror_node); main.ts
// re-applies the stored value at startup.
//
// The order is snapshotted under mu by downloadAttempt
// (transport.go), so a reorder racing a starting attempt can only
// pick one of the two orders, never a torn one.
func (s *Service) SetPreferredNode(node string) error {
	base, ok := nodeBase(node)
	if !ok {
		return fmt.Errorf("mirror: unknown node %q (want dl or us1)", node)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ordered := make([]string, 0, len(s.nodes))
	ordered = append(ordered, base)
	for _, n := range s.nodes {
		if n != base {
			ordered = append(ordered, n)
		}
	}
	s.nodes = ordered
	return nil
}

// nodeOrder returns a copy of the current node try-order.
func (s *Service) nodeOrder() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.nodes...)
}
