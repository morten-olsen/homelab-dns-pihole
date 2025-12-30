package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"github.com/morten-olsen/homelab-dns-pihole/internal/pihole"
	"github.com/morten-olsen/homelab-dns-pihole/pkg/models"
	"go.uber.org/zap"
)

// Handler handles HTTP requests for DNS records
type Handler struct {
	pihole pihole.ClientInterface
	logger *zap.Logger
}

// NewHandler creates a new handler
func NewHandler(client pihole.ClientInterface, logger *zap.Logger) *Handler {
	return &Handler{
		pihole: client,
		logger: logger,
	}
}

// HandleHealth handles health check requests
func (h *Handler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	// Check Pi-hole API connectivity
	healthy, err := h.pihole.CheckHealth(r.Context())

	// Get timestamp from context if available, otherwise use current time
	timestamp := time.Now().UTC().Format(time.RFC3339)
	if ctxTimestamp, ok := r.Context().Value("timestamp").(string); ok {
		timestamp = ctxTimestamp
	}

	if err != nil || !healthy {
		h.writeJSON(w, http.StatusServiceUnavailable, models.HealthResponse{
			Status:    "unhealthy",
			Message:   "DNS provider API is unavailable",
			Timestamp: timestamp,
		})
		return
	}

	h.writeJSON(w, http.StatusOK, models.HealthResponse{
		Status:    "healthy",
		Message:   "DNS server is operational",
		Timestamp: timestamp,
	})
}

// HandleUpsertRecord handles upsert record requests
func (h *Handler) HandleUpsertRecord(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Failed to read request body")
		return
	}

	var req models.UpsertRecordRequest
	if err = json.Unmarshal(body, &req); err != nil {
		h.writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Invalid JSON payload")
		return
	}

	// Validate record
	if err = ValidateRecord(req.Record); err != nil {
		h.writeError(w, http.StatusBadRequest, "INVALID_RECORD", err.Error())
		return
	}

	// Upsert record via Pi-hole
	record, err := h.pihole.UpsertRecord(r.Context(), req.Record)
	if err != nil {
		h.logger.Error("failed to upsert record", zap.Error(err))
		h.writeError(w, http.StatusInternalServerError, "SERVER_ERROR", err.Error())
		return
	}

	h.writeJSON(w, http.StatusOK, models.UpsertRecordResponse{
		Success: true,
		Record:  record,
		Message: "Record created successfully",
	})
}

// HandleGetRecord handles get record requests
func (h *Handler) HandleGetRecord(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	recordType := vars["type"]
	domain := vars["domain"]
	subdomain := vars["subdomain"]

	record, err := h.pihole.GetRecord(r.Context(), recordType, domain, subdomain)
	if err != nil {
		h.logger.Error("failed to get record", zap.Error(err))
		h.writeJSON(w, http.StatusNotFound, models.GetRecordResponse{
			Success: false,
			Error: &models.ErrorResponse{
				Code:    "RECORD_NOT_FOUND",
				Message: "Record does not exist",
			},
		})
		return
	}

	h.writeJSON(w, http.StatusOK, models.GetRecordResponse{
		Success: true,
		Record:  record,
	})
}

// HandleDeleteRecord handles delete record requests
func (h *Handler) HandleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	recordType := vars["type"]
	domain := vars["domain"]
	subdomain := vars["subdomain"]

	err := h.pihole.DeleteRecord(r.Context(), recordType, domain, subdomain)
	if err != nil {
		// 404 is treated as success for idempotency
		if IsNotFound(err) {
			h.writeJSON(w, http.StatusOK, models.DeleteRecordResponse{
				Success: true,
				Message: "Record does not exist (already deleted)",
			})
			return
		}

		h.logger.Error("failed to delete record", zap.Error(err))
		h.writeError(w, http.StatusInternalServerError, "SERVER_ERROR", err.Error())
		return
	}

	h.writeJSON(w, http.StatusOK, models.DeleteRecordResponse{
		Success: true,
		Message: "Record deleted successfully",
	})
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		h.logger.Error("failed to encode response", zap.Error(err))
	}
}

func (h *Handler) writeError(w http.ResponseWriter, status int, code, message string) {
	h.writeJSON(w, status, map[string]interface{}{
		"success": false,
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
	})
}

// ValidateRecord validates a DNS record
func ValidateRecord(record models.RecordRequest) error {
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
			if !IsValidIPv4(value) {
				return fmt.Errorf("invalid IPv4 address: %s", value)
			}
		}
	case "AAAA":
		for _, value := range record.Values {
			if !IsValidIPv6(value) {
				return fmt.Errorf("invalid IPv6 address: %s", value)
			}
		}
	case "CNAME":
		if len(record.Values) != 1 {
			return fmt.Errorf("CNAME records must have exactly one value")
		}
		if !IsValidDomain(record.Values[0]) {
			return fmt.Errorf("invalid CNAME value: %s", record.Values[0])
		}
	}

	return nil
}

// IsValidIPv4 checks if a string is a valid IPv4 address
func IsValidIPv4(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}
	return parsedIP.To4() != nil
}

// IsValidIPv6 checks if a string is a valid IPv6 address
func IsValidIPv6(ip string) bool {
	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return false
	}
	return parsedIP.To4() == nil && parsedIP.To16() != nil
}

// IsValidDomain checks if a string is a valid domain name
func IsValidDomain(domain string) bool {
	return len(domain) > 0 && len(domain) <= 253
}

// IsNotFound checks if an error indicates a record was not found
func IsNotFound(err error) bool {
	return err != nil && strings.Contains(err.Error(), "not found")
}
