package provider

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// HostServices aggregates the domain services for one host. The concrete
// lima.Service satisfies all five interfaces; one Service per host means
// per-host KeyedLocks by construction.
type HostServices struct {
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
	LimactlPath    string
	LimaHome       string
	Timeout        time.Duration
	StartTimeout   time.Duration
	DefaultTimeout time.Duration
	SSHPath        string
	Environment    map[string]string
	Hosts          []HostConfig
	// NamePrefix is prepended to instance names the provider creates. Empty
	// means no prefix.
	NamePrefix string
}

// ServiceFactory builds the per-host client registry from the provider
// configuration. Empty strings fall back to the concrete implementation's
// defaults (limactl binary lookup on PATH, ~/.lima).
type ServiceFactory func(input FactoryInput) (*Client, error)

// Client resolves per-host domain services. The implicit local host is always
// available; remotes are the hosts declared in the provider configuration.
type Client struct {
	Local   HostServices
	Remotes map[string]HostServices
	// DefaultTimeout overrides the per-operation timeouts blocks provider-wide;
	// zero means unset, so each operation falls back to its built-in default.
	DefaultTimeout time.Duration
	// NamePrefix is prepended to instance names the provider creates (the
	// provider `name_prefix` attribute). Empty means no prefix. It is applied
	// by the instance resource, never by the lima library, so the domain
	// services always see real Lima names.
	NamePrefix string
}

// OpTimeout returns the provider-wide default timeout when one was configured,
// and the per-operation built-in default otherwise. Resources use it as the
// fallback for their timeouts blocks, giving precedence: resource timeouts
// block > provider default_timeout > built-in.
func (c *Client) OpTimeout(perOperation time.Duration) time.Duration {
	if c != nil && c.DefaultTimeout > 0 {
		return c.DefaultTimeout
	}

	return perOperation
}

// ForHost returns the services for the named host. Empty names and "local"
// resolve to the local host; unknown names fail with ErrUnknownHost listing
// the configured names.
func (c *Client) ForHost(name string) (HostServices, error) {
	if name == "" || name == localHostName {
		return c.Local, nil
	}

	services, ok := c.Remotes[name]
	if !ok {
		return HostServices{}, fmt.Errorf("%w: %q: configured hosts: %s",
			ErrUnknownHost, name, strings.Join(c.AllNames(), ", "))
	}

	return services, nil
}

// AllNames returns every host name: "local" first, then remotes sorted.
func (c *Client) AllNames() []string {
	names := make([]string, 0, len(c.Remotes)+1)
	names = append(names, localHostName)

	return append(names, c.RemoteNames()...)
}

// RemoteNames returns the declared remote host names, sorted.
func (c *Client) RemoteNames() []string {
	return slices.Sorted(maps.Keys(c.Remotes))
}
