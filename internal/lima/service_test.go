package lima_test

import (
	"context"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi/interfaces"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// zeroInstance returns a fully-initialized zero-value Instance.
func zeroInstance() lima.Instance {
	var (
		nilInt *int
		nilStr *string
	)

	return lima.Instance{
		Name:                  "",
		Hostname:              "",
		Status:                "",
		Dir:                   "",
		Type:                  "",
		Arch:                  "",
		CPUs:                  0,
		Memory:                0,
		Disk:                  0,
		SSHAddress:            "",
		SSHConfigFile:         "",
		SSHLocalPort:          nilInt,
		AutoStartedIdentifier: nilStr,
		AdditionalDisks:       nil,
		Protected:             false,
		LimaVersion:           "",
		Param:                 nil,
		DriverPID:             nilInt,
		HostAgentPID:          nilInt,
		Errors:                nil,
		Message:               "",
		Networks:              nil,
		Config:                nil,
	}
}

// zeroDisk returns a fully-initialized zero-value Disk.
func zeroDisk() lima.Disk {
	return lima.Disk{
		Name:        "",
		Size:        0,
		Format:      "",
		Dir:         "",
		Instance:    "",
		InstanceDir: "",
		MountPoint:  "",
		FSType:      "",
	}
}

// zeroNetwork returns a fully-initialized zero-value Network.
func zeroNetwork() lima.Network {
	return lima.Network{
		Name:      "",
		Mode:      "",
		Gateway:   "",
		Netmask:   "",
		Interface: "",
	}
}

// zeroHostInfo returns a fully-initialized zero-value HostInfo.
func zeroHostInfo() lima.HostInfo {
	return lima.HostInfo{
		Version:   "",
		LimaHome:  "",
		VMTypes:   nil,
		HostOS:    "",
		HostArch:  "",
		Templates: nil,
	}
}

// zeroTemplate returns a fully-initialized zero-value Template.
func zeroTemplate() lima.Template {
	return lima.Template{
		Images: nil,
	}
}

// mockCtrl implements lima.ControllerClient with all fields initialized.
type mockCtrl struct {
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
	createNetworkFn    func(ctx context.Context, name string, mode lima.NetworkCreateMode,
		bridgeAddress, interfaceName string) error
	deleteNetworkFn  func(ctx context.Context, name string) error
	listNetworkFn    func(ctx context.Context, name string) (lima.Network, error)
	listAllNetworks  func(ctx context.Context) ([]lima.Network, error)
	infoFn           func(ctx context.Context) (lima.HostInfo, error)
	checkVersionFn   func(ctx context.Context) (string, error)
	versionFn        func(ctx context.Context) (interfaces.Version, error)
	protectFn        func(ctx context.Context, name string) error
	unprotectFn      func(ctx context.Context, name string) error
	enableAutoFn     func(ctx context.Context, name string) error
	disableAutoFn    func(ctx context.Context, name string) error
	editInstanceFn   func(ctx context.Context, name string, resolved *lima.ResolvedConfig) error
	resolveTplFn     func(ctx context.Context, ref string) (lima.Template, error)
	protectCalls     int
	unprotectCalls   int
	enableAutoCalls  int
	disableAutoCalls int
}

func (m *mockCtrl) CreateInstance(ctx context.Context, name string,
	resolved *lima.ResolvedConfig,
) error {
	if m.createInstanceFn != nil {
		return m.createInstanceFn(ctx, name, resolved)
	}

	return nil
}

func (m *mockCtrl) CloneInstance(ctx context.Context, from, name string,
	resolved *lima.ResolvedConfig,
) error {
	if m.cloneInstanceFn != nil {
		return m.cloneInstanceFn(ctx, from, name, resolved)
	}

	return nil
}

func (m *mockCtrl) DeleteInstance(ctx context.Context, name string) error {
	if m.deleteInstanceFn != nil {
		return m.deleteInstanceFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) ListInstance(ctx context.Context, name string) (lima.Instance, error) {
	if m.listInstanceFn != nil {
		return m.listInstanceFn(ctx, name)
	}

	return zeroInstance(), nil
}

func (m *mockCtrl) ListAllInstances(ctx context.Context) ([]lima.Instance, error) {
	if m.listAllInstancesFn != nil {
		return m.listAllInstancesFn(ctx)
	}

	return nil, nil
}

func (m *mockCtrl) StartInstance(ctx context.Context, name string) error {
	if m.startInstanceFn != nil {
		return m.startInstanceFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) StopInstance(ctx context.Context, name string) error {
	if m.stopInstanceFn != nil {
		return m.stopInstanceFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) RenameInstance(ctx context.Context, oldName, newName string) error {
	if m.renameInstanceFn != nil {
		return m.renameInstanceFn(ctx, oldName, newName)
	}

	return nil
}

func (m *mockCtrl) CreateDisk(ctx context.Context, name string, sizeBytes int64,
	format lima.DiskFormat,
) error {
	if m.createDiskFn != nil {
		return m.createDiskFn(ctx, name, sizeBytes, format)
	}

	return nil
}

func (m *mockCtrl) ResizeDisk(ctx context.Context, name string, sizeBytes int64) error {
	if m.resizeDiskFn != nil {
		return m.resizeDiskFn(ctx, name, sizeBytes)
	}

	return nil
}

func (m *mockCtrl) DeleteDisk(ctx context.Context, name string) error {
	if m.deleteDiskFn != nil {
		return m.deleteDiskFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) ImportDisk(ctx context.Context, name, sourcePath string) error {
	if m.importDiskFn != nil {
		return m.importDiskFn(ctx, name, sourcePath)
	}

	return nil
}

func (m *mockCtrl) ListDisk(ctx context.Context, name string) (lima.Disk, error) {
	if m.listDiskFn != nil {
		return m.listDiskFn(ctx, name)
	}

	return zeroDisk(), nil
}

func (m *mockCtrl) ListAllDisks(ctx context.Context) ([]lima.Disk, error) {
	if m.listAllDisksFn != nil {
		return m.listAllDisksFn(ctx)
	}

	return nil, nil
}

func (m *mockCtrl) CreateNetwork(ctx context.Context, name string,
	mode lima.NetworkCreateMode, bridgeAddress, interfaceName string,
) error {
	if m.createNetworkFn != nil {
		return m.createNetworkFn(ctx, name, mode, bridgeAddress, interfaceName)
	}

	return nil
}

func (m *mockCtrl) DeleteNetwork(ctx context.Context, name string) error {
	if m.deleteNetworkFn != nil {
		return m.deleteNetworkFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) ListNetwork(ctx context.Context, name string) (lima.Network, error) {
	if m.listNetworkFn != nil {
		return m.listNetworkFn(ctx, name)
	}

	return zeroNetwork(), nil
}

func (m *mockCtrl) ListAllNetworks(ctx context.Context) ([]lima.Network, error) {
	if m.listAllNetworks != nil {
		return m.listAllNetworks(ctx)
	}

	return nil, nil
}

func (m *mockCtrl) Info(ctx context.Context) (lima.HostInfo, error) {
	if m.infoFn != nil {
		return m.infoFn(ctx)
	}

	return zeroHostInfo(), nil
}

func (m *mockCtrl) CheckVersion(ctx context.Context) (string, error) {
	if m.checkVersionFn != nil {
		return m.checkVersionFn(ctx)
	}

	return "", nil
}

func (m *mockCtrl) Version(ctx context.Context) (interfaces.Version, error) {
	if m.versionFn != nil {
		return m.versionFn(ctx)
	}

	return zeroVer{}, nil
}

func (m *mockCtrl) ProtectInstance(ctx context.Context, name string) error {
	m.protectCalls++
	if m.protectFn != nil {
		return m.protectFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) UnprotectInstance(ctx context.Context, name string) error {
	m.unprotectCalls++
	if m.unprotectFn != nil {
		return m.unprotectFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) EnableAutostart(ctx context.Context, name string) error {
	m.enableAutoCalls++
	if m.enableAutoFn != nil {
		return m.enableAutoFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) DisableAutostart(ctx context.Context, name string) error {
	m.disableAutoCalls++
	if m.disableAutoFn != nil {
		return m.disableAutoFn(ctx, name)
	}

	return nil
}

func (m *mockCtrl) EditInstance(ctx context.Context, name string,
	resolved *lima.ResolvedConfig,
) error {
	if m.editInstanceFn != nil {
		return m.editInstanceFn(ctx, name, resolved)
	}

	return nil
}

func (m *mockCtrl) ResolveTemplate(ctx context.Context, ref string) (lima.Template, error) {
	if m.resolveTplFn != nil {
		return m.resolveTplFn(ctx, ref)
	}

	return zeroTemplate(), nil
}

// newMockCtrl returns a fully-initialized zero-value mockCtrl.

func newMockCtrl() *mockCtrl {
	return &mockCtrl{}
}

// zeroVer implements interfaces.Version.

type zeroVer struct{}

func (zeroVer) LessThan(other interfaces.Version) bool { return false }
func (zeroVer) GreaterThan(other interfaces.Version) bool {
	return false
}

func (zeroVer) Original() string {
	return "2.2.1"
}

func (zeroVer) Parse(s string) (interfaces.Version, error) {
	return zeroVer{}, nil
}

// newSvc builds a Service with nil KeyedLock to skip AwaitSharedSetup.

func newSvc(ctrl *mockCtrl) *lima.Service {
	return &lima.Service{
		Controller:   ctrl,
		ConfigRouter: nil,
		KeyedLock:    nil,
		Poller:       lima.NewPoller(pollerOpts()),
		Timeout:      30 * time.Second,
	}
}

func pollerOpts() lima.PollerOptions {
	return lima.PollerOptions{
		Timeout:    5 * time.Second,
		MaxRetries: 3,
	}
}

// TestNewService verifies Service creation.

func TestNewService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	poller := lima.NewPoller(pollerOpts())
	svc := lima.NewService(newMockCtrl(), nil, &lima.KeyedLock{},
		poller, 30*time.Second, 60*time.Second, lima.ServiceOptions{})

	if svc == nil {
		t.Fatal("NewService() returned nil")
	}

	if svc.Timeout != 30*time.Second {
		t.Errorf("Timeout = %v, want 30s", svc.Timeout)
	}

	if svc.StartTimeout != 60*time.Second {
		t.Errorf("StartTimeout = %v, want 60s", svc.StartTimeout)
	}
}

// TestNewDefaultService verifies default Service creation.

func TestNewDefaultService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := lima.NewDefaultService()

	if svc == nil {
		t.Fatal("NewDefaultService() returned nil")
	}

	if svc.Controller == nil {
		t.Error("Controller is nil")
	}

	if svc.ConfigRouter == nil {
		t.Error("ConfigRouter is nil")
	}

	if svc.Poller == nil {
		t.Error("Poller is nil")
	}

	if svc.Timeout == 0 {
		t.Error("Timeout is zero")
	}

	if svc.StartTimeout == 0 {
		t.Error("StartTimeout is zero")
	}
}

// TestServiceCreateInstance verifies CreateInstance delegation.

func TestServiceCreateInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testCases := []struct {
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
			err:       errTestSomething,
			wantErr:   true,
			errSubstr: "create instance: something else",
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			ctrl := &mockCtrl{
				createInstanceFn: func(ctx context.Context, name string,
					resolved *lima.ResolvedConfig,
				) error {
					return testCase.err
				},
			}

			svc := newSvc(ctrl)
			err := svc.CreateInstance(t.Context(), "inst", nil)

			if testCase.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}

				if err.Error() != testCase.errSubstr {
					t.Errorf("error = %q, want %q", err.Error(), testCase.errSubstr)
				}

				return
			}

			if err != nil {
				t.Errorf("unexpected error = %v", err)
			}
		})
	}
}

// TestServiceCloneInstance verifies CloneInstance delegation.

func TestServiceCloneInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		cloneInstanceFn: func(ctx context.Context, from, name string,
			resolved *lima.ResolvedConfig,
		) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.CloneInstance(t.Context(), "src", "dst", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// TestServiceDeleteInstance verifies DeleteInstance delegation.

func TestServiceDeleteInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		deleteInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
		listInstanceFn: func(ctx context.Context, name string) (lima.Instance, error) {
			return zeroInstance(), lima.ErrInstanceNotFound
		},
	}

	svc := newSvc(ctrl)

	err := svc.DeleteInstance(t.Context(), "inst")
	if err != nil {
		t.Errorf("DeleteInstance() error = %v", err)
	}
}

// TestServiceListInstance verifies ListInstance delegation.

func TestServiceListInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		listInstanceFn: func(ctx context.Context, name string) (lima.Instance, error) {
			return zeroInstance(), nil
		},
	}

	svc := newSvc(ctrl)

	inst, err := svc.ListInstance(t.Context(), "test")
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	_ = inst // instance returned but we just check no error
}

// TestServiceListAllInstances verifies ListAllInstances delegation.

func TestServiceListAllInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		listAllInstancesFn: func(ctx context.Context) ([]lima.Instance, error) {
			return []lima.Instance{zeroInstance(), zeroInstance()}, nil
		},
	}

	svc := newSvc(ctrl)

	insts, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(insts) != 2 {
		t.Errorf("returned %d, want 2", len(insts))
	}
}

// TestServiceStartInstance verifies StartInstance delegation.

func TestServiceStartInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		startInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := &lima.Service{
		Controller:   ctrl,
		StartTimeout: 60 * time.Second,
		Poller:       lima.NewPoller(pollerOpts()),
	}

	err := svc.StartInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StartInstance() error = %v", err)
	}
}

// TestServiceStopInstance verifies StopInstance delegation.

func TestServiceStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		stopInstanceFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.StopInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StopInstance() error = %v", err)
	}
}

// TestServiceRenameInstance verifies RenameInstance delegation.

func TestServiceRenameInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		renameInstanceFn: func(ctx context.Context, oldName, newName string) error {
			return errTestSomething
		},
	}

	svc := newSvc(ctrl)

	err := svc.RenameInstance(t.Context(), "old", "new")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// TestServiceCreateDisk verifies CreateDisk delegation.

func TestServiceCreateDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		createDiskFn: func(ctx context.Context, name string,
			sizeBytes int64, format lima.DiskFormat,
		) error {
			return nil
		},
		listDiskFn: func(ctx context.Context, name string) (lima.Disk, error) {
			return zeroDisk(), lima.ErrDiskNotFound
		},
	}

	svc := newSvc(ctrl)

	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Errorf("CreateDisk() error = %v", err)
	}
}

// TestServiceResizeDisk verifies ResizeDisk delegation.

func TestServiceResizeDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		resizeDiskFn: func(ctx context.Context, name string, sizeBytes int64) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 2048)
	if err != nil {
		t.Errorf("ResizeDisk() error = %v", err)
	}
}

// TestServiceDeleteDisk verifies DeleteDisk delegation.

func TestServiceDeleteDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		deleteDiskFn: func(ctx context.Context, name string) error {
			return nil
		},
		listDiskFn: func(ctx context.Context, name string) (lima.Disk, error) {
			return zeroDisk(), lima.ErrDiskNotFound
		},
	}

	svc := newSvc(ctrl)

	err := svc.DeleteDisk(t.Context(), "data")
	if err != nil {
		t.Errorf("DeleteDisk() error = %v", err)
	}
}

// TestServiceImportDisk verifies ImportDisk delegation.

func TestServiceImportDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		importDiskFn: func(ctx context.Context, name, sourcePath string) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.ImportDisk(t.Context(), "data", "/path")
	if err != nil {
		t.Errorf("ImportDisk() error = %v", err)
	}
}

// TestServiceListDisk verifies ListDisk delegation.

func TestServiceListDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		listDiskFn: func(ctx context.Context, name string) (lima.Disk, error) {
			return zeroDisk(), nil
		},
	}

	svc := newSvc(ctrl)

	disk, err := svc.ListDisk(t.Context(), "data")
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	_ = disk
}

// TestServiceListAllDisks verifies ListAllDisks delegation.

func TestServiceListAllDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		listAllDisksFn: func(ctx context.Context) ([]lima.Disk, error) {
			return []lima.Disk{zeroDisk()}, nil
		},
	}

	svc := newSvc(ctrl)

	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) != 1 {
		t.Errorf("returned %d, want 1", len(disks))
	}
}

// TestServiceCreateNetwork verifies CreateNetwork delegation.

func TestServiceCreateNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		createNetworkFn: func(ctx context.Context, name string,
			mode lima.NetworkCreateMode, bridgeAddress, interfaceName string,
		) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.CreateNetwork(t.Context(), "net",
		lima.NetworkModeCreateUserV2, "", "",
	)
	if err != nil {
		t.Errorf("CreateNetwork() error = %v", err)
	}
}

// TestServiceDeleteNetwork verifies DeleteNetwork delegation.

func TestServiceDeleteNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		deleteNetworkFn: func(ctx context.Context, name string) error {
			return nil
		},
		listNetworkFn: func(ctx context.Context, name string) (lima.Network, error) {
			return zeroNetwork(), lima.ErrNetworkNotFound
		},
	}

	svc := newSvc(ctrl)

	err := svc.DeleteNetwork(t.Context(), "net")
	if err != nil {
		t.Errorf("DeleteNetwork() error = %v", err)
	}
}

// TestServiceListNetwork verifies ListNetwork delegation.

func TestServiceListNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		listNetworkFn: func(ctx context.Context, name string) (lima.Network, error) {
			return zeroNetwork(), nil
		},
	}

	svc := newSvc(ctrl)

	net, err := svc.ListNetwork(t.Context(), "net")
	if err != nil {
		t.Fatalf("ListNetwork() error = %v", err)
	}

	_ = net
}

// TestServiceListAllNetworks verifies ListAllNetworks delegation.

func TestServiceListAllNetworks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		listAllNetworks: func(ctx context.Context) ([]lima.Network, error) {
			return []lima.Network{zeroNetwork()}, nil
		},
	}

	svc := newSvc(ctrl)

	nets, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	if len(nets) != 1 {
		t.Errorf("returned %d, want 1", len(nets))
	}
}

// TestServiceInfo verifies Info delegation.

func TestServiceInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		infoFn: func(ctx context.Context) (lima.HostInfo, error) {
			return zeroHostInfo(), nil
		},
	}

	svc := newSvc(ctrl)

	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	_ = info
}

// TestServiceCheckVersion verifies CheckVersion delegation.

func TestServiceCheckVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		checkVersionFn: func(ctx context.Context) (string, error) {
			return "", nil
		},
	}

	svc := newSvc(ctrl)

	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	if warn != "" {
		t.Errorf("warning = %q, want empty", warn)
	}
}

// TestServiceVersion verifies Version delegation.

func TestServiceVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		versionFn: func(ctx context.Context) (interfaces.Version, error) {
			return zeroVer{}, nil
		},
	}

	svc := newSvc(ctrl)

	v, err := svc.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if v == nil {
		t.Error("returned nil")
	}
}

// TestServiceResolveTemplate verifies ResolveTemplate delegation.

func TestServiceResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		resolveTplFn: func(_ context.Context, ref string) (lima.Template, error) {
			return lima.Template{Images: []lima.TemplateImage{
				{Location: "ubuntu.img"},
			}}, nil
		},
	}

	svc := newSvc(ctrl)

	tpl, err := svc.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tpl.Images) != 1 {
		t.Errorf("images = %d, want 1", len(tpl.Images))
	}
}

// TestServiceProtectInstance verifies ProtectInstance delegation.

func TestServiceProtectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		protectFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.ProtectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("ProtectInstance() error = %v", err)
	}

	if ctrl.protectCalls != 1 {
		t.Errorf("calls = %d, want 1", ctrl.protectCalls)
	}
}

// TestServiceUnprotectInstance verifies UnprotectInstance delegation.

func TestServiceUnprotectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		unprotectFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.UnprotectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("UnprotectInstance() error = %v", err)
	}

	if ctrl.unprotectCalls != 1 {
		t.Errorf("calls = %d, want 1", ctrl.unprotectCalls)
	}
}

// TestServiceEnableAutostart verifies EnableAutostart delegation.

func TestServiceEnableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		enableAutoFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.EnableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("EnableAutostart() error = %v", err)
	}

	if ctrl.enableAutoCalls != 1 {
		t.Errorf("calls = %d, want 1", ctrl.enableAutoCalls)
	}
}

// TestServiceDisableAutostart verifies DisableAutostart delegation.

func TestServiceDisableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		disableAutoFn: func(ctx context.Context, name string) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.DisableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("DisableAutostart() error = %v", err)
	}

	if ctrl.disableAutoCalls != 1 {
		t.Errorf("calls = %d, want 1", ctrl.disableAutoCalls)
	}
}

// TestServiceEditInstance verifies EditInstance delegation.

func TestServiceEditInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		editInstanceFn: func(ctx context.Context, name string,
			resolved *lima.ResolvedConfig,
		) error {
			return nil
		},
	}

	svc := newSvc(ctrl)

	err := svc.EditInstance(t.Context(), "test", nil)
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

// TestServiceVerifyTemplate verifies VerifyTemplate delegation.

func TestServiceVerifyTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		resolveTplFn: func(_ context.Context, ref string) (lima.Template, error) {
			return lima.Template{Images: []lima.TemplateImage{
				{Location: "ubuntu.img"},
			}}, nil
		},
	}

	svc := newSvc(ctrl)
	inst := lima.Instance{
		Config: []byte(`{"images":[{"location":"ubuntu.img"}]}`),
	}

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if match != lima.TemplateConsistent {
		t.Errorf("match = %v, want TemplateConsistent", match)
	}
}

// TestServiceVerifyTemplateNoImages verifies VerifyTemplate with no images.

func TestServiceVerifyTemplateNoImages(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	ctrl := &mockCtrl{
		resolveTplFn: func(_ context.Context, ref string) (lima.Template, error) {
			return zeroTemplate(), nil
		},
	}

	svc := newSvc(ctrl)
	inst := lima.Instance{Config: []byte(`{}`)}

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if match != lima.TemplateUnknown {
		t.Errorf("match = %v, want TemplateUnknown", match)
	}
}

// TestServiceVerifyTemplateParseError verifies VerifyTemplate with bad JSON.

func TestServiceVerifyTemplateParseError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newSvc(newMockCtrl())
	inst := lima.Instance{Config: []byte(`not json`)}

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if match != lima.TemplateUnknown {
		t.Errorf("match = %v, want TemplateUnknown", match)
	}
}
