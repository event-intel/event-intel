package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/event-intel/event-intel/backend/internal/authstub"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		log.Fatal("connect to main database: ", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Fatal("ping main database: ", err)
	}
	if err := authstub.SeedMainServiceData(ctx, pool); err != nil {
		log.Fatal("seed main database: ", err)
	}

	sqlitePath := envOr("AUTH_STUB_SQLITE_PATH", "./data/alpha-auth-stub.db")
	db, err := authstub.OpenSQLite(sqlitePath)
	if err != nil {
		log.Fatal(err)
	}
	svc := envOr("MAIN_SERVICE_URL", "http://localhost:8080")
	addr := envOr("AUTH_STUB_ADDR", ":8081")
	server := &http.Server{Addr: addr, Handler: authstub.NewHandler(db, svc).Router(), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("Alpha Business auth stub listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
