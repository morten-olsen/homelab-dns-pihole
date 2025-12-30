//go:build e2e
// +build e2e

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/morten-olsen/homelab-dns-pihole/internal/pihole"
	"github.com/morten-olsen/homelab-dns-pihole/internal/server"
	"github.com/morten-olsen/homelab-dns-pihole/pkg/models"
	"go.uber.org/zap"
)

const (
	piholeURL      = "http://localhost:8080"
	piholePassword = "testpassword"
	testTimeout   = 5 * time.Minute
)

func TestMain(m *testing.M) {
	// Check if Docker is available
	if _, err := exec.LookPath("docker"); err != nil {
		fmt.Println("Docker not found, skipping e2e tests")
		os.Exit(0)
	}

	// Check if docker-compose is available (v1 or v2)
	if _, err := exec.LookPath("docker-compose"); err != nil {
		// Try docker compose (v2)
		if _, err := exec.LookPath("docker"); err == nil {
			cmd := exec.Command("docker", "compose", "version")
			if err := cmd.Run(); err != nil {
				fmt.Println("docker-compose not found, skipping e2e tests")
				os.Exit(0)
			}
		} else {
			fmt.Println("docker-compose not found, skipping e2e tests")
			os.Exit(0)
		}
	}

	// Start Pi-hole
	fmt.Println("Starting Pi-hole container...")
	if err := startPihole(); err != nil {
		fmt.Printf("Failed to start Pi-hole: %v\n", err)
		os.Exit(1)
	}

	// Wait for Pi-hole to be ready
	fmt.Println("Waiting for Pi-hole to be ready...")
	if err := waitForPihole(); err != nil {
		fmt.Printf("Pi-hole failed to become ready: %v\n", err)
		stopPihole()
		os.Exit(1)
	}

	fmt.Printf("Pi-hole is ready for testing\n")

	// Run tests
	code := m.Run()

	// Cleanup
	fmt.Println("Stopping Pi-hole container...")
	stopPihole()

	os.Exit(code)
}

func dockerComposeCmd() (string, []string) {
	// Try docker-compose v1 first
	if _, err := exec.LookPath("docker-compose"); err == nil {
		return "docker-compose", []string{"-f", "docker-compose.test.yml"}
	}
	// Fall back to docker compose v2
	return "docker", []string{"compose", "-f", "docker-compose.test.yml"}
}

func startPihole() error {
	cmdName, args := dockerComposeCmd()
	args = append(args, "up", "-d")
	cmd := exec.Command(cmdName, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func stopPihole() {
	cmdName, args := dockerComposeCmd()
	args = append(args, "down", "-v")
	cmd := exec.Command(cmdName, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
}

func waitForPihole() error {
	ctx, cancel := context.WithTimeout(context.Background(), testTimeout)
	defer cancel()

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("timeout waiting for Pi-hole")
		case <-ticker.C:
			// Check if REST API docs endpoint exists (indicates REST API is available)
			req, err := http.NewRequest("GET", piholeURL+"/api/docs", nil)
			if err == nil {
				resp, err := http.DefaultClient.Do(req)
				if err == nil {
					resp.Body.Close()
					// If we get any response (200 OK or 404), the server is up
					if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
						return nil
					}
				}
				if resp != nil {
					resp.Body.Close()
				}
			}
		}
	}
}

// getPiholePassword returns the password for Pi-hole authentication
func getPiholePassword() string {
	// Check if password is provided via environment variable (for CI/CD)
	if password := os.Getenv("PIHOLE_TEST_PASSWORD"); password != "" {
		return password
	}
	return piholePassword
}

var sharedClient pihole.ClientInterface
var sharedClientOnce sync.Once

func getSharedClient(t *testing.T) pihole.ClientInterface {
	sharedClientOnce.Do(func() {
		logger := zap.NewNop()
		password := getPiholePassword()
		client, err := pihole.NewClient(piholeURL, password, logger)
		if err != nil {
			t.Fatalf("Failed to create shared client: %v", err)
		}
		sharedClient = client
	})
	return sharedClient
}

func TestE2E_HealthCheck(t *testing.T) {
	client := getSharedClient(t)

	healthy, err := client.CheckHealth(context.Background())
	if err != nil {
		t.Fatalf("Health check failed: %v", err)
	}
	if !healthy {
		t.Error("Pi-hole is not healthy")
	}
}

func TestE2E_CreateAndGetARecord(t *testing.T) {
	client := getSharedClient(t)

	// Create A record
	record := models.RecordRequest{
		Type:      "A",
		Domain:    "test.local",
		Subdomain: "www",
		Values:    []string{"192.168.1.100"},
	}

	created, err := client.UpsertRecord(context.Background(), record)
	if err != nil {
		t.Fatalf("Failed to create record: %v", err)
	}

	if created.FQDN != "www.test.local" {
		t.Errorf("Expected FQDN www.test.local, got %s", created.FQDN)
	}
	if len(created.Values) != 1 || created.Values[0] != "192.168.1.100" {
		t.Errorf("Expected IP 192.168.1.100, got %v", created.Values)
	}

	// Get the record back
	retrieved, err := client.GetRecord(context.Background(), "A", "test.local", "www")
	if err != nil {
		t.Fatalf("Failed to get record: %v", err)
	}

	if retrieved.FQDN != "www.test.local" {
		t.Errorf("Expected FQDN www.test.local, got %s", retrieved.FQDN)
	}
	if len(retrieved.Values) != 1 || retrieved.Values[0] != "192.168.1.100" {
		t.Errorf("Expected IP 192.168.1.100, got %v", retrieved.Values)
	}

	// Cleanup
	if err := client.DeleteRecord(context.Background(), "A", "test.local", "www"); err != nil {
		t.Logf("Failed to cleanup record: %v", err)
	}
}

func TestE2E_CreateAndGetAAAARecord(t *testing.T) {
	client := getSharedClient(t)

	// Create AAAA record
	record := models.RecordRequest{
		Type:      "AAAA",
		Domain:    "test.local",
		Subdomain: "ipv6",
		Values:    []string{"2001:0db8:85a3:0000:0000:8a2e:0370:7334"},
	}

	created, err := client.UpsertRecord(context.Background(), record)
	if err != nil {
		t.Fatalf("Failed to create record: %v", err)
	}

	if created.FQDN != "ipv6.test.local" {
		t.Errorf("Expected FQDN ipv6.test.local, got %s", created.FQDN)
	}

	// Get the record back
	retrieved, err := client.GetRecord(context.Background(), "AAAA", "test.local", "ipv6")
	if err != nil {
		t.Fatalf("Failed to get record: %v", err)
	}

	if retrieved.FQDN != "ipv6.test.local" {
		t.Errorf("Expected FQDN ipv6.test.local, got %s", retrieved.FQDN)
	}

	// Cleanup
	if err := client.DeleteRecord(context.Background(), "AAAA", "test.local", "ipv6"); err != nil {
		t.Logf("Failed to cleanup record: %v", err)
	}
}

func TestE2E_UpdateRecord(t *testing.T) {
	client := getSharedClient(t)

	// Create initial record
	record := models.RecordRequest{
		Type:      "A",
		Domain:    "test.local",
		Subdomain: "update",
		Values:    []string{"192.168.1.100"},
	}

	_, err := client.UpsertRecord(context.Background(), record)
	if err != nil {
		t.Fatalf("Failed to create record: %v", err)
	}

	// Update with new IP
	record.Values = []string{"192.168.1.200"}
	updated, err := client.UpsertRecord(context.Background(), record)
	if err != nil {
		t.Fatalf("Failed to update record: %v", err)
	}

	if updated.Values[0] != "192.168.1.200" {
		t.Errorf("Expected IP 192.168.1.200, got %v", updated.Values)
	}

	// Verify update
	retrieved, err := client.GetRecord(context.Background(), "A", "test.local", "update")
	if err != nil {
		t.Fatalf("Failed to get record: %v", err)
	}

	if retrieved.Values[0] != "192.168.1.200" {
		t.Errorf("Expected IP 192.168.1.200, got %v", retrieved.Values)
	}

	// Cleanup
	if err := client.DeleteRecord(context.Background(), "A", "test.local", "update"); err != nil {
		t.Logf("Failed to cleanup record: %v", err)
	}
}

func TestE2E_DeleteRecord(t *testing.T) {
	client := getSharedClient(t)

	// Create record
	record := models.RecordRequest{
		Type:      "A",
		Domain:    "test.local",
		Subdomain: "delete",
		Values:    []string{"192.168.1.100"},
	}

	_, err := client.UpsertRecord(context.Background(), record)
	if err != nil {
		t.Fatalf("Failed to create record: %v", err)
	}

	// Delete record
	err = client.DeleteRecord(context.Background(), "A", "test.local", "delete")
	if err != nil {
		t.Fatalf("Failed to delete record: %v", err)
	}

	// Verify deletion
	_, err = client.GetRecord(context.Background(), "A", "test.local", "delete")
	if err == nil {
		t.Error("Record should not exist after deletion")
	}
}

func TestE2E_DeleteNonExistentRecord(t *testing.T) {
	client := getSharedClient(t)

	// Delete non-existent record (should be idempotent)
	err := client.DeleteRecord(context.Background(), "A", "nonexistent.local", "test")
	if err != nil {
		t.Errorf("Deleting non-existent record should not error (idempotent): %v", err)
	}
}

func TestE2E_HTTPEndpoints(t *testing.T) {
	client := getSharedClient(t)
	logger := zap.NewNop()

	srv := server.NewServer(client, nil, logger)
	router := srv.Router()

	// Test health endpoint
	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var healthResp models.HealthResponse
	if err := json.NewDecoder(w.Body).Decode(&healthResp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if healthResp.Status != "healthy" {
		t.Errorf("Expected status 'healthy', got '%s'", healthResp.Status)
	}

	// Test upsert endpoint
	upsertReq := models.UpsertRecordRequest{
		Record: models.RecordRequest{
			Type:      "A",
			Domain:    "test.local",
			Subdomain: "http",
			Values:    []string{"192.168.1.100"},
		},
		Operation: "upsert",
	}

	body, _ := json.Marshal(upsertReq)
	req = httptest.NewRequest("POST", "/records", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var upsertResp models.UpsertRecordResponse
	if err := json.NewDecoder(w.Body).Decode(&upsertResp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if !upsertResp.Success {
		t.Error("Expected success=true")
	}

	// Cleanup
	client.DeleteRecord(context.Background(), "A", "test.local", "http")
}
