package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/pratskevich/url-shortener/internal/config"
	"github.com/pratskevich/url-shortener/internal/db"
	"github.com/pratskevich/url-shortener/internal/handler"
	"github.com/pratskevich/url-shortener/internal/middleware"
	"github.com/pratskevich/url-shortener/internal/repository/postgres"
	"github.com/pratskevich/url-shortener/internal/service"
)

func main() {
	cfg := config.Load()

	pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to postgres: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(context.Background()); err != nil {
		log.Fatalf("ping postgres: %v", err)
	}

	if err := db.RunMigrations(context.Background(), pool); err != nil {
		log.Fatalf("run migrations: %v", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	if _, err := rdb.Ping(context.Background()).Result(); err != nil {
		log.Fatalf("connect to redis: %v", err)
	}
	defer rdb.Close()

	userRepo := postgres.NewUserRepository(pool)
	urlRepo := postgres.NewURLRepository(pool)

	authSvc := service.NewAuthService(userRepo, cfg.JWTSecret)
	urlSvc := service.NewURLService(urlRepo, rdb, cfg.BaseURL)

	authHandler := handler.NewAuthHandler(authSvc)
	urlHandler := handler.NewURLHandler(urlSvc)

	r := chi.NewRouter()
	r.Use(chimiddleware.Logger)
	r.Use(chimiddleware.Recoverer)
	r.Use(chimiddleware.RequestID)

	r.Get("/{code}", urlHandler.Redirect)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/auth/register", authHandler.Register)
		r.Post("/auth/login", authHandler.Login)

		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(cfg.JWTSecret))
			r.Post("/urls", urlHandler.Create)
			r.Get("/urls", urlHandler.List)
			r.Delete("/urls/{code}", urlHandler.Delete)
			r.Get("/urls/{code}/stats", urlHandler.Stats)
		})
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Println("server stopped")
}
