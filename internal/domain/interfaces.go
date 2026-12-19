package domain

import "context"

// DiskService covers Lima disk operations.
type DiskService interface {
	CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error
	ImportDisk(ctx context.Context, name, sourcePath string) error
	ResizeDisk(ctx context.Context, name string, sizeBytes int64) error
	DeleteDisk(ctx context.Context, name string) error
	ListDisk(ctx context.Context, name string) (Disk, error)
	ListAllDisks(ctx context.Context) ([]Disk, error)
}

// NetworkService covers Lima network operations.
type NetworkService interface {
	CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
		bridgeAddress, interfaceName string) error
	DeleteNetwork(ctx context.Context, name string) error
	ListNetwork(ctx context.Context, name string) (Network, error)
	ListAllNetworks(ctx context.Context) ([]Network, error)
}

// HostService exposes host-level Lima information.
type HostService interface {
	Info(ctx context.Context) (HostInfo, error)
	CheckVersion(ctx context.Context) (string, error)
	Version(ctx context.Context) (string, error)
}

// InstanceCreator covers Lima instance creation operations. The mutators
// return the resolved configuration whenever resolution succeeded — even
// when a later step failed — so callers can record the applied fingerprint;
// the resolved config is nil only when resolution failed.
type InstanceCreator interface {
	CreateInstance(ctx context.Context, name string, cfg *InstanceConfig) (*ResolvedConfig, error)
	CloneInstance(ctx context.Context, from, name string, cfg *InstanceConfig) (*ResolvedConfig, error)
}

// InstanceUpdater covers Lima instance update operations. EditInstance
// follows the InstanceCreator contract: the resolved configuration is
// returned whenever resolution succeeded, nil only when it failed.
type InstanceUpdater interface {
	RenameInstance(ctx context.Context, oldName, newName string) error
	EditInstance(ctx context.Context, name string, cfg *InstanceConfig) (*ResolvedConfig, error)
}

// InstanceDeleter covers Lima instance deletion operations.
type InstanceDeleter interface {
	DeleteInstance(ctx context.Context, name string) error
}

// InstanceProtector covers Lima instance protection operations.
type InstanceProtector interface {
	ProtectInstance(ctx context.Context, name string) error
	UnprotectInstance(ctx context.Context, name string) error
}

// InstanceAutostarter covers Lima instance autostart operations.
type InstanceAutostarter interface {
	// EnableAutostart registers the instance for automatic startup with the
	// given condition ("login" or "boot"), keep-alive behavior, and macOS user
	// (empty defers to Lima's $USER default; only honored with "boot").
	EnableAutostart(ctx context.Context, name, condition string, keepAlive bool, user string) error
	DisableAutostart(ctx context.Context, name string) error
}

// InstanceStarter covers Lima instance start/stop operations.
type InstanceStarter interface {
	StartInstance(ctx context.Context, name string) error
	StopInstance(ctx context.Context, name string) error
}

// InstanceReader covers Lima instance read operations.
type InstanceReader interface {
	ListInstance(ctx context.Context, name string) (Instance, error)
	ListAllInstances(ctx context.Context) ([]Instance, error)
}

// InstanceVerifier covers Lima template verification operations.
type InstanceVerifier interface {
	VerifyTemplate(ctx context.Context, ref string, inst Instance) (TemplateMatch, error)
	ResolveTemplate(ctx context.Context, ref string) (Template, error)
}

// InstanceExecutor covers Lima guest command execution.
type InstanceExecutor interface {
	ExecInInstance(ctx context.Context, name string, command string) error
}

// InstanceValidator covers Lima config validation. ValidateInstance runs
// Lima's authoritative template validation on the config resolved from cfg,
// so an invalid vm_type/arch/provisioning config fails before any apply.
type InstanceValidator interface {
	ValidateInstance(ctx context.Context, name string, cfg *InstanceConfig) error
}

// InstanceService covers all Lima instance operations.
type InstanceService interface {
	InstanceCreator
	InstanceUpdater
	InstanceDeleter
	InstanceProtector
	InstanceAutostarter
	InstanceStarter
	InstanceReader
	InstanceVerifier
	InstanceExecutor
	InstanceValidator
}

// SnapshotService covers Lima instance snapshot operations. Snapshot restore
// (`limactl snapshot apply`) is an operational action rather than declarative
// state, so it is deliberately not part of this interface.
type SnapshotService interface {
	CreateSnapshot(ctx context.Context, instance, tag string) error
	DeleteSnapshot(ctx context.Context, instance, id string) error
	ListSnapshots(ctx context.Context, instance string) ([]Snapshot, error)
	FindSnapshotByTag(ctx context.Context, instance, tag string) (Snapshot, error)
}

// Client aggregates the domain service interfaces. The concrete Lima Service satisfies Client.
type Client interface {
	HostService
	InstanceService
	DiskService
	NetworkService
	SnapshotService
}
