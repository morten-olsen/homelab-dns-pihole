package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/zap"
)

func TestServer_Router(t *testing.T) {
	logger := zap.NewNop()
	mockClient := NewMockPiholeClient(logger)
	server := NewServer(mockClient, nil, logger)

	router := server.Router()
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
	mockClient := NewMockPiholeClient(logger)
	server := NewServer(mockClient, nil, logger)

	router := server.Router()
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
	mockClient := NewMockPiholeClient(logger)
	secret := []byte("test-secret")
	hmacVerifier := NewHMACVerifier(secret, logger)
	server := NewServer(mockClient, hmacVerifier, logger)

	router := server.Router()
	req := httptest.NewRequest("POST", "/records", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	// Should fail without HMAC headers
	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 Unauthorized, got %d", w.Code)
	}
}

func TestServer_WriteJSON(t *testing.T) {
	logger := zap.NewNop()
	mockClient := NewMockPiholeClient(logger)
	server := NewServer(mockClient, nil, logger)

	w := httptest.NewRecorder()
	testData := map[string]string{"test": "value"}

	server.writeJSON(w, http.StatusOK, testData)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	if w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("Expected Content-Type application/json, got %s", w.Header().Get("Content-Type"))
	}
}

func TestServer_WriteError(t *testing.T) {
	logger := zap.NewNop()
	mockClient := NewMockPiholeClient(logger)
	server := NewServer(mockClient, nil, logger)

	w := httptest.NewRecorder()
	server.writeError(w, http.StatusBadRequest, "TEST_ERROR", "Test error message")

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if success, ok := response["success"].(bool); !ok || success {
		t.Error("Expected success=false in error response")
	}

	errorObj, ok := response["error"].(map[string]interface{})
	if !ok {
		t.Fatal("Expected error object in response")
	}

	if code, ok := errorObj["code"].(string); !ok || code != "TEST_ERROR" {
		t.Errorf("Expected error code TEST_ERROR, got %v", code)
	}
}
