package lima

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/hashicorp/go-version"
)

const (
	// ServiceDefaultTimeout is the default timeout for service operations.
	ServiceDefaultTimeout = 20 * time.Minute

	// StartInstanceTimeout is the default timeout for StartInstance operations.
	StartInstanceTimeout = 5 * time.Minute

	// StatusAbsent indicates a resource does not exist.
	StatusAbsent = "absent"
	// StatusPresent indicates a resource exists.
	StatusPresent = "present"
)

// TimeoutConfig holds timeout values as strings for parsing.
type TimeoutConfig struct {
	Service string
	Start   string
	Poll    string
}

// parseTimeout parses a timeout string, returning the default if empty or invalid.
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

// Service wraps Lima CLI operations with concurrency, timeouts, and polling.
//
// Service implements Client so callers can accept the interface and receive
// either a bare Ctl or a Service — the latter adds timeouts, keyed mutex
// locking, and existence polling without changing the API surface.
type Service struct {
	Runner   Client
	Mutex    *KeyedMutex
	Timeouts *TimeoutConfig
}

// NewService creates a Service wrapping a Lima client.
func NewService(runner Client, mutex *KeyedMutex, timeouts *TimeoutConfig) *Service {
	return &Service{
		Runner:   runner,
		Mutex:    mutex,
		Timeouts: timeouts,
	}
}

// CreateInstance creates a new Lima instance with concurrency and timeout.
func (s *Service) CreateInstance(ctx context.Context, name, templateRef string, args ...string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			return fmt.Errorf("create instance: %w", s.Runner.CreateInstance(ctx, name, templateRef, args...))
		})
	}

	return fmt.Errorf("create instance: %w", s.Runner.CreateInstance(ctx, name, templateRef, args...))
}

// CloneInstance clones an existing instance with concurrency and timeout.
func (s *Service) CloneInstance(ctx context.Context, from, name string, args ...string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			return fmt.Errorf("clone instance: %w", s.Runner.CloneInstance(ctx, from, name, args...))
		})
	}

	return fmt.Errorf("clone instance: %w", s.Runner.CloneInstance(ctx, from, name, args...))
}

// DeleteInstance deletes a Lima instance and waits for it to disappear.
func (s *Service) DeleteInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Runner.DeleteInstance(ctx, name)
			if err != nil {
				return fmt.Errorf("delete instance: %w", err)
			}

			return s.waitForAbsence(ctx, name)
		})
	}

	err := s.Runner.DeleteInstance(ctx, name)
	if err != nil {
		return fmt.Errorf("delete instance: %w", err)
	}

	return s.waitForAbsence(ctx, name)
}

// ListInstance returns the named Lima instance.
func (s *Service) ListInstance(ctx context.Context, name string) (Instance, error) {
	inst, err := s.Runner.ListInstance(ctx, name)

	return inst, s.wrap(err, "list instance")
}

// ListAllInstances returns all Lima instances.
func (s *Service) ListAllInstances(ctx context.Context) ([]Instance, error) {
	instances, err := s.Runner.ListAllInstances(ctx)

	return instances, s.wrap(err, "list all instances")
}

// StartInstance starts a Lima instance with timeout.
func (s *Service) StartInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withStartTimeout(ctx)
	defer cancel()

	return s.wrap(s.Runner.StartInstance(ctx, name), "start instance")
}

// StopInstance stops a Lima instance.
func (s *Service) StopInstance(ctx context.Context, name string) error {
	return s.wrap(s.Runner.StopInstance(ctx, name), "stop instance")
}

// RenameInstance renames a Lima instance with concurrency control.
func (s *Service) RenameInstance(ctx context.Context, oldName, newName string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, newName, func() error {
			return fmt.Errorf("rename instance %q to %q: %w", oldName, newName, s.Runner.RenameInstance(ctx, oldName, newName))
		})
	}

	return fmt.Errorf("rename instance %q to %q: %w", oldName, newName, s.Runner.RenameInstance(ctx, oldName, newName))
}

// CreateDisk creates a Lima disk with concurrency and timeout.
func (s *Service) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Runner.CreateDisk(ctx, name, sizeBytes, format)
			if err != nil {
				return fmt.Errorf("create disk: %w", err)
			}

			return s.waitForDiskAbsence(ctx, name)
		})
	}

	err := s.Runner.CreateDisk(ctx, name, sizeBytes, format)
	if err != nil {
		return fmt.Errorf("create disk: %w", err)
	}

	return s.waitForDiskAbsence(ctx, name)
}

// ResizeDisk resizes a Lima disk with drift correction.
func (s *Service) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	err := s.Runner.ResizeDisk(ctx, name, sizeBytes)
	if err != nil {
		return fmt.Errorf("resize disk %q to %d bytes: %w", name, sizeBytes, err)
	}

	// Verify drift: Lima may round disk sizes to MiB boundaries.
	actual, err := s.Runner.ListDisk(ctx, name)
	if err != nil {
		return fmt.Errorf("resize disk %q: verify actual size: %w", name, err)
	}

	if actual.Size != sizeBytes {
		// Lima rounded the size. Retry with the actual size.
		err := s.Runner.ResizeDisk(ctx, name, actual.Size)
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

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Runner.DeleteDisk(ctx, name)
			if err != nil {
				return fmt.Errorf("delete disk: %w", err)
			}

			return s.waitForDiskAbsence(ctx, name)
		})
	}

	err := s.Runner.DeleteDisk(ctx, name)
	if err != nil {
		return fmt.Errorf("delete disk: %w", err)
	}

	return s.waitForDiskAbsence(ctx, name)
}

// ImportDisk imports a Lima disk from a file.
func (s *Service) ImportDisk(ctx context.Context, name, sourcePath string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return s.wrap(s.Runner.ImportDisk(ctx, name, sourcePath), "import disk")
}

// ListDisk returns the named Lima disk.
func (s *Service) ListDisk(ctx context.Context, name string) (Disk, error) {
	disk, err := s.Runner.ListDisk(ctx, name)

	return disk, s.wrap(err, "list disk")
}

// ListAllDisks returns all Lima disks.
func (s *Service) ListAllDisks(ctx context.Context) ([]Disk, error) {
	disks, err := s.Runner.ListAllDisks(ctx)

	return disks, s.wrap(err, "list all disks")
}

// Info returns Lima host information.
func (s *Service) Info(ctx context.Context) (HostInfo, error) {
	info, err := s.Runner.Info(ctx)

	return info, s.wrap(err, "get info")
}

// CheckVersion checks the installed Lima version.
func (s *Service) CheckVersion(ctx context.Context) (string, error) {
	warn, err := s.Runner.CheckVersion(ctx)

	return warn, s.wrap(err, "check version")
}

// ProtectInstance enables Lima protection for an instance.
func (s *Service) ProtectInstance(ctx context.Context, name string) error {
	return s.wrap(s.Runner.ProtectInstance(ctx, name), "enable protection")
}

// UnprotectInstance disables Lima protection for an instance.
func (s *Service) UnprotectInstance(ctx context.Context, name string) error {
	return s.wrap(s.Runner.UnprotectInstance(ctx, name), "disable protection")
}

// EnableAutostart enables autostart for an instance.
func (s *Service) EnableAutostart(ctx context.Context, name string) error {
	return s.wrap(s.Runner.EnableAutostart(ctx, name), "enable autostart")
}

// DisableAutostart disables autostart for an instance.
func (s *Service) DisableAutostart(ctx context.Context, name string) error {
	return s.wrap(s.Runner.DisableAutostart(ctx, name), "disable autostart")
}

// EditInstance edits an existing instance configuration.
func (s *Service) EditInstance(ctx context.Context, name string, args ...string) error {
	return s.wrap(s.Runner.EditInstance(ctx, name, args...), "edit instance")
}

// Run runs a raw Limactl command.
func (s *Service) Run(ctx context.Context, args ...string) (string, error) {
	out, err := s.Runner.Run(ctx, args...)

	return out, s.wrap(err, "run limactl")
}

// Version returns the installed Lima version.
func (s *Service) Version(ctx context.Context) (*version.Version, error) {
	v, err := s.Runner.Version(ctx)

	return v, s.wrap(err, "get version")
}

// VerifyTemplate checks whether an instance plausibly came from a template.
func (s *Service) VerifyTemplate(ctx context.Context, ref string, inst Instance) (TemplateMatch, error) {
	return VerifyTemplate(ctx, s.Runner, ref, inst)
}

// ResolveTemplate expands a template reference into its effective configuration.
func (s *Service) ResolveTemplate(ctx context.Context, ref string) (Template, error) {
	tmpl, err := s.Runner.ResolveTemplate(ctx, ref)

	return tmpl, s.wrap(err, "resolve template")
}

// CreateNetwork creates a Lima network with concurrency and timeout.
func (s *Service) CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
	bridgeAddress, interfaceName string,
) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			return fmt.Errorf("create network: %w", s.Runner.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName))
		})
	}

	return fmt.Errorf("create network: %w", s.Runner.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName))
}

// DeleteNetwork deletes a Lima network and waits for it to disappear.
func (s *Service) DeleteNetwork(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Runner.DeleteNetwork(ctx, name)
			if err != nil {
				return fmt.Errorf("delete network: %w", err)
			}

			return s.waitForNetworkAbsence(ctx, name)
		})
	}

	err := s.Runner.DeleteNetwork(ctx, name)
	if err != nil {
		return fmt.Errorf("delete network: %w", err)
	}

	return s.waitForNetworkAbsence(ctx, name)
}

// ListNetwork returns the named Lima network.
func (s *Service) ListNetwork(ctx context.Context, name string) (Network, error) {
	net, err := s.Runner.ListNetwork(ctx, name)

	return net, s.wrap(err, "list network")
}

// ListAllNetworks returns all Lima networks.
func (s *Service) ListAllNetworks(ctx context.Context) ([]Network, error) {
	networks, err := s.Runner.ListAllNetworks(ctx)

	return networks, s.wrap(err, "list all networks")
}

// withTimeout creates a context with the configured service timeout.
func (s *Service) withTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := parseTimeout(s.Timeouts.Service, ServiceDefaultTimeout)
	ctx, cancel := context.WithTimeout(parent, timeout)

	return ctx, cancel
}

// withStartTimeout creates a context with the configured start timeout.
func (s *Service) withStartTimeout(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := parseTimeout(s.Timeouts.Start, StartInstanceTimeout)
	ctx, cancel := context.WithTimeout(parent, timeout)

	return ctx, cancel
}

// waitForAbsence polls until the instance no longer exists.
func (s *Service) waitForAbsence(ctx context.Context, name string) error {
	_, err := poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Runner.ListInstance(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrInstanceNotFound) {
				return true, StatusAbsent, nil
			}

			return false, "", fmt.Errorf("list instance %q: %w", name, listErr)
		}

		return false, StatusPresent, nil
	})

	return err
}

// waitForDiskAbsence polls until the disk no longer exists.
func (s *Service) waitForDiskAbsence(ctx context.Context, name string) error {
	_, err := poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Runner.ListDisk(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrDiskNotFound) {
				return true, StatusAbsent, nil
			}

			return false, "", fmt.Errorf("list disk %q: %w", name, listErr)
		}

		return false, StatusPresent, nil
	})

	return err
}

// waitForNetworkAbsence polls until the network no longer exists.
func (s *Service) waitForNetworkAbsence(ctx context.Context, name string) error {
	_, err := poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Runner.ListNetwork(ctx, name)
		if listErr != nil {
			if errors.Is(listErr, ErrNetworkNotFound) {
				return true, StatusAbsent, nil
			}

			return false, "", fmt.Errorf("list network %q: %w", name, listErr)
		}

		return false, StatusPresent, nil
	})

	return err
}

// wrap wraps an error with an operation label for consistent error context.
// Returns nil when err is nil.
func (s *Service) wrap(err error, msg string) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", msg, err)
}
