package lima

import (
	"context"

	"github.com/hashicorp/go-version"
)

// InstanceClient defines Lima instance lifecycle operations.
type InstanceClient interface {
	CreateInstance(ctx context.Context, name, templateRef string, args ...string) error
	CloneInstance(ctx context.Context, from, name string, args ...string) error
	StartInstance(ctx context.Context, name string) error
	StopInstance(ctx context.Context, name string) error
	DeleteInstance(ctx context.Context, name string) error
	ListInstance(ctx context.Context, name string) (Instance, error)
	RenameInstance(ctx context.Context, oldName, newName string) error
	EnableAutostart(ctx context.Context, name string) error
	DisableAutostart(ctx context.Context, name string) error
	EditInstance(ctx context.Context, name string, args ...string) error
}

// InstanceOpsClient defines Lima instance auxiliary operations.
type InstanceOpsClient interface {
	ListAllInstances(ctx context.Context) ([]Instance, error)
	ProtectInstance(ctx context.Context, name string) error
	UnprotectInstance(ctx context.Context, name string) error
}

// DiskClient defines Lima disk operations.
type DiskClient interface {
	CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error
	ResizeDisk(ctx context.Context, name string, sizeBytes int64) error
	DeleteDisk(ctx context.Context, name string) error
	ImportDisk(ctx context.Context, name, sourcePath string) error
	ListDisk(ctx context.Context, name string) (Disk, error)
	ListAllDisks(ctx context.Context) ([]Disk, error)
}

// NetworkClient defines Lima network operations.
type NetworkClient interface {
	CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
		bridgeAddress, interfaceName string) error
	DeleteNetwork(ctx context.Context, name string) error
	ListNetwork(ctx context.Context, name string) (Network, error)
	ListAllNetworks(ctx context.Context) ([]Network, error)
}

// InfoClient defines Lima info operations.
type InfoClient interface {
	Info(ctx context.Context) (HostInfo, error)
	CheckVersion(ctx context.Context) (string, error)
	Version(ctx context.Context) (*version.Version, error)
}

// Runner defines raw Lima CLI execution.
type Runner interface {
	Run(ctx context.Context, args ...string) (string, error)
}

// TemplateClient specifies the interface for template resolution.
type TemplateClient interface {
	ResolveTemplate(ctx context.Context, ref string) (Template, error)
}

// LimaClient combines all Lima operation interfaces.
type Client interface {
	InstanceClient
	InstanceOpsClient
	DiskClient
	NetworkClient
	InfoClient
	Runner
	TemplateClient
}

// LimaResourceClient extends LimaClient with configuration fields needed by resources.
// Resources embed LimaResourceClient so they can be swapped for fakes in tests.
// Configuration fields are accessed directly on Ctl (Home, DefaultTimeout, Mutex, NamePrefix).
type ResourceClient interface {
	Client
}

// Limactl satisfies LimaClient — verified at compile time.
var _ Client = (*Ctl)(nil)

// Limactl satisfies LimaResourceClient — verified at compile time.
var _ ResourceClient = (*Ctl)(nil)
