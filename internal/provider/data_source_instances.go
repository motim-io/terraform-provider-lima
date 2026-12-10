package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// instanceOutputModel holds one instance in the lima_instances data source.
type instanceOutputModel struct {
	Name          string      `tfsdk:"name"`
	Status        string      `tfsdk:"status"`
	Errors        []string    `tfsdk:"errors"`
	Hostname      string      `tfsdk:"hostname"`
	Dir           string      `tfsdk:"dir"`
	Arch          string      `tfsdk:"arch"`
	VMType        string      `tfsdk:"vm_type"`
	CPUs          int         `tfsdk:"cpus"`
	Memory        int64       `tfsdk:"memory"`
	Disk          int64       `tfsdk:"disk"`
	SSHAddress    string      `tfsdk:"ssh_address"`
	SSHConfigFile string      `tfsdk:"ssh_config_file"`
	SSHLocalPort  types.Int64 `tfsdk:"ssh_local_port"`
	SSHUser       string      `tfsdk:"ssh_user"`
	LimaVersion   string      `tfsdk:"lima_version"`
	Protected     bool        `tfsdk:"protected"`
	Message       string      `tfsdk:"message"`
}

// instancesModel holds the state of the lima_instances data source.
type instancesModel struct {
	Instances []instanceOutputModel `tfsdk:"instances"`
	Count     int                   `tfsdk:"total_count"`
	Host      types.String          `tfsdk:"host"`
}

// instancesConfigModel decodes the lima_instances data source configuration;
// only Host drives host resolution.
type instancesConfigModel struct {
	Count     types.Int64  `tfsdk:"total_count"`
	Instances types.List   `tfsdk:"instances"`
	Host      types.String `tfsdk:"host"`
}

// instancesDataSource implements the lima_instances data source.
type instancesDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *instancesDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_instances"
}

// Schema defines the instances attributes.
func (d *instancesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns the list of Lima instances on the host.",
		Attributes: map[string]schema.Attribute{
			attrHost: schema.StringAttribute{
				Optional:    true,
				Description: hostQueryDescription,
			},
			attrTotalCount: schema.Int64Attribute{
				Computed:    true,
				Description: "Number of instances on the host.",
			},
			attrInstances: schema.ListNestedAttribute{
				Computed:    true,
				Description: "Lima instances on the host.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: instancesSchemaAttributes(),
				},
			},
		},
	}
}

func instancesSchemaAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrName:   schema.StringAttribute{Computed: true, Description: "Instance name."},
		attrStatus: schema.StringAttribute{Computed: true, Description: "Current status."},
		attrErrors: schema.ListAttribute{
			Computed:    true,
			ElementType: types.StringType,
			Description: "Guest errors reported by Lima.",
		},
		attrHostname:      schema.StringAttribute{Computed: true, Description: "Instance hostname."},
		attrDir:           schema.StringAttribute{Computed: true, Description: "Instance directory."},
		attrArch:          schema.StringAttribute{Computed: true, Description: "Architecture."},
		attrVMType:        schema.StringAttribute{Computed: true, Description: "VM backend."},
		attrCPUs:          schema.Int64Attribute{Computed: true, Description: "Number of CPUs."},
		attrMemory:        schema.Int64Attribute{Computed: true, Description: "Memory in bytes."},
		attrDisk:          schema.Int64Attribute{Computed: true, Description: "Disk size in bytes."},
		attrSSHAddress:    schema.StringAttribute{Computed: true, Description: "SSH address."},
		attrSSHConfigFile: schema.StringAttribute{Computed: true, Description: "SSH config file."},
		attrSSHLocalPort:  schema.Int64Attribute{Computed: true, Description: "Local SSH port."},
		attrSSHUser:       schema.StringAttribute{Computed: true, Description: "Guest SSH user (config `user.name`)."},
		attrLimaVersion:   schema.StringAttribute{Computed: true, Description: "Lima version that created the instance."},
		attrProtected:     schema.BoolAttribute{Computed: true, Description: "Deletion protection flag."},
		attrMessage:       schema.StringAttribute{Computed: true, Description: "Lima message."},
	}
}

// Configure receives the provider-configured client.
func (d *instancesDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reads the live instance list.
func (d *instancesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if d.client == nil {
		resp.Diagnostics.AddError("Provider Not Configured", "The Lima provider was not configured.")

		return
	}

	var cfg instancesConfigModel

	diags := req.Config.Get(ctx, &cfg)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveDataSourceHostServices(d.client, cfg.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	instances, err := services.Instance.ListAllInstances(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to List Instances", err.Error())

		return
	}

	var model instancesModel

	model.Host = cfg.Host
	model.Count = len(instances)
	model.Instances = make([]instanceOutputModel, 0, len(instances))

	for _, inst := range instances {
		model.Instances = append(model.Instances, instanceOutputFromInstance(inst))
	}

	resp.State.Set(ctx, &model)
}

func instanceOutputFromInstance(inst domain.Instance) instanceOutputModel {
	// ssh_user comes from the defaulted config Lima reports with the
	// instance (config.user.name); an absent config leaves it empty.
	sshUser := ""

	if view, ok := parseConfigView(inst); ok && view.User != nil {
		sshUser = view.User.Name
	}

	// Preserve null like the resource does: an instance without a local SSH
	// port reports null, not 0.
	sshLocalPort := types.Int64Null()
	if inst.SSHLocalPort != nil {
		sshLocalPort = types.Int64Value(int64(*inst.SSHLocalPort))
	}

	return instanceOutputModel{
		Name:          inst.Name,
		Status:        inst.Status,
		Errors:        inst.Errors,
		Hostname:      inst.Hostname,
		Dir:           inst.Dir,
		Arch:          string(inst.Arch),
		VMType:        string(inst.Type),
		CPUs:          inst.CPUs,
		Memory:        inst.Memory,
		Disk:          inst.Disk,
		SSHAddress:    inst.SSHAddress,
		SSHConfigFile: inst.SSHConfigFile,
		SSHLocalPort:  sshLocalPort,
		Protected:     inst.Protected,
		Message:       inst.Message,
		SSHUser:       sshUser,
		LimaVersion:   inst.LimaVersion,
	}
}
