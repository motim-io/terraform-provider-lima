package lima

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/go-version"

	"github.com/motim/terraform-provider-lima/internal/abi"
)

const (
	// DefaultServiceTimeout is the default timeout for service operations.
	DefaultServiceTimeout = 20 * time.Minute

	// DefaultStartInstanceTimeout is the default timeout for StartInstance operations.
	DefaultStartInstanceTimeout = 5 * time.Minute

	// DefaultPollTimeout is the default polling timeout.
	DefaultPollTimeout = 2 * time.Minute

	// DefaultRetries is the default number of polling retries.
	DefaultRetries = 120

	// DefaultInitialDelay is the default initial polling delay.
	DefaultInitialDelay = 1 * time.Second

	// DefaultMaxDelay is the default maximum polling delay.
	DefaultMaxDelay = 5 * time.Second

	// StatusAbsent indicates a resource does not exist.
	StatusAbsent = "absent"
	// StatusPresent indicates a resource exists.
	StatusPresent = "present"

	// DefaultMaxPollOptions is the maximum number of poll options the Service can set.
	DefaultMaxPollOptions = 3

	// DefaultYAMLIndent is the default indentation for YAML output.
	DefaultYAMLIndent = 2

	// DefaultLimactlPath is the default Lima binary name.
	DefaultLimactlPath = "limactl"

	// MinLimactlVersion is the minimum supported Lima version.
	MinLimactlVersion = "2.2.1"

	// MaxTestedLimactlVersion is the maximum tested Lima version.
	MaxTestedLimactlVersion = "2.2.1"

	// DefaultLimaHome is Lima's default home directory.
	DefaultLimaHome = "~/.lima"

	// LimactlWaitDelay is the timeout for cmd.Wait() to handle orphaned subprocess pipes.
	LimactlWaitDelay = 30 * time.Second

	// SharedSetupKey is the home-wide lock key for SSH keypair setup.
	SharedSetupKey = "_home"
)

// ServiceOptions holds sub-module configuration for the Service.
//
// Timeout-related values live in TimeoutConfig — this struct owns
// only the dependency configuration (Controller, Lock, Config).
//
//exhaustruct:optional
type ServiceOptions struct {
	Controller   ControllerOptions
	ConfigRouter ConfigRouterOptions
	KeyedLock    KeyedLockOptions
	Poller       PollerOptions
}

// TimeoutConfig holds timeout values as strings for parsing.
// All timing configuration flows through this struct.
type TimeoutConfig struct {
	Service          string
	Start            string
	Poll             string
	PollRetries      int
	PollInitialDelay string
	PollMaxDelay     string
}

// parseTimeout parses a timeout string, returning the provided default if empty or invalid.
func parseTimeout(s string, defaultVal time.Duration) time.Duration {
	if s == "" {
		return defaultVal
	}

	d, err := time.ParseDuration(s)
	if err != nil {
		return defaultVal
	}

	return d
}

// Service wraps Lima CLI operations with concurrency, timeouts, polling, and
// configuration resolution.
//
// Service implements Client so callers can accept the interface and receive
// either a bare Controller or a Service — the latter adds timeouts, keyed
// locking, existence polling, and config rendering without changing the API surface.
type Service struct {
	Controller   Client
	ConfigRouter *ConfigRouter
	KeyedLock    *KeyedLock
	Poller       *Poller
	Timeouts     *TimeoutConfig
	Options      ServiceOptions
}

// NewService creates a Service wrapping a Lima client.
// Pass a ConfigRouter (or nil for operations that don't need config resolution)
// to enable InstanceConfig-based create/clone operations.
func NewService(client Client, router *ConfigRouter,
	lock *KeyedLock, poller *Poller, timeouts *TimeoutConfig, opts ServiceOptions) *Service {
	return &Service{
		Controller:   client,
		ConfigRouter: router,
		KeyedLock:    lock,
		Poller:       poller,
		Timeouts:     timeouts,
		Options:      opts,
	}
}

// NewDefaultService creates a Service with default Lima configuration.
// Use for CLI tools and utilities that need a fully configured Service
// without exposing Controller to external packages.
func NewDefaultService() *Service {
	poller := NewPoller(PollerOptions{
		Timeout:      DefaultPollTimeout,
		MaxRetries:   DefaultRetries,
		InitialDelay: DefaultInitialDelay,
		MaxDelay:     DefaultMaxDelay,
	})

	timeouts := &TimeoutConfig{
		Service:          DefaultServiceTimeout.String(),
		Start:            DefaultStartInstanceTimeout.String(),
		Poll:             DefaultPollTimeout.String(),
		PollRetries:      DefaultRetries,
		PollInitialDelay: DefaultInitialDelay.String(),
		PollMaxDelay:     DefaultMaxDelay.String(),
	}

	controller := &Controller{
		Path:           DefaultLimactlPath,
		Home:           DefaultLimaHome,
		Environment:    nil,
		NamePrefix:     "",
		DefaultTimeout: "",
		Lock:           nil,
		Router:         nil,
		WaitDelay:      LimactlWaitDelay,
		MinVersion:     MinLimactlVersion,
		MaxVersion:     MaxTestedLimactlVersion,
	}

	opts := ServiceOptions{
		Ctl: ControllerOptions{
			Path:       DefaultLimactlPath,
			Home:       DefaultLimaHome,
			WaitDelay:  LimactlWaitDelay,
			MinVersion: MinLimactlVersion,
			MaxVersion: MaxTestedLimactlVersion,
		},
		Lock: KeyedLockOptions{
			SharedSetupKey: SharedSetupKey,
		},
		Config: ConfigRouterOptions{
			YAML:   abi.GoYAML{},
			Indent: DefaultYAMLIndent,
		},
	}

	controller.Router = NewConfigRouter(ConfigRouterOptions{
		Controller: controller,
		YAML:       abi.GoYAML{},
		Indent:     DefaultYAMLIndent,
	})

	return NewService(
		controller,
		controller.Router,
		NewKeyedLock(),
		poller,
		timeouts,
		opts,
	)
}

// CreateInstance creates a new Lima instance with concurrency, timeout, and config resolution.
func (s *Service) CreateInstance(ctx context.Context, name string, cfg *InstanceConfig) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.ConfigRouter != nil && cfg != nil {
		_, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve instance config: %w", err)
		}
	}

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
			return s.wrap(s.Controller.CreateInstance(ctx, name, cfg), "create instance")
		})
	}

	return s.wrap(s.Controller.CreateInstance(ctx, name, cfg), "create instance")
}

// CloneInstance clones an existing instance with concurrency, timeout, and config resolution.
func (s *Service) CloneInstance(ctx context.Context, from, name string, cfg *InstanceConfig) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.ConfigRouter != nil && cfg != nil {
		_, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve clone config: %w", err)
		}
	}

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
			return s.wrap(s.Controller.CloneInstance(ctx, from, name, cfg), "clone instance")
		})
	}

	return s.wrap(s.Controller.CloneInstance(ctx, from, name, cfg), "clone instance")
}

// DeleteInstance deletes a Lima instance and waits for it to disappear.
func (s *Service) DeleteInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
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

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, newName, func() error {
			return fmt.Errorf("rename instance %q to %q: %w", oldName, newName,
				s.Controller.RenameInstance(ctx, oldName, newName))
		})
	}

	return fmt.Errorf("rename instance %q to %q: %w", oldName, newName, s.Controller.RenameInstance(ctx, oldName, newName))
}

// CreateDisk creates a Lima disk with concurrency and timeout.
func (s *Service) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.KeyedLock != nil {
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
			err := s.wrap(s.Controller.CreateDisk(ctx, name, sizeBytes, format), "create disk")
			if err != nil {
				return err
			}

			return s.waitForDiskAbsence(ctx, name)
		})
	}

	err := s.wrap(s.Controller.CreateDisk(ctx, name, sizeBytes, format), "create disk")
	if err != nil {
		return err
	}

	return s.waitForDiskAbsence(ctx, name)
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
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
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
	if s.ConfigRouter != nil && cfg != nil {
		_, err := s.ConfigRouter.Resolve(ctx, *cfg)
		if err != nil {
			return fmt.Errorf("resolve edit config: %w", err)
		}
	}

	return s.wrap(s.Controller.EditInstance(ctx, name, cfg), "edit instance")
}

// Version returns the installed Lima version.
func (s *Service) Version(ctx context.Context) (*version.Version, error) {
	v, err := s.Controller.Version(ctx)

	return v, s.wrap(err, "get version")
}

// VerifyTemplate checks whether an instance plausibly came from a template.
func (s *Service) VerifyTemplate(ctx context.Context, ref string, inst Instance) (TemplateMatch, error) {
	return VerifyTemplate(ctx, s.Controller, ref, inst)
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
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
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
		return AwaitSharedSetup(s.KeyedLock, s.Options.Lock.SharedSetupKey, name, func() error {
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
	timeout := parseTimeout(s.Timeouts.Service, DefaultServiceTimeout)
	ctx, cancel := context.WithTimeout(parent, timeout)

	return ctx, cancel
}

// withStartTimeout creates a context with the configured start timeout.
func (s *Service) withStartTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := parseTimeout(s.Timeouts.Start, DefaultStartInstanceTimeout)
	ctx, cancel := context.WithTimeout(parent, timeout)

	return ctx, cancel
}

// waitForAbsence polls until the instance no longer exists.
func (s *Service) waitForAbsence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListInstance(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrInstanceNotFound) {
				return true, StatusAbsent, nil
			}

			return false, "", fmt.Errorf("list instance %q: %w", name, listErr)
		}

		return false, StatusPresent, nil
	})
}

// waitForDiskAbsence polls until the disk no longer exists.
func (s *Service) waitForDiskAbsence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListDisk(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrDiskNotFound) {
				return true, StatusAbsent, nil
			}

			return false, "", fmt.Errorf("list disk %q: %w", name, listErr)
		}

		return false, StatusPresent, nil
	})
}

// waitForNetworkAbsence polls until the network no longer exists.
func (s *Service) waitForNetworkAbsence(ctx context.Context, name string) error {
	return s.Poller.Poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Controller.ListNetwork(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrNetworkNotFound) {
				return true, StatusAbsent, nil
			}

			return false, "", fmt.Errorf("list network %q: %w", name, listErr)
		}

		return false, StatusPresent, nil
	})
}

// wrap wraps an error with an operation label for consistent error context.
// Returns nil when err is nil.
func (s *Service) wrap(err error, msg string) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", msg, err)
}
