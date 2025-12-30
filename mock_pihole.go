package main

import (
	"context"
	"fmt"
	"sync"

	"go.uber.org/zap"
)

// MockPiholeClient is a mock implementation of PiholeClient for testing
type MockPiholeClient struct {
	mu             sync.RWMutex
	healthy        bool
	upsertResponse *RecordResponse
	upsertError    error
	getResponse    *RecordResponse
	getError       error
	deleteError    error
	upsertCalls    []RecordRequest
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

// NewMockPiholeClient creates a new mock Pi-hole client
func NewMockPiholeClient(logger *zap.Logger) *MockPiholeClient {
	return &MockPiholeClient{
		healthy:     true,
		upsertCalls: make([]RecordRequest, 0),
		getCalls:    make([]GetRecordCall, 0),
		deleteCalls: make([]DeleteRecordCall, 0),
		logger:      logger,
	}
}

// SetHealthy sets the health status
func (m *MockPiholeClient) SetHealthy(healthy bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.healthy = healthy
}

// SetUpsertResponse sets the response for UpsertRecord
func (m *MockPiholeClient) SetUpsertResponse(response *RecordResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.upsertResponse = response
	m.upsertError = err
}

// SetGetResponse sets the response for GetRecord
func (m *MockPiholeClient) SetGetResponse(response *RecordResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getResponse = response
	m.getError = err
}

// SetDeleteResponse sets the response for DeleteRecord
func (m *MockPiholeClient) SetDeleteResponse(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteError = err
}

// CheckHealth implements PiholeClient interface
func (m *MockPiholeClient) CheckHealth(ctx context.Context) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.healthy, nil
}

// UpsertRecord implements PiholeClient interface
func (m *MockPiholeClient) UpsertRecord(ctx context.Context, record RecordRequest) (*RecordResponse, error) {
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

// GetRecord implements PiholeClient interface
func (m *MockPiholeClient) GetRecord(ctx context.Context, recordType, domain, subdomain string) (*RecordResponse, error) {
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

// DeleteRecord implements PiholeClient interface
func (m *MockPiholeClient) DeleteRecord(ctx context.Context, recordType, domain, subdomain string) error {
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
func (m *MockPiholeClient) GetUpsertCalls() []RecordRequest {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.upsertCalls
}

// GetGetCalls returns all GetRecord calls
func (m *MockPiholeClient) GetGetCalls() []GetRecordCall {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.getCalls
}

// GetDeleteCalls returns all DeleteRecord calls
func (m *MockPiholeClient) GetDeleteCalls() []DeleteRecordCall {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.deleteCalls
}
