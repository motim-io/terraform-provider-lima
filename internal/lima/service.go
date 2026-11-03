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

	StatusAbsent  = "absent"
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
type Service struct {
	Client   Client
	Mutex    *KeyedMutex
	Timeouts *TimeoutConfig
}

// NewService creates a Service wrapping a Lima client.
func NewService(client Client, mutex *KeyedMutex, timeouts *TimeoutConfig) *Service {
	return &Service{
		Client:   client,
		Mutex:    mutex,
		Timeouts: timeouts,
	}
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

// CreateInstance creates a new Lima instance with concurrency and timeout.
func (s *Service) CreateInstance(ctx context.Context, name, templateRef string, args ...string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			return fmt.Errorf("create instance: %w", s.Client.CreateInstance(ctx, name, templateRef, args...))
		})
	}

	return fmt.Errorf("create instance: %w", s.Client.CreateInstance(ctx, name, templateRef, args...))
}

// CloneInstance clones an existing instance with concurrency and timeout.
func (s *Service) CloneInstance(ctx context.Context, from, name string, args ...string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			return fmt.Errorf("clone instance: %w", s.Client.CloneInstance(ctx, from, name, args...))
		})
	}

	return fmt.Errorf("clone instance: %w", s.Client.CloneInstance(ctx, from, name, args...))
}

// DeleteInstance deletes a Lima instance and waits for it to disappear.
func (s *Service) DeleteInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Client.DeleteInstance(ctx, name)
			if err != nil {
				return fmt.Errorf("delete instance: %w", err)
			}

			return s.waitForAbsence(ctx, name)
		})
	}

	err := s.Client.DeleteInstance(ctx, name)
	if err != nil {
		return fmt.Errorf("delete instance: %w", err)
	}

	return s.waitForAbsence(ctx, name)
}

// ListInstance lists a Lima instance.
func (s *Service) ListInstance(ctx context.Context, name string) (Instance, error) {
	inst, err := s.Client.ListInstance(ctx, name)
	if err != nil {
		return Instance{}, fmt.Errorf("list instance %q: %w", name, err)
	}

	return inst, nil
}

// ListAllInstances lists all Lima instances.
func (s *Service) ListAllInstances(ctx context.Context) ([]Instance, error) {
	instances, err := s.Client.ListAllInstances(ctx)
	if err != nil {
		return nil, fmt.Errorf("list all instances: %w", err)
	}

	return instances, nil
}

// StartInstance starts a Lima instance with timeout.
func (s *Service) StartInstance(ctx context.Context, name string) error {
	ctx, cancel := s.withStartTimeout(ctx)
	defer cancel()

	return fmt.Errorf("start instance: %w", s.Client.StartInstance(ctx, name))
}

// StopInstance stops a Lima instance.
func (s *Service) StopInstance(ctx context.Context, name string) error {
	return fmt.Errorf("stop instance: %w", s.Client.StopInstance(ctx, name))
}

// RenameInstance renames a Lima instance.
func (s *Service) RenameInstance(ctx context.Context, oldName, newName string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, newName, func() error {
			return fmt.Errorf("rename instance %q to %q: %w", oldName, newName, s.Client.RenameInstance(ctx, oldName, newName))
		})
	}

	return fmt.Errorf("rename instance %q to %q: %w", oldName, newName, s.Client.RenameInstance(ctx, oldName, newName))
}

// CreateDisk creates a Lima disk with concurrency and timeout.
func (s *Service) CreateDisk(ctx context.Context, name string, sizeBytes int64, format DiskFormat) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Client.CreateDisk(ctx, name, sizeBytes, format)
			if err != nil {
				return fmt.Errorf("create disk: %w", err)
			}

			return s.waitForDiskAbsence(ctx, name)
		})
	}

	err := s.Client.CreateDisk(ctx, name, sizeBytes, format)
	if err != nil {
		return fmt.Errorf("create disk: %w", err)
	}

	return s.waitForDiskAbsence(ctx, name)
}

// ResizeDisk resizes a Lima disk with drift correction.
func (s *Service) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	err := s.Client.ResizeDisk(ctx, name, sizeBytes)
	if err != nil {
		return fmt.Errorf("resize disk %q to %d bytes: %w", name, sizeBytes, err)
	}

	// Verify drift: Lima may round disk sizes to MiB boundaries.
	actual, err := s.Client.ListDisk(ctx, name)
	if err != nil {
		return fmt.Errorf("resize disk %q: verify actual size: %w", name, err)
	}

	if actual.Size != sizeBytes {
		// Lima rounded the size. Retry with the actual size.
		err := s.Client.ResizeDisk(ctx, name, actual.Size)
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
			err := s.Client.DeleteDisk(ctx, name)
			if err != nil {
				return fmt.Errorf("delete disk: %w", err)
			}

			return s.waitForDiskAbsence(ctx, name)
		})
	}

	err := s.Client.DeleteDisk(ctx, name)
	if err != nil {
		return fmt.Errorf("delete disk: %w", err)
	}

	return s.waitForDiskAbsence(ctx, name)
}

// ImportDisk imports a Lima disk from a file.
func (s *Service) ImportDisk(ctx context.Context, name, sourcePath string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	return fmt.Errorf("import disk: %w", s.Client.ImportDisk(ctx, name, sourcePath))
}

// ListDisk lists a Lima disk.
func (s *Service) ListDisk(ctx context.Context, name string) (Disk, error) {
	disk, err := s.Client.ListDisk(ctx, name)
	if err != nil {
		return Disk{}, fmt.Errorf("list disk %q: %w", name, err)
	}

	return disk, nil
}

// Info returns Lima host information.
func (s *Service) Info(ctx context.Context) (HostInfo, error) {
	info, err := s.Client.Info(ctx)
	if err != nil {
		return HostInfo{}, fmt.Errorf("get info: %w", err)
	}

	return info, nil
}

// CheckVersion checks the installed Lima version.
func (s *Service) CheckVersion(ctx context.Context) (string, error) {
	warn, err := s.Client.CheckVersion(ctx)
	if err != nil {
		return "", fmt.Errorf("check version: %w", err)
	}

	return warn, nil
}

// ProtectInstance enables Lima protection for an instance.
func (s *Service) ProtectInstance(ctx context.Context, name string) error {
	return fmt.Errorf("enable protection: %w", s.Client.ProtectInstance(ctx, name))
}

// UnprotectInstance disables Lima protection for an instance.
func (s *Service) UnprotectInstance(ctx context.Context, name string) error {
	return fmt.Errorf("disable protection: %w", s.Client.UnprotectInstance(ctx, name))
}

// EnableAutostart enables autostart for an instance.
func (s *Service) EnableAutostart(ctx context.Context, name string) error {
	return fmt.Errorf("enable autostart: %w", s.Client.EnableAutostart(ctx, name))
}

// DisableAutostart disables autostart for an instance.
func (s *Service) DisableAutostart(ctx context.Context, name string) error {
	return fmt.Errorf("disable autostart: %w", s.Client.DisableAutostart(ctx, name))
}

// EditInstance edits an existing instance configuration.
func (s *Service) EditInstance(ctx context.Context, name string, args ...string) error {
	return fmt.Errorf("edit instance: %w", s.Client.EditInstance(ctx, name, args...))
}

// Run runs a raw Limactl command.
func (s *Service) Run(ctx context.Context, args ...string) (string, error) {
	out, err := s.Client.Run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("run limactl: %w", err)
	}

	return out, nil
}

// Version returns the installed Lima version.
func (s *Service) Version(ctx context.Context) (*version.Version, error) {
	v, err := s.Client.Version(ctx)
	if err != nil {
		return nil, fmt.Errorf("get version: %w", err)
	}

	return v, nil
}

// VerifyTemplate checks whether an instance plausibly came from a template.
func (s *Service) VerifyTemplate(ctx context.Context, ref string, inst Instance) (TemplateMatch, error) {
	return VerifyTemplate(ctx, s.Client, ref, inst)
}

// CreateNetwork creates a Lima network with concurrency and timeout.
func (s *Service) CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
	bridgeAddress, interfaceName string,
) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			return fmt.Errorf("create network: %w", s.Client.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName))
		})
	}

	return fmt.Errorf("create network: %w", s.Client.CreateNetwork(ctx, name, mode, bridgeAddress, interfaceName))
}

// DeleteNetwork deletes a Lima network and waits for it to disappear.
func (s *Service) DeleteNetwork(ctx context.Context, name string) error {
	ctx, cancel := s.withTimeout(ctx)
	defer cancel()

	if s.Mutex != nil {
		return awaitSharedSetup(s.Mutex, name, func() error {
			err := s.Client.DeleteNetwork(ctx, name)
			if err != nil {
				return fmt.Errorf("delete network: %w", err)
			}

			return s.waitForNetworkAbsence(ctx, name)
		})
	}

	err := s.Client.DeleteNetwork(ctx, name)
	if err != nil {
		return fmt.Errorf("delete network: %w", err)
	}

	return s.waitForNetworkAbsence(ctx, name)
}

// waitForAbsence polls until the instance no longer exists.
func (s *Service) waitForAbsence(ctx context.Context, name string) error {
	_, err := poll(ctx, func(ctx context.Context) (bool, string, error) {
		_, listErr := s.Client.ListInstance(ctx, name)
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
		_, listErr := s.Client.ListDisk(ctx, name)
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
		_, listErr := s.Client.ListNetwork(ctx, name)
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
