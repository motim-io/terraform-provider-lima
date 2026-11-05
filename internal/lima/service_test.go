package lima_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
)

// mockControllerClient implements lima.ControllerClient for Service testing.
type mockControllerClient struct {
	createInstanceFn   func(ctx context.Context, name string, resolved *lima.ResolvedConfig) error
	cloneInstanceFn    func(ctx context.Context, from, name string, resolved *lima.ResolvedConfig) error
	deleteInstanceFn   func(ctx context.Context, name string) error
	listInstanceFn     func(ctx context.Context, name string) (lima.Instance, error)
	listAllInstancesFn func(ctx context.Context) ([]lima.Instance, error)
	startInstanceFn    func(ctx context.Context, name string) error
	stopInstanceFn     func(ctx context.Context, name string) error
	renameInstanceFn   func(ctx context.Context, oldName, newName string) error
	createDiskFn       func(ctx context.Context, name string, sizeBytes int64, format lima.DiskFormat) error
	resizeDiskFn       func(ctx context.Context, name string, sizeBytes int64) error
	deleteDiskFn       func(ctx context.Context, name string) error
	importDiskFn       func(ctx context.Context, name, sourcePath string) error
	listDiskFn         func(ctx context.Context, name string) (lima.Disk, error)
	listAllDisksFn     func(ctx context.Context) ([]lima.Disk, error)
	createNetworkFn    func(ctx context.Context, name string, mode lima.NetworkCreateMode, bridgeAddress, interfaceName string) error
	deleteNetworkFn    func(ctx context.Context, name string) error
	listNetworkFn      func(ctx context.Context, name string) (lima.Network, error)
	listAllNetworksFn  func(ctx context.Context) ([]lima.Network, error)
	infoFn             func(ctx context.Context) (lima.HostInfo, error)
	checkVersionFn     func(ctx context.Context) (string, error)
	versionFn          func(ctx context.Context) (interfaces.Version, error)
	protectInstanceFn  func(ctx context.Context, name string) error
	unprotectFn        func(ctx context.Context, name string) error
	enableAutoFn       func(ctx context.Context, name string) error
	disableAutoFn      func(ctx context.Context, name string) error
	editInstanceFn     func(ctx context.Context, name string, resolved *lima.ResolvedConfig) error
	resolveTplFn       func(ctx context.Context, ref string) (lima.Template, error)
	protectCalls       int
	unprotectCalls     int
	enableAutoCalls    int
	disableAutoCalls   int
}

func (m *mockControllerClient) CreateInstance(ctx context.Context, name string, resolved *lima.ResolvedConfig) error {
	if m.createInstanceFn != nil {
		return m.createInstanceFn(ctx, name, resolved)
	}
	return nil
}

func (m *mockControllerClient) CloneInstance(ctx context.Context, from, name string, resolved *lima.ResolvedConfig) error {
	if m.cloneInstanceFn != nil {
		return m.cloneInstanceFn(ctx, from, name, resolved)
	}
	return nil
}

func (m *mockControllerClient) DeleteInstance(ctx context.Context, name string) error {
	if m.deleteInstanceFn != nil {
		return m.deleteInstanceFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) ListInstance(ctx context.Context, name string) (lima.Instance, error) {
	if m.listInstanceFn != nil {
		return m.listInstanceFn(ctx, name)
	}
	return lima.Instance{}, nil
}

func (m *mockControllerClient) ListAllInstances(ctx context.Context) ([]lima.Instance, error) {
	if m.listAllInstancesFn != nil {
		return m.listAllInstancesFn(ctx)
	}
	return nil, nil
}

func (m *mockControllerClient) StartInstance(ctx context.Context, name string) error {
	if m.startInstanceFn != nil {
		return m.startInstanceFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) StopInstance(ctx context.Context, name string) error {
	if m.stopInstanceFn != nil {
		return m.stopInstanceFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) RenameInstance(ctx context.Context, oldName, newName string) error {
	if m.renameInstanceFn != nil {
		return m.renameInstanceFn(ctx, oldName, newName)
	}
	return nil
}

func (m *mockControllerClient) CreateDisk(ctx context.Context, name string, sizeBytes int64, format lima.DiskFormat) error {
	if m.createDiskFn != nil {
		return m.createDiskFn(ctx, name, sizeBytes, format)
	}
	return nil
}

func (m *mockControllerClient) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	if m.resizeDiskFn != nil {
		return m.resizeDiskFn(ctx, name, sizeBytes)
	}
	return nil
}

func (m *mockControllerClient) DeleteDisk(ctx context.Context, name string) error {
	if m.deleteDiskFn != nil {
		return m.deleteDiskFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) ImportDisk(ctx context.Context, name, sourcePath string) error {
	if m.importDiskFn != nil {
		return m.importDiskFn(ctx, name, sourcePath)
	}
	return nil
}

func (m *mockControllerClient) ListDisk(ctx context.Context, name string) (lima.Disk, error) {
	if m.listDiskFn != nil {
		return m.listDiskFn(ctx, name)
	}
	return lima.Disk{}, nil
}

func (m *mockControllerClient) ListAllDisks(ctx context.Context) ([]lima.Disk, error) {
	if m.listAllDisksFn != nil {
		return m.listAllDisksFn(ctx)
	}
	return nil, nil
}

func (m *mockControllerClient) CreateNetwork(ctx context.Context, name string, mode lima.NetworkCreateMode,
	bridgeAddress, interfaceName string,
) error {
	if m.createNetworkFn != nil {
		return m.createNetworkFn(ctx, name, mode, bridgeAddress, interfaceName)
	}
	return nil
}

func (m *mockControllerClient) DeleteNetwork(ctx context.Context, name string) error {
	if m.deleteNetworkFn != nil {
		return m.deleteNetworkFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) ListNetwork(ctx context.Context, name string) (lima.Network, error) {
	if m.listNetworkFn != nil {
		return m.listNetworkFn(ctx, name)
	}
	return lima.Network{}, nil
}

func (m *mockControllerClient) ListAllNetworks(ctx context.Context) ([]lima.Network, error) {
	if m.listAllNetworksFn != nil {
		return m.listAllNetworksFn(ctx)
	}
	return nil, nil
}

func (m *mockControllerClient) Info(ctx context.Context) (lima.HostInfo, error) {
	if m.infoFn != nil {
		return m.infoFn(ctx)
	}
	return lima.HostInfo{}, nil
}

func (m *mockControllerClient) CheckVersion(ctx context.Context) (string, error) {
	if m.checkVersionFn != nil {
		return m.checkVersionFn(ctx)
	}
	return "", nil
}

func (m *mockControllerClient) Version(ctx context.Context) (interfaces.Version, error) {
	if m.versionFn != nil {
		return m.versionFn(ctx)
	}
	return nil, nil
}

func (m *mockControllerClient) ProtectInstance(ctx context.Context, name string) error {
	m.protectCalls++
	if m.protectInstanceFn != nil {
		return m.protectInstanceFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) UnprotectInstance(ctx context.Context, name string) error {
	m.unprotectCalls++
	if m.unprotectFn != nil {
		return m.unprotectFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) EnableAutostart(ctx context.Context, name string) error {
	m.enableAutoCalls++
	if m.enableAutoFn != nil {
		return m.enableAutoFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) DisableAutostart(ctx context.Context, name string) error {
	m.disableAutoCalls++
	if m.disableAutoFn != nil {
		return m.disableAutoFn(ctx, name)
	}
	return nil
}

func (m *mockControllerClient) EditInstance(ctx context.Context, name string, resolved *lima.ResolvedConfig) error {
	if m.editInstanceFn != nil {
		return m.editInstanceFn(ctx, name, resolved)
	}
	return nil
}

func (m *mockControllerClient) ResolveTemplate(ctx context.Context, ref string) (lima.Template, error) {
	if m.resolveTplFn != nil {
		return m.resolveTplFn(ctx, ref)
	}
	return lima.Template{}, nil
}

// mockVersion implements interfaces.Version for testing.
type mockVersion struct {
	major, minor, patch int
}

func (v *mockVersion) LessThan(other interfaces.Version) bool {
	// Simple comparison using Original() strings for testing.
	// In production, this compares semantic version components.
	return v.Original() < other.Original()
}

func (v *mockVersion) GreaterThan(other interfaces.Version) bool {
	return other.LessThan(v)
}

func (v *mockVersion) Original() string {
	return "2.2.1"
}

func (v *mockVersion) Parse(s string) (interfaces.Version, error) {
	return &mockVersion{}, nil
}

// newTestService creates a Service with nil KeyedLock to skip AwaitSharedSetup.
func newTestService(ctrl *mockControllerClient) *lima.Service {
	return &lima.Service{
		Controller:   ctrl,
		ConfigRouter: nil,
		KeyedLock:    nil,
		Poller:       lima.NewPoller(lima.PollerOptions{Timeout: 5 * time.Second, MaxRetries: 3}),
		Timeout:      30 * time.Second,
	}
}

// ── Factory Tests ─────────────────────────────────────────────────────────────

func TestNewService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mockCtrl := &mockControllerClient{}
	keyedLock := &lima.KeyedLock{}
	poller := lima.NewPoller(lima.PollerOptions{Timeout: 5 * time.Second})

	svc := lima.NewService(mockCtrl, nil, keyedLock, poller,
		30*time.Second, 60*time.Second, lima.ServiceOptions{})

	if svc == nil {
		t.Fatal("NewService() returned nil")
	}

	if svc.Timeout != 30*time.Second {
		t.Errorf("Service.Timeout = %v, want 30s", svc.Timeout)
	}

	if svc.StartTimeout != 60*time.Second {
		t.Errorf("Service.StartTimeout = %v, want 60s", svc.StartTimeout)
	}
}

func TestNewDefaultService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := lima.NewDefaultService()

	if svc == nil {
		t.Fatal("NewDefaultService() returned nil")
	}

	if svc.Controller == nil {
		t.Error("Service.Controller is nil")
	}

	if svc.ConfigRouter == nil {
		t.Error("Service.ConfigRouter is nil")
	}

	if svc.Poller == nil {
		t.Error("Service.Poller is nil")
	}

	if svc.Timeout == 0 {
		t.Error("Service.Timeout is zero")
	}

	if svc.StartTimeout == 0 {
		t.Error("Service.StartTimeout is zero")
	}
}

// ── Instance Tests ────────────────────────────────────────────────────────────

func TestServiceCreateInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name      string
		err       error
		wantErr   bool
		errSubstr string
	}{
		{
			name:    "success",
			err:     nil,
			wantErr: false,
		},
		{
			name:      "controller error",
			err:       errors.New("controller failed"),
			wantErr:   true,
			errSubstr: "create instance: controller failed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := &mockControllerClient{
				createInstanceFn: func(ctx context.Context, name string, resolved *lima.ResolvedConfig) error {
					return tc.err
				},
			}

			svc := newTestService(ctrl)
			err := svc.CreateInstance(t.Context(), "test-instance", nil)

			if tc.wantErr {
				if err == nil {
					t.Fatal("CreateInstance() expected error, got nil")
				}
				if err.Error() != tc.errSubstr {
					t.Errorf("CreateInstance() error = %q, want %q", err.Error(), tc.errSubstr)
				}
				return
			}

			if err != nil {
				t.Errorf("CreateInstance() unexpected error = %v", err)
			}
		})
	}
}

func TestServiceCloneInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		cloneInstanceFn: func(ctx context.Context, from, name string, resolved *lima.ResolvedConfig) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.CloneInstance(t.Context(), "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

func TestServiceDeleteInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	callCount := 0
	ctrl := &mockControllerClient{
		deleteInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
		listInstanceFn: func(ctx context.Context, name string) (lima.Instance, error) {
			callCount++
			if callCount == 1 {
				return lima.Instance{}, lima.ErrInstanceNotFound
			}
			return lima.Instance{}, lima.ErrInstanceNotFound
		},
	}

	svc := newTestService(ctrl)
	err := svc.DeleteInstance(t.Context(), "test-instance")
	if err != nil {
		t.Errorf("DeleteInstance() error = %v", err)
	}
}

func TestServiceListInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		listInstanceFn: func(ctx context.Context, name string) (lima.Instance, error) {
			return lima.Instance{Name: "test", Status: "running"}, nil
		},
	}

	svc := newTestService(ctrl)
	inst, err := svc.ListInstance(t.Context(), "test")
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if inst.Name != "test" {
		t.Errorf("ListInstance() name = %q, want %q", inst.Name, "test")
	}
}

func TestServiceListAllInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		listAllInstancesFn: func(ctx context.Context) ([]lima.Instance, error) {
			return []lima.Instance{{Name: "inst1"}, {Name: "inst2"}}, nil
		},
	}

	svc := newTestService(ctrl)
	insts, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(insts) != 2 {
		t.Errorf("ListAllInstances() returned %d instances, want 2", len(insts))
	}
}

func TestServiceStartInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		startInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := &lima.Service{
		Controller:   ctrl,
		StartTimeout: 60 * time.Second,
		Poller:       lima.NewPoller(lima.PollerOptions{Timeout: 5 * time.Second}),
	}

	err := svc.StartInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StartInstance() error = %v", err)
	}
}

func TestServiceStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		stopInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.StopInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StopInstance() error = %v", err)
	}
}

func TestServiceRenameInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		renameInstanceFn: func(ctx context.Context, oldName, newName string) error {
			return errors.New("rename failed")
		},
	}

	svc := newTestService(ctrl)
	err := svc.RenameInstance(t.Context(), "old", "new")
	if err == nil {
		t.Fatal("RenameInstance() expected error, got nil")
	}

	if !errors.Is(err, errTestSomething) {
		// Just check it wrapped the error properly
		if err.Error() == "" {
			t.Error("RenameInstance() error is empty")
		}
	}
}

// ── Disk Tests ────────────────────────────────────────────────────────────────

func TestServiceCreateDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		createDiskFn: func(ctx context.Context, name string, sizeBytes int64, format lima.DiskFormat) error {
			return nil
		},
		listDiskFn: func(ctx context.Context, name string) (lima.Disk, error) {
			return lima.Disk{}, lima.ErrDiskNotFound
		},
	}

	svc := newTestService(ctrl)
	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Errorf("CreateDisk() error = %v", err)
	}
}

func TestServiceResizeDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		resizeDiskFn: func(ctx context.Context, name string, sizeBytes int64) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.ResizeDisk(t.Context(), "data", 2048)
	if err != nil {
		t.Errorf("ResizeDisk() error = %v", err)
	}
}

func TestServiceDeleteDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		deleteDiskFn: func(ctx context.Context, name string) error {
			return nil
		},
		listDiskFn: func(ctx context.Context, name string) (lima.Disk, error) {
			return lima.Disk{}, lima.ErrDiskNotFound
		},
	}

	svc := newTestService(ctrl)
	err := svc.DeleteDisk(t.Context(), "data")
	if err != nil {
		t.Errorf("DeleteDisk() error = %v", err)
	}
}

func TestServiceImportDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		importDiskFn: func(ctx context.Context, name, sourcePath string) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.ImportDisk(t.Context(), "data", "/path/to/disk")
	if err != nil {
		t.Errorf("ImportDisk() error = %v", err)
	}
}

func TestServiceListDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		listDiskFn: func(ctx context.Context, name string) (lima.Disk, error) {
			return lima.Disk{Name: "data", Size: 1024}, nil
		},
	}

	svc := newTestService(ctrl)
	disk, err := svc.ListDisk(t.Context(), "data")
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	if disk.Name != "data" {
		t.Errorf("ListDisk() name = %q, want %q", disk.Name, "data")
	}
}

func TestServiceListAllDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		listAllDisksFn: func(ctx context.Context) ([]lima.Disk, error) {
			return []lima.Disk{{Name: "disk1", Size: 1024}}, nil
		},
	}

	svc := newTestService(ctrl)
	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) != 1 {
		t.Errorf("ListAllDisks() returned %d disks, want 1", len(disks))
	}
}

// ── Network Tests ─────────────────────────────────────────────────────────────

func TestServiceCreateNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		createNetworkFn: func(ctx context.Context, name string, mode lima.NetworkCreateMode,
			bridgeAddress, interfaceName string,
		) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateUserV2, "", "")
	if err != nil {
		t.Errorf("CreateNetwork() error = %v", err)
	}
}

func TestServiceDeleteNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		deleteNetworkFn: func(ctx context.Context, name string) error {
			return nil
		},
		listNetworkFn: func(ctx context.Context, name string) (lima.Network, error) {
			return lima.Network{}, lima.ErrNetworkNotFound
		},
	}

	svc := newTestService(ctrl)
	err := svc.DeleteNetwork(t.Context(), "mynet")
	if err != nil {
		t.Errorf("DeleteNetwork() error = %v", err)
	}
}

func TestServiceListNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		listNetworkFn: func(ctx context.Context, name string) (lima.Network, error) {
			return lima.Network{Name: "mynet", Mode: lima.NetworkModeCreateUserV2}, nil
		},
	}

	svc := newTestService(ctrl)
	net, err := svc.ListNetwork(t.Context(), "mynet")
	if err != nil {
		t.Fatalf("ListNetwork() error = %v", err)
	}

	if net.Name != "mynet" {
		t.Errorf("ListNetwork() name = %q, want %q", net.Name, "mynet")
	}
}

func TestServiceListAllNetworks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		listAllNetworksFn: func(ctx context.Context) ([]lima.Network, error) {
			return []lima.Network{{Name: "net1"}}, nil
		},
	}

	svc := newTestService(ctrl)
	nets, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	if len(nets) != 1 {
		t.Errorf("ListAllNetworks() returned %d networks, want 1", len(nets))
	}
}

// ── Info/Version Tests ────────────────────────────────────────────────────────

func TestServiceInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		infoFn: func(ctx context.Context) (lima.HostInfo, error) {
			return lima.HostInfo{Version: "2.2.1"}, nil
		},
	}

	svc := newTestService(ctrl)
	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Version != "2.2.1" {
		t.Errorf("Info() version = %q, want %q", info.Version, "2.2.1")
	}
}

func TestServiceCheckVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		checkVersionFn: func(ctx context.Context) (string, error) {
			return "", nil
		},
	}

	svc := newTestService(ctrl)
	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	if warn != "" {
		t.Errorf("CheckVersion() warning = %q, want empty", warn)
	}
}

func TestServiceVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		versionFn: func(ctx context.Context) (interfaces.Version, error) {
			return &mockVersion{major: 2, minor: 2, patch: 1}, nil
		},
	}

	svc := newTestService(ctrl)
	v, err := svc.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if v == nil {
		t.Error("Version() returned nil")
	}
}

// ── Template Tests ────────────────────────────────────────────────────────────

func TestServiceResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		resolveTplFn: func(ctx context.Context, ref string) (lima.Template, error) {
			return lima.Template{Images: []lima.TemplateImage{{Location: "ubuntu.img"}}}, nil
		},
	}

	svc := newTestService(ctrl)
	tpl, err := svc.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tpl.Images) != 1 {
		t.Errorf("ResolveTemplate() images = %d, want 1", len(tpl.Images))
	}
}

// ── Protection/Autostart Tests ────────────────────────────────────────────────

func TestServiceProtectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		protectInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.ProtectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("ProtectInstance() error = %v", err)
	}

	if ctrl.protectCalls != 1 {
		t.Errorf("ProtectInstance() calls = %d, want 1", ctrl.protectCalls)
	}
}

func TestServiceUnprotectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		unprotectFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.UnprotectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("UnprotectInstance() error = %v", err)
	}

	if ctrl.unprotectCalls != 1 {
		t.Errorf("UnprotectInstance() calls = %d, want 1", ctrl.unprotectCalls)
	}
}

func TestServiceEnableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		enableAutoFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.EnableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("EnableAutostart() error = %v", err)
	}

	if ctrl.enableAutoCalls != 1 {
		t.Errorf("EnableAutostart() calls = %d, want 1", ctrl.enableAutoCalls)
	}
}

func TestServiceDisableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		disableAutoFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.DisableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("DisableAutostart() error = %v", err)
	}

	if ctrl.disableAutoCalls != 1 {
		t.Errorf("DisableAutostart() calls = %d, want 1", ctrl.disableAutoCalls)
	}
}

func TestServiceEditInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		editInstanceFn: func(ctx context.Context, name string, resolved *lima.ResolvedConfig) error {
			return nil
		},
	}

	svc := newTestService(ctrl)
	err := svc.EditInstance(t.Context(), "test", nil)
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

func TestServiceVerifyTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		resolveTplFn: func(ctx context.Context, ref string) (lima.Template, error) {
			return lima.Template{Images: []lima.TemplateImage{{Location: "ubuntu.img"}}}, nil
		},
	}

	svc := newTestService(ctrl)

	// Test with valid config JSON that has image locations
	inst := lima.Instance{
		Config: []byte(`{"images":[{"location":"ubuntu.img"}]}`),
	}

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	// Should be TemplateConsistent since instance and template share the same image location
	if match != lima.TemplateConsistent {
		t.Errorf("VerifyTemplate() = %v, want TemplateConsistent", match)
	}
}

func TestServiceVerifyTemplate_NoImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{
		resolveTplFn: func(ctx context.Context, ref string) (lima.Template, error) {
			return lima.Template{}, nil
		},
	}

	svc := newTestService(ctrl)

	inst := lima.Instance{
		Config: []byte(`{}`),
	}

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if match != lima.TemplateUnknown {
		t.Errorf("VerifyTemplate() = %v, want TemplateUnknown", match)
	}
}

func TestServiceVerifyTemplate_ParseError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockControllerClient{}

	svc := newTestService(ctrl)

	inst := lima.Instance{
		Config: []byte(`not valid json`),
	}

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err == nil {
		t.Fatal("VerifyTemplate() expected error, got nil")
	}

	if match != lima.TemplateUnknown {
		t.Errorf("VerifyTemplate() = %v, want TemplateUnknown", match)
	}
}
