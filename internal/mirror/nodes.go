// Node preference for the Mirror service (M5 settings, key
// mirror_node): which mirror node a new download tries first. The
// other nodes stay as fallbacks inside the same attempt; only the
// try-order changes, never the retry/backoff rules.
//
// The chain is the four S1 nodes dl → h1 → us1 → sz1. The user
// preference picks between dl, h1 and us1 (h1 added 2026-12-09, user
// approved 2026-12-09 22:06; h1 shares dl's box and stays glued
// right after dl when another node is preferred); sz1 is the slowest
// node (3M) and is never a preferred first try. There is no live
// health data behind the choice, so the settings page shows no
// health numbers.
package mirror

import "fmt"

// Node IDs for the mirror_node setting and the node chain.
const (
	NodeDL  = "dl"
	NodeH1  = "h1"
	NodeUS1 = "us1"
	NodeSZ1 = "sz1"
)

// nodeBase maps a node id to its base URL. All four chain nodes are
// legal here; whether a node may be a user preference is decided by
// SetPreferredNode, not by this map.
func nodeBase(node string) (string, bool) {
	switch node {
	case NodeDL:
		return PrimaryNode, true
	case NodeH1:
		return H1Node, true
	case NodeUS1:
		return FallbackNode, true
	case NodeSZ1:
		return SZ1Node, true
	default:
		return "", false
	}
}

// SetPreferredNode reorders the node try-order so the named node is
// tried first by every download attempt started afterwards; attempts
// already running keep the order they started with. Only "dl", "h1"
// and "us1" may be preferred: preferring us1 yields
// us1 → dl → h1 → sz1 (h1 stays glued right after dl), preferring h1
// yields h1 → dl → us1 → sz1, preferring dl restores the
// authoritative dl → h1 → us1 → sz1. "sz1" is rejected as a
// preference (slowest node) and the order is left unchanged. An
// unknown node id is likewise rejected. The choice itself is
// persisted by the caller (Preferences key mirror_node); main.ts
// re-applies the stored value at startup.
//
// The order is snapshotted under mu by downloadAttempt
// (transport.go), so a reorder racing a starting attempt can only
// pick one of the two orders, never a torn one.
func (s *Service) SetPreferredNode(node string) error {
	if node != NodeDL && node != NodeH1 && node != NodeUS1 {
		return fmt.Errorf("mirror: unknown or non-preferred node %q (want dl, h1 or us1)", node)
	}
	base, ok := nodeBase(node)
	if !ok {
		return fmt.Errorf("mirror: unknown node %q (want dl, h1 or us1)", node)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// The preferred node goes first; the rest keep the authoritative
	// chain order (dl → h1 → us1 → sz1), not their previous order:
	// preferring dl after us1 must restore the authoritative order,
	// and h1 must stay glued right after dl. Nodes outside the
	// authoritative chain (e.g. test servers) keep their relative
	// order at the tail.
	ordered := make([]string, 0, len(s.nodes))
	ordered = append(ordered, base)
	inChain := make(map[string]bool, len(DefaultNodes))
	for _, n := range DefaultNodes {
		inChain[n] = true
	}
	for _, n := range DefaultNodes {
		if n == base {
			continue
		}
		for _, cur := range s.nodes {
			if cur == n {
				ordered = append(ordered, n)
				break
			}
		}
	}
	for _, cur := range s.nodes {
		if cur != base && !inChain[cur] {
			ordered = append(ordered, cur)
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
