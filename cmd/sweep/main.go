// Package main provides a standalone sweep utility for removing Lima resources
// created during testing.
//
// It follows the same principles as the reference implementation:
//
//   - Instances are removed before disks, because a running instance holds a
//     lock on attached disks and limactl disk delete would fail.
//   - Failed operations do not stop the sweep; all failures are collected and
//     reported at the end.
//   - Protected instances are unconditionally unprotect-ed first, because the
//     deletion list is a snapshot and limactl unprotect on an unprotected
//     instance is a harmless no-op.
//
// Usage:
//
//	go run ./cmd/sweep
//
// The prefix is configurable via the SWEEP_PREFIX environment variable
// (default: "tf-lima-").
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

const (
	defaultPrefix    = "tf-lima-"
	waitDelaySeconds = 30
	startTimeoutMin  = 5
)

// report records what the sweep did.
type sweepReport struct {
	instances []string
	disks     []string
	networks  []string
	failures  []error
}

func (r *sweepReport) addFailure(err error) {
	r.failures = append(r.failures, err)
}

func (r *sweepReport) summary() string {
	var builder strings.Builder
	if len(r.instances) > 0 {
		fmt.Fprintf(&builder, "instances: %v\n", r.instances)
	}

	if len(r.disks) > 0 {
		fmt.Fprintf(&builder, "disks: %v\n", r.disks)
	}

	if len(r.networks) > 0 {
		fmt.Fprintf(&builder, "networks: %v\n", r.networks)
	}

	if len(r.failures) > 0 {
		fmt.Fprintf(&builder, "failures: %d\n", len(r.failures))

		for _, failure := range r.failures {
			fmt.Fprintf(&builder, "  - %v\n", failure)
		}
	}

	return strings.TrimSpace(builder.String())
}

func newLimactlClient() lima.Ctl {
	return lima.Ctl{
		Path:           "limactl",
		Home:           "",
		Environment:    nil,
		NamePrefix:     "",
		DefaultTimeout: "",
		Mutex:          nil,
		Router:         nil,
		WaitDelay:      waitDelaySeconds * time.Second,
		MinVersion:     "2.2.1",
		MaxVersion:     "2.2.1",
		StartTimeout:   startTimeoutMin * time.Minute,
	}
}

func main() {
	ctx := context.Background()

	prefix := os.Getenv("SWEEP_PREFIX")
	if prefix == "" {
		prefix = defaultPrefix
	}

	client := newLimactlClient()
	report := &sweepReport{
		instances: make([]string, 0),
		disks:     make([]string, 0),
		networks:  make([]string, 0),
		failures:  make([]error, 0),
	}

	log.Println("=== Lima Sweep ===")
	// Validate prefix is safe: must be a valid Lima identifier.
	if prefix != defaultPrefix {
		validateErr := helpers.ValidateIdentifier(prefix)
		if validateErr != nil {
			log.Printf("  Custom prefix rejected: %v\n", validateErr)
			os.Exit(1)
		}

		log.Println("  Prefix: custom")
	} else {
		log.Println("  Prefix: default")
	}

	log.Println()

	err := sweepInstances(ctx, prefix, client, report)
	if err != nil {
		log.Printf("Instance sweep error: %v\n", err)
	}

	err = sweepDisks(ctx, prefix, client, report)
	if err != nil {
		log.Printf("Disk sweep error: %v\n", err)
	}

	err = sweepNetworks(ctx, prefix, client, report)
	if err != nil {
		log.Printf("Network sweep error: %v\n", err)
	}

	log.Println("=== Summary ===")
	log.Println(report.summary())

	if len(report.failures) > 0 {
		os.Exit(1)
	}
}

func sweepInstances(ctx context.Context, prefix string, client lima.Client, report *sweepReport) error {
	log.Println("Instances:")

	instances, err := client.ListAllInstances(ctx)
	if err != nil {
		return fmt.Errorf("list instances: %w", err)
	}

	for _, instance := range instances {
		if !strings.HasPrefix(instance.Name, prefix) {
			continue
		}

		if instance.Protected {
			err := client.UnprotectInstance(ctx, instance.Name)
			if err != nil {
				report.addFailure(fmt.Errorf("unprotect instance %q: %w", instance.Name, err))

				continue
			}
		}

		err := client.DeleteInstance(ctx, instance.Name)
		if err != nil {
			report.addFailure(fmt.Errorf("delete instance %q: %w", instance.Name, err))

			continue
		}

		report.instances = append(report.instances, instance.Name)
	}

	if len(report.instances) == 0 {
		log.Println("  (none)")
	} else {
		log.Printf("  removed %d instance(s)\n", len(report.instances))
	}

	return nil
}

func sweepDisks(ctx context.Context, prefix string, client lima.Client, report *sweepReport) error {
	log.Println("Disks:")

	disks, err := client.ListAllDisks(ctx)
	if err != nil {
		return fmt.Errorf("list disks: %w", err)
	}

	for _, disk := range disks {
		if !strings.HasPrefix(disk.Name, prefix) {
			continue
		}

		err := client.DeleteDisk(ctx, disk.Name)
		if err != nil {
			report.addFailure(fmt.Errorf("delete disk %q: %w", disk.Name, err))

			continue
		}

		report.disks = append(report.disks, disk.Name)
	}

	if len(report.disks) == 0 {
		log.Println("  (none)")
	} else {
		log.Printf("  removed %d disk(s)\n", len(report.disks))
	}

	return nil
}

func sweepNetworks(ctx context.Context, prefix string, client lima.Client, report *sweepReport) error {
	log.Println("Networks:")

	networks, err := client.ListAllNetworks(ctx)
	if err != nil {
		return fmt.Errorf("list networks: %w", err)
	}

	for _, network := range networks {
		if !strings.HasPrefix(network.Name, prefix) {
			continue
		}

		err := client.DeleteNetwork(ctx, network.Name)
		if err != nil {
			report.addFailure(fmt.Errorf("delete network %q: %w", network.Name, err))

			continue
		}

		report.networks = append(report.networks, network.Name)
	}

	if len(report.networks) == 0 {
		log.Println("  (none)")
	} else {
		log.Printf("  removed %d network(s)\n", len(report.networks))
	}

	return nil
}
