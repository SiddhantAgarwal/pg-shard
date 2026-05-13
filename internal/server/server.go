package server

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/siddhantagarwal/pg-shard/pkg/router"
	"github.com/siddhantagarwal/pg-shard/pkg/topology"
)

// Server holds the dependencies for all HTTP handlers.
type Server struct {
	router *router.Router
	reg    *topology.Registry
	metaDB *pgxpool.Pool
}

// NewServer creates a Server with the given dependencies.
func NewServer(r *router.Router, reg *topology.Registry, metaDB *pgxpool.Pool) *Server {
	return &Server{router: r, reg: reg, metaDB: metaDB}
}

// NewMux wires all routes and returns an http.Handler.
func (s *Server) NewMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /users", s.handleCreateUser)
	mux.HandleFunc("GET /users/{id}", s.handleGetUser)
	mux.HandleFunc("PUT /users/{id}", s.handleUpdateUser)
	mux.HandleFunc("DELETE /users/{id}", s.handleDeleteUser)
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.HandleFunc("GET /topology", s.handleTopology)
	mux.HandleFunc("POST /reload", s.handleReload)

	return mux
}

// NewHTTPServer returns a preconfigured *http.Server using the provided mux.
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
}
