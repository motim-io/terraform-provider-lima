package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

const providerTypeName = "lima"

func TestNewReturnsProvider(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	if p == nil {
		t.Fatal("New() returned nil")
	}
}

func TestProviderMetadata(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")

	var resp provider.MetadataResponse

	p.Metadata(context.Background(), provider.MetadataRequest{}, &resp)

	if resp.TypeName != providerTypeName {
		t.Errorf("TypeName = %q, want %q", resp.TypeName, providerTypeName)
	}

	if resp.Version != "0.1.0" {
		t.Errorf("Version = %q, want %q", resp.Version, "0.1.0")
	}
}

func TestProviderSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")

	var resp provider.SchemaResponse

	p.Schema(context.Background(), provider.SchemaRequest{}, &resp)

	for _, name := range []string{
		attrLimactlPath, attrLimaHome, attrSSHPath, attrHosts,
		attrTimeoutSecs, attrStartTimeoutSecs, attrEnvironment,
	} {
		if _, ok := resp.Schema.Attributes[name]; !ok {
			t.Errorf("schema is missing attribute %q", name)
		}
	}
}

func TestResources(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	factories := p.Resources(context.Background())

	want := []string{typeNameInstance, typeNameDisk, "lima_network", "lima_snapshot"}

	if len(factories) != len(want) {
		t.Fatalf("Resources() returned %d factories, want %d", len(factories), len(want))
	}

	for factoryIndex, factory := range factories {
		r := factory()

		var resp resource.MetadataResponse

		r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

		if resp.TypeName != want[factoryIndex] {
			t.Errorf("factory %d Metadata().TypeName = %q, want %q", factoryIndex, resp.TypeName, want[factoryIndex])
		}
	}
}

func TestDataSources(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	factories := p.DataSources(context.Background())

	want := []string{
		"lima_host", "lima_instances", "lima_disks", "lima_networks", "lima_hosts", "lima_templates",
		typeNameInstance, typeNameDisk,
	}

	if len(factories) != len(want) {
		t.Fatalf("DataSources() returned %d factories, want %d", len(factories), len(want))
	}

	for factoryIndex, factory := range factories {
		d := factory()

		var resp datasource.MetadataResponse

		d.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: providerTypeName}, &resp)

		if resp.TypeName != want[factoryIndex] {
			t.Errorf("factory %d Metadata().TypeName = %q, want %q", factoryIndex, resp.TypeName, want[factoryIndex])
		}
	}
}

func TestConfigureNilFactory(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")

	var resp provider.ConfigureResponse
	p.Configure(context.Background(), provider.ConfigureRequest{}, &resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Configure() with nil factory should report an error diagnostic")
	}
}
