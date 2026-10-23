package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/event-intel/event-intel/backend/internal/auth"
	"github.com/event-intel/event-intel/backend/internal/companies"
	"github.com/event-intel/event-intel/backend/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatal("connect to database: ", err)
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		log.Fatal("ping database: ", err)
	}

	// 1. Auth service
	authService, err := auth.NewService(auth.NewPostgresRepository(pool))
	if err != nil {
		log.Fatal(err)
	}
	authHandler := auth.NewHandler(authService, cfg.CookieSecure)

	// 2. Companies service & repository
	companyRepo := companies.NewPostgresRepository(pool)
	companyService := companies.NewService(companyRepo)
	companyHandler := companies.NewHandler(companyService)

	// 3. gRPC server for ML-pipeline integration
	grpcServer := companies.NewGRPCServer(companyService, 50051)
	if err := grpcServer.Start(); err != nil {
		log.Printf("Warning: failed to start gRPC server on 50051: %v", err)
	} else {
		log.Println("gRPC Company Service listening on :50051")
	}
	defer grpcServer.Stop()

	// 4. HTTP Router
	rootRouter := chi.NewRouter()
	rootRouter.Use(middleware.Logger)
	rootRouter.Use(middleware.Recoverer)

	rootRouter.Mount("/api/v1/auth", authHandler.Routes())
	rootRouter.Mount("/api/v1/companies", companyHandler.Routes())

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           rootRouter,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("HTTP server listening on %s", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("HTTP server: ", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Fatal("shutdown HTTP server: ", err)
	}
}
