package models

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

// UpsertRecordRequest represents an upsert record request
type UpsertRecordRequest struct {
	Record    RecordRequest `json:"record"`
	Operation string        `json:"operation"`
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

// HealthResponse represents a health check response
type HealthResponse struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}
