// Package disk implements the lima_disk resource and datasource for the OpenTofu Lima provider.
package disk

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/motim/terraform-provider-lima/internal/lima"
)

var _ datasource.DataSource = (*DataSource)(nil)

// DataSource implements the datasource.DataSource interface for lima_disk data.
type DataSource struct {
	lima.Client
}

// NewDataSource creates a new disk data source.
func NewDataSource(l lima.Client) *DataSource {
	return &DataSource{l}
}

// defaultTimeout is the default timeout duration for datasource operations.
const defaultTimeout = 5 * time.Minute

// Metadata implements datasource.DataSource.
func (d *DataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "lima_disk"
}

// Schema implements datasource.DataSource.
func (d *DataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description:         "Reads a Lima disk by name. Mirrors the `lima_disk` resource schema.",
		MarkdownDescription: "",
		DeprecationMessage:  "",
		Blocks:              nil,
		Attributes:          diskDataSourceAttributes(ctx),
	}
}

// diskDataSourceAttributes returns the attribute map for the disk data source.
func diskDataSourceAttributes(ctx context.Context) map[string]schema.Attribute {
	return map[string]schema.Attribute{
		lima.AttrName: schema.StringAttribute{
			Required:    true,
			Description: "Name of the Lima disk.",
		},
		"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
			Read: true,
		}),
		"size": schema.StringAttribute{
			Computed:    true,
			Description: "Disk size in IEC format (e.g. 50GiB).",
		},
		"size_bytes": schema.Int64Attribute{
			Computed:    true,
			Description: "Disk size in bytes.",
		},
		"format": schema.StringAttribute{
			Computed:    true,
			Description: "Disk format.",
		},
		"source_file": schema.StringAttribute{
			Optional:    true,
			Description: "Source file path used when importing a disk.",
		},
		lima.AttrDir: schema.StringAttribute{
			Computed:    true,
			Description: "Directory where lima.ctl stores the disk.",
		},
		"instance": schema.StringAttribute{
			Computed:    true,
			Description: "Instance using the disk, empty when standalone.",
		},
		"instance_dir": schema.StringAttribute{
			Computed:    true,
			Description: "Directory of the instance using the disk.",
		},
		"mount_point": schema.StringAttribute{
			Computed:    true,
			Description: "Mount point of the disk inside the instance.",
		},
		"fs_type": schema.StringAttribute{
			Computed:    true,
			Description: "Filesystem type of the mounted disk.",
		},
	}
}

func (d *DataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data Model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	// Apply datasource read timeout from framework.
	timeout, diags := data.Timeouts.Read(ctx, defaultTimeout)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	disk, err := d.ListDisk(ctx, data.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima disk",
			fmt.Sprintf("disk %q not found: %v", data.Name.ValueString(), err))

		return
	}

	data.ApplyDisk(disk)
	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}
