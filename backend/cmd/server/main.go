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

	// Auth: Keycloak OIDC verifier + сервис синхронизации профиля.
	authService := auth.NewService(auth.NewPostgresRepository(pool))
	verifier := auth.NewVerifier(cfg.KeycloakURL, cfg.KeycloakExternalURL, cfg.KeycloakRealm, cfg.KeycloakClientID)
	authHandler := auth.NewHandler(authService, verifier, cfg)

	access := companies.NewPostgresAccessChecker(pool)
	feedService := feed.NewService(feed.NewPostgresRepository(pool), access)
	feedHandler := feed.NewHandler(feedService)

	var answerGenerator chat.AnswerGenerator
	switch cfg.AnswerGenerator {
	case "stub":
		answerGenerator = chat.StubAnswerGenerator{}
	}
	chatService := chat.NewService(chat.NewPostgresRepository(pool), feedService, access, answerGenerator)
	chatHandler := chat.NewHandler(chatService)

	// Маршрутизация.
	//
	// /api/v1/auth/oidc — публичный, отдаёт конфиг OIDC.
	// /api/v1/users/me — требует Authenticate.
	// /api/v1/companies/.../insights, /api/v1/insights/..., /api/v1/insights/.../chat,
	//   /api/v1/chats/... — требуют Authenticate.
	// /api/v1/admin/feed/hidden — требует Authenticate + role admin|service_lawyer.
	// /api/v1/feed/moderation/... — требует Authenticate + role service_lawyer.
	router := authHandler.Routes()

	// Группа с аутентификацией.
	router.Group(func(r chi.Router) {
		r.Use(authHandler.Authenticate)
		r.Get("/api/v1/users/me", authHandler.Me)
		feedHandler.RegisterRoutes(r)
		chatHandler.RegisterRoutes(r)
	})

	// Модерация ленты: только admin и service_lawyer.
	router.Group(func(r chi.Router) {
		r.Use(authHandler.Authenticate)
		r.Use(authHandler.RequireRole(auth.RoleAdmin, auth.RoleServiceLawyer))
		feedHandler.RegisterModerationRoutes(r)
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
