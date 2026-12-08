// Package main wires the concrete Lima implementation into the provider.
// This is the only place in the codebase where concrete implementations are
// constructed — the provider and the library depend on interfaces and
// domain types only.
package main

import (
	"context"
	"errors"
	"flag"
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
		Address:         "registry.opentofu.org/motim/lima",
		Debug:           debug,
		ProtocolVersion: protocolVersion,
	}

	err := providerserver.Serve(ctx, providerFunc, opts)
	if err != nil {
		log.Fatal(err.Error())
	}
}

// limaFactory builds the provider client from the given configuration
// values. Empty strings fall back to library defaults (limactl binary lookup
// on PATH, ~/.lima). Remote hosts are not wired yet: they land with the
// per-host service registry.
func limaFactory(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
	limactlPath := input.LimactlPath
	if limactlPath == "" {
		limactlPath = defaultLimactlPath
	}

	limaHome := input.LimaHome
	if limaHome == "" {
		home := os.Getenv("HOME")
		if home == "" {
			return nil, errMissingLimaHome
		}

		limaHome = filepath.Join(home, defaultLimaHomeDir)
	}

	svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         limactlPath,
		Home:         limaHome,
		Timeout:      input.Timeout,
		StartTimeout: input.StartTimeout,
		Transport:    nil,
	})

	return &limaProvider.Client{
		Local: limaProvider.HostServices{
			Host:     svc,
			Instance: svc,
			Disk:     svc,
			Network:  svc,
			Snapshot: svc,
		},
		Remotes: map[string]limaProvider.HostServices{},
	}, nil
}
