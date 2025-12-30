package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/morten-olsen/homelab-dns-pihole/internal/auth"
	"github.com/morten-olsen/homelab-dns-pihole/internal/pihole"
	"github.com/morten-olsen/homelab-dns-pihole/internal/server"
	"go.uber.org/zap"
)

func main() {
	// Initialize logger
	logger, err := zap.NewProduction()
	if err != nil {
		panic(fmt.Sprintf("failed to initialize logger: %v", err))
	}
	defer func() {
		//nolint:errcheck // Ignore sync errors on exit - logger may be closed
		_ = logger.Sync()
	}()

	// Get configuration from environment
	port := getEnv("PORT", "7100")
	hmacSecret := getEnv("HMAC_SECRET", "")
	piholeURL := getEnv("PIHOLE_URL", "")
	piholePassword := getEnv("PIHOLE_PASSWORD", "")

	if piholeURL == "" {
		logger.Fatal("PIHOLE_URL must be set")
	}
	if piholePassword == "" {
		logger.Fatal("PIHOLE_PASSWORD must be set")
	}

	// Initialize Pi-hole client
	piholeClient, err := pihole.NewClient(piholeURL, piholePassword, logger)
	if err != nil {
		logger.Fatal("failed to create Pi-hole client", zap.Error(err))
	}

	// Initialize HMAC verifier
	var hmacVerifier *auth.Verifier
	if hmacSecret != "" {
		hmacVerifier = auth.NewVerifier([]byte(hmacSecret), logger)
	}

	// Create server
	srv := server.NewServer(piholeClient, hmacVerifier, logger)

	// Setup HTTP server
	httpServer := &http.Server{
		Addr:         ":" + port,
		Handler:      srv.Router(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		logger.Info("starting DNS provider backend", zap.String("port", port))
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("failed to start server", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down server")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Error("server forced to shutdown", zap.Error(err))
	}

	logger.Info("server exited")
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
