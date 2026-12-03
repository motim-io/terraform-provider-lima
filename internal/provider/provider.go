// Package provider implements the terraform-plugin-framework provider for Lima.
package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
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
	LimactlPath     types.String `tfsdk:"limactl_path"`
	LimaHome        types.String `tfsdk:"lima_home"`
	TimeoutSeconds  types.Int64  `tfsdk:"timeout_seconds"`
	StartTimeoutSec types.Int64  `tfsdk:"start_timeout_seconds"`
}

// Metadata returns implementation-specific metadata for the provider.
func (p *Provider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "lima"
	resp.Version = p.version
}

// Schema defines the optional provider configuration attributes.
func (p *Provider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Lima VMs, disks, and networks on the local host.",
		Attributes: map[string]schema.Attribute{
			attrLimactlPath: schema.StringAttribute{
				Optional:    true,
				Description: "Path to the limactl binary. Defaults to `limactl` on PATH.",
			},
			attrLimaHome: schema.StringAttribute{
				Optional:    true,
				Description: "Lima home directory. Defaults to `~/.lima`.",
			},
			attrTimeoutSecs: schema.Int64Attribute{
				Optional:    true,
				Description: "Timeout for each lima operation in seconds. Defaults to 1200.",
			},
			attrStartTimeoutSecs: schema.Int64Attribute{
				Optional:    true,
				Description: "Timeout for `limactl start` in seconds. Defaults to 300.",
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

	timeout := defaultTimeout
	if model.TimeoutSeconds.ValueInt64() > 0 {
		timeout = time.Duration(model.TimeoutSeconds.ValueInt64()) * time.Second
	}

	startTimeout := defaultStartTimeout
	if model.StartTimeoutSec.ValueInt64() > 0 {
		startTimeout = time.Duration(model.StartTimeoutSec.ValueInt64()) * time.Second
	}

	client, err := p.factory(model.LimactlPath.ValueString(), model.LimaHome.ValueString(), timeout, startTimeout)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Configure the Lima Provider",
			err.Error(),
		)

		return
	}

	resp.ResourceData = client
	resp.DataSourceData = client
}

// Resources returns the resource factories supported by the provider.
func (p *Provider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		func() resource.Resource {
			return &instanceResource{service: nil}
		},
		func() resource.Resource {
			return &diskResource{service: nil}
		},
		func() resource.Resource {
			return &networkResource{service: nil}
		},
	}
}

// DataSources returns the data source factories supported by the provider.
func (p *Provider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		func() datasource.DataSource {
			return &hostDataSource{service: nil}
		},
		func() datasource.DataSource {
			return &instancesDataSource{service: nil}
		},
		func() datasource.DataSource {
			return &disksDataSource{service: nil}
		},
		func() datasource.DataSource {
			return &networksDataSource{service: nil}
		},
	}
}

// resourceClient extracts the Client from a resource's Configure request.
func resourceClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *Client {
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Provider Data",
			fmt.Sprintf("Resource expected *provider.Client, got %T", req.ProviderData),
		)

		return nil
	}

	return client
}

// dataSourceClient extracts the Client from a data source's Configure request.
func dataSourceClient(req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) *Client {
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Provider Data",
			fmt.Sprintf("Data source expected *provider.Client, got %T", req.ProviderData),
		)

		return nil
	}

	return client
}
