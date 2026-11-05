package lima

import (
	"context"

	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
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
	Version(ctx context.Context) (interfaces.Version, error)
}

// TemplateClient specifies the interface for template resolution.
type TemplateClient interface {
	ResolveTemplate(ctx context.Context, ref string) (Template, error)
}

// ControllerClient defines the interface for Lima CLI operations used by Service.
// *Controller implements this interface; mocks can be used in tests.
//
//nolint:interfacebloat // composite interface aggregating all Lima CLI operations
type ControllerClient interface {
	InstanceCreatorClient
	InstanceReaderClient
	InstanceUpdaterClient
	InstanceDeleterClient
	InstanceStarterClient
	InstanceProtectorClient
	InstanceAutostartClient
	DiskReaderClient
	DiskCreatorClient
	DiskModifierClient
	DiskDeleterClient
	NetworkReaderClient
	NetworkCreatorClient
	NetworkDeleterClient
	InfoClient
	TemplateClient
}

// InstanceUpdaterClient defines Lima instance update operations with resolved config.
type InstanceUpdaterClient interface {
	RenameInstance(ctx context.Context, oldName, newName string) error
	EditInstance(ctx context.Context, name string, resolved *ResolvedConfig) error
}

// InstanceCreatorClient defines Lima instance creation operations with resolved config.
type InstanceCreatorClient interface {
	CreateInstance(ctx context.Context, name string, resolved *ResolvedConfig) error
	CloneInstance(ctx context.Context, from, name string, resolved *ResolvedConfig) error
}

// InstanceReaderClient defines Lima instance read operations.
type InstanceReaderClient interface {
	ListInstance(ctx context.Context, name string) (Instance, error)
	ListAllInstances(ctx context.Context) ([]Instance, error)
}

// InstanceDeleterClient defines Lima instance deletion operations.
type InstanceDeleterClient interface {
	DeleteInstance(ctx context.Context, name string) error
}

// InstanceStarterClient defines Lima instance start/stop operations.
type InstanceStarterClient interface {
	StartInstance(ctx context.Context, name string) error
	StopInstance(ctx context.Context, name string) error
}

// InstanceProtectorClient defines Lima instance protection operations.
type InstanceProtectorClient interface {
	ProtectInstance(ctx context.Context, name string) error
	UnprotectInstance(ctx context.Context, name string) error
}

// InstanceAutostartClient defines Lima instance autostart operations.
type InstanceAutostartClient interface {
	EnableAutostart(ctx context.Context, name string) error
	DisableAutostart(ctx context.Context, name string) error
}

// DiskReaderClient defines Lima disk read operations.
type DiskReaderClient interface {
	ListDisk(ctx context.Context, name string) (Disk, error)
	ListAllDisks(ctx context.Context) ([]Disk, error)
}

// DiskCreatorClient defines Lima disk creation operations.
type DiskCreatorClient interface {
	CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error
	ImportDisk(ctx context.Context, name, sourcePath string) error
}

// DiskModifierClient defines Lima disk modification operations.
type DiskModifierClient interface {
	ResizeDisk(ctx context.Context, name string, sizeBytes int64) error
}

// DiskDeleterClient defines Lima disk deletion operations.
type DiskDeleterClient interface {
	DeleteDisk(ctx context.Context, name string) error
}

// NetworkReaderClient defines Lima network read operations.
type NetworkReaderClient interface {
	ListNetwork(ctx context.Context, name string) (Network, error)
	ListAllNetworks(ctx context.Context) ([]Network, error)
}

// NetworkCreatorClient defines Lima network creation operations.
type NetworkCreatorClient interface {
	CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
		bridgeAddress, interfaceName string) error
}

// NetworkDeleterClient defines Lima network deletion operations.
type NetworkDeleterClient interface {
	DeleteNetwork(ctx context.Context, name string) error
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
