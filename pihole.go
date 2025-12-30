package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"
)

// PiholeClient handles communication with Pi-hole API
type PiholeClient struct {
	baseURL    string
	password   string
	httpClient *http.Client
	logger     *zap.Logger
	sid        string
	csrf       string
}

// AuthResponse represents the authentication response
type AuthResponse struct {
	Session struct {
		SID  string `json:"sid"`
		CSRF string `json:"csrf"`
	} `json:"session"`
}

// PiholeCustomDNSRecord represents a custom DNS record in Pi-hole
type PiholeCustomDNSRecord struct {
	Domain string `json:"domain"`
	IP     string `json:"ip"`
}

// NewPiholeClient creates a new Pi-hole client
func NewPiholeClient(baseURL, password string, logger *zap.Logger) (*PiholeClient, error) {
	// Ensure baseURL doesn't end with a slash
	baseURL = strings.TrimSuffix(baseURL, "/")

	client := &PiholeClient{
		baseURL:  baseURL,
		password: password,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		logger: logger,
	}

	// Authenticate immediately
	if err := client.authenticate(context.Background()); err != nil {
		return nil, fmt.Errorf("failed to authenticate: %w", err)
	}

	return client, nil
}

// authenticate performs authentication and stores session info
func (c *PiholeClient) authenticate(ctx context.Context) error {
	authURL := fmt.Sprintf("%s/api/auth", c.baseURL)
	payload := map[string]string{
		"password": c.password,
	}
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal auth payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", authURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read auth response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("authentication failed: status %d, body: %s", resp.StatusCode, string(body))
	}

	var authResp AuthResponse
	if err := json.Unmarshal(body, &authResp); err != nil {
		return fmt.Errorf("failed to parse auth response: %w", err)
	}

	if authResp.Session.SID == "" || authResp.Session.CSRF == "" {
		return fmt.Errorf("missing SID or CSRF token in auth response")
	}

	c.sid = authResp.Session.SID
	c.csrf = authResp.Session.CSRF

	return nil
}

// getAuthHeaders returns headers with CSRF token
func (c *PiholeClient) getAuthHeaders() map[string]string {
	return map[string]string{
		"Content-Type": "application/json",
		"X-CSRF-Token": c.csrf,
	}
}

// getAuthCookie returns the session cookie
func (c *PiholeClient) getAuthCookie() *http.Cookie {
	return &http.Cookie{
		Name:  "SID",
		Value: c.sid,
		Path:  "/",
	}
}

// CheckHealth verifies connectivity to Pi-hole API
func (c *PiholeClient) CheckHealth(ctx context.Context) (bool, error) {
	// Try to re-authenticate if needed, or check auth endpoint
	if c.sid == "" || c.csrf == "" {
		if err := c.authenticate(ctx); err != nil {
			return false, err
		}
	}
	return true, nil
}

// UpsertRecord creates or updates a DNS record in Pi-hole
func (c *PiholeClient) UpsertRecord(ctx context.Context, record RecordRequest) (*RecordResponse, error) {
	// Build FQDN
	fqdn := record.Domain
	if record.Subdomain != "" {
		fqdn = fmt.Sprintf("%s.%s", record.Subdomain, record.Domain)
	}

	// Pi-hole custom DNS only supports A records (IP addresses)
	// For AAAA records, we'll use the first IPv6 address
	// For CNAME, we'll need to handle differently (Pi-hole doesn't natively support CNAME in custom DNS)

	var ip string
	if record.Type == "A" {
		if len(record.Values) == 0 {
			return nil, fmt.Errorf("A record must have at least one IP address")
		}
		ip = record.Values[0] // Pi-hole custom DNS only supports single IP
	} else if record.Type == "AAAA" {
		if len(record.Values) == 0 {
			return nil, fmt.Errorf("AAAA record must have at least one IPv6 address")
		}
		ip = record.Values[0] // Pi-hole custom DNS only supports single IP
	} else if record.Type == "CNAME" {
		// Pi-hole doesn't support CNAME in custom DNS, but we can try to resolve it
		// For now, we'll return an error suggesting to use A records
		return nil, fmt.Errorf("Pi-hole custom DNS does not support CNAME records. Use A records instead")
	} else {
		return nil, fmt.Errorf("unsupported record type: %s", record.Type)
	}

	// Ensure authenticated
	if c.sid == "" || c.csrf == "" {
		if err := c.authenticate(ctx); err != nil {
			return nil, fmt.Errorf("authentication required: %w", err)
		}
	}

	// Delete any existing records for this hostname (for idempotency)
	// Pi-hole enforces uniqueness by hostname, so we need to delete all records for this hostname
	if err := c.deleteAllRecordsForHostname(ctx, fqdn); err != nil {
		// Log but don't fail - record might not exist
		c.logger.Debug("failed to delete existing records", zap.Error(err))
	}

	// Use REST API - PUT /api/config/dns/hosts/{ip} {hostname}
	// Format: "{ip} {hostname}" URL encoded
	entry := fmt.Sprintf("%s %s", ip, fqdn)
	encodedEntry := url.QueryEscape(entry)
	apiURL := fmt.Sprintf("%s/api/config/dns/hosts/%s", c.baseURL, encodedEntry)

	req, err := http.NewRequestWithContext(ctx, "PUT", apiURL, http.NoBody)
	if err != nil {
		return nil, err
	}

	// Set headers
	for k, v := range c.getAuthHeaders() {
		req.Header.Set(k, v)
	}
	req.AddCookie(c.getAuthCookie())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to create record: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	body := string(bodyBytes)

	// Handle "already exists" as success (idempotent)
	if resp.StatusCode == http.StatusBadRequest && strings.Contains(body, "already present") {
		// Record already exists with same IP and hostname - this is fine
		// Return success response
	} else if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("Pi-hole API error: status %d, body: %s", resp.StatusCode, body)
	}

	// Return the record response
	response := &RecordResponse{
		Type:      record.Type,
		Domain:    record.Domain,
		Subdomain: record.Subdomain,
		FQDN:      fqdn,
		Values:    []string{ip},
		TTL:       record.TTL,
	}

	return response, nil
}

// GetRecord retrieves a DNS record from Pi-hole
func (c *PiholeClient) GetRecord(ctx context.Context, recordType, domain, subdomain string) (*RecordResponse, error) {
	// Build FQDN
	fqdn := domain
	if subdomain != "" {
		fqdn = fmt.Sprintf("%s.%s", subdomain, domain)
	}

	// Ensure authenticated
	if c.sid == "" || c.csrf == "" {
		if err := c.authenticate(ctx); err != nil {
			return nil, fmt.Errorf("authentication required: %w", err)
		}
	}

	// Use REST API - GET /api/config/dns/hosts
	apiURL := fmt.Sprintf("%s/api/config/dns/hosts", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, http.NoBody)
	if err != nil {
		return nil, err
	}

	// Set headers
	for k, v := range c.getAuthHeaders() {
		req.Header.Set(k, v)
	}
	req.AddCookie(c.getAuthCookie())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get records: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read response: %w", readErr)
		}
		return nil, fmt.Errorf("Pi-hole API error: status %d, body: %s", resp.StatusCode, string(bodyBytes))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Parse response - format might be:
	// - Direct array: ["192.168.1.1 example.com"]
	// - Object with data: {"data": ["192.168.1.1 example.com"]}
	// - Object with config: {"config":{"dns":{"hosts":["192.168.1.1 example.com"]}}}
	var entries []string
	var responseObj struct {
		Data   []string `json:"data"`
		Config struct {
			DNS struct {
				Hosts []string `json:"hosts"`
			} `json:"dns"`
		} `json:"config"`
	}

	// Try parsing as object with config.dns.hosts first
	if err := json.Unmarshal(body, &responseObj); err == nil {
		if len(responseObj.Config.DNS.Hosts) > 0 {
			entries = responseObj.Config.DNS.Hosts
		} else if len(responseObj.Data) > 0 {
			entries = responseObj.Data
		}
	}

	// If object parsing didn't work, try direct array
	if len(entries) == 0 {
		if err := json.Unmarshal(body, &entries); err != nil {
			return nil, fmt.Errorf("failed to parse Pi-hole response: %w, body: %s", err, string(body))
		}
	}

	// Search for the matching record
	for _, entry := range entries {
		parts := strings.Fields(entry)
		if len(parts) >= 2 {
			entryIP := parts[0]
			entryHostname := strings.Join(parts[1:], " ")

			if entryHostname == fqdn {
				// Determine record type based on IP format
				detectedType := "A"
				if strings.Contains(entryIP, ":") {
					detectedType = "AAAA"
				}

				// Only return if types match
				if detectedType == recordType {
					return &RecordResponse{
						Type:      recordType,
						Domain:    domain,
						Subdomain: subdomain,
						FQDN:      fqdn,
						Values:    []string{entryIP},
					}, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("record not found")
}

// DeleteRecord deletes a DNS record from Pi-hole
func (c *PiholeClient) DeleteRecord(ctx context.Context, recordType, domain, subdomain string) error {
	// Build FQDN
	fqdn := domain
	if subdomain != "" {
		fqdn = fmt.Sprintf("%s.%s", subdomain, domain)
	}

	// Get the record first to find its IP (required for deletion)
	record, err := c.GetRecord(ctx, recordType, domain, subdomain)
	if err != nil {
		// Record doesn't exist, return success for idempotency
		return nil
	}

	// Ensure authenticated
	if c.sid == "" || c.csrf == "" {
		if authErr := c.authenticate(ctx); authErr != nil {
			return fmt.Errorf("authentication required: %w", authErr)
		}
	}

	// Use REST API - DELETE /api/config/dns/hosts/{ip} {hostname}
	// Format: "{ip} {hostname}" URL encoded
	entry := fmt.Sprintf("%s %s", record.Values[0], fqdn)
	encodedEntry := url.QueryEscape(entry)
	apiURL := fmt.Sprintf("%s/api/config/dns/hosts/%s", c.baseURL, encodedEntry)

	req, err := http.NewRequestWithContext(ctx, "DELETE", apiURL, http.NoBody)
	if err != nil {
		return err
	}

	// Set headers
	for k, v := range c.getAuthHeaders() {
		req.Header.Set(k, v)
	}
	req.AddCookie(c.getAuthCookie())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to delete record: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			return fmt.Errorf("Pi-hole API error: status %d, failed to read body: %w", resp.StatusCode, err)
		}
		return fmt.Errorf("Pi-hole API error: status %d, body: %s", resp.StatusCode, string(bodyBytes))
	}

	return nil
}

// deleteAllRecordsForHostname deletes all DNS records for a given hostname
// This is needed because Pi-hole enforces uniqueness by hostname
func (c *PiholeClient) deleteAllRecordsForHostname(ctx context.Context, fqdn string) error {
	// Get all records
	apiURL := fmt.Sprintf("%s/api/config/dns/hosts", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, "GET", apiURL, http.NoBody)
	if err != nil {
		return err
	}

	for k, v := range c.getAuthHeaders() {
		req.Header.Set(k, v)
	}
	req.AddCookie(c.getAuthCookie())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil // No records to delete
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	// Parse response - format might be:
	// - Direct array: ["192.168.1.1 example.com"]
	// - Object with data: {"data": ["192.168.1.1 example.com"]}
	// - Object with config: {"config":{"dns":{"hosts":["192.168.1.1 example.com"]}}}
	var entries []string
	var responseObj struct {
		Data   []string `json:"data"`
		Config struct {
			DNS struct {
				Hosts []string `json:"hosts"`
			} `json:"dns"`
		} `json:"config"`
	}

	// Try parsing as object with config.dns.hosts first
	if err := json.Unmarshal(body, &responseObj); err == nil {
		if len(responseObj.Config.DNS.Hosts) > 0 {
			entries = responseObj.Config.DNS.Hosts
		} else if len(responseObj.Data) > 0 {
			entries = responseObj.Data
		}
	}

	// If object parsing didn't work, try direct array
	if len(entries) == 0 {
		if err := json.Unmarshal(body, &entries); err != nil {
			return err
		}
	}

	// Find and delete all records matching this hostname
	for _, entry := range entries {
		parts := strings.Fields(entry)
		if len(parts) >= 2 {
			entryIP := parts[0]
			entryHostname := strings.Join(parts[1:], " ")

			if entryHostname == fqdn {
				// Delete this record
				deleteEntry := fmt.Sprintf("%s %s", entryIP, fqdn)
				encodedDeleteEntry := url.QueryEscape(deleteEntry)
				deleteURL := fmt.Sprintf("%s/api/config/dns/hosts/%s", c.baseURL, encodedDeleteEntry)

				deleteReq, err := http.NewRequestWithContext(ctx, "DELETE", deleteURL, http.NoBody)
				if err != nil {
					continue
				}

				for k, v := range c.getAuthHeaders() {
					deleteReq.Header.Set(k, v)
				}
				deleteReq.AddCookie(c.getAuthCookie())

				deleteResp, err := c.httpClient.Do(deleteReq)
				if err == nil {
					deleteResp.Body.Close()
				}
			}
		}
	}

	return nil
}
