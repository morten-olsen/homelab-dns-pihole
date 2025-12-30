package pihole

import (
	"context"
	"fmt"
	"sync"

	"github.com/morten-olsen/homelab-dns-pihole/pkg/models"
	"go.uber.org/zap"
)

// MockClient is a mock implementation of ClientInterface for testing
type MockClient struct {
	mu             sync.RWMutex
	healthy        bool
	upsertResponse *models.RecordResponse
	upsertError    error
	getResponse    *models.RecordResponse
	getError       error
	deleteError    error
	upsertCalls    []models.RecordRequest
	getCalls       []GetRecordCall
	deleteCalls    []DeleteRecordCall
	logger         *zap.Logger
}

// MockError represents a mock error
type MockError struct {
	Message    string
	IsNotFound bool
}

func (e *MockError) Error() string {
	return e.Message
}

// GetRecordCall represents a call to GetRecord
type GetRecordCall struct {
	RecordType string
	Domain     string
	Subdomain  string
}

// DeleteRecordCall represents a call to DeleteRecord
type DeleteRecordCall struct {
	RecordType string
	Domain     string
	Subdomain  string
}

// NewMockClient creates a new mock Pi-hole client
func NewMockClient(logger *zap.Logger) *MockClient {
	return &MockClient{
		healthy:     true,
		upsertCalls: make([]models.RecordRequest, 0),
		getCalls:    make([]GetRecordCall, 0),
		deleteCalls: make([]DeleteRecordCall, 0),
		logger:      logger,
	}
}

// SetHealthy sets the health status
func (m *MockClient) SetHealthy(healthy bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.healthy = healthy
}

// SetUpsertResponse sets the response for UpsertRecord
func (m *MockClient) SetUpsertResponse(response *models.RecordResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.upsertResponse = response
	m.upsertError = err
}

// SetGetResponse sets the response for GetRecord
func (m *MockClient) SetGetResponse(response *models.RecordResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getResponse = response
	m.getError = err
}

// SetDeleteResponse sets the response for DeleteRecord
func (m *MockClient) SetDeleteResponse(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteError = err
}

// CheckHealth implements ClientInterface
func (m *MockClient) CheckHealth(ctx context.Context) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.healthy, nil
}

// UpsertRecord implements ClientInterface
func (m *MockClient) UpsertRecord(ctx context.Context, record models.RecordRequest) (*models.RecordResponse, error) {
	m.mu.Lock()
	m.upsertCalls = append(m.upsertCalls, record)
	response := m.upsertResponse
	err := m.upsertError
	m.mu.Unlock()

	if err != nil {
		return nil, err
	}
	return response, nil
}

// GetRecord implements ClientInterface
func (m *MockClient) GetRecord(ctx context.Context, recordType, domain, subdomain string) (*models.RecordResponse, error) {
	m.mu.Lock()
	m.getCalls = append(m.getCalls, GetRecordCall{
		RecordType: recordType,
		Domain:     domain,
		Subdomain:  subdomain,
	})
	response := m.getResponse
	err := m.getError
	m.mu.Unlock()

	if err != nil {
		if mockErr, ok := err.(*MockError); ok && mockErr.IsNotFound {
			return nil, fmt.Errorf("record not found")
		}
		return nil, err
	}
	return response, nil
}

// DeleteRecord implements ClientInterface
func (m *MockClient) DeleteRecord(ctx context.Context, recordType, domain, subdomain string) error {
	m.mu.Lock()
	m.deleteCalls = append(m.deleteCalls, DeleteRecordCall{
		RecordType: recordType,
		Domain:     domain,
		Subdomain:  subdomain,
	})
	err := m.deleteError
	m.mu.Unlock()

	if err != nil {
		if mockErr, ok := err.(*MockError); ok && mockErr.IsNotFound {
			return nil // Idempotent - return success if not found
		}
		return err
	}
	return nil
}

// GetUpsertCalls returns all UpsertRecord calls
func (m *MockClient) GetUpsertCalls() []models.RecordRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.upsertCalls
}

// GetGetCalls returns all GetRecord calls
func (m *MockClient) GetGetCalls() []GetRecordCall {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.getCalls
}

// GetDeleteCalls returns all DeleteRecord calls
func (m *MockClient) GetDeleteCalls() []DeleteRecordCall {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.deleteCalls
}
