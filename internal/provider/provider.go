// Package provider implements the terraform-plugin-framework provider for Lima.
package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Provider is the root terraform-plugin-framework provider implementation.
type Provider struct {
	factory ServiceFactory
	version string
}

// New returns a new Provider built with the given service factory. The
// factory is responsible for constructing the concrete domain services; it
// runs at Configure time from the provider configuration. The version
// reported by the provider is the given value ("dev" for development builds,
// the Makefile's VERSION for releases).
func New(factory ServiceFactory, version string) *Provider {
	if version == "" {
		version = "dev"
	}

	return &Provider{factory: factory, version: version}
}

// providerModel mirrors the provider configuration block. Plain strings and
// ints are not used here because optional attributes arrive as null values,
// which the framework cannot reflect into a plain int64/string target.
type providerModel struct {
	LimactlPath     types.String               `tfsdk:"limactl_path"`
	LimaHome        types.String               `tfsdk:"lima_home"`
	TimeoutSeconds  types.Int64                `tfsdk:"timeout_seconds"`
	StartTimeoutSec types.Int64                `tfsdk:"start_timeout_seconds"`
	DefaultTimeout  types.String               `tfsdk:"default_timeout"`
	NamePrefix      types.String               `tfsdk:"name_prefix"`
	SSHPath         types.String               `tfsdk:"ssh_path"`
	Environment     types.Map                  `tfsdk:"environment"`
	Hosts           map[string]hostConfigModel `tfsdk:"hosts"`
}

// hostConfigModel mirrors one hosts map value.
type hostConfigModel struct {
	Host         types.String `tfsdk:"host"`
	User         types.String `tfsdk:"user"`
	Port         types.Int64  `tfsdk:"port"`
	IdentityFile types.String `tfsdk:"identity_file"`
	LimactlPath  types.String `tfsdk:"limactl_path"`
	LimaHome     types.String `tfsdk:"lima_home"`
}

// Metadata returns implementation-specific metadata for the provider.
func (p *Provider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "lima"
	resp.Version = p.version
}

// Schema defines the optional provider configuration attributes.
func (p *Provider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Lima VMs, disks, and networks on one or more hosts — " +
			"the local machine plus any number of remote hosts reached over SSH.",
		Attributes: map[string]schema.Attribute{
			attrLimactlPath: schema.StringAttribute{
				Optional:    true,
				Description: "Path to the limactl binary. Defaults to `limactl` on PATH.",
			},
			attrLimaHome: schema.StringAttribute{
				Optional:    true,
				Description: "Lima home directory. Defaults to `$LIMA_HOME`, else `~/.lima`.",
			},
			attrTimeoutSecs: schema.Int64Attribute{
				Optional:    true,
				Description: "Timeout for each lima operation in seconds. Defaults to 1200.",
			},
			attrStartTimeoutSecs: schema.Int64Attribute{
				Optional:    true,
				Description: "Timeout for `limactl start` in seconds. Defaults to 300.",
			},
			attrDefaultTimeout: schema.StringAttribute{
				Optional: true,
				Description: "Overrides the timeout of every resource operation that does not set its " +
					"own `timeouts` block, as a Go duration such as `20m` or `1h30m`. When unset, each " +
					"operation uses its built-in default.",
			},
			attrNamePrefix: schema.StringAttribute{
				Optional: true,
				Description: "Prefix prepended to the `name` of every managed instance to form the real " +
					"Lima instance name; disk names are not prefixed. Defaults to an empty string. " +
					"Import IDs are always the real Lima instance name, prefix included.",
			},
			attrSSHPath: schema.StringAttribute{
				Optional:    true,
				Description: "Path to the ssh binary used for remote hosts. Defaults to `ssh`.",
			},
			attrEnvironment: schema.MapAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Extra environment variables merged into every limactl invocation. " +
					"Attributes and this map win over the inherited environment.",
			},
			attrHosts: hostsAttribute(),
		},
	}
}

// hostsAttribute returns the `hosts` provider attribute: remote hosts managed
// over SSH, keyed by host name and referenced by resource `host` attributes.
func hostsAttribute() schema.MapNestedAttribute {
	return schema.MapNestedAttribute{
		Optional: true,
		Description: "Remote hosts managed over SSH, keyed by host name (referenced by resource `host` attributes). " +
			"The implicit local host needs no entry. " +
			"Each value: host (required), user, port, identity_file, limactl_path, lima_home.",
		NestedObject: schema.NestedAttributeObject{
			Attributes: map[string]schema.Attribute{
				attrHost: schema.StringAttribute{
					Required:    true,
					Description: "Hostname or `user@host`.",
				},
				attrUser: schema.StringAttribute{
					Optional:    true,
					Description: "SSH user, overriding the ssh configuration.",
				},
				attrPort: schema.Int64Attribute{
					Optional:    true,
					Description: "SSH port. Defaults to 22.",
				},
				attrIdentityFile: schema.StringAttribute{
					Optional:    true,
					Description: "SSH identity file (`ssh -i`).",
				},
				attrLimactlPath: schema.StringAttribute{
					Optional:    true,
					Description: "Fixed remote limactl path; omit for auto-discovery.",
				},
				attrLimaHome: schema.StringAttribute{
					Optional:    true,
					Description: "Remote LIMA_HOME. Defaults to `~/.lima` on the remote.",
				},
			},
		},
	}
}

// Configure builds the lima client from the provider configuration.
func (p *Provider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	if p.factory == nil {
		resp.Diagnostics.AddError(
			"Unable to Configure the Lima Provider",
			"No service factory was provided at startup.",
		)

		return
	}

	var model providerModel

	diags := req.Config.Get(ctx, &model)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	hosts, err := validateHosts(&model)
	if err != nil {
		resp.Diagnostics.AddError(summaryInvalidProviderConfig, err.Error())

		return
	}

	// Attributes win over environment fallbacks; empty env values count as
	// unset (see envconfig.go).
	limactlPath, limaHome, sshPath := resolveProviderStrings(model)

	timeout, startTimeout, providerDefault, err := resolveTimeouts(model)
	if err != nil {
		resp.Diagnostics.AddError(summaryInvalidProviderConfig, err.Error())

		return
	}

	namePrefix, err := resolveNamePrefix(model)
	if err != nil {
		resp.Diagnostics.AddError(summaryInvalidProviderConfig, err.Error())

		return
	}

	client, err := p.factory(FactoryInput{
		LimactlPath:    limactlPath,
		LimaHome:       limaHome,
		Timeout:        timeout,
		StartTimeout:   startTimeout,
		DefaultTimeout: providerDefault,
		SSHPath:        sshPath,
		Environment:    stringMapFromMap(model.Environment),
		Hosts:          hosts,
		NamePrefix:     namePrefix,
	})
	if err != nil {
		resp.Diagnostics.AddError("Unable to Configure the Lima Provider", err.Error())

		return
	}

	resp.ResourceData = client
	resp.DataSourceData = client
}

// Resources returns the resource factories supported by the provider.
func (p *Provider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource {
			return &instanceResource{client: nil}
		},
		func() resource.Resource {
			return &diskResource{client: nil}
		},
		func() resource.Resource {
			return &networkResource{client: nil}
		},
		func() resource.Resource {
			return &snapshotResource{client: nil}
		},
	}
}

// DataSources returns the data source factories supported by the provider.
func (p *Provider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource {
			return &hostDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &instancesDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &disksDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &networksDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &hostsDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &templatesDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &instanceDataSource{client: nil}
		},
		func() datasource.DataSource {
			return &diskDataSource{client: nil}
		},
	}
}

// extractClient pulls the *Client out of the framework's ProviderData.
//
// ProviderData is unset when the framework validates resource or data source
// config during a validate-only flow without first calling the provider's
// Configure RPC, so a nil ProviderData is not an error — the handlers reject
// the missing service when one is actually needed. A non-nil ProviderData of
// the wrong type is still a misconfiguration and fails loudly. summary is the
// diagnostic summary; subject is the sentence-case name used in the detail.
func extractClient(providerData any, diags *diag.Diagnostics, summary, subject string) *Client {
	if providerData == nil {
		return nil
	}

	client, ok := providerData.(*Client)
	if !ok {
		diags.AddError(summary,
			fmt.Sprintf("%s expected *provider.Client, got %T", subject, providerData))

		return nil
	}

	return client
}

// resourceClient extracts the Client from a resource's Configure request.
func resourceClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *Client {
	return extractClient(req.ProviderData, &resp.Diagnostics,
		"Unexpected Resource Provider Data", "Resource")
}

// dataSourceClient extracts the Client from a data source's Configure request.
func dataSourceClient(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) *Client {
	return extractClient(req.ProviderData, &resp.Diagnostics,
		"Unexpected Data Source Provider Data", "Data source")
}
