package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// hostTemplateModel holds one template in the lima_host data source.
type hostTemplateModel struct {
	Name     string `tfsdk:"name"`
	Location string `tfsdk:"location"`
}

// hostModel holds the Terraform-visible state of the lima_host data source.
type hostModel struct {
	Version   string              `tfsdk:"version"`
	LimaHome  string              `tfsdk:"lima_home"`
	VMTypes   []string            `tfsdk:"vm_types"`
	HostOS    string              `tfsdk:"host_os"`
	HostArch  string              `tfsdk:"host_arch"`
	Templates []hostTemplateModel `tfsdk:"templates"`
	Host      types.String        `tfsdk:"host"`
}

// hostInfoConfigModel decodes the lima_host data source configuration; only Host
// drives host resolution.
type hostInfoConfigModel struct {
	Version   types.String `tfsdk:"version"`
	LimaHome  types.String `tfsdk:"lima_home"`
	VMTypes   types.List   `tfsdk:"vm_types"`
	HostOS    types.String `tfsdk:"host_os"`
	HostArch  types.String `tfsdk:"host_arch"`
	Templates types.List   `tfsdk:"templates"`
	Host      types.String `tfsdk:"host"`
}

// hostDataSource implements the lima_host data source.
type hostDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *hostDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_host"
}

// Schema defines the host attributes.
func (d *hostDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns host capabilities reported by `limactl info`.",
		Attributes: map[string]schema.Attribute{
			attrHost: schema.StringAttribute{
				Optional:    true,
				Description: hostQueryDescription,
			},
			attrVersion: schema.StringAttribute{
				Computed:    true,
				Description: "Lima version.",
			},
			attrLimaHome: schema.StringAttribute{
				Computed:    true,
				Description: "Lima home directory.",
			},
			attrVMTypes: schema.ListAttribute{
				Computed:    true,
				Description: "VM types supported by the host.",
				ElementType: types.StringType,
			},
			attrHostOS: schema.StringAttribute{
				Computed:    true,
				Description: "Host operating system.",
			},
			attrHostArch: schema.StringAttribute{
				Computed:    true,
				Description: "Host architecture.",
			},
			attrTemplates: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Lima templates available on the host.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						attrName: schema.StringAttribute{
							Computed:    true,
							Description: "Template name.",
						},
						attrLocation: schema.StringAttribute{
							Computed:    true,
							Description: "Template location.",
						},
					},
				},
			},
		},
	}
}

// Configure receives the provider-configured client.
func (d *hostDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reads host capabilities from limactl info.
func (d *hostDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var cfg hostInfoConfigModel

	diags := req.Config.Get(ctx, &cfg)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, err := d.client.ForHost(hostFromModel(cfg.Host))
	if err != nil {
		resp.Diagnostics.AddError("Invalid Host", unknownHostRemedy(err, false))

		return
	}

	info, err := services.Host.Info(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Host Info", err.Error())

		return
	}

	var model hostModel

	model.Host = cfg.Host
	model.Version = info.Version
	model.LimaHome = info.LimaHome
	model.HostOS = info.HostOS
	model.HostArch = info.HostArch

	model.VMTypes = info.VMTypes
	if model.VMTypes == nil {
		model.VMTypes = []string{}
	}

	model.Templates = make([]hostTemplateModel, 0, len(info.Templates))
	for _, tmpl := range info.Templates {
		model.Templates = append(model.Templates, hostTemplateModel{
			Name:     tmpl.Name,
			Location: tmpl.Location,
		})
	}

	resp.State.Set(ctx, &model)
}
