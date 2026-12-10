package provider_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/motim/terraform-provider-lima/internal/domain"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

var errFakeOp = errors.New("fake service operation failed")

// errInstanceExists models a create failure where the instance name is
// already taken by an external instance.
var errInstanceExists = errors.New("cannot create instance: instance already exists")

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

// baseInstanceWithConfig returns the base instance carrying the given live
// Lima config JSON (the defaulted config `limactl list --json` reports).
func baseInstanceWithConfig(cfgJSON string) domain.Instance {
	inst := baseInstance()
	inst.Config = json.RawMessage(cfgJSON)

	return inst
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
	instances map[string]domain.Instance
	createErr error
	// postCreateErr simulates a post-create step failure (protect/autostart
	// in the real service): the instance IS registered, then this error is
	// returned by CreateInstance.
	postCreateErr error
	editErr       error
	// renameErr simulates a rename failure; renameFrom/renameTo record the
	// names passed to the most recent RenameInstance call.
	renameErr           error
	renameFrom          string
	renameTo            string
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
	// validateErr simulates a plan-time validation failure (F17):
	// ValidateInstance returns this error. validateCfg records the config
	// passed to the most recent ValidateInstance call.
	validateErr error
	validateCfg *domain.InstanceConfig
	calls       []string
	createCfg   *domain.InstanceConfig
	editCfg     *domain.InstanceConfig
	// createStatus overrides the status of instances registered by
	// CreateInstance (empty keeps the default Running status).
	createStatus string
	// resolvedHash is the ConfigHash the fake reports from the resolved
	// config of Create/Clone/Edit operations (F14); empty by default.
	resolvedHash string
	// startDegraded simulates a degraded start: StartInstance returns
	// startErr but the instance ends up Running.
	startDegraded bool
	// listErrAfterCalls makes ListInstance fail once the number of successful
	// calls exceeds this value (0 disables it). Models a transient read
	// failure mid-orchestration; listCalls counts the successful calls.
	listErrAfterCalls int
	listCalls         int
	// autostartCondition/autostartKeepAlive/autostartUser record the
	// declarative flags the most recent EnableAutostart call carried.
	autostartCondition string
	autostartKeepAlive bool
	autostartUser      string
}

func newFakeInstanceService() *fakeInstanceService {
	return &fakeInstanceService{
		instances:           map[string]domain.Instance{},
		createErr:           nil,
		postCreateErr:       nil,
		editErr:             nil,
		renameErr:           nil,
		renameFrom:          "",
		renameTo:            "",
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
		validateErr:         nil,
		validateCfg:         nil,
		calls:               nil,
		createCfg:           nil,
		editCfg:             nil,
		createStatus:        "",
		resolvedHash:        "",
		startDegraded:       false,
		listErrAfterCalls:   0,
		listCalls:           0,
		autostartCondition:  "",
		autostartKeepAlive:  false,
		autostartUser:       "",
	}
}

func (f *fakeInstanceService) CreateInstance(
	_ context.Context, name string, cfg *domain.InstanceConfig,
) (*domain.ResolvedConfig, error) {
	f.record("CreateInstance")

	resolved := f.resolvedConfig()

	if f.createErr != nil {
		return resolved, f.createErr
	}

	f.createCfg = cfg

	inst := baseInstance()
	inst.Name = name
	inst.Dir = "/tmp/lima/data/" + name

	if f.createStatus != "" {
		inst.Status = f.createStatus
	}

	f.instances[name] = inst

	if f.postCreateErr != nil {
		return resolved, f.postCreateErr
	}

	return resolved, nil
}

func (f *fakeInstanceService) CloneInstance(
	_ context.Context, _, _ string, _ *domain.InstanceConfig,
) (*domain.ResolvedConfig, error) {
	f.record("CloneInstance")

	return f.resolvedConfig(), nil
}

// RenameInstance records the call and moves the instance to the new name,
// mirroring Lima: after a rename, lookups use the new name.
func (f *fakeInstanceService) RenameInstance(_ context.Context, oldName, newName string) error {
	f.record("RenameInstance")
	f.renameFrom, f.renameTo = oldName, newName

	if f.renameErr != nil {
		return f.renameErr
	}

	inst, ok := f.instances[oldName]
	if !ok {
		return domain.ErrInstanceNotFound
	}

	delete(f.instances, oldName)

	inst.Name = newName
	f.instances[newName] = inst

	return nil
}

func (f *fakeInstanceService) EditInstance(
	_ context.Context, name string, cfg *domain.InstanceConfig,
) (*domain.ResolvedConfig, error) {
	f.record("EditInstance")

	resolved := f.resolvedConfig()

	if f.editErr != nil {
		return resolved, f.editErr
	}

	if inst, ok := f.instances[name]; ok && inst.Status == instanceStatus {
		return resolved, errEditRunning
	}

	f.editCfg = cfg

	return resolved, nil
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

func (f *fakeInstanceService) EnableAutostart(
	_ context.Context, _, condition string, keepAlive bool, user string,
) error {
	f.record("EnableAutostart")

	if f.enableAutostartErr != nil {
		return f.enableAutostartErr
	}

	f.autostartCondition = condition
	f.autostartKeepAlive = keepAlive
	f.autostartUser = user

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
		if f.startDegraded {
			if inst, ok := f.instances[name]; ok {
				inst.Status = instanceStatus
				f.instances[name] = inst
			}
		}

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

	f.listCalls++

	if f.listErrAfterCalls > 0 && f.listCalls > f.listErrAfterCalls {
		return domain.Instance{}, errFakeOp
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

func (f *fakeInstanceService) ValidateInstance(
	_ context.Context, _ string, cfg *domain.InstanceConfig,
) error {
	f.record("ValidateInstance")

	if f.validateErr != nil {
		return f.validateErr
	}

	f.validateCfg = cfg

	return nil
}

// resolvedConfig builds the ResolvedConfig the fake reports for mutator
// operations: only ConfigHash carries meaning to the provider (F14).
func (f *fakeInstanceService) resolvedConfig() *domain.ResolvedConfig {
	return &domain.ResolvedConfig{
		YAML:           nil,
		ConfigHash:     f.resolvedHash,
		OverrideFlags:  nil,
		SetExpressions: nil,
	}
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
	lastImport *diskImportCall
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

type diskImportCall struct {
	name string
	path string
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
		lastImport: nil,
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

func (f *fakeDiskService) ImportDisk(_ context.Context, name, sourcePath string) error {
	f.calls = append(f.calls, "ImportDisk")

	if f.importErr != nil {
		return f.importErr
	}

	f.lastImport = &diskImportCall{name: name, path: sourcePath}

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

// ── Snapshot ────────────────────────────────────────────────────────────────

type snapshotCall struct {
	instance string
	tag      string
	id       string
}

type fakeSnapshotService struct {
	snapshots  map[string][]domain.Snapshot
	createErr  error
	deleteErr  error
	listErr    error
	findErr    error
	calls      []string
	lastCreate *snapshotCall
	lastDelete *snapshotCall
	lastFind   *snapshotCall
}

func newFakeSnapshotService() *fakeSnapshotService {
	return &fakeSnapshotService{
		snapshots:  map[string][]domain.Snapshot{},
		createErr:  nil,
		deleteErr:  nil,
		listErr:    nil,
		findErr:    nil,
		calls:      nil,
		lastCreate: nil,
		lastDelete: nil,
		lastFind:   nil,
	}
}

// baseSnapshot builds a snapshot with a fixed creation time.
func baseSnapshot(id, tag string) domain.Snapshot {
	createdAt := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	return domain.Snapshot{ID: id, Tag: tag, CreatedAt: &createdAt}
}

func (f *fakeSnapshotService) CreateSnapshot(_ context.Context, instance, tag string) error {
	f.calls = append(f.calls, "CreateSnapshot")

	if f.createErr != nil {
		return f.createErr
	}

	id := fmt.Sprintf("snap-%d", len(f.snapshots[instance])+1)
	f.lastCreate = &snapshotCall{instance: instance, tag: tag, id: id}
	f.snapshots[instance] = append(f.snapshots[instance], baseSnapshot(id, tag))

	return nil
}

func (f *fakeSnapshotService) DeleteSnapshot(_ context.Context, instance, snapshotID string) error {
	f.calls = append(f.calls, "DeleteSnapshot")

	if f.deleteErr != nil {
		return f.deleteErr
	}

	f.lastDelete = &snapshotCall{instance: instance, tag: "", id: snapshotID}

	found := false
	kept := make([]domain.Snapshot, 0, len(f.snapshots[instance]))

	for _, snap := range f.snapshots[instance] {
		if snap.ID == snapshotID {
			found = true

			continue
		}

		kept = append(kept, snap)
	}

	f.snapshots[instance] = kept

	if !found {
		return fmt.Errorf("%w: snapshot %q of instance %q", domain.ErrSnapshotNotFound, snapshotID, instance)
	}

	return nil
}

func (f *fakeSnapshotService) ListSnapshots(_ context.Context, instance string) ([]domain.Snapshot, error) {
	f.calls = append(f.calls, "ListSnapshots")

	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.snapshots[instance], nil
}

func (f *fakeSnapshotService) FindSnapshotByTag(_ context.Context, instance, tag string) (domain.Snapshot, error) {
	f.calls = append(f.calls, "FindSnapshotByTag")

	if f.findErr != nil {
		return domain.Snapshot{}, f.findErr
	}

	f.lastFind = &snapshotCall{instance: instance, tag: tag, id: ""}

	for _, snap := range f.snapshots[instance] {
		if snap.Tag == tag {
			return snap, nil
		}
	}

	return domain.Snapshot{}, fmt.Errorf("%w: tag %q of instance %q", domain.ErrSnapshotNotFound, tag, instance)
}

// ── Client ──────────────────────────────────────────────────────────────────

func newInstanceClient(svc *fakeInstanceService) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: svc, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}

// newInstanceClientWithRemote builds a client whose remote host name serves
// instances from remoteSvc; the local host serves from localSvc.
func newInstanceClientWithRemote(localSvc, remoteSvc *fakeInstanceService, remoteName string) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: localSvc, Disk: nil, Network: nil, Snapshot: nil},
		Remotes: map[string]limaProvider.HostServices{
			remoteName: {Host: nil, Instance: remoteSvc, Disk: nil, Network: nil, Snapshot: nil},
		},
	}
}

// newInstanceClientWithHost builds a client whose local host serves both
// instances and host info (template catalogue validation tests).
func newInstanceClientWithHost(instSvc *fakeInstanceService, hostSvc *fakeHostService) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: hostSvc, Instance: instSvc, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}

// newSnapshotClientWithRemote builds a client whose remote host name serves
// snapshots from remoteSvc; the local host serves snapshots from localSvc and
// instances from localInst. Remote instances are not wired: tests using this
// builder never probe remote instances.
func newSnapshotClientWithRemote(
	localSvc *fakeSnapshotService, localInst *fakeInstanceService,
	remoteSvc *fakeSnapshotService, remoteName string,
) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local: limaProvider.HostServices{
			Host: nil, Instance: localInst, Disk: nil, Network: nil, Snapshot: localSvc,
		},
		Remotes: map[string]limaProvider.HostServices{
			remoteName: {Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: remoteSvc},
		},
	}
}

func newDiskClient(svc *fakeDiskService) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: svc, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}

// newNetworkClient builds a client serving networks from svc.
func newNetworkClient(svc *fakeNetworkService) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: nil, Network: svc, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}

// newDiskClientWithRemote builds a client whose remote host name serves disks
// from remoteSvc; the local host serves from localSvc.
func newDiskClientWithRemote(localSvc, remoteSvc *fakeDiskService, remoteName string) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: localSvc, Network: nil, Snapshot: nil},
		Remotes: map[string]limaProvider.HostServices{
			remoteName: {Host: nil, Instance: nil, Disk: remoteSvc, Network: nil, Snapshot: nil},
		},
	}
}

// newNetworkClientWithRemote builds a client whose remote host name serves
// networks from remoteSvc; the local host serves from localSvc.
func newNetworkClientWithRemote(localSvc, remoteSvc *fakeNetworkService, remoteName string) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: nil, Network: localSvc, Snapshot: nil},
		Remotes: map[string]limaProvider.HostServices{
			remoteName: {Host: nil, Instance: nil, Disk: nil, Network: remoteSvc, Snapshot: nil},
		},
	}
}

func newHostClient(svc *fakeHostService) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: svc, Instance: nil, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}

// newHostClientWithRemote builds a client whose remote host name serves host
// info from remoteSvc; the local host serves from localSvc.
func newHostClientWithRemote(localSvc, remoteSvc *fakeHostService, remoteName string) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: localSvc, Instance: nil, Disk: nil, Network: nil, Snapshot: nil},
		Remotes: map[string]limaProvider.HostServices{
			remoteName: {Host: remoteSvc, Instance: nil, Disk: nil, Network: nil, Snapshot: nil},
		},
	}
}

// newHostsClient builds a client declaring the given remote host names; the
// lima_hosts data source reads names only and never touches services.
func newHostsClient(remoteNames ...string) *limaProvider.Client {
	remotes := make(map[string]limaProvider.HostServices, len(remoteNames))
	for _, name := range remoteNames {
		remotes[name] = limaProvider.HostServices{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil}
	}

	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: nil, Disk: nil, Network: nil, Snapshot: nil},
		Remotes:        remotes,
	}
}

// newSnapshotClient builds a client for the snapshot resource. inst backs the
// plan-time VM backend check and the read/delete instance-existence probes;
// pass nil only for tests that never reach those paths.
func newSnapshotClient(svc *fakeSnapshotService, inst *fakeInstanceService) *limaProvider.Client {
	return &limaProvider.Client{
		DefaultTimeout: 0,
		NamePrefix:     "",
		Local:          limaProvider.HostServices{Host: nil, Instance: inst, Disk: nil, Network: nil, Snapshot: svc},
		Remotes:        map[string]limaProvider.HostServices{},
	}
}
