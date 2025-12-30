package main

import "context"

// PiholeClientInterface defines the interface for Pi-hole client operations
type PiholeClientInterface interface {
	CheckHealth(ctx context.Context) (bool, error)
	UpsertRecord(ctx context.Context, record RecordRequest) (*RecordResponse, error)
	GetRecord(ctx context.Context, recordType, domain, subdomain string) (*RecordResponse, error)
	DeleteRecord(ctx context.Context, recordType, domain, subdomain string) error
}
