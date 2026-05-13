package server

import (
	"encoding/json"
	"fmt"
	"net/http"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	status := map[string]any{
		"status": "ok",
		"nodes":  map[string]string{},
	}

	for _, node := range s.reg.AllNodes() {
		pool, err := s.router.GetNodePool(node.ID)
		if err != nil {
			status["status"] = "degraded"
			status["nodes"].(map[string]string)[node.ID] = "unhealthy: " + err.Error()

			continue
		}

		if err := pool.Ping(r.Context()); err != nil {
			status["status"] = "degraded"
			status["nodes"].(map[string]string)[node.ID] = "unhealthy: " + err.Error()

			continue
		}

		status["nodes"].(map[string]string)[node.ID] = "healthy"
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(status)
}

func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	nodes := s.reg.AllNodes()
	mappings := make(map[string]string)

	for _, node := range nodes {
		for _, sid := range node.ShardIDs {
			mappings[fmt.Sprintf("shard-%d", sid)] = node.ID
		}
	}

	resp := map[string]any{
		"nodes":    nodes,
		"mappings": mappings,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if err := s.reg.LoadFromDB(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.router.RebuildRing(150)

	if err := s.router.Reload(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "reloaded"})
}
