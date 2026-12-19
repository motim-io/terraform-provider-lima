// Package main wires the concrete Lima implementation into the provider.
// This is the only place in the codebase where concrete implementations are
// constructed — the provider and the library depend on interfaces and
// domain types only.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/motim/terraform-provider-lima/internal/lima"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// version is set by the linker during release builds (see Makefile).
var version = "dev"

// errMissingLimaHome is returned when lima_home is empty and HOME is
// unavailable.
var errMissingLimaHome = errors.New(
	"lima_home is not set and HOME is not set: provide lima_home in the provider configuration",
)

// protocolVersion is the protocol version the provider serves to Terraform.
const protocolVersion = 6

// registryAddress is the OpenTofu registry address the provider serves.
const registryAddress = "registry.opentofu.org/motim/lima"

// defaultLimactlPath is used when the provider configuration leaves
// `limactl_path` empty.
const defaultLimactlPath = "limactl"

// defaultLimaHomeDir is the directory name under HOME for the Lima home.
const defaultLimaHomeDir = ".lima"

func main() {
	var debug bool

	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	ctx := context.Background()

	providerFunc := func() provider.Provider {
		return limaProvider.New(limaFactory, version)
	}

	opts := providerserver.ServeOpts{
		Address:         registryAddress,
		Debug:           debug,
		ProtocolVersion: protocolVersion,
	}

	err := providerserver.Serve(ctx, providerFunc, opts)
	if err != nil {
		log.Fatal(err.Error())
	}
}

// limaFactory builds the per-host client registry from the provider
// configuration. Empty strings fall back to library defaults (limactl binary
// lookup on PATH, ~/.lima). Each declared remote host gets its own Service
// over an SSH transport; the implicit local host needs no configuration.
func limaFactory(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
	if input.LimactlPath == "" {
		input.LimactlPath = defaultLimactlPath
	}

	if input.LimaHome == "" {
		home := os.Getenv("HOME")
		if home == "" {
			return nil, errMissingLimaHome
		}

		input.LimaHome = filepath.Join(home, defaultLimaHomeDir)
	}

	local := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         input.LimactlPath,
		Home:         input.LimaHome,
		Timeout:      input.Timeout,
		StartTimeout: input.StartTimeout,
		Environment:  input.Environment,
		NamePrefix:   input.NamePrefix,
		Transport:    nil,
	})

	remotes := make(map[string]limaProvider.HostServices, len(input.Hosts))

	for _, host := range input.Hosts {
		svc, err := remoteHostServices(input, host)
		if err != nil {
			return nil, err
		}

		remotes[host.Name] = svc
	}

	return &limaProvider.Client{
		Local: limaProvider.HostServices{
			Host: local, Instance: local, Disk: local, Network: local, Snapshot: local,
		},
		Remotes:        remotes,
		DefaultTimeout: input.DefaultTimeout,
		NamePrefix:     input.NamePrefix,
	}, nil
}

// remoteHostServices builds the SSH transport and Lima service for a declared
// remote host. Remote exec is owned by the transport; Path stays empty (the
// transport runs limactl remotely) and Home carries the host's configured
// LIMA_HOME, so the apply-time socket-path guard measures the same budget the
// transport passes to the remote via LIMA_HOME. An empty value falls back to
// the library default — the control machine's ~/.lima — which may differ from
// the remote's own default; for such remotes the plan-time check, which reads
// the remote's real home via limactl info, is the authoritative socket-path
// guard. The environment rides on the SSH transport, not on the service
// options.
func remoteHostServices(
	input limaProvider.FactoryInput, host limaProvider.HostConfig,
) (limaProvider.HostServices, error) {
	transport, err := lima.NewSSHTransport(lima.SSHTransportOptions{
		SSHPath:      input.SSHPath,
		Target:       host.Target,
		User:         host.User,
		Port:         host.Port,
		IdentityFile: host.IdentityFile,
		LimactlPath:  host.LimactlPath,
		Home:         host.LimaHome,
		Environment:  input.Environment,
		WaitDelay:    0,
	})
	if err != nil {
		return limaProvider.HostServices{}, fmt.Errorf("host %q: %w", host.Name, err)
	}

	svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         "",
		Home:         host.LimaHome,
		Timeout:      input.Timeout,
		StartTimeout: input.StartTimeout,
		Environment:  nil,
		NamePrefix:   input.NamePrefix,
		Transport:    transport,
	})

	return limaProvider.HostServices{Host: svc, Instance: svc, Disk: svc, Network: svc, Snapshot: svc}, nil
}
