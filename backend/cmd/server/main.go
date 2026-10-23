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
	mlClient, err := mlclient.NewClient(cfg.MLGRPCAddr)
	if err != nil {
		log.Fatal("connect ML client: ", err)
	}
	defer mlClient.Close()
	companyGRPC := companies.NewCompanyGRPCServer(pool, cfg.CompanyGRPCAddr)
	if err := companyGRPC.Start(); err != nil {
		log.Fatal("start company gRPC service: ", err)
	}
	defer companyGRPC.Stop()

	access := companies.NewPostgresAccessChecker(pool)
	feedService := feed.NewService(feed.NewPostgresRepository(pool), access, mlClient)
	feedHandler := feed.NewHandler(feedService)

	chatService := chat.NewService(chat.NewPostgresRepository(pool), feedService, access, chat.NewMLConversation(mlClient))
	chatHandler := chat.NewHandler(chatService)

	router := chi.NewRouter()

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
		Addr: cfg.HTTPAddr, Handler: router,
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
