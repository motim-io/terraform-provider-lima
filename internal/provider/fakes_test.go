package provider_test

import (
	"context"
	"errors"
	"sort"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

var errFakeOp = errors.New("fake service operation failed")

// ── Instance ────────────────────────────────────────────────────────────────

type fakeInstanceService struct {
	instances map[string]domain.Instance
	createErr error
	editErr   error
	deleteErr error
	protectErr error
	unprotectErr error
	enableAutostartErr error
	disableAutostartErr error
	listErr   error
	listAllErr error
	calls      []string
	createCfg  *domain.InstanceConfig
	editCfg    *domain.InstanceConfig
}

func newFakeInstanceService() *fakeInstanceService {
	return &fakeInstanceService{instances: map[string]domain.Instance{}}
}

func (f *fakeInstanceService) record(name string) { f.calls = append(f.calls, name) }

func (f *fakeInstanceService) CreateInstance(_ context.Context, name string, cfg *domain.InstanceConfig) error {
	f.record("CreateInstance")
	if f.createErr != nil {
		return f.createErr
	}

	f.createCfg = cfg
	f.instances[name] = domain.Instance{Name: name, Status: "Running", Hostname: "testhost", Dir: "/tmp/lima/data/" + name}
	return nil
}

func (f *fakeInstanceService) CloneInstance(_ context.Context, _, _ string, _ *domain.InstanceConfig) error {
	return nil
}

func (f *fakeInstanceService) RenameInstance(_ context.Context, _, _ string) error { return nil }

func (f *fakeInstanceService) EditInstance(_ context.Context, _ string, cfg *domain.InstanceConfig) error {
	f.record("EditInstance")
	if f.editErr != nil {
		return f.editErr
	}

	f.editCfg = cfg
	return nil
}

func (f *fakeInstanceService) DeleteInstance(_ context.Context, name string) error {
	f.record("DeleteInstance")
	if f.deleteErr != nil {
		return f.deleteErr
	}

	delete(f.instances, name)
	return nil
}

func (f *fakeInstanceService) ProtectInstance(_ context.Context, name string) error {
	f.record("ProtectInstance")
	if f.protectErr != nil {
		return f.protectErr
	}

	inst := f.instances[name]
	inst.Protected = true
	f.instances[name] = inst
	return nil
}

func (f *fakeInstanceService) UnprotectInstance(_ context.Context, name string) error {
	f.record("UnprotectInstance")
	if f.unprotectErr != nil {
		return f.unprotectErr
	}

	inst := f.instances[name]
	inst.Protected = false
	f.instances[name] = inst
	return nil
}

func (f *fakeInstanceService) EnableAutostart(_ context.Context, name string) error {
	f.record("EnableAutostart")
	if f.enableAutostartErr != nil {
		return f.enableAutostartErr
	}

	return nil
}

func (f *fakeInstanceService) DisableAutostart(_ context.Context, name string) error {
	f.record("DisableAutostart")
	if f.disableAutostartErr != nil {
		return f.disableAutostartErr
	}

	return nil
}

func (f *fakeInstanceService) StartInstance(_ context.Context, _ string) error { return nil }

func (f *fakeInstanceService) StopInstance(_ context.Context, _ string) error { return nil }

func (f *fakeInstanceService) ListInstance(_ context.Context, name string) (domain.Instance, error) {
	if f.listErr != nil {
		return domain.Instance{}, f.listErr
	}

	inst, ok := f.instances[name]
	if !ok {
		return domain.Instance{}, domain.ErrInstanceNotFound
	}

	return inst, nil
}

func (f *fakeInstanceService) ListAllInstances(_ context.Context) ([]domain.Instance, error) {
	if f.listAllErr != nil {
		return nil, f.listAllErr
	}

	out := make([]domain.Instance, 0, len(f.instances))
	for _, inst := range f.instances {
		out = append(out, inst)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *fakeInstanceService) VerifyTemplate(_ context.Context, _ string, _ domain.Instance) (domain.TemplateMatch, error) {
	return domain.TemplateUnknown, nil
}

func (f *fakeInstanceService) ResolveTemplate(_ context.Context, _ string) (domain.Template, error) {
	return domain.Template{}, nil
}

// ── Disk ────────────────────────────────────────────────────────────────────

type fakeDiskService struct {
	disks map[string]domain.Disk
	createErr error
	resizeErr error
	deleteErr error
	importErr error
	listErr error
	listAllErr error
	calls []string
	lastCreate *diskCreateCall
	lastResize *diskResizeCall
}

type diskCreateCall struct {
	name      string
	sizeBytes int64
	format    domain.DiskFormat
}

type diskResizeCall struct {
	name      string
	sizeBytes int64
}

func newFakeDiskService() *fakeDiskService {
	return &fakeDiskService{disks: map[string]domain.Disk{}}
}

func (f *fakeDiskService) CreateDisk(_ context.Context, name string, sizeBytes int64, format domain.DiskFormat) error {
	f.calls = append(f.calls, "CreateDisk")
	if f.createErr != nil {
		return f.createErr
	}

	f.lastCreate = &diskCreateCall{name: name, sizeBytes: sizeBytes, format: format}
	f.disks[name] = domain.Disk{Name: name, Size: sizeBytes, Format: format, Dir: "/tmp/lima/data/" + name}
	return nil
}

func (f *fakeDiskService) ImportDisk(_ context.Context, name, _ string) error {
	f.calls = append(f.calls, "ImportDisk")
	if f.importErr != nil {
		return f.importErr
	}

	f.disks[name] = domain.Disk{Name: name, Dir: "/tmp/lima/data/" + name}
	return nil
}

func (f *fakeDiskService) ResizeDisk(_ context.Context, name string, sizeBytes int64) error {
	f.calls = append(f.calls, "ResizeDisk")
	if f.resizeErr != nil {
		return f.resizeErr
	}

	f.lastResize = &diskResizeCall{name: name, sizeBytes: sizeBytes}
	d := f.disks[name]
	d.Size = sizeBytes
	f.disks[name] = d
	return nil
}

func (f *fakeDiskService) DeleteDisk(_ context.Context, name string) error {
	f.calls = append(f.calls, "DeleteDisk")
	if f.deleteErr != nil {
		return f.deleteErr
	}

	delete(f.disks, name)
	return nil
}

func (f *fakeDiskService) ListDisk(_ context.Context, name string) (domain.Disk, error) {
	if f.listErr != nil {
		return domain.Disk{}, f.listErr
	}

	d, ok := f.disks[name]
	if !ok {
		return domain.Disk{}, domain.ErrDiskNotFound
	}

	return d, nil
}

func (f *fakeDiskService) ListAllDisks(_ context.Context) ([]domain.Disk, error) {
	if f.listAllErr != nil {
		return nil, f.listAllErr
	}

	out := make([]domain.Disk, 0, len(f.disks))
	for _, d := range f.disks {
		out = append(out, d)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ── Network ─────────────────────────────────────────────────────────────────

type fakeNetworkService struct {
	networks map[string]domain.Network
	createErr error
	deleteErr error
	listErr error
	listAllErr error
	calls []string
	lastCreate *networkCreateCall
}

type networkCreateCall struct {
	name    string
	mode    domain.NetworkCreateMode
	gateway string
	iface   string
}

func newFakeNetworkService() *fakeNetworkService {
	return &fakeNetworkService{networks: map[string]domain.Network{}}
}

func (f *fakeNetworkService) CreateNetwork(_ context.Context, name string, mode domain.NetworkCreateMode, bridgeAddress, iface string) error {
	f.calls = append(f.calls, "CreateNetwork")
	if f.createErr != nil {
		return f.createErr
	}

	f.lastCreate = &networkCreateCall{name: name, mode: mode, gateway: bridgeAddress, iface: iface}
	f.networks[name] = domain.Network{Name: name, Mode: mode, Gateway: bridgeAddress, Interface: iface, Netmask: "255.255.255.0"}
	return nil
}

func (f *fakeNetworkService) DeleteNetwork(_ context.Context, name string) error {
	f.calls = append(f.calls, "DeleteNetwork")
	if f.deleteErr != nil {
		return f.deleteErr
	}

	delete(f.networks, name)
	return nil
}

func (f *fakeNetworkService) ListNetwork(_ context.Context, name string) (domain.Network, error) {
	if f.listErr != nil {
		return domain.Network{}, f.listErr
	}

	n, ok := f.networks[name]
	if !ok {
		return domain.Network{}, domain.ErrNetworkNotFound
	}

	return n, nil
}

func (f *fakeNetworkService) ListAllNetworks(_ context.Context) ([]domain.Network, error) {
	if f.listAllErr != nil {
		return nil, f.listAllErr
	}

	out := make([]domain.Network, 0, len(f.networks))
	for _, n := range f.networks {
		out = append(out, n)
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ── Host ────────────────────────────────────────────────────────────────────

type fakeHostService struct {
	info    domain.HostInfo
	infoErr error
}

func newFakeHostService(info domain.HostInfo) *fakeHostService {
	return &fakeHostService{info: info}
}

func (f *fakeHostService) Info(_ context.Context) (domain.HostInfo, error) {
	if f.infoErr != nil {
		return domain.HostInfo{}, f.infoErr
	}

	return f.info, nil
}

func (f *fakeHostService) CheckVersion(_ context.Context) (string, error) { return "2.3.0", nil }

func (f *fakeHostService) Version(_ context.Context) (string, error) { return "2.3.0", nil }

// ── Client ──────────────────────────────────────────────────────────────────

func newFakeClient() *limaProvider.Client {
	return &limaProvider.Client{
		Host:     newFakeHostService(domain.HostInfo{Version: "2.3.0", LimaHome: "/tmp/lima", VMTypes: []string{"qemu", "vz"}, HostOS: "macOS", HostArch: "arm64"}),
		Instance: newFakeInstanceService(),
		Disk:     newFakeDiskService(),
		Network:  newFakeNetworkService(),
	}
}
