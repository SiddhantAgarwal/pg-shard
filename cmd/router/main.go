package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siddhantagarwal/pg-shard/pkg/hashring"
	"github.com/siddhantagarwal/pg-shard/pkg/router"
	"github.com/siddhantagarwal/pg-shard/pkg/topology"
)

// User represents a user record stored in a shard.
type User struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type createUserRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type updateUserRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type Server struct {
	router *router.Router
	reg    *topology.Registry
	metaDB *pgxpool.Pool
}

func main() {
	metaDSN := os.Getenv("META_DSN")
	if metaDSN == "" {
		metaDSN = "host=localhost port=5433 dbname=postgres user=postgres password=postgres sslmode=disable"
	}

	ctx := context.Background()

	metaDB, err := pgxpool.New(ctx, metaDSN)
	if err != nil {
		log.Fatalf("connect to meta db: %v", err)
	}
	defer metaDB.Close()

	reg := topology.NewRegistry(metaDB)
	if err := reg.LoadFromDB(ctx); err != nil {
		log.Fatalf("load topology: %v", err)
	}

	ring := hashring.NewRing(150)
	for _, node := range reg.AllNodes() {
		ring.AddNode(node.ID)
	}

	r := router.NewRouter(reg, ring)
	if err := r.InitPools(ctx); err != nil {
		log.Fatalf("init pools: %v", err)
	}
	defer r.Close()

	srv := &Server{router: r, reg: reg, metaDB: metaDB}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /users", srv.handleCreateUser)
	mux.HandleFunc("GET /users/{id}", srv.handleGetUser)
	mux.HandleFunc("PUT /users/{id}", srv.handleUpdateUser)
	mux.HandleFunc("DELETE /users/{id}", srv.handleDeleteUser)
	mux.HandleFunc("GET /health", srv.handleHealth)
	mux.HandleFunc("GET /topology", srv.handleTopology)
	mux.HandleFunc("POST /reload", srv.handleReload)

	port := os.Getenv("ROUTER_PORT")
	if port == "" {
		port = "8080"
	}

	server := &http.Server{
		Addr:         ":" + port,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("router listening on %s", server.Addr)

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	user := User{
		ID:        uuid.New(),
		Name:      req.Name,
		Email:     req.Email,
		CreatedAt: time.Now().UTC(),
	}

	pool, err := s.router.GetPool(user.ID.String())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = pool.Exec(r.Context(),
		`INSERT INTO users (id, name, email, created_at) VALUES ($1, $2, $3, $4)`,
		user.ID, user.Name, user.Email, user.CreatedAt,
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	nodeID := s.router.GetNodeID(user.ID.String())

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Shard-Node", nodeID)
	_ = json.NewEncoder(w).Encode(user)
}

func (s *Server) handleGetUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "invalid uuid", http.StatusBadRequest)
		return
	}

	pool, err := s.router.GetPool(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var user User

	err = pool.QueryRow(r.Context(),
		`SELECT id, name, email, created_at FROM users WHERE id = $1`, id,
	).Scan(&user.ID, &user.Name, &user.Email, &user.CreatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}

		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	nodeID := s.router.GetNodeID(id)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Shard-Node", nodeID)
	_ = json.NewEncoder(w).Encode(user)
}

func (s *Server) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "invalid uuid", http.StatusBadRequest)
		return
	}

	var req updateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	pool, err := s.router.GetPool(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = pool.Exec(r.Context(),
		`UPDATE users SET name = $1, email = $2 WHERE id = $3`,
		req.Name, req.Email, id,
	)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		http.Error(w, "invalid uuid", http.StatusBadRequest)
		return
	}

	pool, err := s.router.GetPool(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, err = pool.Exec(r.Context(), `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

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

	// Rebuild the hash ring from the new topology.
	s.router.RebuildRing(150)

	// Re-init pools for any new nodes.
	if err := s.router.Reload(ctx); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "reloaded"})
}
