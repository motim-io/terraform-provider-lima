package instance

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// Constants for inspect datasource attribute names and descriptions.
const (
	inspectAttrName        = "name"
	inspectAttrHostname    = "hostname"
	inspectAttrStatus      = "status"
	inspectAttrDir         = "dir"
	inspectAttrVMType      = "vm_type"
	inspectAttrArch        = "arch"
	inspectAttrCPUs        = "cpus"
	inspectAttrDisk        = "disk"
	inspectAttrMemory      = "memory"
	inspectAttrSSHAddress  = "ssh_address"
	inspectAttrLimaVersion = "lima_version"
	inspectAttrMessage     = "message"
	inspectAttrProtected   = "protected"

	inspectDescName        = "Instance name."
	inspectDescHostname    = "Guest hostname."
	inspectDescStatus      = "Instance status."
	inspectDescDir         = "Lima directory for this instance."
	inspectDescVMType      = "Virtual machine type."
	inspectDescArch        = "Machine architecture."
	inspectDescCPUs        = "Number of CPUs."
	inspectDescDisk        = "Primary disk size in GiB."
	inspectDescMemory      = "Memory in GiB."
	inspectDescSSHAddress  = "SSH address on the host."
	inspectDescLimaVersion = "Lima version."
	inspectDescMessage     = "Last instance message."
	inspectDescProtected   = "Whether the instance is protected."
)

var _ datasource.DataSource = (*InspectDataSource)(nil)

// InspectDataSource implements the datasource.DataSource for listing all Lima instances.
type InspectDataSource struct {
	lima.Client
}

// NewInspectDataSource creates a new instances data source.
func NewInspectDataSource(l lima.Client) *InspectDataSource {
	return &InspectDataSource{l}
}

// Metadata implements datasource.DataSource.
func (d *InspectDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest,
	resp *datasource.MetadataResponse,
) {
	resp.TypeName = "lima_instances"
}

// Schema implements datasource.DataSource.
func (d *InspectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest,
	resp *datasource.SchemaResponse,
) {
	resp.Schema = schema.Schema{
		Description: "Reads every Lima instance in `LIMA_HOME`, whether or not Terraform manages them.",
		Attributes: map[string]schema.Attribute{
			"instances": schema.ListNestedAttribute{
				Computed:    true,
				Description: "Every instance Lima reports, in the order `limactl list` returns them.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: inspectInstanceAttributes(),
				},
			},
		},
	}
}

func (d *InspectDataSource) Read(ctx context.Context, req datasource.ReadRequest,
	resp *datasource.ReadResponse,
) {
	var data InspectModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	instances, err := d.ListAllInstances(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list Lima instances",
			fmt.Sprintf("running `limactl list` failed: %v", err))

		return
	}

	data.Instances = make([]InspectInstanceModel, 0, len(instances))
	for _, inst := range instances {
		data.Instances = append(data.Instances, InspectInstanceModel{
			Name:        types.StringValue(inst.Name),
			Hostname:    types.StringValue(inst.Hostname),
			Status:      types.StringValue(inst.Status),
			Dir:         types.StringValue(inst.Dir),
			VMType:      types.StringValue(string(inst.VMType)),
			Arch:        types.StringValue(string(inst.Arch)),
			CPUs:        types.Int32Value(safeInt32(inst.CPUs)),
			Disk:        types.Float64Value(float64(inst.Disk)),
			Memory:      types.Float64Value(float64(inst.Memory)),
			SSHAddress:  types.StringValue(inst.SSHAddress),
			LimaVersion: types.StringValue(inst.LimaVersion),
			Message:     types.StringValue(inst.Message),
			Protected:   types.BoolValue(inst.Protected),
		})
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, data)...)
}

// inspectInstanceAttributes returns the observed attributes for a single instance.
func inspectInstanceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		inspectAttrName: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescName,
		},
		inspectAttrHostname: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescHostname,
		},
		inspectAttrStatus: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescStatus,
		},
		inspectAttrDir: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescDir,
		},
		inspectAttrVMType: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescVMType,
		},
		inspectAttrArch: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescArch,
		},
		inspectAttrCPUs: schema.Int32Attribute{
			Computed:    true,
			Description: inspectDescCPUs,
		},
		inspectAttrDisk: schema.Float64Attribute{
			Computed:    true,
			Description: inspectDescDisk,
		},
		inspectAttrMemory: schema.Float64Attribute{
			Computed:    true,
			Description: inspectDescMemory,
		},
		inspectAttrSSHAddress: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescSSHAddress,
		},
		inspectAttrLimaVersion: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescLimaVersion,
		},
		inspectAttrMessage: schema.StringAttribute{
			Computed:    true,
			Description: inspectDescMessage,
		},
		inspectAttrProtected: schema.BoolAttribute{
			Computed:    true,
			Description: inspectDescProtected,
		},
	}
}

// InspectModel represents the terraform state for the instances datasource.
type InspectModel struct {
	Instances []InspectInstanceModel `tfsdk:"instances"`
}

// InspectInstanceModel represents a single instance in the instances list.
type InspectInstanceModel struct {
	Name        types.String  `tfsdk:"name"`
	Hostname    types.String  `tfsdk:"hostname"`
	Status      types.String  `tfsdk:"status"`
	Dir         types.String  `tfsdk:"dir"`
	VMType      types.String  `tfsdk:"vm_type"`
	Arch        types.String  `tfsdk:"arch"`
	CPUs        types.Int32   `tfsdk:"cpus"`
	Disk        types.Float64 `tfsdk:"disk"`
	Memory      types.Float64 `tfsdk:"memory"`
	SSHAddress  types.String  `tfsdk:"ssh_address"`
	LimaVersion types.String  `tfsdk:"lima_version"`
	Message     types.String  `tfsdk:"message"`
	Protected   types.Bool    `tfsdk:"protected"`
}
