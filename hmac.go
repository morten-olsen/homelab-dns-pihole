package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// HMACVerifier verifies HMAC signatures on incoming requests
type HMACVerifier struct {
	secret     []byte
	logger     *zap.Logger
	usedNonces map[string]time.Time
	mu         sync.RWMutex
}

// NewHMACVerifier creates a new HMAC verifier
func NewHMACVerifier(secret []byte, logger *zap.Logger) *HMACVerifier {
	verifier := &HMACVerifier{
		secret:     secret,
		logger:     logger,
		usedNonces: make(map[string]time.Time),
	}

	// Start cleanup goroutine for expired nonces
	go verifier.cleanupNonces()

	return verifier
}

// VerifyRequest verifies the HMAC signature of an HTTP request
func (v *HMACVerifier) VerifyRequest(r *http.Request) error {
	// Extract headers
	timestampStr := r.Header.Get("X-DNS-Timestamp")
	nonce := r.Header.Get("X-DNS-Nonce")
	signature := r.Header.Get("X-DNS-Signature")

	if timestampStr == "" || nonce == "" || signature == "" {
		return fmt.Errorf("missing required HMAC headers")
	}

	// Parse timestamp
	timestamp, err := time.Parse(time.RFC3339, timestampStr)
	if err != nil {
		return fmt.Errorf("invalid timestamp format: %w", err)
	}

	// Verify timestamp is within ±5 minutes
	now := time.Now()
	if timestamp.Before(now.Add(-5*time.Minute)) || timestamp.After(now.Add(5*time.Minute)) {
		return fmt.Errorf("timestamp out of range")
	}

	// Check if nonce has been used
	v.mu.RLock()
	if usedTime, exists := v.usedNonces[nonce]; exists {
		// Check if nonce is within timestamp window
		if usedTime.After(timestamp.Add(-5 * time.Minute)) {
			v.mu.RUnlock()
			return fmt.Errorf("nonce already used")
		}
	}
	v.mu.RUnlock()

	// Read request body
	var body []byte
	if r.Body != nil {
		body, err = io.ReadAll(r.Body)
		if err != nil {
			return fmt.Errorf("failed to read request body: %w", err)
		}
		// Restore body for handler
		r.Body = io.NopCloser(strings.NewReader(string(body)))
	}

	// Build signature components
	components := []string{
		r.Method,
		r.URL.Path,
		timestampStr,
		nonce,
		string(body),
	}

	// Calculate HMAC
	message := strings.Join(components, "\n")

	// Try SHA256 first, then SHA512
	expectedSignature256 := v.calculateHMAC(message, sha256.New)
	expectedSignature512 := v.calculateHMAC(message, sha512.New)

	// Compare signatures
	signatureBytes, err := hex.DecodeString(signature)
	if err != nil {
		return fmt.Errorf("invalid signature format: %w", err)
	}

	expected256Bytes, err := hex.DecodeString(expectedSignature256)
	if err != nil {
		return fmt.Errorf("invalid expected signature format: %w", err)
	}
	expected512Bytes, err := hex.DecodeString(expectedSignature512)
	if err != nil {
		return fmt.Errorf("invalid expected signature format: %w", err)
	}

	if !hmac.Equal(signatureBytes, expected256Bytes) && !hmac.Equal(signatureBytes, expected512Bytes) {
		return fmt.Errorf("signature mismatch")
	}

	// Store nonce
	v.mu.Lock()
	v.usedNonces[nonce] = timestamp
	v.mu.Unlock()

	return nil
}

func (v *HMACVerifier) calculateHMAC(message string, hashFunc func() hash.Hash) string {
	mac := hmac.New(hashFunc, v.secret)
	mac.Write([]byte(message))
	return hex.EncodeToString(mac.Sum(nil))
}

// cleanupNonces periodically removes expired nonces
func (v *HMACVerifier) cleanupNonces() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		v.mu.Lock()
		now := time.Now()
		for nonce, usedTime := range v.usedNonces {
			if usedTime.Before(now.Add(-10 * time.Minute)) {
				delete(v.usedNonces, nonce)
			}
		}
		v.mu.Unlock()
	}
}
