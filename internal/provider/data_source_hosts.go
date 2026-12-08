package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// hostsModel holds the Terraform-visible state of the lima_hosts data source.
type hostsModel struct {
	Names       types.List `tfsdk:"names"`
	RemoteNames types.List `tfsdk:"remote_names"`
}

// hostsDataSource implements the lima_hosts data source: the hosts declared
// in the provider configuration, for driving for_each without hardcoded names.
type hostsDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *hostsDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_hosts"
}

// Schema defines the hosts attributes.
func (d *hostsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns the host names configured in the provider, for driving " +
			"`for_each` across hosts without hardcoded names.",
		Attributes: map[string]schema.Attribute{
			attrNames: schema.ListAttribute{
				Computed:    true,
				Description: "All host names, including the implicit local host.",
				ElementType: types.StringType,
			},
			attrRemoteNames: schema.ListAttribute{
				Computed:    true,
				Description: "Declared remote host names only.",
				ElementType: types.StringType,
			},
		},
	}
}

// Configure receives the provider-configured client.
func (d *hostsDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reports the configured host names. It performs no service calls and
// needs no SSH: the names come from the provider configuration alone.
func (d *hostsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var model hostsModel

	model.Names = types.ListValueMust(types.StringType, stringListValues(d.client.AllNames()))
	model.RemoteNames = types.ListValueMust(types.StringType, stringListValues(d.client.RemoteNames()))

	resp.State.Set(ctx, &model)
}

// stringListValues converts host names to Terraform string attribute values.
func stringListValues(names []string) []attr.Value {
	values := make([]attr.Value, 0, len(names))
	for _, name := range names {
		values = append(values, types.StringValue(name))
	}

	return values
}
