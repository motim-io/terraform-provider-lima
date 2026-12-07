package provider

import (
	"time"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// Client aggregates the domain services used by the provider resources and
// data sources. Each resource takes only the narrow domain interface it
// needs; Client just packages them for injection into the provider.
type Client struct {
	Host     domain.HostService
	Instance domain.InstanceService
	Disk     domain.DiskService
	Network  domain.NetworkService
	Snapshot domain.SnapshotService
}

// ServiceFactory builds a Client from the given configuration values.
// Empty strings fall back to the concrete implementation's defaults
// (limactl binary lookup on PATH, ~/.lima).
type ServiceFactory func(limactlPath, limaHome string, timeout, startTimeout time.Duration) (*Client, error)
