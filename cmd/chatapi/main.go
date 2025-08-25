package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yourname/chat-api/internal/config"
	api "github.com/yourname/chat-api/internal/http"
	"github.com/yourname/chat-api/internal/migrate"
	"github.com/yourname/chat-api/internal/repo"
)

func main() {
	// Load config
	cfg := config.Load()

	// Connect DB
	db, err := pgxpool.New(context.Background(), cfg.DBURL)
	if err != nil {
		log.Fatalf("❌ cannot connect db: %v", err)
	}
	defer db.Close()

	// Run migrations
	if err := migrate.RunMigrations(db); err != nil {
		log.Fatalf("❌ migration failed: %v", err)
	}

	// Repo & AuthHandler
	store := repo.NewPGRepo(db)
	authHandler := api.NewAuthHandler(store, []byte(cfg.JWTSecret), cfg.JWTTTL)

	// Router
	r := chi.NewRouter()

	// Public routes
	r.Post("/api/auth/register", authHandler.Register)
	r.Post("/api/auth/login", authHandler.Login)

	// Protected routes
	r.Group(func(protected chi.Router) {
		protected.Use(api.AuthMiddleware([]byte(cfg.JWTSecret)))
		protected.Get("/api/me", authHandler.Me)
	})

	// HTTP Server
	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      r,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server goroutine
	go func() {
		log.Printf("🚀 Chat API running at %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("❌ server error: %v", err)
		}
	}()

	// Graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("🛑 shutting down...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("❌ shutdown error: %v", err)
	}
	log.Println("✅ server stopped gracefully")
}
