package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// HealthResponse represents a health check response
type HealthResponse struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

// UpsertRecordRequest represents an upsert record request
type UpsertRecordRequest struct {
	Record    RecordRequest `json:"record"`
	Operation string        `json:"operation"`
}

// RecordRequest represents a DNS record in a request
type RecordRequest struct {
	Type      string   `json:"type"`
	Domain    string   `json:"domain"`
	Subdomain string   `json:"subdomain"`
	Values    []string `json:"values"`
	TTL       *int32   `json:"ttl,omitempty"`
}

// RecordResponse represents a DNS record in a response
type RecordResponse struct {
	Type      string   `json:"type"`
	Domain    string   `json:"domain"`
	Subdomain string   `json:"subdomain"`
	FQDN      string   `json:"fqdn"`
	Values    []string `json:"values"`
	TTL       *int32   `json:"ttl,omitempty"`
}

// UpsertRecordResponse represents an upsert record response
type UpsertRecordResponse struct {
	Success bool            `json:"success"`
	Record  *RecordResponse `json:"record,omitempty"`
	Message string          `json:"message,omitempty"`
	Error   *ErrorResponse  `json:"error,omitempty"`
}

// GetRecordResponse represents a get record response
type GetRecordResponse struct {
	Success bool            `json:"success"`
	Record  *RecordResponse `json:"record,omitempty"`
	Error   *ErrorResponse  `json:"error,omitempty"`
}

// DeleteRecordResponse represents a delete record response
type DeleteRecordResponse struct {
	Success bool           `json:"success"`
	Message string         `json:"message,omitempty"`
	Error   *ErrorResponse `json:"error,omitempty"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Code    string                 `json:"code"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	// Check Pi-hole API connectivity
	healthy, err := s.pihole.CheckHealth(r.Context())
	if err != nil || !healthy {
		s.writeJSON(w, http.StatusServiceUnavailable, HealthResponse{
			Status:    "unhealthy",
			Message:   "DNS provider API is unavailable",
			Timestamp: time.Now().UTC().Format(time.RFC3339),
		})
		return
	}

	s.writeJSON(w, http.StatusOK, HealthResponse{
		Status:    "healthy",
		Message:   "DNS server is operational",
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleUpsertRecord(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Failed to read request body")
		return
	}

	var req UpsertRecordRequest
	if err = json.Unmarshal(body, &req); err != nil {
		s.writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid JSON payload")
		return
	}

	// Validate record
	if err = validateRecord(req.Record); err != nil {
		s.writeError(w, http.StatusBadRequest, "INVALID_RECORD", err.Error())
		return
	}

	// Upsert record via Pi-hole
	record, err := s.pihole.UpsertRecord(r.Context(), req.Record)
	if err != nil {
		s.logger.Error("failed to upsert record", zap.Error(err))
		s.writeError(w, http.StatusInternalServerError, "SERVER_ERROR", err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, UpsertRecordResponse{
		Success: true,
		Record:  record,
		Message: "Record created successfully",
	})
}

func (s *Server) handleGetRecord(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	recordType := vars["type"]
	domain := vars["domain"]
	subdomain := vars["subdomain"]

	record, err := s.pihole.GetRecord(r.Context(), recordType, domain, subdomain)
	if err != nil {
		s.logger.Error("failed to get record", zap.Error(err))
		s.writeJSON(w, http.StatusNotFound, GetRecordResponse{
			Success: false,
			Error: &ErrorResponse{
				Code:    "RECORD_NOT_FOUND",
				Message: "Record does not exist",
			},
		})
		return
	}

	s.writeJSON(w, http.StatusOK, GetRecordResponse{
		Success: true,
		Record:  record,
	})
}

func (s *Server) handleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	recordType := vars["type"]
	domain := vars["domain"]
	subdomain := vars["subdomain"]

	err := s.pihole.DeleteRecord(r.Context(), recordType, domain, subdomain)
	if err != nil {
		// 404 is treated as success for idempotency
		if isNotFound(err) {
			s.writeJSON(w, http.StatusOK, DeleteRecordResponse{
				Success: true,
				Message: "Record does not exist (already deleted)",
			})
			return
		}

		s.logger.Error("failed to delete record", zap.Error(err))
		s.writeError(w, http.StatusInternalServerError, "SERVER_ERROR", err.Error())
		return
	}

	s.writeJSON(w, http.StatusOK, DeleteRecordResponse{
		Success: true,
		Message: "Record deleted successfully",
	})
}

func validateRecord(record RecordRequest) error {
	if record.Type == "" {
		return fmt.Errorf("record type is required")
	}
	if record.Domain == "" {
		return fmt.Errorf("domain is required")
	}
	if len(record.Values) == 0 {
		return fmt.Errorf("values are required")
	}

	// Type-specific validation
	switch record.Type {
	case "A":
		for _, value := range record.Values {
			if !isValidIPv4(value) {
				return fmt.Errorf("invalid IPv4 address: %s", value)
			}
		}
	case "AAAA":
		for _, value := range record.Values {
			if !isValidIPv6(value) {
				return fmt.Errorf("invalid IPv6 address: %s", value)
			}
		}
	case "CNAME":
		if len(record.Values) != 1 {
			return fmt.Errorf("CNAME records must have exactly one value")
		}
		if !isValidDomain(record.Values[0]) {
			return fmt.Errorf("invalid CNAME value: %s", record.Values[0])
		}
	}

	return nil
}

func isValidIPv4(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}
	return parsedIP.To4() != nil
}

func isValidIPv6(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}
	return parsedIP.To4() == nil && parsedIP.To16() != nil
}

func isValidDomain(domain string) bool {
	return len(domain) > 0 && len(domain) <= 253
}

func isNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "not found")
}
