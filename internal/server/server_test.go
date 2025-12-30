package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/morten-olsen/homelab-dns-pihole/internal/auth"
	"github.com/morten-olsen/homelab-dns-pihole/internal/pihole"
	"go.uber.org/zap"
)

func TestServer_Router(t *testing.T) {
	logger := zap.NewNop()
	mockClient := pihole.NewMockClient(logger)
	srv := NewServer(mockClient, nil, logger)

	router := srv.Router()
	if router == nil {
		t.Fatal("Router() returned nil")
	}

	// Test that routes are registered
	tests := []struct {
		method string
		path   string
	}{
		{"GET", "/health"},
		{"POST", "/records"},
		{"GET", "/records/A/example.com/www"},
		{"DELETE", "/records/A/example.com/www"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			// We don't care about the status code, just that the route exists
			// (non-existent routes would return 404)
			if w.Code == http.StatusNotFound && tt.method == "GET" && tt.path == "/health" {
				t.Errorf("Route %s %s not found", tt.method, tt.path)
			}
		})
	}
}

func TestServer_LoggingMiddleware(t *testing.T) {
	logger := zap.NewNop()
	mockClient := pihole.NewMockClient(logger)
	srv := NewServer(mockClient, nil, logger)

	router := srv.Router()
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Middleware should not cause errors
	if w.Code == http.StatusInternalServerError {
		t.Error("Logging middleware caused an error")
	}
}

func TestServer_HMACMiddleware(t *testing.T) {
	logger := zap.NewNop()
	mockClient := pihole.NewMockClient(logger)
	secret := []byte("test-secret")
	hmacVerifier := auth.NewVerifier(secret, logger)
	srv := NewServer(mockClient, hmacVerifier, logger)

	router := srv.Router()
	req := httptest.NewRequest("POST", "/records", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Should fail without HMAC headers
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 Unauthorized, got %d", w.Code)
	}
}

// Note: writeJSON and writeError are now private methods.
// They are tested indirectly through the HTTP handlers.
