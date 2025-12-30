package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestNewHMACVerifier(t *testing.T) {
	logger := zap.NewNop()
	secret := []byte("test-secret")

	verifier := NewHMACVerifier(secret, logger)
	if verifier == nil {
		t.Fatal("NewHMACVerifier() returned nil")
	}
	if verifier.secret == nil {
		t.Error("HMACVerifier secret is nil")
	}
}

func TestHMACVerifier_VerifyRequest(t *testing.T) {
	logger := zap.NewNop()
	secret := []byte("test-secret")
	verifier := NewHMACVerifier(secret, logger)

	tests := []struct {
		name        string
		method      string
		path        string
		body        string
		timestamp   string
		nonce       string
		signature   string
		wantErr     bool
		description string
	}{
		{
			name:        "valid request SHA256",
			method:      "POST",
			path:        "/records",
			body:        `{"record":{"type":"A","domain":"example.com"}}`,
			timestamp:   time.Now().UTC().Format(time.RFC3339),
			nonce:       "test-nonce-1",
			signature:   "",
			wantErr:     false,
			description: "valid request with SHA256",
		},
		{
			name:        "missing headers",
			method:      "POST",
			path:        "/records",
			body:        "",
			timestamp:   "",
			nonce:       "",
			signature:   "",
			wantErr:     true,
			description: "missing required headers",
		},
		{
			name:        "invalid timestamp",
			method:      "POST",
			path:        "/records",
			body:        "",
			timestamp:   "invalid-timestamp",
			nonce:       "test-nonce-2",
			signature:   "dummy",
			wantErr:     true,
			description: "invalid timestamp format",
		},
		{
			name:        "expired timestamp",
			method:      "POST",
			path:        "/records",
			body:        "",
			timestamp:   time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339),
			nonce:       "test-nonce-3",
			signature:   "dummy",
			wantErr:     true,
			description: "timestamp too old",
		},
		{
			name:        "future timestamp",
			method:      "POST",
			path:        "/records",
			body:        "",
			timestamp:   time.Now().Add(10 * time.Minute).UTC().Format(time.RFC3339),
			nonce:       "test-nonce-4",
			signature:   "dummy",
			wantErr:     true,
			description: "timestamp too far in future",
		},
		{
			name:        "invalid signature",
			method:      "POST",
			path:        "/records",
			body:        `{"test":"data"}`,
			timestamp:   time.Now().UTC().Format(time.RFC3339),
			nonce:       "test-nonce-5",
			signature:   "invalid-signature",
			wantErr:     true,
			description: "signature mismatch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))

			if tt.timestamp != "" {
				req.Header.Set("X-DNS-Timestamp", tt.timestamp)
			}
			if tt.nonce != "" {
				req.Header.Set("X-DNS-Nonce", tt.nonce)
			}

			signature := tt.signature
			if signature == "" && !tt.wantErr && tt.timestamp != "" && tt.nonce != "" {
				// Calculate correct signature for valid requests
				components := []string{
					tt.method,
					tt.path,
					tt.timestamp,
					tt.nonce,
					tt.body,
				}
				message := strings.Join(components, "\n")
				mac := hmac.New(sha256.New, secret)
				mac.Write([]byte(message))
				signature = hex.EncodeToString(mac.Sum(nil))
			}

			if signature != "" {
				req.Header.Set("X-DNS-Signature", signature)
			}

			err := verifier.VerifyRequest(req)
			if (err != nil) != tt.wantErr {
				t.Errorf("VerifyRequest() error = %v, wantErr %v (%s)", err, tt.wantErr, tt.description)
			}
		})
	}
}

func TestHMACVerifier_NonceReplay(t *testing.T) {
	logger := zap.NewNop()
	secret := []byte("test-secret")
	verifier := NewHMACVerifier(secret, logger)

	method := "POST"
	path := "/records"
	body := `{"test":"data"}`
	timestamp := time.Now().UTC().Format(time.RFC3339)
	nonce := "replay-test-nonce"

	// Calculate signature
	components := []string{method, path, timestamp, nonce, body}
	message := strings.Join(components, "\n")
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(message))
	signature := hex.EncodeToString(mac.Sum(nil))

	// First request should succeed
	req1 := httptest.NewRequest(method, path, strings.NewReader(body))
	req1.Header.Set("X-DNS-Timestamp", timestamp)
	req1.Header.Set("X-DNS-Nonce", nonce)
	req1.Header.Set("X-DNS-Signature", signature)

	err := verifier.VerifyRequest(req1)
	if err != nil {
		t.Fatalf("First request should succeed: %v", err)
	}

	// Second request with same nonce should fail
	req2 := httptest.NewRequest(method, path, strings.NewReader(body))
	req2.Header.Set("X-DNS-Timestamp", timestamp)
	req2.Header.Set("X-DNS-Nonce", nonce)
	req2.Header.Set("X-DNS-Signature", signature)

	err = verifier.VerifyRequest(req2)
	if err == nil {
		t.Error("Replay attack should be detected (same nonce)")
	}
}

func TestHMACVerifier_SHA512(t *testing.T) {
	logger := zap.NewNop()
	secret := []byte("test-secret")
	verifier := NewHMACVerifier(secret, logger)

	method := "POST"
	path := "/records"
	body := `{"test":"data"}`
	timestamp := time.Now().UTC().Format(time.RFC3339)
	nonce := "sha512-test-nonce"

	// Calculate SHA512 signature
	components := []string{method, path, timestamp, nonce, body}
	message := strings.Join(components, "\n")
	mac := hmac.New(sha512.New, secret)
	mac.Write([]byte(message))
	signature := hex.EncodeToString(mac.Sum(nil))

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-DNS-Timestamp", timestamp)
	req.Header.Set("X-DNS-Nonce", nonce)
	req.Header.Set("X-DNS-Signature", signature)

	err := verifier.VerifyRequest(req)
	if err != nil {
		t.Errorf("SHA512 signature should be accepted: %v", err)
	}
}

func TestHMACVerifier_CalculateHMAC(t *testing.T) {
	logger := zap.NewNop()
	secret := []byte("test-secret")
	verifier := NewHMACVerifier(secret, logger)

	message := "test message"

	sha256Sig := verifier.calculateHMAC(message, sha256.New)
	sha512Sig := verifier.calculateHMAC(message, sha512.New)

	if sha256Sig == "" {
		t.Error("SHA256 signature should not be empty")
	}
	if sha512Sig == "" {
		t.Error("SHA512 signature should not be empty")
	}
	if sha256Sig == sha512Sig {
		t.Error("SHA256 and SHA512 signatures should be different")
	}

	// Verify signatures are valid hex
	_, err := hex.DecodeString(sha256Sig)
	if err != nil {
		t.Errorf("SHA256 signature is not valid hex: %v", err)
	}
	_, err = hex.DecodeString(sha512Sig)
	if err != nil {
		t.Errorf("SHA512 signature is not valid hex: %v", err)
	}
}
