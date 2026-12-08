package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// networkOutputModel holds one network in the lima_networks data source.
type networkOutputModel struct {
	Name      string `tfsdk:"name"`
	Mode      string `tfsdk:"mode"`
	Gateway   string `tfsdk:"gateway"`
	Netmask   string `tfsdk:"netmask"`
	Interface string `tfsdk:"interface"`
}

// networksModel holds the state of the lima_networks data source.
type networksModel struct {
	Networks []networkOutputModel `tfsdk:"networks"`
	Count    int                  `tfsdk:"total_count"`
}

// networksDataSource implements the lima_networks data source.
type networksDataSource struct {
	service domain.NetworkService
}

// Metadata returns the full data source type name.
func (d *networksDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_networks"
}

// Schema defines the networks attributes.
func (d *networksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns the list of Lima networks on the host.",
		Attributes: map[string]schema.Attribute{
			attrTotalCount: schema.Int64Attribute{
				Computed:    true,
				Description: "Number of networks on the host.",
			},
			attrNetworks: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Lima networks on the host.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						attrName:      schema.StringAttribute{Computed: true, Description: "Network name."},
						attrMode:      schema.StringAttribute{Computed: true, Description: "Network mode."},
						attrGateway:   schema.StringAttribute{Computed: true, Description: "Gateway."},
						attrNetmask:   schema.StringAttribute{Computed: true, Description: "Netmask."},
						attrInterface: schema.StringAttribute{Computed: true, Description: "Interface."},
					},
				},
			},
		},
	}
}

// Configure receives the provider-configured client.
func (d *networksDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.service = client.Local.Network
}

// Read reads the live network list.
func (d *networksDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.service == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	networks, err := d.service.ListAllNetworks(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to List Networks", err.Error())

		return
	}

	var model networksModel

	model.Count = len(networks)
	model.Networks = make([]networkOutputModel, 0, len(networks))

	for _, net := range networks {
		model.Networks = append(model.Networks, networkOutputModel{
			Name:      net.Name,
			Mode:      string(net.Mode),
			Gateway:   net.Gateway,
			Netmask:   net.Netmask,
			Interface: net.Interface,
		})
	}

	resp.State.Set(ctx, &model)
}
