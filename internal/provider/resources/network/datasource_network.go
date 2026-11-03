// Package network implements the lima_network resource and datasource for the OpenTofu Lima provider.
package network

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

var _ datasource.DataSource = (*DataSource)(nil)

// DataSource implements the datasource.DataSource interface for lima_network data.
type DataSource struct {
	lima.Client
}

// NewDataSource creates a new network data source.
func NewDataSource(l lima.Client) *DataSource {
	return &DataSource{l}
}

// Metadata implements datasource.DataSource.
func (d *DataSource) Metadata(_ context.Context,
	_ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "lima_network"
}

// Schema implements datasource.DataSource.
func (d *DataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Reads a Lima network by name. Mirrors the `lima_network` resource schema.",
		MarkdownDescription: "",
		DeprecationMessage:  "",
		Blocks:              nil,
		Attributes:          networkDataSourceAttributes(),
	}
}

// networkDataSourceAttributes returns the attribute map for the network data source.
func networkDataSourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		lima.AttrName: schema.StringAttribute{
			Required:            true,
			Description:         "Name of the Lima network.",
			CustomType:          nil,
			Optional:            false,
			Computed:            false,
			Sensitive:           false,
			MarkdownDescription: "",
			DeprecationMessage:  "",
			Validators:          nil,
		},
		"mode": schema.StringAttribute{
			Computed:            true,
			Description:         "Network mode.",
			CustomType:          nil,
			Required:            false,
			Optional:            false,
			Sensitive:           false,
			MarkdownDescription: "",
			DeprecationMessage:  "",
			Validators:          nil,
		},
		"gateway": schema.StringAttribute{
			Computed:            true,
			Description:         "Gateway in CIDR notation.",
			CustomType:          nil,
			Required:            false,
			Optional:            false,
			Sensitive:           false,
			MarkdownDescription: "",
			DeprecationMessage:  "",
			Validators:          nil,
		},
		"interface": schema.StringAttribute{
			Optional:            true,
			Description:         "Host interface for bridged mode.",
			CustomType:          nil,
			Required:            false,
			Computed:            false,
			Sensitive:           false,
			MarkdownDescription: "",
			DeprecationMessage:  "",
			Validators:          nil,
		},
		"netmask": schema.StringAttribute{
			Computed:            true,
			Description:         "Netmask derived from the gateway.",
			CustomType:          nil,
			Required:            false,
			Optional:            false,
			Sensitive:           false,
			MarkdownDescription: "",
			DeprecationMessage:  "",
			Validators:          nil,
		},
	}
}

func (d *DataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data Model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	net, err := d.ListNetwork(ctx, data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima network",
			fmt.Sprintf("network %q not found: %v", data.Name.ValueString(), err))

		return
	}

	data.ApplyNetwork(net)
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
