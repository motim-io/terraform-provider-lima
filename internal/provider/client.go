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

// HostConfig is one validated remote host declaration from the provider
// configuration.
type HostConfig struct {
	Name         string
	Target       string
	User         string
	Port         int
	IdentityFile string
	LimactlPath  string
	LimaHome     string
}

// FactoryInput is the full provider configuration handed to a ServiceFactory.
type FactoryInput struct {
	LimactlPath  string
	LimaHome     string
	Timeout      time.Duration
	StartTimeout time.Duration
	SSHPath      string
	Hosts        []HostConfig
}

// ServiceFactory builds a Client from the given configuration values.
// Empty strings fall back to the concrete implementation's defaults
// (limactl binary lookup on PATH, ~/.lima).
type ServiceFactory func(input FactoryInput) (*Client, error)
