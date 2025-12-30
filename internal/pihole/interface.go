package pihole

import (
	"context"

	"github.com/morten-olsen/homelab-dns-pihole/pkg/models"
)

// ClientInterface defines the interface for Pi-hole client operations
type ClientInterface interface {
	CheckHealth(ctx context.Context) (bool, error)
	UpsertRecord(ctx context.Context, record models.RecordRequest) (*models.RecordResponse, error)
	GetRecord(ctx context.Context, recordType, domain, subdomain string) (*models.RecordResponse, error)
	DeleteRecord(ctx context.Context, recordType, domain, subdomain string) error
}
