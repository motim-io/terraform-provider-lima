package provider

import (
	"context"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// instanceDataSourceModel holds the Terraform-visible state of the lima_instance
// data source. It also decodes the configuration: name and host are the only
// inputs, the computed attributes are null there.
type instanceDataSourceModel struct {
	Name          types.String `tfsdk:"name"`
	Host          types.String `tfsdk:"host"`
	Status        types.String `tfsdk:"status"`
	CPUs          types.Int64  `tfsdk:"cpus"`
	Memory        types.Int64  `tfsdk:"memory"`
	Disk          types.Int64  `tfsdk:"disk"`
	VMType        types.String `tfsdk:"vm_type"`
	Arch          types.String `tfsdk:"arch"`
	SSHAddress    types.String `tfsdk:"ssh_address"`
	SSHConfigFile types.String `tfsdk:"ssh_config_file"`
	SSHLocalPort  types.Int64  `tfsdk:"ssh_local_port"`
	SSHUser       types.String `tfsdk:"ssh_user"`
	LimaVersion   types.String `tfsdk:"lima_version"`
	Hostname      types.String `tfsdk:"hostname"`
	Dir           types.String `tfsdk:"dir"`
	Protected     types.Bool   `tfsdk:"protected"`
}

// instanceDataSource implements the lima_instance data source.
type instanceDataSource struct {
	client *Client
}

// Metadata returns the full data source type name.
func (d *instanceDataSource) Metadata(
	_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse,
) {
	resp.TypeName = req.ProviderTypeName + "_instance"
}

// Schema defines the instance attributes.
func (d *instanceDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Returns a Lima instance by name.",
		Attributes:          instanceDataSourceAttributes(),
	}
}

// Configure receives the provider-configured client.
func (d *instanceDataSource) Configure(
	_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse,
) {
	client := dataSourceClient(req, resp)
	if client == nil {
		return
	}

	d.client = client
}

// Read reads the named live instance.
func (d *instanceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	if !requireConfiguredClient(d.client, &resp.Diagnostics) {
		return
	}

	var cfg instanceDataSourceModel

	diags := req.Config.Get(ctx, &cfg)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	services, ok := resolveDataSourceHostServices(d.client, cfg.Host, &resp.Diagnostics)
	if !ok {
		return
	}

	inst, err := services.Instance.ListInstance(ctx, cfg.Name.ValueString())
	if err != nil {
		reportInstanceReadError(err, &resp.Diagnostics)

		return
	}

	model := instanceDataSourceFromInstance(inst)
	model.Host = cfg.Host

	resp.State.Set(ctx, &model)
}

// instanceDataSourceFromInstance builds the lima_instance data source model from
// a live instance. Host is a configuration input, filled by the caller.
func instanceDataSourceFromInstance(inst domain.Instance) instanceDataSourceModel {
	// ssh_user comes from the defaulted config Lima reports with the instance
	// (config.user.name); an absent config leaves it null.
	sshUser := types.StringNull()
	if view, ok := parseConfigView(inst); ok && view.User != nil {
		sshUser = types.StringValue(view.User.Name)
	}

	// Preserve null like the resource does: an instance without a local SSH
	// port reports null, not 0.
	sshLocalPort := types.Int64Null()
	if inst.SSHLocalPort != nil {
		sshLocalPort = types.Int64Value(int64(*inst.SSHLocalPort))
	}

	return instanceDataSourceModel{
		Name:          types.StringValue(inst.Name),
		Host:          types.StringNull(),
		Status:        types.StringValue(inst.Status),
		CPUs:          types.Int64Value(int64(inst.CPUs)),
		Memory:        types.Int64Value(inst.Memory),
		Disk:          types.Int64Value(inst.Disk),
		VMType:        types.StringValue(string(inst.Type)),
		Arch:          types.StringValue(string(inst.Arch)),
		SSHAddress:    types.StringValue(inst.SSHAddress),
		SSHConfigFile: types.StringValue(inst.SSHConfigFile),
		SSHLocalPort:  sshLocalPort,
		SSHUser:       sshUser,
		LimaVersion:   types.StringValue(inst.LimaVersion),
		Hostname:      types.StringValue(inst.Hostname),
		Dir:           types.StringValue(inst.Dir),
		Protected:     types.BoolValue(inst.Protected),
	}
}

// reportInstanceReadError reports a ListInstance failure: a missing instance is
// a not-found diagnostic, any other failure keeps the caller's summary via
// serviceError.
func reportInstanceReadError(err error, diags *diag.Diagnostics) {
	if errors.Is(err, domain.ErrInstanceNotFound) {
		diags.AddError("Instance Not Found", err.Error())

		return
	}

	sum, detail := serviceError(err, "Unable to Read Instance")
	diags.AddError(sum, detail)
}

// instanceDataSourceAttributes returns the lima_instance data source attributes.
func instanceDataSourceAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		attrName:          schema.StringAttribute{Required: true, Description: "Instance name."},
		attrHost:          schema.StringAttribute{Optional: true, Description: hostQueryDescription},
		attrStatus:        schema.StringAttribute{Computed: true, Description: "Current status."},
		attrCPUs:          schema.Int64Attribute{Computed: true, Description: "Number of CPUs."},
		attrMemory:        schema.Int64Attribute{Computed: true, Description: "Memory in bytes."},
		attrDisk:          schema.Int64Attribute{Computed: true, Description: "Disk size in bytes."},
		attrVMType:        schema.StringAttribute{Computed: true, Description: "VM backend."},
		attrArch:          schema.StringAttribute{Computed: true, Description: "Architecture."},
		attrSSHAddress:    schema.StringAttribute{Computed: true, Description: "SSH address."},
		attrSSHConfigFile: schema.StringAttribute{Computed: true, Description: "SSH config file."},
		attrSSHLocalPort:  schema.Int64Attribute{Computed: true, Description: "Local SSH port."},
		attrSSHUser:       schema.StringAttribute{Computed: true, Description: "Guest SSH user (config `user.name`)."},
		attrLimaVersion:   schema.StringAttribute{Computed: true, Description: instanceLimaVersionDescription},
		attrHostname:      schema.StringAttribute{Computed: true, Description: instanceHostnameDescription},
		attrDir:           schema.StringAttribute{Computed: true, Description: "Instance directory."},
		attrProtected:     schema.BoolAttribute{Computed: true, Description: "Deletion protection flag."},
	}
}
