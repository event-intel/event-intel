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

	// 1. gRPC клиент к ML-сервису (AgentService на порту 50052)
	mlClient, err := mlclient.NewClient(cfg.MLGRPCAddr)
	if err != nil {
		log.Fatal("connect ML client: ", err)
	}
	defer mlClient.Close()

	// 2. gRPC сервер компаний для ML-пайплайна (CompanyService на порту 50051)
	companyGRPC := companies.NewCompanyGRPCServer(pool, cfg.CompanyGRPCAddr)
	if err := companyGRPC.Start(); err != nil {
		log.Printf("Warning: failed to start company gRPC server on %s: %v", cfg.CompanyGRPCAddr, err)
	} else {
		log.Printf("Company gRPC service listening on %s", cfg.CompanyGRPCAddr)
	}
	defer companyGRPC.Stop()

	// 3. Сервисы компаний, ленты и чатов
	companyRepo := companies.NewPostgresRepository(pool)
	companyService := companies.NewService(companyRepo)
	access := companies.NewPostgresAccessChecker(pool)
	companyHandler := companies.NewHandler(companyService, access)
	feedService := feed.NewService(feed.NewPostgresRepository(pool), access, mlClient)
	feedHandler := feed.NewHandler(feedService)

	chatService := chat.NewService(chat.NewPostgresRepository(pool), feedService, access, chat.NewMLConversation(mlClient), chat.NewMLStreamClient(cfg.MLHTTPAddr))
	chatHandler := chat.NewHandler(chatService)

	// 4. HTTP Router
	router := chi.NewRouter()
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)

	// CORS middleware для взаимодействия с Frontend
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusOK)
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	router.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"healthy","service":"backend"}`))
	})

	// Защищенные маршруты (требуют Bearer JWT, выданный auth-stub на порту :8081)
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
		companyHandler.RegisterRoutes(r)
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
