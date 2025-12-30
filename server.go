package main

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

type Server struct {
	pihole       PiholeClientInterface
	hmacVerifier *HMACVerifier
	logger       *zap.Logger
}

func NewServer(pihole PiholeClientInterface, hmacVerifier *HMACVerifier, logger *zap.Logger) *Server {
	return &Server{
		pihole:       pihole,
		hmacVerifier: hmacVerifier,
		logger:       logger,
	}
}

func (s *Server) Router() *mux.Router {
	router := mux.NewRouter()

	// Health check endpoint
	router.HandleFunc("/health", s.handleHealth).Methods("GET")

	// Record endpoints
	router.HandleFunc("/records", s.handleUpsertRecord).Methods("POST")
	router.HandleFunc("/records/{type}/{domain}/{subdomain}", s.handleGetRecord).Methods("GET")
	router.HandleFunc("/records/{type}/{domain}/{subdomain}", s.handleDeleteRecord).Methods("DELETE")

	// Add middleware
	router.Use(s.loggingMiddleware)
	if s.hmacVerifier != nil {
		router.Use(s.hmacMiddleware)
	}

	return router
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
		if err := s.hmacVerifier.VerifyRequest(r); err != nil {
			s.logger.Warn("HMAC verification failed", zap.Error(err))
			s.writeError(w, http.StatusUnauthorized, "AUTH_FAILED", err.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		s.logger.Error("failed to encode response", zap.Error(err))
	}
}

func (s *Server) writeError(w http.ResponseWriter, status int, code, message string) {
	s.writeJSON(w, status, map[string]interface{}{
		"success": false,
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
	})
}
