package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

var errConfigureBoom = errors.New("boom")

func emptyClient() *limaProvider.Client {
	return &limaProvider.Client{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil}
}

// configureRequestFor builds a provider.ConfigureRequest for the given
// configuration attributes.
func configureRequestFor(t *testing.T, prov *limaProvider.Provider, attrs map[string]any) provider.ConfigureRequest {
	t.Helper()

	ctx := context.Background()

	var schemaResp provider.SchemaResponse
	prov.Schema(ctx, provider.SchemaRequest{}, &schemaResp)

	sch := schemaResp.Schema
	tfType := sch.Type().TerraformType(ctx)

	raw := make(map[string]any, len(attrs)+4)
	for name := range sch.Attributes {
		raw[name] = nil
	}

	maps.Copy(raw, attrs)

	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal configure JSON: %v", err)
	}

	value, err := tftypes.ValueFromJSONWithOpts(data, tfType, tftypes.ValueFromJSONOpts{})
	if err != nil {
		t.Fatalf("parse configure value: %v", err)
	}

	return provider.ConfigureRequest{
		Config: tfsdk.Config{Raw: value, Schema: sch},
	}
}

func TestNewDefaultVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "")

	var resp provider.MetadataResponse
	prov.Metadata(context.Background(), provider.MetadataRequest{}, &resp)

	if resp.Version != "dev" {
		t.Errorf("Version = %q, want %q", resp.Version, "dev")
	}
}

func TestProviderConfigureDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	called := false
	prov := limaProvider.New(func(_, _ string, _, _ time.Duration) (*limaProvider.Client, error) {
		called = true

		return emptyClient(), nil
	}, "0.1.0")

	var schemaResp provider.SchemaResponse
	prov.Schema(context.Background(), provider.SchemaRequest{}, &schemaResp)

	req := provider.ConfigureRequest{
		Config: tfsdk.Config{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil),
		},
	}

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), req, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Configure() expected diagnostic for undecodable config, got none")
	}

	if called {
		t.Error("factory should not be called when config cannot be decoded")
	}
}

func TestProviderConfigureSuccess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	fakeClient := emptyClient()

	var (
		gotPath, gotHome     string
		gotTimeout, gotStart time.Duration
	)

	prov := limaProvider.New(func(
		limactlPath, limaHome string, timeout, startTimeout time.Duration,
	) (*limaProvider.Client, error) {
		gotPath, gotHome = limactlPath, limaHome
		gotTimeout, gotStart = timeout, startTimeout

		return fakeClient, nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		"limactl_path": "/custom/limactl",
		attrLimaHome:   "/custom/home",
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotPath != "/custom/limactl" {
		t.Errorf("factory limactlPath = %q, want %q", gotPath, "/custom/limactl")
	}

	if gotHome != "/custom/home" {
		t.Errorf("factory limaHome = %q, want %q", gotHome, "/custom/home")
	}

	if gotTimeout != 20*time.Minute {
		t.Errorf("factory timeout = %v, want %v (default)", gotTimeout, 20*time.Minute)
	}

	if gotStart != 5*time.Minute {
		t.Errorf("factory startTimeout = %v, want %v (default)", gotStart, 5*time.Minute)
	}

	if resp.ResourceData != fakeClient {
		t.Error("Configure() ResourceData is not the factory client")
	}

	if resp.DataSourceData != fakeClient {
		t.Error("Configure() DataSourceData is not the factory client")
	}
}

func TestProviderConfigureTimeoutOverrides(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var gotTimeout, gotStart time.Duration

	prov := limaProvider.New(func(_, _ string, timeout, startTimeout time.Duration) (*limaProvider.Client, error) {
		gotTimeout, gotStart = timeout, startTimeout

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		"timeout_seconds":       42,
		"start_timeout_seconds": 7,
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotTimeout != 42*time.Second {
		t.Errorf("factory timeout = %v, want %v", gotTimeout, 42*time.Second)
	}

	if gotStart != 7*time.Second {
		t.Errorf("factory startTimeout = %v, want %v", gotStart, 7*time.Second)
	}
}

func TestProviderConfigureFactoryError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(func(_, _ string, _, _ time.Duration) (*limaProvider.Client, error) {
		return nil, errConfigureBoom
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{}), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Configure() expected error diagnostic from factory, got none")
	}

	for _, diag := range resp.Diagnostics {
		if !strings.Contains(diag.Summary(), "Unable to Configure") {
			t.Errorf("diagnostic summary = %q, want it to contain %q", diag.Summary(), "Unable to Configure")
		}

		// detail carries the factory error
		if !strings.Contains(diag.Detail(), "boom") {
			t.Errorf("diagnostic detail = %q, want it to contain %q", diag.Detail(), "boom")
		}
	}

	if resp.ResourceData != nil {
		t.Errorf("Configure() should not set ResourceData on factory error, got %v", resp.ResourceData)
	}
}

func TestResourceConfigureRejectsBadProviderData(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, factory := range []any{
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[0],
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[1],
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[2],
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[3],
	} {
		factoryFn, isFactory := factory.(func() resource.Resource)

		if !isFactory {
			t.Fatalf("factory is %T", factory)
		}

		res := factoryFn()

		resp := &resource.ConfigureResponse{}
		withConfigure, isConfigurable := res.(resource.ResourceWithConfigure)

		if !isConfigurable {
			t.Fatalf("resource does not implement ResourceWithConfigure (%T)", res)
		}

		withConfigure.Configure(context.Background(), resource.ConfigureRequest{ProviderData: "not-a-client"}, resp)

		if !resp.Diagnostics.HasError() {
			t.Error("Configure() expected error diagnostic for non-Client ProviderData")
		}
	}
}

func TestDataSourceConfigureRejectsBadProviderData(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	for index := range 4 {
		dataSource := prov.DataSources(context.Background())[index]()

		resp := &datasource.ConfigureResponse{}
		withConfigure, isConfigurable := dataSource.(datasource.DataSourceWithConfigure)

		if !isConfigurable {
			t.Fatalf("data source does not implement DataSourceWithConfigure (%T)", dataSource)
		}

		withConfigure.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: 42}, resp)

		if !resp.Diagnostics.HasError() {
			t.Error("Configure() expected error diagnostic for non-Client ProviderData")
		}
	}
}

func TestResourceConfigureAcceptsNilProviderData(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, factory := range []any{
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[0],
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[1],
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[2],
		limaProvider.New(nil, "0.1.0").Resources(context.Background())[3],
	} {
		factoryFn, isFactory := factory.(func() resource.Resource)

		if !isFactory {
			t.Fatalf("factory is %T", factory)
		}

		res := factoryFn()

		resp := &resource.ConfigureResponse{}
		withConfigure, isConfigurable := res.(resource.ResourceWithConfigure)

		if !isConfigurable {
			t.Fatalf("resource does not implement ResourceWithConfigure (%T)", res)
		}

		// Validate-only flows call Configure without the provider's Configure
		// RPC having run, leaving ProviderData unset. This must not error:
		// the resource's handlers reject the missing service when it is needed.
		withConfigure.Configure(context.Background(), resource.ConfigureRequest{}, resp)

		if resp.Diagnostics.HasError() {
			t.Error("Configure() expected no diagnostics for nil ProviderData")
		}
	}
}

func TestDataSourceConfigureAcceptsNilProviderData(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	for index := range 4 {
		dataSource := prov.DataSources(context.Background())[index]()

		resp := &datasource.ConfigureResponse{}
		withConfigure, isConfigurable := dataSource.(datasource.DataSourceWithConfigure)

		if !isConfigurable {
			t.Fatalf("data source does not implement DataSourceWithConfigure (%T)", dataSource)
		}

		// See TestResourceConfigureAcceptsNilProviderData.
		withConfigure.Configure(context.Background(), datasource.ConfigureRequest{}, resp)

		if resp.Diagnostics.HasError() {
			t.Error("Configure() expected no diagnostics for nil ProviderData")
		}
	}
}
