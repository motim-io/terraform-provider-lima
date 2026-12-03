package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// ── Metadata / Schema ────────────────────────────────────────────────────────

func TestHostDataSourceMetadataAndSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[0]()

	var metaResp datasource.MetadataResponse
	d.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "lima"}, &metaResp)

	if metaResp.TypeName != "lima_host" {
		t.Errorf("TypeName = %q, want %q", metaResp.TypeName, "lima_host")
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

	for _, name := range []string{"version", "lima_home", "vm_types", "host_os", "host_arch", "templates"} {
		if _, ok := schemaResp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestInstancesDataSourceMetadataAndSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[1]()

	var metaResp datasource.MetadataResponse
	d.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "lima"}, &metaResp)

	if metaResp.TypeName != "lima_instances" {
		t.Errorf("TypeName = %q, want %q", metaResp.TypeName, "lima_instances")
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

	for _, name := range []string{"count", "instances"} {
		if _, ok := schemaResp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestDisksDataSourceMetadataAndSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[2]()

	var metaResp datasource.MetadataResponse
	d.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "lima"}, &metaResp)

	if metaResp.TypeName != "lima_disks" {
		t.Errorf("TypeName = %q, want %q", metaResp.TypeName, "lima_disks")
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

	for _, name := range []string{"count", "disks"} {
		if _, ok := schemaResp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

func TestNetworksDataSourceMetadataAndSchema(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[3]()

	var metaResp datasource.MetadataResponse
	d.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "lima"}, &metaResp)

	if metaResp.TypeName != "lima_networks" {
		t.Errorf("TypeName = %q, want %q", metaResp.TypeName, "lima_networks")
	}

	var schemaResp datasource.SchemaResponse
	d.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

	for _, name := range []string{"count", "networks"} {
		if _, ok := schemaResp.Schema.Attributes[name]; !ok {
			t.Errorf("schema missing attribute %q", name)
		}
	}
}

// ── Read ─────────────────────────────────────────────────────────────────────

func newHostDataSource(t *testing.T, svc *fakeHostService) datasource.DataSource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[0]()
	client := &limaProvider.Client{Host: svc}
	configureDataSource(t, d, client)

	return d
}

func TestHostDataSourceRead(t *testing.T) {
	t.Parallel()

	svc := newFakeHostService(domain.HostInfo{
		Version:  "2.3.0",
		LimaHome: "/tmp/lima",
		VMTypes:  []string{"qemu", "vz"},
		HostOS:   "macOS",
		HostArch: "arm64",
		Templates: []domain.TemplateInfo{
			{Name: "ubuntu", Location: "/tmp/templates/ubuntu.yaml"},
			{Name: "alpine", Location: "/tmp/templates/alpine.yaml"},
		},
	})

	d := newHostDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model hostOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Version != "2.3.0" {
		t.Errorf("version = %q, want %q", model.Version, "2.3.0")
	}

	if model.LimaHome != "/tmp/lima" {
		t.Errorf("lima_home = %q, want %q", model.LimaHome, "/tmp/lima")
	}

	if len(model.VMTypes) != 2 {
		t.Errorf("vm_types length = %d, want 2", len(model.VMTypes))
	}

	if model.HostOS != "macOS" {
		t.Errorf("host_os = %q, want %q", model.HostOS, "macOS")
	}

	if model.HostArch != "arm64" {
		t.Errorf("host_arch = %q, want %q", model.HostArch, "arm64")
	}

	if len(model.Templates) != 2 {
		t.Errorf("templates length = %d, want 2", len(model.Templates))
	} else if model.Templates[0].Name != "ubuntu" || model.Templates[0].Location != "/tmp/templates/ubuntu.yaml" {
		t.Errorf("templates[0] = %+v, want ubuntu", model.Templates[0])
	}
}

func TestHostDataSourceReadEmptyVMTypes(t *testing.T) {
	t.Parallel()

	svc := newFakeHostService(domain.HostInfo{
		Version: "2.3.0",
		VMTypes: nil,
	})

	d := newHostDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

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
	t.Parallel()

	svc := newFakeHostService(domain.HostInfo{})
	svc.infoErr = errFakeOp

	d := newHostDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestHostDataSourceReadNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[0]()

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── Instances ────────────────────────────────────────────────────────────────

func newInstancesDataSource(t *testing.T, svc *fakeInstanceService) datasource.DataSource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[1]()
	client := &limaProvider.Client{Instance: svc}
	configureDataSource(t, d, client)

	return d
}

func TestInstancesDataSourceRead(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-a"] = domain.Instance{
		Name:        "inst-a",
		Status:      "Running",
		Hostname:    "host-a",
		Dir:         "/tmp/lima/data/inst-a",
		Type:        domain.InstanceTypeVZ,
		Arch:        domain.ArchAARCH64,
		CPUs:        4,
		Memory:      4 * 1024 * 1024 * 1024,
		Disk:        20 * 1024 * 1024 * 1024,
		SSHAddress:  "192.168.0.2",
		Protected:   true,
		Message:     "ok",
		SSHLocalPort: func() *int { p := 22; return &p }(),
	}

	d := newInstancesDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model instancesOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Count != 1 {
		t.Errorf("count = %d, want 1", model.Count)
	}

	if len(model.Instances) != 1 {
		t.Fatalf("instances length = %d, want 1", len(model.Instances))
	}

	entry := model.Instances[0]
	if entry.Name != "inst-a" {
		t.Errorf("instances[0].name = %q, want %q", entry.Name, "inst-a")
	}

	if entry.Status != "Running" {
		t.Errorf("instances[0].status = %q, want %q", entry.Status, "Running")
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
	t.Parallel()

	svc := newFakeInstanceService()
	d := newInstancesDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model instancesOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Count != 0 {
		t.Errorf("count = %d, want 0", model.Count)
	}
}

func TestInstancesDataSourceReadNilPort(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.instances["inst-b"] = domain.Instance{
		Name:   "inst-b",
		Status: "Stopped",
		// SSHLocalPort intentionally nil
	}
	d := newInstancesDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model instancesOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Instances[0].SSHLocalPort != 0 {
		t.Errorf("ssh_local_port = %d, want 0 for nil port", model.Instances[0].SSHLocalPort)
	}
}

func TestInstancesDataSourceReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeInstanceService()
	svc.listAllErr = errFakeOp
	d := newInstancesDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestInstancesDataSourceReadNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[1]()

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── Disks ───────────────────────────────────────────────────────────────────

func newDisksDataSource(t *testing.T, svc *fakeDiskService) datasource.DataSource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[2]()
	client := &limaProvider.Client{Disk: svc}
	configureDataSource(t, d, client)

	return d
}

func TestDisksDataSourceRead(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.disks["disk-a"] = domain.Disk{
		Name:        "disk-a",
		Size:        20 * 1024 * 1024 * 1024,
		Format:      domain.DiskFormatQcow2,
		Dir:         "/tmp/lima/data/disk-a",
		Instance:    "inst-a",
		InstanceDir: "/tmp/lima/data/inst-a",
		MountPoint:  "/mnt/disk",
		FSType:      "ext4",
	}

	d := newDisksDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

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

	if entry.Instance != "inst-a" {
		t.Errorf("disks[0].instance = %q, want %q", entry.Instance, "inst-a")
	}

	if entry.FSType != "ext4" {
		t.Errorf("disks[0].fs_type = %q, want %q", entry.FSType, "ext4")
	}
}

func TestDisksDataSourceReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeDiskService()
	svc.listAllErr = errFakeOp
	d := newDisksDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestDisksDataSourceReadNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[2]()

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

// ── Networks ─────────────────────────────────────────────────────────────────

func newNetworksDataSource(t *testing.T, svc *fakeNetworkService) datasource.DataSource {
	t.Helper()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[3]()
	client := &limaProvider.Client{Network: svc}
	configureDataSource(t, d, client)

	return d
}

func TestNetworksDataSourceRead(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.networks["net-a"] = domain.Network{
		Name:      "net-a",
		Mode:      domain.NetworkModeCreateHost,
		Gateway:   "192.168.42.1/24",
		Netmask:   "255.255.255.0",
		Interface: "en0",
	}

	d := newNetworksDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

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

	if entry.Mode != "host" {
		t.Errorf("networks[0].mode = %q, want %q", entry.Mode, "host")
	}

	if entry.Interface != "en0" {
		t.Errorf("networks[0].interface = %q, want %q", entry.Interface, "en0")
	}
}

func TestNetworksDataSourceReadError(t *testing.T) {
	t.Parallel()

	svc := newFakeNetworkService()
	svc.listAllErr = errFakeOp
	d := newNetworksDataSource(t, svc)

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic, got none")
	}
}

func TestNetworksDataSourceReadNoService(t *testing.T) {
	t.Parallel()

	p := limaProvider.New(nil, "0.1.0")
	d := p.DataSources(context.Background())[3]()

	resp := emptyDataSourceResponse(t, d)
	d.Read(context.Background(), datasource.ReadRequest{}, resp)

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
	Count     int             `tfsdk:"count"`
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
	Count int         `tfsdk:"count"`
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
	Count    int            `tfsdk:"count"`
}
