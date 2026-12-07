package provider_test

import (
	"context"
	"errors"
	"sort"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

var errFakeOp = errors.New("fake service operation failed")

// errEditRunning mirrors Lima's constraint that limactl edit refuses running
// instances (cmd/limactl/edit.go).
var errEditRunning = errors.New("cannot edit a running instance")

func baseInstance() domain.Instance {
	return domain.Instance{
		Name:                  instanceName,
		Hostname:              instanceHostname,
		Status:                instanceStatus,
		Dir:                   instanceDir,
		Type:                  domain.InstanceTypeVZ,
		Arch:                  domain.ArchAARCH64,
		CPUs:                  4,
		Memory:                4 * 1024 * 1024 * 1024,
		Disk:                  50 * 1024 * 1024 * 1024,
		SSHAddress:            sshAddress,
		SSHConfigFile:         sshConfigFile,
		SSHLocalPort:          nil,
		AutoStartedIdentifier: nil,
		AdditionalDisks:       nil,
		Protected:             true,
		LimaVersion:           hostVersion,
		Param:                 nil,
		DriverPID:             nil,
		HostAgentPID:          nil,
		Errors:                nil,
		Message:               "ok",
		Networks:              nil,
		Config:                nil,
	}
}

func baseDisk() domain.Disk {
	return domain.Disk{
		Name:        diskName,
		Size:        20 * 1024 * 1024 * 1024,
		Format:      domain.DiskFormatQcow2,
		Dir:         "/tmp/lima/data/" + diskName,
		Instance:    instanceName,
		InstanceDir: instanceDir,
		MountPoint:  diskMount,
		FSType:      diskFS,
	}
}

func baseNetwork() domain.Network {
	return domain.Network{
		Name:      netName,
		Mode:      domain.NetworkModeCreateBridged,
		Gateway:   netGateway,
		Netmask:   netNetmask,
		Interface: netInterface,
	}
}

func baseHostInfo() domain.HostInfo {
	return domain.HostInfo{
		Version:   hostVersion,
		LimaHome:  limaHomeDir,
		VMTypes:   []string{attrQemu, "vz"},
		HostOS:    hostOS,
		HostArch:  hostArch,
		Templates: []domain.TemplateInfo{},
	}
}

// ── Instance ────────────────────────────────────────────────────────────────

type fakeInstanceService struct {
	instances           map[string]domain.Instance
	createErr           error
	editErr             error
	deleteErr           error
	protectErr          error
	unprotectErr        error
	enableAutostartErr  error
	disableAutostartErr error
	startErr            error
	stopErr             error
	listErr             error
	listAllErr          error
	execErr             error
	calls               []string
	createCfg           *domain.InstanceConfig
	editCfg             *domain.InstanceConfig
}

func newFakeInstanceService() *fakeInstanceService {
	return &fakeInstanceService{
		instances:           map[string]domain.Instance{},
		createErr:           nil,
		editErr:             nil,
		deleteErr:           nil,
		protectErr:          nil,
		unprotectErr:        nil,
		enableAutostartErr:  nil,
		disableAutostartErr: nil,
		startErr:            nil,
		stopErr:             nil,
		listErr:             nil,
		listAllErr:          nil,
		execErr:             nil,
		calls:               nil,
		createCfg:           nil,
		editCfg:             nil,
	}
}

func (f *fakeInstanceService) CreateInstance(_ context.Context, name string, cfg *domain.InstanceConfig) error {
	f.record("CreateInstance")

	if f.createErr != nil {
		return f.createErr
	}

	f.createCfg = cfg

	inst := baseInstance()
	inst.Name = name
	inst.Dir = "/tmp/lima/data/" + name
	f.instances[name] = inst

	return nil
}

func (f *fakeInstanceService) CloneInstance(_ context.Context, _, _ string, _ *domain.InstanceConfig) error {
	f.record("CloneInstance")

	return nil
}

func (f *fakeInstanceService) RenameInstance(_ context.Context, _, _ string) error {
	return nil
}

func (f *fakeInstanceService) EditInstance(_ context.Context, name string, cfg *domain.InstanceConfig) error {
	f.record("EditInstance")

	if f.editErr != nil {
		return f.editErr
	}

	if inst, ok := f.instances[name]; ok && inst.Status == instanceStatus {
		return errEditRunning
	}

	f.editCfg = cfg

	return nil
}

func (f *fakeInstanceService) DeleteInstance(_ context.Context, name string) error {
	f.record("DeleteInstance")

	if f.deleteErr != nil {
		return f.deleteErr
	}

	if _, ok := f.instances[name]; !ok {
		return domain.ErrInstanceNotFound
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

func (f *fakeInstanceService) EnableAutostart(_ context.Context, _ string) error {
	f.record("EnableAutostart")

	if f.enableAutostartErr != nil {
		return f.enableAutostartErr
	}

	return nil
}

func (f *fakeInstanceService) DisableAutostart(_ context.Context, _ string) error {
	f.record("DisableAutostart")

	if f.disableAutostartErr != nil {
		return f.disableAutostartErr
	}

	return nil
}

func (f *fakeInstanceService) StartInstance(_ context.Context, name string) error {
	f.record("StartInstance")

	if f.startErr != nil {
		return f.startErr
	}

	if inst, ok := f.instances[name]; ok {
		inst.Status = instanceStatus
		f.instances[name] = inst
	}

	return nil
}

func (f *fakeInstanceService) StopInstance(_ context.Context, name string) error {
	f.record("StopInstance")

	if f.stopErr != nil {
		return f.stopErr
	}

	if inst, ok := f.instances[name]; ok {
		inst.Status = instanceStatusStopped
		f.instances[name] = inst
	}

	return nil
}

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

func (f *fakeInstanceService) VerifyTemplate(
	_ context.Context,
	_ string,
	_ domain.Instance,
) (domain.TemplateMatch, error) {
	return domain.TemplateUnknown, nil
}

func (f *fakeInstanceService) ResolveTemplate(_ context.Context, _ string) (domain.Template, error) {
	return domain.Template{Images: nil}, nil
}

func (f *fakeInstanceService) ExecInInstance(_ context.Context, _ string, _ string) error {
	f.record("ExecInInstance")

	return f.execErr
}

func (f *fakeInstanceService) record(name string) {
	f.calls = append(f.calls, name)
}

// ── Disk ────────────────────────────────────────────────────────────────────

type fakeDiskService struct {
	disks      map[string]domain.Disk
	createErr  error
	resizeErr  error
	deleteErr  error
	importErr  error
	listErr    error
	listAllErr error
	calls      []string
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
	return &fakeDiskService{
		disks:      map[string]domain.Disk{},
		createErr:  nil,
		resizeErr:  nil,
		deleteErr:  nil,
		importErr:  nil,
		listErr:    nil,
		listAllErr: nil,
		calls:      nil,
		lastCreate: nil,
		lastResize: nil,
	}
}

func (f *fakeDiskService) CreateDisk(
	_ context.Context,
	name string,
	sizeBytes int64,
	format domain.DiskFormat,
) error {
	f.calls = append(f.calls, "CreateDisk")

	if f.createErr != nil {
		return f.createErr
	}

	f.lastCreate = &diskCreateCall{name: name, sizeBytes: sizeBytes, format: format}

	d := baseDisk()
	d.Name = name
	d.Size = sizeBytes
	d.Format = format
	d.Dir = "/tmp/lima/data/" + name
	f.disks[name] = d

	return nil
}

func (f *fakeDiskService) ImportDisk(_ context.Context, name, _ string) error {
	f.calls = append(f.calls, "ImportDisk")

	if f.importErr != nil {
		return f.importErr
	}

	d := baseDisk()
	d.Name = name
	d.Dir = "/tmp/lima/data/" + name
	f.disks[name] = d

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

	if _, ok := f.disks[name]; !ok {
		return domain.ErrDiskNotFound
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
	networks   map[string]domain.Network
	createErr  error
	deleteErr  error
	listErr    error
	listAllErr error
	calls      []string
	lastCreate *networkCreateCall
}

type networkCreateCall struct {
	name    string
	mode    domain.NetworkCreateMode
	gateway string
	iface   string
}

func newFakeNetworkService() *fakeNetworkService {
	return &fakeNetworkService{
		networks:   map[string]domain.Network{},
		createErr:  nil,
		deleteErr:  nil,
		listErr:    nil,
		listAllErr: nil,
		calls:      nil,
		lastCreate: nil,
	}
}

func (f *fakeNetworkService) CreateNetwork(
	_ context.Context,
	name string,
	mode domain.NetworkCreateMode,
	bridgeAddress, iface string,
) error {
	f.calls = append(f.calls, "CreateNetwork")

	if f.createErr != nil {
		return f.createErr
	}

	f.lastCreate = &networkCreateCall{name: name, mode: mode, gateway: bridgeAddress, iface: iface}

	n := baseNetwork()
	n.Name = name
	n.Mode = mode
	n.Gateway = bridgeAddress
	n.Interface = iface
	f.networks[name] = n

	return nil
}

func (f *fakeNetworkService) DeleteNetwork(_ context.Context, name string) error {
	f.calls = append(f.calls, "DeleteNetwork")

	if f.deleteErr != nil {
		return f.deleteErr
	}

	if _, ok := f.networks[name]; !ok {
		return domain.ErrNetworkNotFound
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
	return &fakeHostService{info: info, infoErr: nil}
}

func (f *fakeHostService) Info(_ context.Context) (domain.HostInfo, error) {
	if f.infoErr != nil {
		return domain.HostInfo{}, f.infoErr
	}

	return f.info, nil
}

func (f *fakeHostService) CheckVersion(_ context.Context) (string, error) {
	return hostVersion, nil
}

func (f *fakeHostService) Version(_ context.Context) (string, error) {
	return hostVersion, nil
}

// ── Client ──────────────────────────────────────────────────────────────────

func newInstanceClient(svc *fakeInstanceService) *limaProvider.Client {
	return &limaProvider.Client{Host: nil, Instance: svc, Disk: nil, Network: nil}
}

func newDiskClient(svc *fakeDiskService) *limaProvider.Client {
	return &limaProvider.Client{Host: nil, Instance: nil, Disk: svc, Network: nil}
}

func newNetworkClient(svc *fakeNetworkService) *limaProvider.Client {
	return &limaProvider.Client{Host: nil, Instance: nil, Disk: nil, Network: svc}
}

func newHostClient(svc *fakeHostService) *limaProvider.Client {
	return &limaProvider.Client{Host: svc, Instance: nil, Disk: nil, Network: nil}
}
