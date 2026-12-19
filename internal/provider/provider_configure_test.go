package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

var errConfigureBoom = errors.New("boom")

func emptyClient() *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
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
	prov := limaProvider.New(func(_ limaProvider.FactoryInput) (*limaProvider.Client, error) {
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
	// Not parallel: clears the env fallbacks this test asserts defaults for,
	// shielding it from ambient TF_LIMA_* values.
	t.Setenv(envSSHPath, "")
	t.Setenv(envTimeoutSeconds, "")
	t.Setenv(envStartTimeoutSeconds, "")

	fakeClient := emptyClient()

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return fakeClient, nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		attrLimactlPath: "/custom/limactl",
		attrLimaHome:    "/custom/home",
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotInput.LimactlPath != "/custom/limactl" {
		t.Errorf("factory limactlPath = %q, want %q", gotInput.LimactlPath, "/custom/limactl")
	}

	if gotInput.LimaHome != "/custom/home" {
		t.Errorf("factory limaHome = %q, want %q", gotInput.LimaHome, "/custom/home")
	}

	if gotInput.Timeout != 20*time.Minute {
		t.Errorf("factory timeout = %v, want %v (default)", gotInput.Timeout, 20*time.Minute)
	}

	if gotInput.StartTimeout != 5*time.Minute {
		t.Errorf("factory startTimeout = %v, want %v (default)", gotInput.StartTimeout, 5*time.Minute)
	}

	if gotInput.SSHPath != "" {
		t.Errorf("factory SSHPath = %q, want %q (default)", gotInput.SSHPath, "")
	}

	if gotInput.Hosts != nil {
		t.Errorf("factory Hosts = %+v, want nil (no hosts configured)", gotInput.Hosts)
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

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		attrTimeoutSecs:      42,
		attrStartTimeoutSecs: 7,
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotInput.Timeout != 42*time.Second {
		t.Errorf("factory timeout = %v, want %v", gotInput.Timeout, 42*time.Second)
	}

	if gotInput.StartTimeout != 7*time.Second {
		t.Errorf("factory startTimeout = %v, want %v", gotInput.StartTimeout, 7*time.Second)
	}
}

func TestProviderConfigureDefaultTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("attribute sets factory default", func(t *testing.T) {
		t.Parallel()

		var gotInput limaProvider.FactoryInput

		prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
			gotInput = input

			return emptyClient(), nil
		}, "0.1.0")

		resp := &provider.ConfigureResponse{}
		prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
			attrDefaultTimeout: "25m",
		}), resp)

		for _, diag := range resp.Diagnostics {
			t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
		}

		if gotInput.DefaultTimeout != 25*time.Minute {
			t.Errorf("factory DefaultTimeout = %v, want %v", gotInput.DefaultTimeout, 25*time.Minute)
		}
	})

	t.Run("unset yields zero", func(t *testing.T) {
		t.Parallel()

		var gotInput limaProvider.FactoryInput

		prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
			gotInput = input

			return emptyClient(), nil
		}, "0.1.0")

		resp := &provider.ConfigureResponse{}
		prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{}), resp)

		for _, diag := range resp.Diagnostics {
			t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
		}

		if gotInput.DefaultTimeout != 0 {
			t.Errorf("factory DefaultTimeout = %v, want 0", gotInput.DefaultTimeout)
		}
	})
}

func TestProviderConfigureFactoryError(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: clears the timeout env fallbacks so an ambient invalid
	// value cannot error before the factory.
	t.Setenv(envTimeoutSeconds, "")
	t.Setenv(envStartTimeoutSeconds, "")

	prov := limaProvider.New(func(_ limaProvider.FactoryInput) (*limaProvider.Client, error) {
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
	for index := range 8 {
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
	for index := range 8 {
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

// hostsValidationCase is one invalid hosts configuration and the error its
// validation must produce.
type hostsValidationCase struct {
	name     string
	hosts    map[string]any
	sentinel error
	fragment string
}

// hostsValidationCases covers every validateHosts rule.
func hostsValidationCases() []hostsValidationCase {
	return []hostsValidationCase{
		{
			name:     "reserved local key",
			hosts:    map[string]any{hostNameLocal: map[string]any{attrHost: "x.example.com"}},
			sentinel: limaProvider.ErrReservedHostName,
			fragment: "reserved for the implicit local host",
		},
		{
			name:     "slash in name",
			hosts:    map[string]any{slashedName: map[string]any{attrHost: "x.example.com"}},
			sentinel: limaProvider.ErrInvalidHostName,
			fragment: "must not contain '/'",
		},
		{
			name:     "missing host",
			hosts:    map[string]any{hostNameWeb: map[string]any{attrUser: sshUserDeploy}},
			sentinel: limaProvider.ErrInvalidHostName,
			fragment: "hosts.web.host is required",
		},
		{
			name: "user and user@host",
			hosts: map[string]any{hostNameWeb: map[string]any{
				attrHost: sshUserDeploy + "@" + hostWebTarget,
				attrUser: sshUserDeploy,
			}},
			sentinel: limaProvider.ErrInvalidHostName,
			fragment: "conflicts",
		},
		{
			name:     "negative port",
			hosts:    map[string]any{hostNameWeb: map[string]any{attrHost: hostWebTarget, attrPort: -1}},
			sentinel: limaProvider.ErrInvalidHostName,
			fragment: "between 0 and 65535",
		},
		{
			name:     "port above range",
			hosts:    map[string]any{hostNameWeb: map[string]any{attrHost: hostWebTarget, attrPort: 70000}},
			sentinel: limaProvider.ErrInvalidHostName,
			fragment: "between 0 and 65535",
		},
		{
			name:     "empty key",
			hosts:    map[string]any{"": map[string]any{attrHost: hostWebTarget}},
			sentinel: limaProvider.ErrInvalidHostName,
			fragment: "must not be empty",
		},
	}
}

func TestProviderConfigureHostsValidation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, hostCase := range hostsValidationCases() {
		t.Run(hostCase.name, func(t *testing.T) {
			t.Parallel()

			called := false
			prov := limaProvider.New(func(_ limaProvider.FactoryInput) (*limaProvider.Client, error) {
				called = true

				return emptyClient(), nil
			}, "0.1.0")

			resp := &provider.ConfigureResponse{}
			prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
				attrHosts: hostCase.hosts,
			}), resp)

			if !resp.Diagnostics.HasError() {
				t.Fatal("Configure() expected error diagnostic, got none")
			}

			if called {
				t.Error("factory must not be called for invalid hosts")
			}

			if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
				return d.Summary() == testSummaryInvalidConfig &&
					strings.Contains(d.Detail(), hostCase.sentinel.Error()) &&
					strings.Contains(d.Detail(), hostCase.fragment)
			}) {
				t.Errorf("diagnostics = %v, want one with sentinel %q and fragment %q",
					resp.Diagnostics, hostCase.sentinel.Error(), hostCase.fragment)
			}
		})
	}
}

func TestProviderConfigureHostsParsed(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: clears the timeout env fallbacks so an ambient invalid
	// value cannot error before the factory.
	t.Setenv(envTimeoutSeconds, "")
	t.Setenv(envStartTimeoutSeconds, "")

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		attrSSHPath: sshBinaryPath,
		attrHosts: map[string]any{
			// Deliberately unordered: the factory must receive sorted names.
			hostNameWeb: map[string]any{
				attrHost:         hostWebTarget,
				attrUser:         sshUserDeploy,
				attrPort:         2222,
				attrIdentityFile: sshIdentityFile,
				attrLimactlPath:  remoteLimactl,
				attrLimaHome:     remoteLimaHome,
			},
			hostNameCI: map[string]any{attrHost: hostCITarget},
		},
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotInput.SSHPath != sshBinaryPath {
		t.Errorf("factory SSHPath = %q, want %q", gotInput.SSHPath, sshBinaryPath)
	}

	want := []limaProvider.HostConfig{
		{Name: hostNameCI, Target: hostCITarget, User: "", Port: 0, IdentityFile: "", LimactlPath: "", LimaHome: ""},
		{
			Name:         hostNameWeb,
			Target:       hostWebTarget,
			User:         sshUserDeploy,
			Port:         2222,
			IdentityFile: sshIdentityFile,
			LimactlPath:  remoteLimactl,
			LimaHome:     remoteLimaHome,
		},
	}

	if !slices.Equal(gotInput.Hosts, want) {
		t.Errorf("factory Hosts = %+v, want %+v", gotInput.Hosts, want)
	}
}

// testSummaryInvalidConfig mirrors the provider's diagnostic summary for
// invalid configuration (the private constant is not visible to this package).
const testSummaryInvalidConfig = "Invalid Lima Provider Configuration"

func TestProviderConfigureEnvFallbacks(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.
	for _, key := range providerEnvKeys() {
		t.Setenv(key, "")
	}

	t.Setenv(envLimactlPath, "/env/limactl")
	t.Setenv(envLimaHome, "/env/home")
	t.Setenv(envSSHPath, "/env/ssh")
	t.Setenv(envTimeoutSeconds, "60")
	t.Setenv(envStartTimeoutSeconds, "30")

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotInput.LimactlPath != "/env/limactl" {
		t.Errorf("factory limactlPath = %q, want %q", gotInput.LimactlPath, "/env/limactl")
	}

	if gotInput.LimaHome != "/env/home" {
		t.Errorf("factory limaHome = %q, want %q", gotInput.LimaHome, "/env/home")
	}

	if gotInput.SSHPath != "/env/ssh" {
		t.Errorf("factory SSHPath = %q, want %q", gotInput.SSHPath, "/env/ssh")
	}

	if gotInput.Timeout != 60*time.Second {
		t.Errorf("factory timeout = %v, want %v", gotInput.Timeout, 60*time.Second)
	}

	if gotInput.StartTimeout != 30*time.Second {
		t.Errorf("factory startTimeout = %v, want %v", gotInput.StartTimeout, 30*time.Second)
	}
}

func TestProviderConfigureAttributeBeatsEnv(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.
	for _, key := range providerEnvKeys() {
		t.Setenv(key, "")
	}

	t.Setenv(envLimactlPath, "/env/limactl")
	t.Setenv(envLimaHome, "/env/home")
	t.Setenv(envSSHPath, "/env/ssh")
	t.Setenv(envTimeoutSeconds, "60")
	t.Setenv(envStartTimeoutSeconds, "30")

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		attrLimactlPath:      testAttrLimactlPath,
		attrLimaHome:         "/attr/home",
		attrSSHPath:          "/attr/ssh",
		attrTimeoutSecs:      100,
		attrStartTimeoutSecs: 90,
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotInput.LimactlPath != testAttrLimactlPath {
		t.Errorf("factory limactlPath = %q, want %q", gotInput.LimactlPath, testAttrLimactlPath)
	}

	if gotInput.LimaHome != "/attr/home" {
		t.Errorf("factory limaHome = %q, want %q", gotInput.LimaHome, "/attr/home")
	}

	if gotInput.SSHPath != "/attr/ssh" {
		t.Errorf("factory SSHPath = %q, want %q", gotInput.SSHPath, "/attr/ssh")
	}

	if gotInput.Timeout != 100*time.Second {
		t.Errorf("factory timeout = %v, want %v", gotInput.Timeout, 100*time.Second)
	}

	if gotInput.StartTimeout != 90*time.Second {
		t.Errorf("factory startTimeout = %v, want %v", gotInput.StartTimeout, 90*time.Second)
	}
}

// TestProviderConfigureEnvironment verifies the provider `environment`
// attribute is decoded and handed to the factory as a plain map, ready to be
// merged into every limactl invocation.
func TestProviderConfigureEnvironment(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		attrEnvironment: map[string]any{testEnvKey: testEnvValue, "BAZ": "qux"},
	}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	want := map[string]string{testEnvKey: testEnvValue, "BAZ": "qux"}
	if !maps.Equal(gotInput.Environment, want) {
		t.Errorf("factory Environment = %v, want %v", gotInput.Environment, want)
	}
}

// TestProviderConfigureEnvironmentUnset verifies an unset `environment`
// attribute yields a nil map (no environment injected).
func TestProviderConfigureEnvironmentUnset(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{}), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if gotInput.Environment != nil {
		t.Errorf("factory Environment = %v, want nil (unset)", gotInput.Environment)
	}
}

func TestProviderConfigureInvalidEnvTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.
	for _, key := range providerEnvKeys() {
		t.Setenv(key, "")
	}

	t.Setenv(envTimeoutSeconds, "abc")

	called := false
	prov := limaProvider.New(func(_ limaProvider.FactoryInput) (*limaProvider.Client, error) {
		called = true

		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{}), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Configure() expected error diagnostic for malformed env timeout, got none")
	}

	if called {
		t.Error("factory must not be called for invalid env values")
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Summary() == testSummaryInvalidConfig &&
			strings.Contains(d.Detail(), envTimeoutSeconds)
	}) {
		t.Errorf("diagnostics = %v, want one naming %q", resp.Diagnostics, envTimeoutSeconds)
	}
}

func TestProviderConfigureNegativeEnvStartTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.
	for _, key := range providerEnvKeys() {
		t.Setenv(key, "")
	}

	t.Setenv(envStartTimeoutSeconds, "-5")

	prov := limaProvider.New(func(_ limaProvider.FactoryInput) (*limaProvider.Client, error) {
		return emptyClient(), nil
	}, "0.1.0")

	resp := &provider.ConfigureResponse{}
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{}), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Configure() expected error diagnostic for negative env timeout, got none")
	}

	if !slices.ContainsFunc(resp.Diagnostics, func(d diag.Diagnostic) bool {
		return d.Summary() == testSummaryInvalidConfig &&
			strings.Contains(d.Detail(), envStartTimeoutSeconds)
	}) {
		t.Errorf("diagnostics = %v, want one naming %q", resp.Diagnostics, envStartTimeoutSeconds)
	}
}
