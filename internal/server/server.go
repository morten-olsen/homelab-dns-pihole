package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/morten-olsen/homelab-dns-pihole/internal/auth"
	"github.com/morten-olsen/homelab-dns-pihole/internal/handlers"
	"github.com/morten-olsen/homelab-dns-pihole/internal/pihole"
	"go.uber.org/zap"
)

type contextKey string

const timestampKey contextKey = "timestamp"

// Server represents the HTTP server
type Server struct {
	handler      *handlers.Handler
	hmacVerifier *auth.Verifier
	logger       *zap.Logger
}

// NewServer creates a new server
func NewServer(piholeClient pihole.ClientInterface, hmacVerifier *auth.Verifier, logger *zap.Logger) *Server {
	handler := handlers.NewHandler(piholeClient, logger)
	return &Server{
		handler:      handler,
		hmacVerifier: hmacVerifier,
		logger:       logger,
	}
}

// Router returns the HTTP router
func (s *Server) Router() *mux.Router {
	router := mux.NewRouter()

	// Add timestamp middleware
	router.Use(s.timestampMiddleware)

	// Health check endpoint (no HMAC required)
	router.HandleFunc("/health", s.handler.HandleHealth).Methods("GET")

	// Record endpoints
	router.HandleFunc("/records", s.handler.HandleUpsertRecord).Methods("POST")
	router.HandleFunc("/records/{type}/{domain}/{subdomain}", s.handler.HandleGetRecord).Methods("GET")
	router.HandleFunc("/records/{type}/{domain}/{subdomain}", s.handler.HandleDeleteRecord).Methods("DELETE")

	// Add middleware
	router.Use(s.loggingMiddleware)
	if s.hmacVerifier != nil {
		router.Use(s.hmacMiddleware)
	}

	return router
}

func (s *Server) timestampMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), timestampKey, time.Now().UTC().Format(time.RFC3339))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		s.logger.Info("request",
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.Duration("duration", time.Since(start)),
		)
	})
}

func (s *Server) hmacMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip HMAC for health endpoint
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}

		if err := s.hmacVerifier.VerifyRequest(r); err != nil {
			s.logger.Warn("HMAC verification failed", zap.Error(err))
			s.writeError(w, http.StatusUnauthorized, "AUTH_FAILED", err.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	response := map[string]interface{}{
		"success": false,
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
	}
	// Encode error response
	if err := json.NewEncoder(w).Encode(response); err != nil {
		s.logger.Error("failed to encode error response", zap.Error(err))
	}
}
