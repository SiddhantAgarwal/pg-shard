package hashring

import (
	"hash/fnv"
	"sort"
	"sync"
)

type vnode struct {
	hash uint32
	node string
}

// Ring is a consistent hash ring with virtual nodes.
type Ring struct {
	mu            sync.RWMutex
	vnodesPerNode int
	nodes         map[string]struct{}
	vnodes        []vnode
	hash          func(string) uint32
}

// NewRing creates a new hash ring. vnodesPerNode controls how many virtual
// nodes each physical node gets on the ring.
func NewRing(vnodesPerNode int) *Ring {
	if vnodesPerNode <= 0 {
		vnodesPerNode = 150
	}

	return &Ring{
		vnodesPerNode: vnodesPerNode,
		nodes:         make(map[string]struct{}),
		hash:          fnvHash,
	}
}

func fnvHash(s string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(s))

	return h.Sum32()
}

// AddNode adds a physical node to the ring.
func (r *Ring) AddNode(nodeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.nodes[nodeID]; ok {
		return
	}

	r.nodes[nodeID] = struct{}{}

	for i := 0; i < r.vnodesPerNode; i++ {
		key := nodeID + "#" + string(rune(i))
		r.vnodes = append(r.vnodes, vnode{hash: r.hash(key), node: nodeID})
	}

	sort.Slice(r.vnodes, func(i, j int) bool {
		return r.vnodes[i].hash < r.vnodes[j].hash
	})
}

// RemoveNode removes a physical node and all its virtual nodes.
func (r *Ring) RemoveNode(nodeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.nodes[nodeID]; !ok {
		return
	}

	delete(r.nodes, nodeID)

	filtered := r.vnodes[:0]
	for _, v := range r.vnodes {
		if v.node != nodeID {
			filtered = append(filtered, v)
		}
	}

	r.vnodes = filtered
}

// GetNode returns the physical node responsible for the given key.
func (r *Ring) GetNode(key string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.vnodes) == 0 {
		return ""
	}

	h := r.hash(key)
	// Binary search for the first vnode with hash >= h
	idx := sort.Search(len(r.vnodes), func(i int) bool {
		return r.vnodes[i].hash >= h
	})

	if idx == len(r.vnodes) {
		idx = 0
	}

	return r.vnodes[idx].node
}

// GetNodeForString is a convenience helper for UUID shard keys.
func (r *Ring) GetNodeForString(key string) string {
	return r.GetNode(key)
}

// Nodes returns a snapshot of the current physical node IDs.
func (r *Ring) Nodes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]string, 0, len(r.nodes))
	for n := range r.nodes {
		out = append(out, n)
	}

	return out
}
