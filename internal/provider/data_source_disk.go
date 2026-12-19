package provider

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// diskDataSourceModel holds the Terraform-visible state of the lima_disk data
// source. It also decodes the configuration: name and host are the only inputs,
// the computed attributes are null there.
type diskDataSourceModel struct {
	Name         types.String `tfsdk:"name"`
	Host         types.String `tfsdk:"host"`
	Size         types.String `tfsdk:"size"`
	Format       types.String `tfsdk:"format"`
	ActualFormat types.String `tfsdk:"actual_format"`
	Dir          types.String `tfsdk:"dir"`
	MountPoint   types.String `tfsdk:"mount_point"`
	FSType       types.String `tfsdk:"fs_type"`
	Instance     types.String `tfsdk:"instance"`
}

// diskDataSource implements the lima_disk data source.
type diskDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *diskDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_disk"
}

// Schema defines the disk attributes.
func (d *diskDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns a Lima disk by name.",
		Attributes: map[string]schema.Attribute{
			attrName: schema.StringAttribute{
				Required:    true,
				Description: "Disk name.",
			},
			attrHost: schema.StringAttribute{
				Optional:    true,
				Description: hostQueryDescription,
			},
			attrSize: schema.StringAttribute{
				Computed:    true,
				Description: "Disk size (e.g. `20GiB`).",
			},
			attrFormat: schema.StringAttribute{
				Computed:    true,
				Description: "Disk format.",
			},
			attrActualFormat: schema.StringAttribute{
				Computed:    true,
				Description: "Format actually stored by Lima.",
			},
			attrDir: schema.StringAttribute{
				Computed:    true,
				Description: "Disk directory.",
			},
			attrMountPoint: schema.StringAttribute{
				Computed:    true,
				Description: "Mount point, if any.",
			},
			attrFSType: schema.StringAttribute{
				Computed:    true,
				Description: "Filesystem type, if any.",
			},
			attrInstance: schema.StringAttribute{
				Computed:    true,
				Description: "Instance using the disk, if any.",
			},
		},
	}
}

// Configure receives the provider-configured client.
func (d *diskDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reads the named live disk.
func (d *diskDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if !requireConfiguredClient(d.client, &resp.Diagnostics) {
		return
	}

	var cfg diskDataSourceModel

	diags := req.Config.Get(ctx, &cfg)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveDataSourceHostServices(d.client, cfg.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	live, err := services.Disk.ListDisk(ctx, cfg.Name.ValueString())
	if err != nil {
		reportDiskReadError(err, &resp.Diagnostics)

		return
	}

	model := diskDataSourceFromDisk(live)
	model.Host = cfg.Host

	resp.State.Set(ctx, &model)
}

// diskDataSourceFromDisk builds the lima_disk data source model from a live
// disk. Host is a configuration input, filled by the caller.
func diskDataSourceFromDisk(disk domain.Disk) diskDataSourceModel {
	return diskDataSourceModel{
		Name:         types.StringValue(disk.Name),
		Host:         types.StringNull(),
		Size:         types.StringValue(helpers.FormatSize(disk.Size)),
		Format:       types.StringValue(string(disk.Format)),
		ActualFormat: types.StringValue(string(disk.Format)),
		Dir:          types.StringValue(disk.Dir),
		MountPoint:   types.StringValue(disk.MountPoint),
		FSType:       types.StringValue(disk.FSType),
		Instance:     types.StringValue(disk.Instance),
	}
}

// reportDiskReadError reports a ListDisk failure: a missing disk is a not-found
// diagnostic, any other failure keeps the caller's summary via serviceError.
func reportDiskReadError(err error, diags *diag.Diagnostics) {
	if errors.Is(err, domain.ErrDiskNotFound) {
		diags.AddError("Disk Not Found", err.Error())

		return
	}

	sum, detail := serviceError(err, "Unable to Read Disk")
	diags.AddError(sum, detail)
}
