package lima

import (
	"context"

	"github.com/hashicorp/go-version"
)

// InstanceCreator defines Lima instance creation operations.
type InstanceCreator interface {
	CreateInstance(ctx context.Context, name string, cfg *InstanceConfig) error
	CloneInstance(ctx context.Context, from, name string, cfg *InstanceConfig) error
}

// InstanceReader defines Lima instance read operations.
type InstanceReader interface {
	ListInstance(ctx context.Context, name string) (Instance, error)
	ListAllInstances(ctx context.Context) ([]Instance, error)
}

// InstanceUpdater defines Lima instance update operations.
type InstanceUpdater interface {
	RenameInstance(ctx context.Context, oldName, newName string) error
	EditInstance(ctx context.Context, name string, cfg *InstanceConfig) error
}

// InstanceDeleter defines Lima instance deletion operations.
type InstanceDeleter interface {
	DeleteInstance(ctx context.Context, name string) error
}

// InstanceProtector defines Lima instance protection operations.
type InstanceProtector interface {
	ProtectInstance(ctx context.Context, name string) error
	UnprotectInstance(ctx context.Context, name string) error
}

// InstanceConfigurator defines Lima instance autostart configuration operations.
type InstanceConfigurator interface {
	EnableAutostart(ctx context.Context, name string) error
	DisableAutostart(ctx context.Context, name string) error
}

// InstanceStarter defines Lima instance start/stop operations.
type InstanceStarter interface {
	StartInstance(ctx context.Context, name string) error
	StopInstance(ctx context.Context, name string) error
}

// InstanceClient defines Lima instance lifecycle operations.
// It embeds all instance sub-interfaces for backward compatibility.
type InstanceClient interface {
	InstanceCreator
	InstanceReader
	InstanceUpdater
	InstanceStarter
	InstanceDeleter
	InstanceProtector
	InstanceConfigurator
}

// DiskReader defines Lima disk read operations.
type DiskReader interface {
	ListDisk(ctx context.Context, name string) (Disk, error)
	ListAllDisks(ctx context.Context) ([]Disk, error)
}

// DiskCreator defines Lima disk creation operations.
type DiskCreator interface {
	CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error
	ImportDisk(ctx context.Context, name, sourcePath string) error
}

// DiskModifier defines Lima disk modification operations.
type DiskModifier interface {
	ResizeDisk(ctx context.Context, name string, sizeBytes int64) error
}

// DiskDeleter defines Lima disk deletion operations.
type DiskDeleter interface {
	DeleteDisk(ctx context.Context, name string) error
}

// DiskClient defines Lima disk operations.
type DiskClient interface {
	DiskReader
	DiskCreator
	DiskModifier
	DiskDeleter
}

// NetworkReader defines Lima network read operations.
type NetworkReader interface {
	ListNetwork(ctx context.Context, name string) (Network, error)
	ListAllNetworks(ctx context.Context) ([]Network, error)
}

// NetworkCreator defines Lima network creation operations.
type NetworkCreator interface {
	CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
		bridgeAddress, interfaceName string) error
}

// NetworkDeleter defines Lima network deletion operations.
type NetworkDeleter interface {
	DeleteNetwork(ctx context.Context, name string) error
}

// NetworkClient defines Lima network operations.
type NetworkClient interface {
	NetworkReader
	NetworkCreator
	NetworkDeleter
}

// InfoClient defines Lima info operations.
type InfoClient interface {
	Info(ctx context.Context) (HostInfo, error)
	CheckVersion(ctx context.Context) (string, error)
	Version(ctx context.Context) (*version.Version, error)
}

// TemplateClient specifies the interface for template resolution.
type TemplateClient interface {
	ResolveTemplate(ctx context.Context, ref string) (Template, error)
}

// Client combines all Lima operation interfaces.
// This is an intentional composite interface used as the primary API contract.
//
//nolint:interfacebloat // composite API contract aggregating all Lima operations
type Client interface {
	InstanceCreator
	InstanceReader
	InstanceUpdater
	InstanceStarter
	InstanceDeleter
	InstanceProtector
	InstanceConfigurator
	DiskReader
	DiskCreator
	DiskModifier
	DiskDeleter
	NetworkReader
	NetworkCreator
	NetworkDeleter
	InfoClient
	TemplateClient
}

// Ctl satisfies Client — verified at compile time.
var _ Client = (*Ctl)(nil)

// Service satisfies Client — verified at compile time.
var _ Client = (*Service)(nil)
