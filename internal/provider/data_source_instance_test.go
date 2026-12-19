package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// instanceDataSourceModelForTest decodes the lima_instance data source state;
// it mirrors the schema so the framework can convert every attribute.
type instanceDataSourceModelForTest struct {
	Name          string       `tfsdk:"name"`
	Host          types.String `tfsdk:"host"`
	Status        string       `tfsdk:"status"`
	CPUs          int64        `tfsdk:"cpus"`
	Memory        int64        `tfsdk:"memory"`
	Disk          int64        `tfsdk:"disk"`
	VMType        string       `tfsdk:"vm_type"`
	Arch          string       `tfsdk:"arch"`
	SSHAddress    string       `tfsdk:"ssh_address"`
	SSHConfigFile string       `tfsdk:"ssh_config_file"`
	SSHLocalPort  types.Int64  `tfsdk:"ssh_local_port"`
	SSHUser       types.String `tfsdk:"ssh_user"`
	LimaVersion   string       `tfsdk:"lima_version"`
	Hostname      string       `tfsdk:"hostname"`
	Dir           string       `tfsdk:"dir"`
	Protected     bool         `tfsdk:"protected"`
}

// readInstanceDataSource drives Read against attrs, fails on any diagnostic,
// and returns the decoded state model.
func readInstanceDataSource(
	t *testing.T, dataSource datasource.DataSource, attrs map[string]any,
) instanceDataSourceModelForTest {
	t.Helper()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), dataSourceReadRequest(t, dataSource, attrs), resp)

	for _, di := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", di.Summary(), di.Detail())
	}

	var model instanceDataSourceModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	return model
}

func TestInstanceDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ported := 22
	inst := baseInstanceWithConfig(`{"user":{"name":"vinicius"}}`)
	inst.SSHLocalPort = &ported

	svc := newFakeInstanceService()
	svc.instances[instanceName] = inst
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	model := readInstanceDataSource(t, dataSource, map[string]any{attrName: instanceName})

	// Every computed attribute must reflect the live instance.
	checks := []struct {
		attr string
		got  any
		want any
	}{
		{attrName, model.Name, instanceName},
		{attrStatus, model.Status, instanceStatus},
		{attrCPUs, model.CPUs, int64(4)},
		{attrMemory, model.Memory, int64(4 * 1024 * 1024 * 1024)},
		{attrDisk, model.Disk, int64(50 * 1024 * 1024 * 1024)},
		{attrVMType, model.VMType, string(domain.InstanceTypeVZ)},
		{attrArch, model.Arch, string(domain.ArchAARCH64)},
		{attrSSHAddress, model.SSHAddress, sshAddress},
		{attrSSHConfigFile, model.SSHConfigFile, sshConfigFile},
		{attrSSHLocalPort, model.SSHLocalPort, types.Int64Value(22)},
		{attrSSHUser, model.SSHUser, types.StringValue(sshUserGuest)},
		{attrLimaVersion, model.LimaVersion, hostVersion},
		{attrHostname, model.Hostname, instanceHostname},
		{attrDir, model.Dir, instanceDir},
		{attrProtected, model.Protected, true},
	}

	for _, check := range checks {
		if check.got != check.want {
			t.Errorf("%s = %v, want %v", check.attr, check.got, check.want)
		}
	}
}

// TestInstanceDataSourceReadNullValues verifies the null-preserving behavior:
// an instance without a defaulted config reports ssh_user null, and one
// without a local SSH port reports ssh_local_port null (not 0).
func TestInstanceDataSourceReadNullValues(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstance()
	inst.Config = nil
	inst.SSHLocalPort = nil

	svc := newFakeInstanceService()
	svc.instances[instanceName] = inst
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	model := readInstanceDataSource(t, dataSource, map[string]any{attrName: instanceName})

	if !model.SSHUser.IsNull() {
		t.Errorf("ssh_user = %v, want null without a defaulted config", model.SSHUser)
	}

	if !model.SSHLocalPort.IsNull() {
		t.Errorf("ssh_local_port = %v, want null without a local port", model.SSHLocalPort)
	}
}

func TestInstanceDataSourceReadNotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrName: instanceName}), resp)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Instance Not Found")
}

func TestInstanceDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listErr = errFakeOp
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrName: instanceName}), resp)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Unable to Read Instance")
}

func TestInstanceDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrName: instanceName}), resp)

	assertDiagSummary(t, resp.Diagnostics, diag.SeverityError, "Provider Not Configured")
}

func TestInstanceDataSourceReadUnknownHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()
	configureDataSource(t, dataSource, newInstanceClient(newFakeInstanceService()))

	assertDataSourceUnknownHost(t, dataSource)
}

func TestInstanceDataSourceReadDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[6]()
	configureDataSource(t, dataSource, newInstanceClient(newFakeInstanceService()))

	assertDataSourceDecodeError(t, dataSource)
}
