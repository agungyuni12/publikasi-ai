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

	"github.com/alexedwards/scs/mysqlstore"
	"github.com/alexedwards/scs/v2"

	"publikasi-ai/internal/config"
	"publikasi-ai/internal/database"
	"publikasi-ai/internal/router"
	"publikasi-ai/internal/service"
)

func main() {
	cfg := config.Load()

	db, err := database.Connect(cfg.DBDSN)
	if err != nil {
		log.Fatalf("database tidak dapat dihubungkan: %v", err)
	}
	defer db.Close()

	if err := database.Migrate(db); err != nil {
		log.Fatalf("migrasi database gagal: %v", err)
	}
	log.Printf("database terhubung dan skema siap")

	storage, err := service.NewStorage(cfg.StorageDir)
	if err != nil {
		log.Fatalf("storage tidak dapat disiapkan: %v", err)
	}

	sessions := scs.New()
	sessions.Store = mysqlstore.New(db)
	sessions.Lifetime = cfg.SessionLifetime
	sessions.IdleTimeout = cfg.SessionLifetime
	sessions.Cookie.Name = "session_id"
	sessions.Cookie.Path = "/"
	sessions.Cookie.HttpOnly = true
	sessions.Cookie.Secure = cfg.CookieSecure
	sessions.Cookie.SameSite = http.SameSiteStrictMode

	distDir := os.Getenv("FRONTEND_DIST")
	if distDir == "" {
		distDir = "./dist"
	}

	handler := router.New(cfg, db, sessions, storage, distDir)

	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       120 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("server publikasi berjalan pada %s", cfg.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server berhenti tidak normal: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("shutdown server: %v", err)
	}
	log.Printf("server dihentikan dengan rapi")
}
