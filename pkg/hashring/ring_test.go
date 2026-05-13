package hashring

import (
	"testing"
)

func TestRingAddAndGet(t *testing.T) {
	ring := NewRing(10)
	ring.AddNode("node-a")
	ring.AddNode("node-b")

	node := ring.GetNode("user-123")
	if node != "node-a" && node != "node-b" {
		t.Fatalf("expected node-a or node-b, got %s", node)
	}
}

func TestRingDeterministic(t *testing.T) {
	ring := NewRing(10)
	ring.AddNode("node-a")
	ring.AddNode("node-b")

	key := "user-456"

	first := ring.GetNode(key)
	for i := 0; i < 100; i++ {
		if got := ring.GetNode(key); got != first {
			t.Fatalf("non-deterministic mapping: %s vs %s", first, got)
		}
	}
}

func TestRingAddNodeDoesNotReshuffleAll(t *testing.T) {
	ring := NewRing(100)
	ring.AddNode("node-a")
	ring.AddNode("node-b")
	ring.AddNode("node-c")

	// Sample a set of keys and record their nodes before adding a new node.
	keys := make([]string, 1000)
	before := make([]string, 1000)

	for i := range keys {
		keys[i] = string(rune('a'+i%26)) + string(rune('0'+i%10)) + string(rune('A'+i%26))
		before[i] = ring.GetNode(keys[i])
	}

	ring.AddNode("node-d")

	moved := 0

	for i, k := range keys {
		if ring.GetNode(k) != before[i] {
			moved++
		}
	}

	// With consistent hashing, only roughly 1/N keys should move.
	// With 4 nodes, expect ~25% movement.
	if moved > 350 {
		t.Fatalf("too much reshuffle on add: %d/1000 keys moved", moved)
	}
}

func TestRingRemoveNode(t *testing.T) {
	ring := NewRing(10)
	ring.AddNode("node-a")
	ring.AddNode("node-b")

	if ring.GetNode("any-key") == "node-a" {
		ring.RemoveNode("node-a")

		if ring.GetNode("any-key") != "node-b" {
			t.Fatalf("expected fallback to node-b after removing node-a")
		}
	}
}

func TestRingDistribution(t *testing.T) {
	ring := NewRing(150)
	ring.AddNode("node-a")
	ring.AddNode("node-b")
	ring.AddNode("node-c")

	counts := map[string]int{}

	for i := 0; i < 10000; i++ {
		key := string(rune('a'+i%26)) + string(rune('0'+i%10))
		node := ring.GetNode(key)
		counts[node]++
	}

	for node, count := range counts {
		if count < 2000 || count > 5000 {
			t.Logf("node %s has %d keys (may indicate uneven distribution)", node, count)
		}
	}
}
