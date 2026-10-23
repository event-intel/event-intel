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
	"github.com/event-intel/event-intel/backend/internal/chat"
	"github.com/event-intel/event-intel/backend/internal/companies"
	"github.com/event-intel/event-intel/backend/internal/config"
	"github.com/event-intel/event-intel/backend/internal/feed"
	"github.com/event-intel/event-intel/backend/internal/httpapi"
	"github.com/event-intel/event-intel/backend/internal/mlclient"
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

	// Инициализация ML клиента
	mlClient, err := mlclient.NewClient(cfg.MLGRPCAddr)
	if err != nil {
		log.Fatal("connect ML client: ", err)
	}
	defer mlClient.Close()

	// 1. Auth service & handler
	authService, err := auth.NewService(auth.NewPostgresRepository(pool))
	if err != nil {
		log.Fatal("init auth service: ", err)
	}
	authHandler := auth.NewHandler(authService, cfg.CookieSecure)

	// 2. Companies service, repository & handler
	companyRepo := companies.NewPostgresRepository(pool)
	companyService := companies.NewService(companyRepo)
	companyHandler := companies.NewHandler(companyService)

	// 3. gRPC server для интеграции с компаниями
	grpcServer := companies.NewGRPCServer(companyService, 50051)
	if err := grpcServer.Start(); err != nil {
		log.Printf("Warning: failed to start gRPC server on 50051: %v", err)
	} else {
		log.Println("gRPC Company Service listening on :50051")
	}
	defer grpcServer.Stop()

	// 4. Feed & Chat services
	access := companies.NewPostgresAccessChecker(pool)
	feedService := feed.NewService(feed.NewPostgresRepository(pool), access, mlClient)
	feedHandler := feed.NewHandler(feedService)

	chatService := chat.NewService(chat.NewPostgresRepository(pool), feedService, access, chat.NewMLConversation(mlClient))
	chatHandler := chat.NewHandler(chatService)

	// 5. HTTP Router
	router := chi.NewRouter()
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)

	// Публичные роуты
	router.Mount("/api/v1/auth", authHandler.Routes())
	router.Mount("/api/v1/companies", companyHandler.Routes())

	// Защищенные роуты (требуют авторизации)
	router.Group(func(r chi.Router) {
		r.Use(auth.Middleware)
		r.Get("/api/v1/users/me", func(w http.ResponseWriter, req *http.Request) {
			claims, ok := auth.ClaimsFromContext(req.Context())
			if !ok {
				httpapi.WriteError(w, http.StatusUnauthorized, "unauthorized", "Bearer token required")
				return
			}
			httpapi.WriteJSON(w, http.StatusOK, map[string]string{"id": claims.UserID.String(), "email": claims.Email})
		})
		feedHandler.RegisterRoutes(r)
		chatHandler.RegisterRoutes(r)
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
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