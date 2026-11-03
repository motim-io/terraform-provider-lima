// Package main implements the OpenTofu provider for Lima VMs.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/motim/terraform-provider-lima/internal/provider"
)

// version is set by the linker during release builds (see Makefile).
var version = "dev"

// protocolVersion is the Terraform provider protocol version (fixed at 6).
const protocolVersion = 6

func main() {
	var debug bool

	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	ctx := context.Background()
	providerFunc := provider.New(version)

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
