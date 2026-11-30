package lima

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// ── Interfaces ────────────────────────────────────────────────────────────────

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
	Version(ctx context.Context) (string, error)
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

// Service satisfies Client.
var _ Client = (*Service)(nil)

// ServiceOptions holds sub-module configuration for the Service.
//
// Timeout-related values live on the Service as time.Duration.
// This struct owns only the dependency configuration.
type ServiceOptions struct {
	Controller   ControllerOptions
	ConfigRouter ConfigRouterOptions
	KeyedLock    KeyedLockOptions
	Poller       PollerOptions
}

// Service wraps Lima CLI operations with concurrency, timeouts, polling, and
// configuration resolution.
//
// Service implements Client so callers can accept the interface and receive
// either a bare Controller or a Service — the latter adds timeouts, keyed
// locking, existence polling, and config rendering without changing the API surface.
type Service struct {
	Controller   *Controller
	ConfigRouter *ConfigRouter
	KeyedLock    *KeyedLock
	Poller       *Poller
	Timeout      time.Duration
	StartTimeout time.Duration
	Options      ServiceOptions
}

// NewService creates a Service wrapping a Lima client.
// Pass a ConfigRouter (or nil for operations that don't need config resolution)
// to enable InstanceConfig-based create/clone operations.
func NewService(controller *Controller, configRouter *ConfigRouter,
	keyedLock *KeyedLock, poller *Poller,
	timeout, startTimeout time.Duration, opts ServiceOptions) *Service {
	return &Service{
		Controller:   controller,
		ConfigRouter: configRouter,
		KeyedLock:    keyedLock,
		Poller:       poller,
		Timeout:      timeout,
		StartTimeout: startTimeout,
		Options:      opts,
	}
}

// NewDefaultService creates a Service with default Lima configuration.
// Use for CLI tools and utilities that need a fully configured Service
// without exposing Controller to external packages.
func NewDefaultService() *Service {
	optsPoller := PollerOptions{
		Timeout:      defaultPollTimeout,
		MaxRetries:   defaultPollMaxRetries,
		InitialDelay: defaultPollInitialDelay,
		MaxDelay:     defaultPollMaxDelay,
	}
	poller := NewPoller(optsPoller)

	versionFactory := abi.VersionFactory{}
	minVer, _ := versionFactory.Parse(minLimactlVersion)
	maxVer, _ := versionFactory.Parse(maxTestedLimactlVersion)

	optsController := ControllerOptions{
		Path:          defaultLimactlBinary,
		Home:          defaultLimaHome,
		WaitDelay:     limactlWaitDelay,
		MinVersion:    minVer,
		MaxVersion:    maxVer,
		VersionParser: versionFactory,
	}
	controller := NewController(optsController)

	optsConfigRouter := ConfigRouterOptions{
		Controller: controller,
		YAML:       abi.GoYAML{},
		Indent:     defaultYAMLIndent,
	}

	configRouter, _ := NewConfigRouter(optsConfigRouter)

	optsKeyedLock := KeyedLockOptions{
		DefaultSharedSetupKey: defaultSharedSetupKey,
	}

	keyedLock := NewKeyedLock()

	opts := ServiceOptions{
		Controller:   optsController,
		KeyedLock:    optsKeyedLock,
		ConfigRouter: optsConfigRouter,
		Poller:       optsPoller,
	}

	return NewService(
		controller,
		configRouter,
		keyedLock,
		poller,
		defaultServiceTimeout,
		defaultStartInstanceTimeout,
		opts,
	)
}

// CreateInstance creates a new Lima instance with concurrency, timeout, and config resolution.
func (s *Service) CreateInstance(ctx context.Context, name string, cfg *InstanceConfig) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	var resolved *ResolvedConfig

	if s.ConfigRouter != nil && cfg != nil {
		r, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve instance config: %w", err)
		}

		resolved = r
	}

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			return s.wrap(s.Controller.CreateInstance(ctx, name, resolved), "create instance")
		})
	}

	return s.wrap(s.Controller.CreateInstance(ctx, name, resolved), "create instance")
}

// CloneInstance clones an existing instance with concurrency, timeout, and config resolution.
func (s *Service) CloneInstance(ctx context.Context, from, name string, cfg *InstanceConfig) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	var resolved *ResolvedConfig

	if s.ConfigRouter != nil && cfg != nil {
		r, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve clone config: %w", err)
		}

		resolved = r
	}

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			return s.wrap(s.Controller.CloneInstance(ctx, from, name, resolved), "clone instance")
		})
	}

	return s.wrap(s.Controller.CloneInstance(ctx, from, name, resolved), "clone instance")
}

// DeleteInstance deletes a Lima instance and waits for it to disappear.
func (s *Service) DeleteInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			err := s.wrap(s.Controller.DeleteInstance(ctx, name), "delete instance")
			if err != nil {
				return err
			}

			return s.waitForAbsence(ctx, name)
		})
	}

	err := s.wrap(s.Controller.DeleteInstance(ctx, name), "delete instance")
	if err != nil {
		return err
	}

	return s.waitForAbsence(ctx, name)
}

// ListInstance returns the named Lima instance.
func (s *Service) ListInstance(ctx context.Context, name string) (Instance, error) {
	inst, err := s.Controller.ListInstance(ctx, name)

	return inst, s.wrap(err, "list instance")
}

// ListAllInstances returns all Lima instances.
func (s *Service) ListAllInstances(ctx context.Context) ([]Instance, error) {
	instances, err := s.Controller.ListAllInstances(ctx)

	return instances, s.wrap(err, "list all instances")
}

// StartInstance starts a Lima instance with timeout.
func (s *Service) StartInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withStartTimeout(ctx)
	defer cancel()

	return s.wrap(s.Controller.StartInstance(ctx, name), "start instance")
}

// StopInstance stops a Lima instance.
func (s *Service) StopInstance(ctx context.Context, name string) error {
	return s.wrap(s.Controller.StopInstance(ctx, name), "stop instance")
}

// RenameInstance renames a Lima instance with concurrency control.
func (s *Service) RenameInstance(ctx context.Context, oldName, newName string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	msg := fmt.Sprintf("rename instance %q to %q", oldName, newName)

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, newName, func() error {
			err := s.Controller.RenameInstance(ctx, oldName, newName)

			return s.wrap(err, msg)
		})
	}

	err := s.Controller.RenameInstance(ctx, oldName, newName)

	return s.wrap(err, msg)
}

// CreateDisk creates a Lima disk with concurrency and timeout.
func (s *Service) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			err := s.wrap(s.Controller.CreateDisk(ctx, name, sizeBytes, format), "create disk")
			if err != nil {
				return err
			}

			return s.waitForDiskPresence(ctx, name)
		})
	}

	err := s.wrap(s.Controller.CreateDisk(ctx, name, sizeBytes, format), "create disk")
	if err != nil {
		return err
	}

	return s.waitForDiskPresence(ctx, name)
}

// ResizeDisk resizes a Lima disk with drift correction.
func (s *Service) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	err := s.Controller.ResizeDisk(ctx, name, sizeBytes)
	if err != nil {
		return fmt.Errorf("resize disk %q to %d bytes: %w", name, sizeBytes, err)
	}

	// Verify drift: Lima may round disk sizes to MiB boundaries.
	actual, err := s.Controller.ListDisk(ctx, name)
	if err != nil {
		return fmt.Errorf("resize disk %q: verify actual size: %w", name, err)
	}

	if actual.Size != sizeBytes {
		// Lima rounded the size. Retry with the actual size.
		err := s.Controller.ResizeDisk(ctx, name, actual.Size)
		if err != nil {
			return fmt.Errorf(
				"resize disk %q: drift-corrected %d→%d bytes: resize: %w",
				name, sizeBytes, actual.Size, err,
			)
		}
	}

	return nil
}

// DeleteDisk deletes a Lima disk and waits for it to disappear.
func (s *Service) DeleteDisk(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			err := s.wrap(s.Controller.DeleteDisk(ctx, name), "delete disk")
			if err != nil {
				return err
			}

			return s.waitForDiskAbsence(ctx, name)
		})
	}

	err := s.wrap(s.Controller.DeleteDisk(ctx, name), "delete disk")
	if err != nil {
		return err
	}

	return s.waitForDiskAbsence(ctx, name)
}

// ImportDisk imports a Lima disk from a file.
func (s *Service) ImportDisk(ctx context.Context, name, sourcePath string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.wrap(s.Controller.ImportDisk(ctx, name, sourcePath), "import disk")
}

// ListDisk returns the named Lima disk.
func (s *Service) ListDisk(ctx context.Context, name string) (Disk, error) {
	disk, err := s.Controller.ListDisk(ctx, name)

	return disk, s.wrap(err, "list disk")
}

// ListAllDisks returns all Lima disks.
func (s *Service) ListAllDisks(ctx context.Context) ([]Disk, error) {
	disks, err := s.Controller.ListAllDisks(ctx)

	return disks, s.wrap(err, "list all disks")
}

// Info returns Lima host information.
func (s *Service) Info(ctx context.Context) (HostInfo, error) {
	info, err := s.Controller.Info(ctx)

	return info, s.wrap(err, "get info")
}

// CheckVersion checks the installed Lima version.
func (s *Service) CheckVersion(ctx context.Context) (string, error) {
	warn, err := s.Controller.CheckVersion(ctx)

	return warn, s.wrap(err, "check version")
}

// ProtectInstance enables Lima protection for an instance.
func (s *Service) ProtectInstance(ctx context.Context, name string) error {
	return s.wrap(s.Controller.ProtectInstance(ctx, name), "enable protection")
}

// UnprotectInstance disables Lima protection for an instance.
func (s *Service) UnprotectInstance(ctx context.Context, name string) error {
	return s.wrap(s.Controller.UnprotectInstance(ctx, name), "disable protection")
}

// EnableAutostart enables autostart for an instance.
func (s *Service) EnableAutostart(ctx context.Context, name string) error {
	return s.wrap(s.Controller.EnableAutostart(ctx, name), "enable autostart")
}

// DisableAutostart disables autostart for an instance.
func (s *Service) DisableAutostart(ctx context.Context, name string) error {
	return s.wrap(s.Controller.DisableAutostart(ctx, name), "disable autostart")
}

// EditInstance edits an existing instance configuration with config resolution.
func (s *Service) EditInstance(ctx context.Context, name string, cfg *InstanceConfig) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	var resolved *ResolvedConfig

	if s.ConfigRouter != nil && cfg != nil {
		r, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve edit config: %w", err)
		}

		resolved = r
	}

	return s.wrap(s.Controller.EditInstance(ctx, name, resolved), "edit instance")
}

// Version returns the installed Lima version as a string.
func (s *Service) Version(ctx context.Context) (string, error) {
	v, err := s.Controller.Version(ctx)
	if err != nil {
		return "", s.wrap(err, "get version")
	}

	return v.Original(), nil
}

// VerifyTemplate checks whether an instance plausibly came from a template.
func (s *Service) VerifyTemplate(ctx context.Context, ref string, inst Instance) (TemplateMatch, error) {
	return verifyTemplate(ctx, s.Controller, ref, inst)
}

// ResolveTemplate expands a template reference into its effective configuration.
func (s *Service) ResolveTemplate(ctx context.Context, ref string) (Template, error) {
	tmpl, err := s.Controller.ResolveTemplate(ctx, ref)

	return tmpl, s.wrap(err, "resolve template")
}

// CreateNetwork creates a Lima network with concurrency and timeout.
func (s *Service) CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
	bridgeAddress, interfaceName string,
) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			return s.wrap(s.Controller.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName), "create network")
		})
	}

	return s.wrap(s.Controller.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName), "create network")
}

// DeleteNetwork deletes a Lima network and waits for it to disappear.
func (s *Service) DeleteNetwork(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, name, func() error {
			err := s.wrap(s.Controller.DeleteNetwork(ctx, name), "delete network")
			if err != nil {
				return err
			}

			return s.waitForNetworkAbsence(ctx, name)
		})
	}

	err := s.wrap(s.Controller.DeleteNetwork(ctx, name), "delete network")
	if err != nil {
		return err
	}

	return s.waitForNetworkAbsence(ctx, name)
}

// ListNetwork returns the named Lima network.
func (s *Service) ListNetwork(ctx context.Context, name string) (Network, error) {
	net, err := s.Controller.ListNetwork(ctx, name)

	return net, s.wrap(err, "list network")
}

// ListAllNetworks returns all Lima networks.
func (s *Service) ListAllNetworks(ctx context.Context) ([]Network, error) {
	networks, err := s.Controller.ListAllNetworks(ctx)

	return networks, s.wrap(err, "list all networks")
}

// withTimeout creates a context with the configured service timeout.
func (s *Service) withTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, s.Timeout)

	return ctx, cancel
}

// withStartTimeout creates a context with the configured start timeout.
func (s *Service) withStartTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, s.StartTimeout)

	return ctx, cancel
}

// waitForAbsence polls until the instance no longer exists.
func (s *Service) waitForAbsence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListInstance(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrInstanceNotFound) {
				return true, statusAbsent, nil
			}

			return false, "", fmt.Errorf("list instance %q: %w", name, listErr)
		}

		return false, statusPresent, nil
	})
}

// waitForDiskAbsence polls until the disk no longer exists.
func (s *Service) waitForDiskAbsence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListDisk(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrDiskNotFound) {
				return true, statusAbsent, nil
			}

			return false, "", fmt.Errorf("list disk %q: %w", name, listErr)
		}

		return false, statusPresent, nil
	})
}

// waitForDiskPresence polls until the disk exists.
func (s *Service) waitForDiskPresence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListDisk(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrDiskNotFound) {
				return false, statusAbsent, nil
			}

			return false, "", fmt.Errorf("list disk %q: %w", name, listErr)
		}

		return true, statusPresent, nil
	})
}

// waitForNetworkAbsence polls until the network no longer exists.
func (s *Service) waitForNetworkAbsence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListNetwork(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrNetworkNotFound) {
				return true, statusAbsent, nil
			}

			return false, "", fmt.Errorf("list network %q: %w", name, listErr)
		}

		return false, statusPresent, nil
	})
}

// wrap wraps an error with an operation label for consistent error context.
// Returns nil when err is nil.
func (s *Service) wrap(err error, msg string) error {
	return helpers.Wrap(err, msg)
}
