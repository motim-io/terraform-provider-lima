package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// ── Metadata / Schema ────────────────────────────────────────────────────────

func TestDataSourceMetadataAndSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	type spec struct {
		index     int
		wantType  string
		wantAttrs []string
	}

	cases := []spec{
		{0, "lima_host", []string{"version", attrLimaHome, "vm_types", "host_os", "host_arch", "templates"}},
		{1, "lima_instances", []string{attrTotalCount, "instances"}},
		{2, "lima_disks", []string{attrTotalCount, "disks"}},
		{3, "lima_networks", []string{attrTotalCount, "networks"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.wantType, func(t *testing.T) {
			t.Parallel()

			prov := limaProvider.New(nil, "0.1.0")
			dataSource := prov.DataSources(context.Background())[testCase.index]()

			var metaResp datasource.MetadataResponse
			dataSource.Metadata(context.Background(),
				datasource.MetadataRequest{ProviderTypeName: providerTypeName}, &metaResp)

			if metaResp.TypeName != testCase.wantType {
				t.Errorf("TypeName = %q, want %q", metaResp.TypeName, testCase.wantType)
			}

			var schemaResp datasource.SchemaResponse
			dataSource.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

			for _, attrName := range testCase.wantAttrs {
				if _, ok := schemaResp.Schema.Attributes[attrName]; !ok {
					t.Errorf("schema missing attribute %q", attrName)
				}
			}
		})
	}
}

// ── Host ─────────────────────────────────────────────────────────────────────

func hostTemplateCheck(t *testing.T, model hostOutputModelForTest) {
	t.Helper()

	if model.Version != hostVersion {
		t.Errorf("version = %q, want %q", model.Version, hostVersion)
	}

	if model.LimaHome != limaHomeDir {
		t.Errorf("lima_home = %q, want %q", model.LimaHome, limaHomeDir)
	}

	if model.HostOS != hostOS {
		t.Errorf("host_os = %q, want %q", model.HostOS, hostOS)
	}

	if model.HostArch != hostArch {
		t.Errorf("host_arch = %q, want %q", model.HostArch, hostArch)
	}

	assertTemplates(t, model)
}

func assertTemplates(t *testing.T, model hostOutputModelForTest) {
	t.Helper()

	if len(model.Templates) != 2 {
		t.Fatalf("templates length = %d, want 2", len(model.Templates))
	}

	if model.Templates[0].Name != variantUbuntu || model.Templates[0].Location != "/tmp/templates/ubuntu.yaml" {
		t.Errorf("templates[0] = %+v, want ubuntu", model.Templates[0])
	}

	if model.Templates[1].Name != "alpine" || model.Templates[1].Location != "/tmp/templates/alpine.yaml" {
		t.Errorf("templates[1] = %+v, want alpine", model.Templates[1])
	}
}

func TestHostDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	info := baseHostInfo()
	info.VMTypes = []string{attrQemu, "vz"}
	info.Templates = []domain.TemplateInfo{
		{Name: variantUbuntu, Location: "/tmp/templates/ubuntu.yaml"},
		{Name: "alpine", Location: "/tmp/templates/alpine.yaml"},
	}

	svc := newFakeHostService(info)
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[0]()
	configureDataSource(t, dataSource, newHostClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model hostOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	hostTemplateCheck(t, model)
}

func TestHostDataSourceReadEmptyVMTypes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	info := baseHostInfo()
	info.VMTypes = nil

	svc := newFakeHostService(info)
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[0]()
	configureDataSource(t, dataSource, newHostClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model hostOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.VMTypes == nil {
		t.Error("vm_types should be non-nil empty slice, got nil")
	} else if len(model.VMTypes) != 0 {
		t.Errorf("vm_types length = %d, want 0", len(model.VMTypes))
	}
}

func TestHostDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	info := baseHostInfo()
	svc := newFakeHostService(info)
	svc.infoErr = errFakeOp

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[0]()
	configureDataSource(t, dataSource, newHostClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestHostDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[0]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── Instances ────────────────────────────────────────────────────────────────

func readInstances(t *testing.T, dataSource datasource.DataSource) instancesOutputModelForTest {
	t.Helper()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model instancesOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	return model
}

func TestInstancesDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ported := 22
	inst := baseInstance()
	inst.Name = instanceOther
	inst.Hostname = "host-a"
	inst.Dir = "/tmp/lima/data/inst-a"
	inst.Status = instanceStatus
	inst.SSHLocalPort = &ported

	svc := newFakeInstanceService()
	svc.instances[instanceOther] = inst
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[1]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	model := readInstances(t, dataSource)

	if model.Count != 1 {
		t.Errorf("count = %d, want 1", model.Count)
	}

	if len(model.Instances) != 1 {
		t.Fatalf("instances length = %d, want 1", len(model.Instances))
	}

	entry := model.Instances[0]

	assertInstanceEntry(t, entry)
}

func assertInstanceEntry(t *testing.T, entry instanceEntry) {
	t.Helper()

	if entry.Name != instanceOther {
		t.Errorf("instances[0].name = %q, want %q", entry.Name, instanceOther)
	}

	if entry.Status != instanceStatus {
		t.Errorf("instances[0].status = %q, want %q", entry.Status, instanceStatus)
	}

	if entry.CPUs != 4 {
		t.Errorf("instances[0].cpus = %d, want 4", entry.CPUs)
	}

	if entry.SSHLocalPort != 22 {
		t.Errorf("instances[0].ssh_local_port = %d, want 22", entry.SSHLocalPort)
	}

	if !entry.Protected {
		t.Error("instances[0].protected = false, want true")
	}
}

func TestInstancesDataSourceReadEmpty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[1]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	model := readInstances(t, dataSource)

	if model.Count != 0 {
		t.Errorf("count = %d, want 0", model.Count)
	}
}

func TestInstancesDataSourceReadNilPort(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	inst := baseInstance()
	inst.Name = "inst-b"
	inst.Status = instanceStatusStopped
	inst.SSHLocalPort = nil

	svc := newFakeInstanceService()
	svc.instances["inst-b"] = inst
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[1]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	model := readInstances(t, dataSource)

	if model.Instances[0].SSHLocalPort != 0 {
		t.Errorf("ssh_local_port = %d, want 0 for nil port", model.Instances[0].SSHLocalPort)
	}
}

func TestInstancesDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listAllErr = errFakeOp
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[1]()
	configureDataSource(t, dataSource, newInstanceClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestInstancesDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[1]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── Disks ───────────────────────────────────────────────────────────────────

func TestDisksDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	disk := baseDisk()
	disk.Name = "disk-a"
	disk.Dir = "/tmp/lima/data/disk-a"
	disk.Instance = instanceOther
	disk.InstanceDir = "/tmp/lima/data/inst-a"
	disk.MountPoint = diskMount
	disk.FSType = diskFS

	svc := newFakeDiskService()
	svc.disks["disk-a"] = disk
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[2]()
	configureDataSource(t, dataSource, newDiskClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model disksOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Count != 1 {
		t.Errorf("count = %d, want 1", model.Count)
	}

	entry := model.Disks[0]

	if entry.Name != "disk-a" {
		t.Errorf("disks[0].name = %q, want %q", entry.Name, "disk-a")
	}

	if entry.Format != "qcow2" {
		t.Errorf("disks[0].format = %q, want %q", entry.Format, "qcow2")
	}

	if entry.Instance != instanceOther {
		t.Errorf("disks[0].instance = %q, want %q", entry.Instance, instanceOther)
	}

	if entry.FSType != diskFS {
		t.Errorf("disks[0].fs_type = %q, want %q", entry.FSType, diskFS)
	}
}

func TestDisksDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeDiskService()
	svc.listAllErr = errFakeOp
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[2]()
	configureDataSource(t, dataSource, newDiskClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestDisksDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[2]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── Networks ─────────────────────────────────────────────────────────────────

func TestNetworksDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	network := baseNetwork()
	network.Name = "net-a"
	network.Mode = domain.NetworkModeCreateHost
	network.Gateway = netGateway
	network.Netmask = netNetmask
	network.Interface = netInterface

	svc := newFakeNetworkService()
	svc.networks["net-a"] = network
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[3]()
	configureDataSource(t, dataSource, newNetworkClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model networksOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Count != 1 {
		t.Errorf("count = %d, want 1", model.Count)
	}

	entry := model.Networks[0]

	if entry.Name != "net-a" {
		t.Errorf("networks[0].name = %q, want %q", entry.Name, "net-a")
	}

	if entry.Mode != networkModeHost {
		t.Errorf("networks[0].mode = %q, want %q", entry.Mode, networkModeHost)
	}

	if entry.Interface != netInterface {
		t.Errorf("networks[0].interface = %q, want %q", entry.Interface, netInterface)
	}
}

func TestNetworksDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeNetworkService()
	svc.listAllErr = errFakeOp
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[3]()
	configureDataSource(t, dataSource, newNetworkClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestNetworksDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[3]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── output models (mirror the data-source internal models for reading state) ─

type templateEntry struct {
	Name     string `tfsdk:"name"`
	Location string `tfsdk:"location"`
}

type hostOutputModelForTest struct {
	Version   string          `tfsdk:"version"`
	LimaHome  string          `tfsdk:"lima_home"`
	VMTypes   []string        `tfsdk:"vm_types"`
	HostOS    string          `tfsdk:"host_os"`
	HostArch  string          `tfsdk:"host_arch"`
	Templates []templateEntry `tfsdk:"templates"`
}

type instanceEntry struct {
	Name          string `tfsdk:"name"`
	Status        string `tfsdk:"status"`
	Hostname      string `tfsdk:"hostname"`
	Dir           string `tfsdk:"dir"`
	Arch          string `tfsdk:"arch"`
	VMType        string `tfsdk:"vm_type"`
	CPUs          int    `tfsdk:"cpus"`
	Memory        int64  `tfsdk:"memory"`
	Disk          int64  `tfsdk:"disk"`
	SSHAddress    string `tfsdk:"ssh_address"`
	SSHConfigFile string `tfsdk:"ssh_config_file"`
	SSHLocalPort  int    `tfsdk:"ssh_local_port"`
	Protected     bool   `tfsdk:"protected"`
	Message       string `tfsdk:"message"`
}

type instancesOutputModelForTest struct {
	Instances []instanceEntry `tfsdk:"instances"`
	Count     int             `tfsdk:"total_count"`
}

type diskEntry struct {
	Name        string `tfsdk:"name"`
	Size        string `tfsdk:"size"`
	Format      string `tfsdk:"format"`
	Dir         string `tfsdk:"dir"`
	Instance    string `tfsdk:"instance"`
	InstanceDir string `tfsdk:"instance_dir"`
	MountPoint  string `tfsdk:"mount_point"`
	FSType      string `tfsdk:"fs_type"`
}

type disksOutputModelForTest struct {
	Disks []diskEntry `tfsdk:"disks"`
	Count int         `tfsdk:"total_count"`
}

type networkEntry struct {
	Name      string `tfsdk:"name"`
	Mode      string `tfsdk:"mode"`
	Gateway   string `tfsdk:"gateway"`
	Netmask   string `tfsdk:"netmask"`
	Interface string `tfsdk:"interface"`
}

type networksOutputModelForTest struct {
	Networks []networkEntry `tfsdk:"networks"`
	Count    int            `tfsdk:"total_count"`
}
