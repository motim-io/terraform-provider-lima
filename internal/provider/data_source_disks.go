package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// diskOutputModel holds one disk in the lima_disks data source.
type diskOutputModel struct {
	Name        string `tfsdk:"name"`
	Size        string `tfsdk:"size"`
	Format      string `tfsdk:"format"`
	Dir         string `tfsdk:"dir"`
	Instance    string `tfsdk:"instance"`
	InstanceDir string `tfsdk:"instance_dir"`
	MountPoint  string `tfsdk:"mount_point"`
	FSType      string `tfsdk:"fs_type"`
}

// disksModel holds the state of the lima_disks data source.
type disksModel struct {
	Disks []diskOutputModel `tfsdk:"disks"`
	Count int               `tfsdk:"total_count"`
	Host  types.String      `tfsdk:"host"`
}

// disksConfigModel decodes the lima_disks data source configuration; only Host
// drives host resolution.
type disksConfigModel struct {
	Count types.Int64  `tfsdk:"total_count"`
	Disks types.List   `tfsdk:"disks"`
	Host  types.String `tfsdk:"host"`
}

// disksDataSource implements the lima_disks data source.
type disksDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *disksDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_disks"
}

// Schema defines the disks attributes.
func (d *disksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns the list of Lima disks on the host.",
		Attributes: map[string]schema.Attribute{
			attrHost: schema.StringAttribute{
				Optional:    true,
				Description: hostQueryDescription,
			},
			attrTotalCount: schema.Int64Attribute{
				Computed:    true,
				Description: "Number of disks on the host.",
			},
			attrDisks: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Lima disks on the host.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						attrName:        schema.StringAttribute{Computed: true, Description: "Disk name."},
						attrSize:        schema.StringAttribute{Computed: true, Description: "Disk size (e.g. `20GiB`)."},
						attrFormat:      schema.StringAttribute{Computed: true, Description: "Disk format."},
						attrDir:         schema.StringAttribute{Computed: true, Description: "Disk directory."},
						attrInstance:    schema.StringAttribute{Computed: true, Description: "Instance using the disk, if any."},
						attrInstanceDir: schema.StringAttribute{Computed: true, Description: "Instance directory, if any."},
						attrMountPoint:  schema.StringAttribute{Computed: true, Description: "Mount point, if any."},
						attrFSType:      schema.StringAttribute{Computed: true, Description: "Filesystem type, if any."},
					},
				},
			},
		},
	}
}

// Configure receives the provider-configured client.
func (d *disksDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reads the live disk list.
func (d *disksDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var cfg disksConfigModel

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

	disks, err := services.Disk.ListAllDisks(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to List Disks", err.Error())

		return
	}

	var model disksModel

	model.Host = cfg.Host
	model.Count = len(disks)
	model.Disks = make([]diskOutputModel, 0, len(disks))

	for _, disk := range disks {
		model.Disks = append(model.Disks, diskOutputModel{
			Name:        disk.Name,
			Size:        helpers.FormatSize(disk.Size),
			Format:      string(disk.Format),
			Dir:         disk.Dir,
			Instance:    disk.Instance,
			InstanceDir: disk.InstanceDir,
			MountPoint:  disk.MountPoint,
			FSType:      disk.FSType,
		})
	}

	resp.State.Set(ctx, &model)
}
