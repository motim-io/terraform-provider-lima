package lima

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// ── Interfaces ────────────────────────────────────────────────────────────────

// CLIInstanceLifecycle is the Create/Clone/Edit/Delete/Rename slice of the
// concrete Controller surface that Service consumes. Each per-resource slice
// stays small on purpose (consumer-side interface segregation); together the
// slices describe the full CLI surface.
type (
	CLIInstanceLifecycle interface {
		CreateInstance(ctx context.Context, name string, resolved *ResolvedConfig) error
		CloneInstance(ctx context.Context, from, name string, resolved *ResolvedConfig) error
		EditInstance(ctx context.Context, name string, resolved *ResolvedConfig) error
		DeleteInstance(ctx context.Context, name string) error
		RenameInstance(ctx context.Context, oldName, newName string) error
		ValidateInstance(ctx context.Context, name string, resolved *ResolvedConfig) error
	}
	// CLIInstanceControl is the autostart/protection slice of the concrete Controller.
	CLIInstanceControl interface {
		EnableAutostart(ctx context.Context, name, condition string, keepAlive bool, user string) error
		DisableAutostart(ctx context.Context, name string) error
		ProtectInstance(ctx context.Context, name string) error
		UnprotectInstance(ctx context.Context, name string) error
	}
	// CLIInstanceStarter is the start/stop slice of the concrete Controller.
	CLIInstanceStarter interface {
		StartInstance(ctx context.Context, name string, timeout time.Duration) error
		StopInstance(ctx context.Context, name string) error
		ForceStopInstance(ctx context.Context, name string) error
	}
	// CLIInstanceRead is the read slice of the concrete Controller.
	CLIInstanceRead interface {
		ListInstance(ctx context.Context, name string) (Instance, error)
		ListAllInstances(ctx context.Context) ([]Instance, error)
	}
	// CLIDiskOperations is the disk slice of the concrete Controller.
	CLIDiskOperations interface {
		CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error
		ImportDisk(ctx context.Context, name, path string) error
		ResizeDisk(ctx context.Context, name string, sizeBytes int64) error
		DeleteDisk(ctx context.Context, name string) error
		ListDisk(ctx context.Context, name string) (Disk, error)
		ListAllDisks(ctx context.Context) ([]Disk, error)
	}
	// CLINetworkOperations is the network slice of the concrete Controller.
	CLINetworkOperations interface {
		CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
			bridgeAddress, interfaceName string) error
		DeleteNetwork(ctx context.Context, name string) error
		ListAllNetworks(ctx context.Context) ([]Network, error)
		ListNetwork(ctx context.Context, name string) (Network, error)
	}
	// CLISnapshotOperations is the snapshot slice of the concrete Controller.
	CLISnapshotOperations interface {
		CreateSnapshot(ctx context.Context, name, tag string) error
		DeleteSnapshot(ctx context.Context, name, id string) error
		ListSnapshots(ctx context.Context, name string) ([]Snapshot, error)
	}
	// CLIInfoOperations is the info slice of the concrete Controller.
	CLIInfoOperations interface {
		Info(ctx context.Context) (HostInfo, error)
		CheckVersion(ctx context.Context) (string, error)
		Version(ctx context.Context) (abi.GoVersion, error)
	}
	// CLIInstanceExec is the guest command execution slice of the concrete Controller.
	CLIInstanceExec interface {
		ExecInInstance(ctx context.Context, name string, command string) error
	}
)

// CLIExecutor is the full CLI surface of the concrete Controller that
// Service consumes.
type CLIExecutor interface {
	CLIInstanceLifecycle
	CLIInstanceControl
	CLIInstanceStarter
	CLIInstanceRead
	CLIDiskOperations
	CLINetworkOperations
	CLISnapshotOperations
	CLIInfoOperations
	CLIInstanceExec
	TemplateClient
}

// ConfigResolver is the minimal surface of ConfigRouter consumed by Service.
type ConfigResolver interface {
	Resolve(ctx context.Context, cfg InstanceConfig) (*ResolvedConfig, error)
}

// SharedSetupLock is the minimal surface of KeyedLock consumed by Service.
type SharedSetupLock interface {
	Lock(key string)
	Unlock(key string)
}

// Pollerer is the minimal surface of Poller consumed by Service.
type Pollerer interface {
	Poll(ctx context.Context, check func(ctx context.Context) (bool, string, error)) error
}

// TemplateClient specifies the interface for template resolution.
type TemplateClient interface {
	ResolveTemplate(ctx context.Context, ref string) (Template, error)
}

// Client aggregates the domain service interfaces. This is the composite
// contract for the lima package; the concrete Service satisfies it.
type Client = domain.Client

// Service satisfies Client.
var _ Client = (*Service)(nil)

// ServiceOptions holds sub-module configuration for the Service.
//
// Timeout-related values live on the Service as time.Duration. The injected
// sub-modules are Service fields; this struct carries only the configuration
// that cannot ride on them: the home-wide lock key for shared setup.
type ServiceOptions struct {
	KeyedLock KeyedLockOptions
}

// Service wraps Lima CLI operations with concurrency, timeouts, polling, and
// configuration resolution.
//
// Service implements domain.Client, so callers can accept the interface and
// receive either a bare Controller or a Service — the latter adds timeouts,
// keyed locking, existence polling, and config rendering without changing the
// API surface. The sub-modules are injected as narrow interfaces.
type Service struct {
	Controller   CLIExecutor
	ConfigRouter ConfigResolver
	KeyedLock    SharedSetupLock
	Poller       Pollerer
	Timeout      time.Duration
	StartTimeout time.Duration
	Options      ServiceOptions
}

// NewService creates a Service wrapping a Lima controller.
// Pass a ConfigRouter (or nil for operations that don't need config resolution)
// to enable InstanceConfig-based create/clone operations.
func NewService(controller CLIExecutor, configRouter ConfigResolver,
	keyedLock SharedSetupLock, poller Pollerer,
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

// NewDefaultServiceOptions customizes the default Service factory.
// Zero values keep the built-in defaults (limactl on PATH, ~/.lima,
// defaultServiceTimeout, defaultStartInstanceTimeout).
type NewDefaultServiceOptions struct {
	// Path is the limactl binary path. Defaults to "limactl" on PATH.
	Path string
	// Home is LIMA_HOME. Defaults to ~/.lima.
	Home string
	// Timeout is the default per-operation timeout. Defaults to defaultServiceTimeout.
	Timeout time.Duration
	// StartTimeout is the StartInstance timeout. Defaults to defaultStartInstanceTimeout.
	StartTimeout time.Duration
	// Environment is additional environment variables merged into every
	// limactl invocation by the local transport (the provider's `environment`
	// attribute). Ignored when Transport is set: a remote transport carries
	// its own environment.
	Environment map[string]string
	// NamePrefix is the provider's instance name prefix. The provider applies
	// it to instance names before calling the domain services, so the
	// Controller receives real Lima names; it stores the prefix for reference
	// and does not apply it itself.
	NamePrefix string
	// Transport, when non-nil, executes limactl through it (e.g. an
	// SSHTransport for a remote host) instead of the default local exec.
	// Path/Home still configure the Controller; the transport owns exec.
	Transport Transport
}

// normalizeDefaultServiceOptions applies zero-value defaults to the options.
func normalizeDefaultServiceOptions(opts NewDefaultServiceOptions) NewDefaultServiceOptions {
	if opts.Path == "" {
		opts.Path = defaultLimactlBinary
	}

	if opts.Home == "" {
		opts.Home = defaultLimaHome()
	}

	if opts.Timeout <= 0 {
		opts.Timeout = defaultServiceTimeout
	}

	if opts.StartTimeout <= 0 {
		opts.StartTimeout = defaultStartInstanceTimeout
	}

	return opts
}

// newDefaultController builds a Controller from the normalized options.
func newDefaultController(opts NewDefaultServiceOptions) *Controller {
	versionFactory := abi.VersionFactory{GoVersion: abi.GoVersion{}}

	// The version constants are compile-time inputs: a parse failure is a
	// programming error, so fail loudly instead of silently degrading the
	// controller's version bounds.
	minVer := mustParseVersion(versionFactory, minLimactlVersion)
	maxVer := mustParseVersion(versionFactory, maxTestedLimactlVersion)

	optsController := ControllerOptions{
		Path:          opts.Path,
		Home:          opts.Home,
		Environment:   opts.Environment,
		NamePrefix:    opts.NamePrefix,
		WaitDelay:     limactlWaitDelay,
		MinVersion:    minVer,
		MaxVersion:    maxVer,
		VersionParser: versionFactory,
		Transport:     opts.Transport,
	}

	return NewController(optsController)
}

// mustParseVersion parses a compile-time version constant, failing loudly on a
// programming error instead of silently degrading the caller's version bounds.
func mustParseVersion(factory abi.VersionFactory, version string) abi.GoVersion {
	parsed, err := factory.Parse(version)
	if err != nil {
		panic(fmt.Sprintf("invalid limactl version constant %q: %v", version, err))
	}

	return parsed
}

// newDefaultPollerOptions returns the default polling configuration.
func newDefaultPollerOptions() PollerOptions {
	return PollerOptions{
		Timeout:      defaultPollTimeout,
		MaxRetries:   defaultPollMaxRetries,
		InitialDelay: defaultPollInitialDelay,
		MaxDelay:     defaultPollMaxDelay,
	}
}

// NewDefaultServiceWith creates a Service with default Lima configuration,
// customized by opts. Zero values in opts keep the built-in defaults.
func NewDefaultServiceWith(opts NewDefaultServiceOptions) *Service {
	opts = normalizeDefaultServiceOptions(opts)

	optsPoller := newDefaultPollerOptions()
	poller := NewPoller(optsPoller)

	controller := newDefaultController(opts)

	// Controller and YAML are both set here: a failure is a programming
	// error, so fail loudly instead of returning a nil router.
	configRouter := mustNewConfigRouter(ConfigRouterOptions{
		Controller: controller,
		YAML:       abi.GoYAML{},
		Indent:     defaultYAMLIndent,
	})

	optsKeyedLock := KeyedLockOptions{
		DefaultSharedSetupKey: defaultSharedSetupKey,
	}

	keyedLock := NewKeyedLock()

	serviceOpts := ServiceOptions{
		KeyedLock: optsKeyedLock,
	}

	return NewService(
		controller,
		configRouter,
		keyedLock,
		poller,
		opts.Timeout,
		opts.StartTimeout,
		serviceOpts,
	)
}

// mustNewConfigRouter builds a ConfigRouter, failing loudly on a programming
// error instead of returning a nil router.
func mustNewConfigRouter(opts ConfigRouterOptions) *ConfigRouter {
	router, err := NewConfigRouter(opts)
	if err != nil {
		panic(fmt.Sprintf("building the config router: %v", err))
	}

	return router
}

// CreateInstance creates a new Lima instance with concurrency, timeout, and config resolution.
// After a successful create it applies the instance protection and autostart side
// effects from the config. Returns the resolved config whenever resolution
// succeeded — even on a post-create failure, where the VM exists with that
// config — and nil only when resolution failed.
func (s *Service) CreateInstance(ctx context.Context, name string, cfg *InstanceConfig) (*ResolvedConfig, error) {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	resolved, err := s.resolveConfig(ctx, cfg, "instance")
	if err != nil {
		return nil, err
	}

	err = s.withLock(name, func() error {
		return s.wrap(s.Controller.CreateInstance(ctx, name, resolved), "create instance")
	})
	if err != nil {
		return resolved, err
	}

	err = s.applyCreateControls(ctx, name, cfg)
	if err != nil {
		return resolved, fmt.Errorf("%w: %w", ErrPostCreateFailure, err)
	}

	return resolved, nil
}

// CloneInstance clones an existing instance with concurrency, timeout, and
// config resolution. Returns the resolved config whenever resolution
// succeeded, nil only when it failed.
func (s *Service) CloneInstance(ctx context.Context, from, name string, cfg *InstanceConfig) (*ResolvedConfig, error) {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	resolved, err := s.resolveConfig(ctx, cfg, "clone")
	if err != nil {
		return nil, err
	}

	err = s.withLock(name, func() error {
		return s.wrap(s.Controller.CloneInstance(ctx, from, name, resolved), "clone instance")
	})
	if err != nil {
		return resolved, err
	}

	return resolved, nil
}

// ValidateInstance validates the config resolved from cfg with Lima's
// authoritative template validation (plan time). Validation does not mutate
// state, so it takes no lock.
func (s *Service) ValidateInstance(ctx context.Context, name string, cfg *InstanceConfig) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	resolved, err := s.resolveConfig(ctx, cfg, "instance")
	if err != nil {
		return err
	}

	return s.wrap(s.Controller.ValidateInstance(ctx, name, resolved), "validate instance")
}

// DeleteInstance deletes a Lima instance and waits for it to disappear.
func (s *Service) DeleteInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.withLock(name, func() error {
		err := s.wrap(s.Controller.DeleteInstance(ctx, name), "delete instance")
		if err != nil {
			return err
		}

		return s.waitForAbsence(ctx, name)
	})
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

// StartInstance starts a Lima instance with timeout. The start timeout is
// passed to limactl via --timeout so Lima waits for the instance to run and
// exits gracefully when it expires; the context deadline is a hard safety net
// beyond it. On timeout the real instance state is re-inspected before
// recording failure: the hostagent is decoupled from limactl, so the VM keeps
// booting after limactl exits, and a timed-out start must not record failure
// while the VM is actually running (state divergence).
func (s *Service) StartInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withStartTimeout(ctx)
	defer cancel()

	err := s.wrap(s.Controller.StartInstance(ctx, name, s.StartTimeout), "start instance")
	if err == nil {
		return nil
	}

	if !isStartTimeoutError(err) {
		return err
	}

	if s.instanceRunningAfterStartTimeout(ctx, name) {
		log.Printf("lima: start of instance %q timed out but the instance is running; "+
			"treating as success", name)

		return nil
	}

	return err
}

// StopInstance stops a Lima instance with timeout. A failed graceful stop is
// retried once with `stop --force` (a stuck or unresponsive guest can ignore
// the graceful request); the retry runs inside the same timed context.
// Context errors (deadline/cancel) skip the retry — the operation budget is
// exhausted.
func (s *Service) StopInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	err := s.Controller.StopInstance(ctx, name)
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return s.wrap(err, "stop instance")
	}

	log.Printf("lima: graceful stop of instance %q failed (%v); retrying with --force", name, err)

	forceErr := s.Controller.ForceStopInstance(ctx, name)
	if forceErr == nil {
		return nil
	}

	return s.wrap(fmt.Errorf("%w (forced stop also failed: %w)", err, forceErr), "stop instance")
}

// RenameInstance renames a Lima instance with concurrency control.
func (s *Service) RenameInstance(ctx context.Context, oldName, newName string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	msg := fmt.Sprintf("rename instance %q to %q", oldName, newName)

	return s.withLock(newName, func() error {
		err := s.Controller.RenameInstance(ctx, oldName, newName)

		return s.wrap(err, msg)
	})
}

// CreateDisk creates a Lima disk with concurrency and timeout.
func (s *Service) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.withLock(name, func() error {
		err := s.wrap(s.Controller.CreateDisk(ctx, name, sizeBytes, format), "create disk")
		if err != nil {
			return err
		}

		return s.waitForDiskPresence(ctx, name)
	})
}

// ResizeDisk resizes a Lima disk with drift correction under the keyed lock.
// Lima may round disk sizes to MiB boundaries: when the size Lima reports
// after the resize differs from the requested one, the operation retries with
// the reported size and re-verifies the result instead of trusting a blind
// retry. A retry that would shrink the disk is rejected up front with a clear
// diagnostic, because Lima refuses shrinks.
func (s *Service) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.withLock(name, func() error {
		err := s.Controller.ResizeDisk(ctx, name, sizeBytes)
		if err != nil {
			return fmt.Errorf("resize disk %q to %d bytes: %w", name, sizeBytes, err)
		}

		// Verify drift: Lima may round disk sizes to MiB boundaries.
		actual, err := s.Controller.ListDisk(ctx, name)
		if err != nil {
			return fmt.Errorf("resize disk %q: verify actual size: %w", name, err)
		}

		if actual.Size == sizeBytes {
			return nil
		}

		if actual.Size < sizeBytes {
			// Correcting the drift would shrink the disk, which Lima
			// refuses. Report the drift instead of a confusing shrink error.
			return fmt.Errorf(
				"resize disk %q: Lima reports %d bytes after resizing to %d bytes: %w",
				name, actual.Size, sizeBytes, ErrDiskShrinkDrift,
			)
		}

		// Lima rounded the size up. Retry with the reported size, then
		// re-verify that the correction took effect.
		err = s.Controller.ResizeDisk(ctx, name, actual.Size)
		if err != nil {
			return fmt.Errorf(
				"resize disk %q: drift-corrected %d→%d bytes: resize: %w",
				name, sizeBytes, actual.Size, err,
			)
		}

		rechecked, err := s.Controller.ListDisk(ctx, name)
		if err != nil {
			return fmt.Errorf("resize disk %q: re-verify actual size: %w", name, err)
		}

		if rechecked.Size != actual.Size {
			return fmt.Errorf(
				"resize disk %q: retried %d bytes, Lima reports %d bytes: %w",
				name, actual.Size, rechecked.Size, ErrDiskDriftUnsettled,
			)
		}

		return nil
	})
}

// DeleteDisk deletes a Lima disk and waits for it to disappear.
func (s *Service) DeleteDisk(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.withLock(name, func() error {
		err := s.wrap(s.Controller.DeleteDisk(ctx, name), "delete disk")
		if err != nil {
			return err
		}

		return s.waitForDiskAbsence(ctx, name)
	})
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

// EnableAutostart enables autostart for an instance with the given
// condition, keep-alive behavior, and macOS user.
func (s *Service) EnableAutostart(ctx context.Context, name, condition string, keepAlive bool, user string) error {
	return s.wrap(s.Controller.EnableAutostart(ctx, name, condition, keepAlive, user), "enable autostart")
}

// DisableAutostart disables autostart for an instance.
func (s *Service) DisableAutostart(ctx context.Context, name string) error {
	return s.wrap(s.Controller.DisableAutostart(ctx, name), "disable autostart")
}

// EditInstance edits an existing instance configuration with config
// resolution. Returns the resolved config whenever resolution succeeded,
// nil only when it failed.
func (s *Service) EditInstance(ctx context.Context, name string, cfg *InstanceConfig) (*ResolvedConfig, error) {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	resolved, err := s.resolveConfig(ctx, cfg, "edit")
	if err != nil {
		return nil, err
	}

	err = s.wrap(s.Controller.EditInstance(ctx, name, resolved), "edit instance")
	if err != nil {
		return resolved, err
	}

	return resolved, nil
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

// ExecInInstance runs a command inside the guest VM with timeout.
func (s *Service) ExecInInstance(ctx context.Context, name string, command string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.wrap(s.Controller.ExecInInstance(ctx, name, command), "exec in instance")
}

// CreateNetwork creates a Lima network with concurrency and timeout.
func (s *Service) CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
	bridgeAddress, interfaceName string,
) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.withLock(name, func() error {
		return s.wrap(s.Controller.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName), "create network")
	})
}

// DeleteNetwork deletes a Lima network and waits for it to disappear.
func (s *Service) DeleteNetwork(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.withLock(name, func() error {
		err := s.wrap(s.Controller.DeleteNetwork(ctx, name), "delete network")
		if err != nil {
			return err
		}

		return s.waitForNetworkAbsence(ctx, name)
	})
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

// CreateSnapshot creates a snapshot of the instance under the given tag.
// Backends without snapshot support (the Virtualization.framework driver
// reports "unimplemented" for every snapshot operation) fail with
// ErrSnapshotUnsupported instead of the raw CLI error.
func (s *Service) CreateSnapshot(ctx context.Context, instance, tag string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	create := func() error {
		err := s.wrap(s.Controller.CreateSnapshot(ctx, instance, tag), "create snapshot")
		if err != nil && isErrorReason(err, ErrSnapshotUnsupported, "unimplemented") {
			return fmt.Errorf("%w for instance %q; use vm_type %q with a qcow2 disk: %w",
				ErrSnapshotUnsupported, instance, InstanceTypeQEMU, err)
		}

		return err
	}

	return s.withLock(instance, create)
}

// DeleteSnapshot deletes the snapshot with the given ID from the instance.
// A snapshot Lima no longer knows about maps to ErrSnapshotNotFound so
// callers can treat the delete as already complete.
func (s *Service) DeleteSnapshot(ctx context.Context, instance, snapshotID string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	del := func() error {
		err := s.wrap(s.Controller.DeleteSnapshot(ctx, instance, snapshotID), "delete snapshot")
		if err != nil && isErrorReason(err, ErrSnapshotNotFound, "not found") {
			return fmt.Errorf("%w: snapshot %q of instance %q: %w", ErrSnapshotNotFound, snapshotID, instance, err)
		}

		return err
	}

	return s.withLock(instance, del)
}

// ListSnapshots returns every snapshot of the instance.
func (s *Service) ListSnapshots(ctx context.Context, instance string) ([]Snapshot, error) {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	snapshots, err := s.Controller.ListSnapshots(ctx, instance)

	return snapshots, s.wrap(err, "list snapshots")
}

// FindSnapshotByTag resolves the snapshot with the given tag. Lima allows
// duplicate tags; when several snapshots share one, the most recently created
// wins, which makes the lookup deterministic right after a create. When no
// match reports a creation time the tag cannot be disambiguated and
// ErrSnapshotTagAmbiguous is returned.
func (s *Service) FindSnapshotByTag(ctx context.Context, instance, tag string) (Snapshot, error) {
	snapshots, err := s.ListSnapshots(ctx, instance)
	if err != nil {
		return Snapshot{}, err
	}

	matches := make([]Snapshot, 0, len(snapshots))

	for _, snap := range snapshots {
		if snap.Tag == tag {
			matches = append(matches, snap)
		}
	}

	switch len(matches) {
	case 0:
		return Snapshot{}, fmt.Errorf("%w: tag %q of instance %q", ErrSnapshotNotFound, tag, instance)
	case 1:
		return matches[0], nil
	}

	return newestSnapshot(matches, instance, tag)
}

// newestSnapshot picks the most recently created snapshot among tag
// duplicates. Snapshots without a creation time never win against one that
// has; if every match lacks a timestamp the choice is ambiguous.
func newestSnapshot(matches []Snapshot, instance, tag string) (Snapshot, error) {
	newest := matches[0]
	ambiguous := false

	for _, snap := range matches[1:] {
		switch {
		case snap.CreatedAt == nil && newest.CreatedAt == nil:
			ambiguous = true
		case newest.CreatedAt == nil:
			newest = snap
		case snap.CreatedAt != nil && snap.CreatedAt.After(*newest.CreatedAt):
			newest = snap
		}
	}

	if ambiguous {
		return Snapshot{}, fmt.Errorf(
			"%w: tag %q of instance %q matches %d snapshots without creation times",
			ErrSnapshotTagAmbiguous, tag, instance, len(matches))
	}

	return newest, nil
}

// applyCreateControls applies protection and autostart side effects after
// create: Protected/Autostart are applied as side effects
// (`limactl protect`/`autostart enable`) rather than through the YAML
// document — limactl create/edit/clone reject --protected and --autostart as
// unknown flags. Safe to call with a nil cfg.
func (s *Service) applyCreateControls(ctx context.Context, name string, cfg *InstanceConfig) error {
	if cfg == nil {
		return nil
	}

	if cfg.Protected {
		err := s.ProtectInstance(ctx, name)
		if err != nil {
			return fmt.Errorf("enable protection: %w", err)
		}
	}

	if cfg.Autostart {
		keepAlive := cfg.AutostartKeepAlive == nil || *cfg.AutostartKeepAlive

		err := s.EnableAutostart(ctx, name, cfg.AutostartCondition, keepAlive, cfg.AutostartUser)
		if err != nil {
			return fmt.Errorf("enable autostart: %w", err)
		}
	}

	return nil
}

// withTimeout creates a context with the configured service timeout.
func (s *Service) withTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, s.Timeout)

	return ctx, cancel
}

// withStartTimeout creates the StartInstance context: the hard safety net
// beyond the --timeout handed to limactl (see startTimeoutGraceDivisor), so
// Lima's graceful timeout handling fires first.
func (s *Service) withStartTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(parent, s.StartTimeout+s.StartTimeout/startTimeoutGraceDivisor)

	return ctx, cancel
}

// isStartTimeoutError reports whether err represents a start timeout: either
// the provider's hard context deadline fired, or limactl's own --timeout
// expired. On --timeout expiry the hostagent watch ends without a running
// event and limactl exits with "did not receive an event with the `running`
// status" on stderr (pkg/instance/start.go in Lima); the substring also
// matches the analogous stop-path wording, which is harmless here because
// the re-inspection only converts to success when the instance is actually
// running.
func isStartTimeoutError(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}

	return hasCommandErrorReason(err, "did not receive an event")
}

// instanceRunningAfterStartTimeout re-inspects the real instance state after
// a timed-out start. The parent context may already be expired, so the
// re-inspection runs on a fresh context bounded by the service timeout.
func (s *Service) instanceRunningAfterStartTimeout(parent context.Context, name string) bool {
	ctx, cancel := s.withTimeout(context.WithoutCancel(parent))
	defer cancel()

	inst, err := s.Controller.ListInstance(ctx, name)
	if err != nil {
		return false
	}

	return strings.EqualFold(inst.Status, statusRunning)
}

// withLock runs fn under the home-wide shared-setup lock when a KeyedLock is
// configured; without one, fn runs directly.
func (s *Service) withLock(key string, fn func() error) error {
	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.KeyedLock.DefaultSharedSetupKey, key, fn)
	}

	return fn()
}

// resolveConfig resolves cfg through the ConfigRouter when both are available;
// operation names the operation in the error message. The resolved config is
// nil when resolution is not needed (no router or no config).
func (s *Service) resolveConfig(ctx context.Context, cfg *InstanceConfig, operation string) (*ResolvedConfig, error) {
	var resolved *ResolvedConfig

	if s.ConfigRouter != nil && cfg != nil {
		r, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return nil, fmt.Errorf("resolve %s config: %w", operation, err)
		}

		resolved = r
	}

	return resolved, nil
}

// wrapWaitFor wraps a polling error with a descriptive context.
func wrapWaitFor(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("poll wait: %w", err)
}

// waitForResource polls until the named resource reaches the desired existence
// state: present waits for it to appear, absent for it to disappear. listFn
// reports notFound when the resource is gone; kind names the resource in list
// errors. abortFn, when non-nil, inspects each listed resource and aborts the
// poll with its error (used to fail fast on a broken instance instead of
// spinning until the timeout).
func waitForResource[L any](
	ctx context.Context, svc *Service, name, kind string, present bool,
	notFound error, listFn func(context.Context, string) (L, error),
	abortFn func(L) error,
) error {
	return wrapWaitFor(svc.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		res, listErr := listFn(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, notFound) {
				return !present, statusAbsent, nil
			}

			return false, "", fmt.Errorf("list %s %q: %w", kind, name, listErr)
		}

		if abortFn != nil {
			abortErr := abortFn(res)
			if abortErr != nil {
				return false, "", abortErr
			}
		}

		return present, statusPresent, nil
	}))
}

// abortInstanceBroken aborts polling when the listed instance is in the broken
// state: Lima registered it but the VM failed to come up, so waiting for it to
// settle would spin until the timeout.
func abortInstanceBroken(inst domain.Instance) error {
	if strings.EqualFold(inst.Status, domain.StatusBroken) {
		return fmt.Errorf("%w (instance %q)", ErrInstanceBroken, inst.Name)
	}

	return nil
}

// waitForAbsence polls until the instance no longer exists.
func (s *Service) waitForAbsence(ctx context.Context, name string) error {
	return waitForResource(ctx, s, name, "instance", false, ErrInstanceNotFound,
		s.Controller.ListInstance, abortInstanceBroken)
}

// waitForDiskAbsence polls until the disk no longer exists.
func (s *Service) waitForDiskAbsence(ctx context.Context, name string) error {
	return waitForResource(ctx, s, name, "disk", false, ErrDiskNotFound, s.Controller.ListDisk, nil)
}

// waitForDiskPresence polls until the disk exists.
func (s *Service) waitForDiskPresence(ctx context.Context, name string) error {
	return waitForResource(ctx, s, name, "disk", true, ErrDiskNotFound, s.Controller.ListDisk, nil)
}

// waitForNetworkAbsence polls until the network no longer exists.
func (s *Service) waitForNetworkAbsence(ctx context.Context, name string) error {
	return waitForResource(ctx, s, name, "network", false, ErrNetworkNotFound,
		s.Controller.ListNetwork, nil)
}

// wrap wraps an error with an operation label for consistent error context.
// Returns nil when err is nil.
func (s *Service) wrap(err error, msg string) error {
	return helpers.Wrap(err, msg)
}
