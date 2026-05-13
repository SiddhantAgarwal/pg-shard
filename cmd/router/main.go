package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siddhantagarwal/pg-shard/internal/server"
	"github.com/siddhantagarwal/pg-shard/pkg/hashring"
	"github.com/siddhantagarwal/pg-shard/pkg/router"
	"github.com/siddhantagarwal/pg-shard/pkg/topology"
)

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

	srv := server.NewServer(r, reg, metaDB)
	mux := srv.NewMux()

	port := os.Getenv("ROUTER_PORT")
	if port == "" {
		port = "8080"
	}

	httpServer := server.NewHTTPServer(":"+port, mux)

	go func() {
		log.Printf("router listening on %s", httpServer.Addr)

		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
