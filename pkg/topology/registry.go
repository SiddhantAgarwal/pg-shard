package topology

import (
	"context"
	"fmt"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Node represents a physical Postgres node and the shards it owns.
type Node struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	DB       string `json:"db"`
	User     string `json:"user"`
	Password string `json:"-"`
	ShardIDs []int  `json:"shard_ids"`
}

// DSN returns a pgx connection string.
func (n *Node) DSN() string {
	return fmt.Sprintf("host=%s port=%d dbname=%s user=%s password=%s sslmode=disable",
		n.Host, n.Port, n.DB, n.User, n.Password)
}

// Registry holds the in-memory topology backed by SQL persistence.
type Registry struct {
	mu    sync.RWMutex
	nodes map[string]*Node
	db    *pgxpool.Pool
}

// NewRegistry creates a registry backed by the given meta DB pool.
func NewRegistry(db *pgxpool.Pool) *Registry {
	return &Registry{
		nodes: make(map[string]*Node),
		db:    db,
	}
}

// LoadFromDB loads the latest topology from the meta database.
func (r *Registry) LoadFromDB(ctx context.Context) error {
	rows, err := r.db.Query(ctx, `
		SELECT id, host, port, dbname, username, password, shard_ids
		FROM nodes
		ORDER BY id
	`)
	if err != nil {
		return fmt.Errorf("query nodes: %w", err)
	}
	defer rows.Close()

	newNodes := make(map[string]*Node)

	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.Host, &n.Port, &n.DB, &n.User, &n.Password, &n.ShardIDs); err != nil {
			return fmt.Errorf("scan node: %w", err)
		}

		newNodes[n.ID] = &n
	}

	if err := rows.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	r.nodes = newNodes
	r.mu.Unlock()

	return nil
}

// GetNode returns a node by ID.
func (r *Registry) GetNode(id string) (*Node, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	n, ok := r.nodes[id]

	return n, ok
}

// GetNodeForShard returns the first node that owns the given shard.
func (r *Registry) GetNodeForShard(shardID int) (*Node, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, n := range r.nodes {
		for _, sid := range n.ShardIDs {
			if sid == shardID {
				return n, true
			}
		}
	}

	return nil, false
}

// AllNodes returns a snapshot of all known nodes.
func (r *Registry) AllNodes() []*Node {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]*Node, 0, len(r.nodes))
	for _, n := range r.nodes {
		out = append(out, n)
	}

	return out
}

// NodeCount returns the number of physical nodes.
func (r *Registry) NodeCount() int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return len(r.nodes)
}
