// Package provider implements the OpenTofu provider for Lima virtual machines, networks and disks.
package provider

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
	"github.com/motim/terraform-provider-lima/internal/provider/resources/disk"
	"github.com/motim/terraform-provider-lima/internal/provider/resources/host"
	"github.com/motim/terraform-provider-lima/internal/provider/resources/instance"
	"github.com/motim/terraform-provider-lima/internal/provider/resources/network"
)

var _ provider.Provider = (*limaProvider)(nil)

// limaProvider is the OpenTofu provider for Lima virtual machines.
type limaProvider struct {
	version string
	//exhaustruct:optional
	client lima.ResourceClient
}

type providerModel struct {
	LimactlPath    types.String `tfsdk:"limactl_path"`
	Home           types.String `tfsdk:"home"`
	NamePrefix     types.String `tfsdk:"name_prefix"`
	Environment    types.Map    `tfsdk:"environment"`
	DefaultTimeout types.String `tfsdk:"default_timeout"`
}

// New returns a constructor function that creates a new Lima provider instance.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &limaProvider{version: version}
	}
}

func (p *limaProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "lima"
	resp.Version = p.version
}

func (p *limaProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Manage Lima virtual machines, networks and disks on macOS hosts via the Limactl CLI.",
		MarkdownDescription: "",
		DeprecationMessage:  "",
		Blocks:              nil,
		Attributes: map[string]schema.Attribute{
			"limactl_path": schema.StringAttribute{
				Optional:            true,
				Description:         "Path to the limactl binary. Defaults to `limactl` resolved from PATH.",
				CustomType:          nil,
				Required:            false,
				Sensitive:           false,
				MarkdownDescription: "",
				DeprecationMessage:  "",
				Validators:          nil,
			},
			"home": schema.StringAttribute{
				Optional:    true,
				Description: "Value to pass to Lima as `LIMA_HOME`. Defaults to Lima's default (`~/.lima`).",
			},
			"name_prefix": schema.StringAttribute{
				Optional:    true,
				Description: "Prefix applied to the `name` of every managed instance to form the real Lima instance name.",
			},
			"environment": schema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Additional environment variables for every `limactl` invocation.",
			},
			"default_timeout": schema.StringAttribute{
				Optional: true,
				Description: "Overrides the timeout of every operation that does not set its own, " +
					"as a Go duration (e.g. `20m`, `1h30m`). Must be followed by a valid unit " +
					"(s, m, h).",
				Validators: []validator.String{durationValidator{}},
			},
		},
	}
}

func (p *limaProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)

	if resp.Diagnostics.HasError() {
		return
	}

	p.validateProviderConfig(&config, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	binaryPath := config.LimactlPath.ValueString()
	if binaryPath == "" {
		binaryPath = lima.DefaultLimactlPath
	}

	home := resolveString(config.Home, "LIMA_HOME")
	namePrefix := resolveString(config.NamePrefix, "LIMA_PROVIDER_NAME_PREFIX")

	environment, diags := parseEnvironment(ctx, config.Environment)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	defaultTimeout := resolveString(config.DefaultTimeout, "LIMA_PROVIDER_DEFAULT_TIMEOUT")

	p.validateNamePrefix(namePrefix, resp)
	p.validateDefaultTimeout(defaultTimeout, resp)

	if resp.Diagnostics.HasError() {
		return
	}

	client := lima.Ctl{
		Path:           binaryPath,
		Home:           home,
		Environment:    environment,
		NamePrefix:     namePrefix,
		DefaultTimeout: defaultTimeout,
		Mutex:          lima.NewKeyedMutex(),
	}
	resp.ResourceData = client

	versionWarning, versionErr := client.CheckVersion(ctx)
	if versionErr != nil {
		resp.Diagnostics.AddError("Limactl version check failed", versionErr.Error())

		return
	}

	if versionWarning != "" {
		resp.Diagnostics.AddWarning("Limactl version untested", versionWarning)
	}

	p.client = client
}

// resolveString returns the HCL value if set, falling back to env var.
func resolveString(v types.String, envVar string) string {
	if !v.IsNull() && !v.IsUnknown() {
		return v.ValueString()
	}

	return os.Getenv(envVar)
}

// parseEnvironment extracts the environment map from provider config.
func parseEnvironment(ctx context.Context, env types.Map) (map[string]string, diag.Diagnostics) {
	if env.IsNull() || env.IsUnknown() {
		return nil, nil
	}

	var (
		diags diag.Diagnostics
		raw   map[string]types.String
	)
	diags.Append(env.ElementsAs(ctx, &raw, false)...)

	environment := make(map[string]string, len(raw))
	for k, v := range raw {
		if !v.IsNull() && !v.IsUnknown() {
			environment[k] = v.ValueString()
		}
	}

	return environment, diags
}

func (p *limaProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource { return instance.NewResource(p.client) },
		func() resource.Resource { return network.NewResource(p.client) },
		func() resource.Resource { return disk.NewResource(p.client) },
	}
}

func (p *limaProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource { return instance.NewDataSource(p.client) },
		func() datasource.DataSource { return host.NewDataSource(p.client) },
		func() datasource.DataSource { return instance.NewInspectDataSource(p.client) },
		func() datasource.DataSource { return network.NewDataSource(p.client) },
		func() datasource.DataSource { return disk.NewDataSource(p.client) },
	}
}

// durationValidator validates that a string is a valid Go duration.
type durationValidator struct{}

func (v durationValidator) Description(_ context.Context) string {
	return "must be a valid Go duration such as \"20m\" or \"1h30m\""
}

func (v durationValidator) MarkdownDescription(_ context.Context) string {
	return "must be a valid Go duration such as \"20m\" or \"1h30m\""
}

func (v durationValidator) ValidateString(_ context.Context, req validator.StringRequest,
	resp *validator.StringResponse,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	duration, err := time.ParseDuration(req.ConfigValue.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid duration",
			fmt.Sprintf("%q is not a valid Go duration. Use a value such as \"20m\", \"1h\" or \"90s\".",
				req.ConfigValue.ValueString()))

		return
	}

	if duration <= 0 {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid duration",
			fmt.Sprintf("%q must be greater than zero.", req.ConfigValue.ValueString()))
	}
}

// parseDuration parses a Go duration string. Returns 0 if empty or invalid.
func parseDuration(s string) time.Duration {
	duration, err := time.ParseDuration(s)
	if err != nil {
		return 0
	}

	return duration
}

// validateProviderConfig checks for unknown provider configuration values.
func (p *limaProvider) validateProviderConfig(config *providerModel, resp *provider.ConfigureResponse) {
	for name, attr := range map[string]types.String{
		"limactl_path":    config.LimactlPath,
		"home":            config.Home,
		"default_timeout": config.DefaultTimeout,
		"name_prefix":     config.NamePrefix,
	} {
		if attr.IsUnknown() {
			resp.Diagnostics.AddAttributeError(
				path.Root(name),
				"Unknown provider configuration value",
				fmt.Sprintf("The provider cannot be configured because %q is not known until apply. "+
					"Provider configuration must not depend on values produced by other resources. "+
					"Set %q to a literal value, or supply it through an environment variable.", name, name),
			)
		}
	}
}

// validateNamePrefix checks that name_prefix satisfies Lima identifier constraints.
func (p *limaProvider) validateNamePrefix(namePrefix string, resp *provider.ConfigureResponse) {
	if namePrefix != "" {
		err := helpers.ValidateIdentifier(namePrefix)
		if err != nil {
			resp.Diagnostics.AddAttributeError(
				path.Root("name_prefix"),
				"Invalid name_prefix",
				fmt.Sprintf("%q cannot be used as an instance name prefix: %s", namePrefix, err),
			)
		}
	}
}

// validateDefaultTimeout checks that default_timeout is a valid positive duration.
func (p *limaProvider) validateDefaultTimeout(defaultTimeout string, resp *provider.ConfigureResponse) {
	if defaultTimeout != "" {
		duration := parseDuration(defaultTimeout)
		if duration <= 0 {
			resp.Diagnostics.AddAttributeError(
				path.Root("default_timeout"),
				"Invalid default_timeout",
				fmt.Sprintf("%q is not a valid Go duration. Use a value such as \"20m\", \"1h\" or \"90s\".", defaultTimeout),
			)
		}
	}
}
