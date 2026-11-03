// Package host implements the lima_host datasource for the OpenTofu Lima provider.
package host

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

var _ datasource.DataSource = (*DataSource)(nil)

// DataSource implements the datasource.DataSource interface for lima.host data.
type DataSource struct {
	lima.Client
}

// NewDataSource creates a new host data source.
func NewDataSource(l lima.Client) *DataSource {
	return &DataSource{l}
}

// Metadata implements datasource.DataSource.
func (d *DataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "lima_host"
}

// Schema implements datasource.DataSource.
func (d *DataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reports the capabilities of the local Lima installation, as detected by `limactl info`.",
		Attributes: map[string]schema.Attribute{
			"lima_version": schema.StringAttribute{
				Computed:    true,
				Description: "Lima version reported by `limactl info`.",
			},
			"host_os": schema.StringAttribute{
				Computed:    true,
				Description: "Host operating system as Lima reports it (e.g. `darwin` or `linux`).",
			},
			"host_arch": schema.StringAttribute{
				Computed:    true,
				Description: "Host architecture as Lima reports it (e.g. `aarch64` or `x86_64`).",
			},
			"vm_types": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "VM backends this Lima build supports (e.g. `[\"qemu\", \"vz\", \"krunkit\"]`).",
			},
			"lima_home": schema.StringAttribute{
				Computed:    true,
				Description: "The `LIMA_HOME` Lima is using.",
			},
			"binary_path": schema.StringAttribute{
				Computed:    true,
				Description: "Absolute path to the `limactl` executable.",
			},
			"templates": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Names of templates available for `template:<name>`.",
			},
			"instance_names": schema.ListAttribute{
				Computed:    true,
				ElementType: types.StringType,
				Description: "Names of every instance currently present in `LIMA_HOME`.",
			},
		},
	}
}

func (d *DataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data Model
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	info, err := d.Info(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read Lima host info",
			fmt.Sprintf("running `limactl info` failed: %v", err))

		return
	}

	instances, instErr := d.ListAllInstances(ctx)
	if instErr != nil {
		resp.Diagnostics.AddError("Failed to list Lima instances",
			fmt.Sprintf("running `limactl list` failed: %v", instErr))

		return
	}

	data.LimaVersion = types.StringValue(info.Version)
	data.HostOS = types.StringValue(info.HostOS)
	data.HostArch = types.StringValue(info.HostArch)
	data.LimaHome = types.StringValue(info.LimaHome)

	vmTypes := make([]types.String, 0, len(info.VMTypes))
	for _, v := range info.VMTypes {
		vmTypes = append(vmTypes, types.StringValue(v))
	}

	data.VMTypes = vmTypes

	templates := info.TemplateNames()

	templateStrs := make([]types.String, 0, len(templates))
	for _, t := range templates {
		templateStrs = append(templateStrs, types.StringValue(t))
	}

	data.Templates = templateStrs

	names := make([]types.String, 0, len(instances))
	for _, i := range instances {
		names = append(names, types.StringValue(i.Name))
	}

	data.InstanceNames = names

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

// Model represents the terraform state for the host datasource.
type Model struct {
	LimaVersion   types.String   `tfsdk:"lima_version"`
	HostOS        types.String   `tfsdk:"host_os"`
	HostArch      types.String   `tfsdk:"host_arch"`
	VMTypes       []types.String `tfsdk:"vm_types"`
	LimaHome      types.String   `tfsdk:"lima_home"`
	BinaryPath    types.String   `tfsdk:"binary_path"`
	Templates     []types.String `tfsdk:"templates"`
	InstanceNames []types.String `tfsdk:"instance_names"`
}
