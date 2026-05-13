package router

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siddhantagarwal/pg-shard/pkg/hashring"
	"github.com/siddhantagarwal/pg-shard/pkg/topology"
)

// Router maps user IDs to the correct Postgres shard and manages connection pools.
type Router struct {
	registry *topology.Registry
	ring     *hashring.Ring
	pools    map[string]*pgxpool.Pool
	mu       sync.RWMutex
}

// NewRouter creates a Router from the given registry and hash ring.
func NewRouter(registry *topology.Registry, ring *hashring.Ring) *Router {
	return &Router{
		registry: registry,
		ring:     ring,
		pools:    make(map[string]*pgxpool.Pool),
	}
}

// InitPools creates connection pools for all nodes in the registry.
func (r *Router) InitPools(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, pool := range r.pools {
		pool.Close()
	}

	r.pools = make(map[string]*pgxpool.Pool)

	for _, node := range r.registry.AllNodes() {
		config, err := pgxpool.ParseConfig(node.DSN())
		if err != nil {
			return fmt.Errorf("parse config for %s: %w", node.ID, err)
		}

		config.MaxConns = 10
		config.MinConns = 2

		pool, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			return fmt.Errorf("create pool for %s: %w", node.ID, err)
		}

		err = pool.Ping(ctx)
		if err != nil {
			return fmt.Errorf("ping pool failed for %s: %w", node.ID, err)
		}

		r.pools[node.ID] = pool
	}

	return nil
}

// GetNodeID returns the physical node ID responsible for the given user ID.
func (r *Router) GetNodeID(userID string) string {
	return r.ring.GetNodeForString(userID)
}

// GetPool returns the connection pool for the node responsible for userID.
func (r *Router) GetPool(userID string) (*pgxpool.Pool, error) {
	nodeID := r.GetNodeID(userID)
	if nodeID == "" {
		return nil, fmt.Errorf("no node found for user %s", userID)
	}

	r.mu.RLock()
	pool, ok := r.pools[nodeID]
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("no pool for node %s", nodeID)
	}

	return pool, nil
}

// GetNodePool returns the pool for a specific node ID.
func (r *Router) GetNodePool(nodeID string) (*pgxpool.Pool, error) {
	r.mu.RLock()
	pool, ok := r.pools[nodeID]
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("no pool for node %s", nodeID)
	}

	return pool, nil
}

// AllPools returns a snapshot of all node pools.
func (r *Router) AllPools() map[string]*pgxpool.Pool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make(map[string]*pgxpool.Pool, len(r.pools))
	maps.Copy(out, r.pools)

	return out
}

// Close closes all connection pools.
func (r *Router) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()

	for _, pool := range r.pools {
		pool.Close()
	}

	r.pools = make(map[string]*pgxpool.Pool)
}

// Reload rebuilds pools from the current registry state.
func (r *Router) Reload(ctx context.Context) error {
	return r.InitPools(ctx)
}

// RebuildRing reconstructs the hash ring from the current registry nodes.
func (r *Router) RebuildRing(vnodesPerNode int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.ring = hashring.NewRing(vnodesPerNode)
	for _, node := range r.registry.AllNodes() {
		r.ring.AddNode(node.ID)
	}
}
