package lima_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// ── Resolve: SetExpressions ────────────────────────────────────────────────

// sampleSetMounts returns mount shapes exercising every nested option block
// plus JSON-unsafe characters in a location.
func sampleSetMounts() []lima.MountShape {
	return []lima.MountShape{
		{
			Location:   `/tmp/a"b c ç`,
			MountPoint: new("/mnt/point"),
			Writable:   new(false),
			SSHFS:      &lima.SSHFSShape{Cache: new(true), FollowSymlinks: nil, SFTPDriver: nil},
			NineP:      nil,
			Virtiofs:   nil,
		},
		{
			Location:   "/mnt/share",
			MountPoint: nil,
			Writable:   new(true),
			SSHFS:      nil,
			NineP:      &lima.NinePShape{SecurityModel: new("none"), ProtocolVersion: nil, Msize: nil, Cache: nil},
			Virtiofs:   &lima.VirtiofsShape{QueueSize: new(128)},
		},
	}
}

func TestResolve_SetExpressions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, routerErr := lima.NewConfigRouter(defaultRouterOptions())
	if routerErr != nil {
		t.Fatalf("NewConfigRouter() error = %v", routerErr)
	}

	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs2
	cfg.Mounts = sampleSetMounts()
	cfg.PortForwards = []lima.PortForwardShape{
		{
			GuestIPMustBeZero: new(false),
			GuestIP:           "",
			GuestPort:         new(8080),
			GuestPortRange:    []int{5000, 5100},
			GuestSocket:       "",
			HostIP:            "",
			HostPort:          nil,
			HostPortRange:     nil,
			HostSocket:        "",
			Proto:             "tcp",
			Reverse:           false,
			Ignore:            false,
			Static:            false,
		},
	}
	cfg.AdditionalDisks = []lima.AdditionalDisk{
		{Name: "data", Format: new(true), FSType: new("ext4"), FSArgs: nil, Mount: nil, MountPoint: nil},
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	want := []string{
		`.mounts = [{"location":"/tmp/a\"b c ç","mountPoint":"/mnt/point","writable":false,"sshfs":{"cache":true}},` +
			`{"location":"/mnt/share","writable":true,"9p":{"securityModel":"none"},"virtiofs":{"queueSize":128}}]`,
		`.portForwards = [{"guestIPMustBeZero":false,"guestPort":8080,"guestPortRange":[5000,5100],"proto":"tcp"}]`,
		`.additionalDisks = [{"name":"data","format":true,"fsType":"ext4"}]`,
	}

	if !slices.Equal(resolved.SetExpressions, want) {
		t.Errorf("SetExpressions = %#v, want %#v", resolved.SetExpressions, want)
	}
}

func TestResolve_SetExpressionsFullPortForward(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, routerErr := lima.NewConfigRouter(defaultRouterOptions())
	if routerErr != nil {
		t.Fatalf("NewConfigRouter() error = %v", routerErr)
	}

	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs2
	cfg.PortForwards = []lima.PortForwardShape{
		{
			GuestIPMustBeZero: new(true),
			GuestIP:           "127.0.0.1",
			GuestPort:         new(8080),
			GuestPortRange:    []int{5000, 5100},
			GuestSocket:       "/tmp/guest.sock",
			HostIP:            "127.0.0.1",
			HostPort:          new(9090),
			HostPortRange:     []int{6000, 6100},
			HostSocket:        "/tmp/host.sock",
			Proto:             "udp",
			Reverse:           true,
			Ignore:            true,
			Static:            true,
		},
	}

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	// Every optional field set: the payload must carry Lima's exact wire
	// keys (guestIP, not guestIp). Map marshalling orders keys
	// alphabetically.
	want := []string{
		`.portForwards = [{"guestIP":"127.0.0.1","guestIPMustBeZero":true,` +
			`"guestPort":8080,"guestPortRange":[5000,5100],"guestSocket":"/tmp/guest.sock",` +
			`"hostIP":"127.0.0.1","hostPort":9090,"hostPortRange":[6000,6100],` +
			`"hostSocket":"/tmp/host.sock","ignore":true,"proto":"udp","reverse":true,"static":true}]`,
	}

	if !slices.Equal(resolved.SetExpressions, want) {
		t.Errorf("SetExpressions = %#v, want %#v", resolved.SetExpressions, want)
	}
}

func TestResolve_SetExpressionsSkipped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, routerErr := lima.NewConfigRouter(defaultRouterOptions())
	if routerErr != nil {
		t.Fatalf("NewConfigRouter() error = %v", routerErr)
	}

	t.Run("nil lists", func(t *testing.T) {
		t.Parallel()

		cfg := makeTestConfig()
		cfg.Config = testConfigCPUs2

		resolved, err := router.Resolve(context.Background(), cfg)
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}

		if len(resolved.SetExpressions) != 0 {
			t.Errorf("SetExpressions = %#v, want empty", resolved.SetExpressions)
		}
	})

	t.Run("empty lists", func(t *testing.T) {
		t.Parallel()

		cfg := makeTestConfig()
		cfg.Config = testConfigCPUs2
		cfg.Mounts = []lima.MountShape{}
		cfg.PortForwards = []lima.PortForwardShape{}
		cfg.AdditionalDisks = []lima.AdditionalDisk{}

		resolved, err := router.Resolve(context.Background(), cfg)
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}

		if len(resolved.SetExpressions) != 0 {
			t.Errorf("SetExpressions = %#v, want empty", resolved.SetExpressions)
		}
	})
}

// a4FullConfig returns a config declaring every attribute the 2026-12-09
// audit (A4-1) made editable in place, for the full --set plan test.
func a4FullConfig() lima.InstanceConfig {
	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs2
	cfg.Networks = []lima.InstanceNetwork{
		{
			Lima:       "lima-bridge",
			Socket:     "/tmp/br.sock",
			VZNAT:      new(true),
			MACAddress: "52:54:00:12:34:56",
			Interface:  "br0",
			Metric:     new(uint32(10)),
		},
		{
			Lima:       "lima-nat",
			Socket:     "",
			VZNAT:      nil,
			MACAddress: "",
			Interface:  "",
			Metric:     nil,
		},
	}
	cfg.DNS = []string{"8.8.8.8", "1.1.1.1"}
	cfg.Video = &lima.VideoShape{
		Display: new("qemu"),
		VNC:     &lima.VNCShape{Display: new("0.0.0.0:51")},
	}
	cfg.VMOpts = &lima.VMOptsShape{
		QEMU: &lima.QEMUOptsShape{
			MinimumVersion: new("8.2.0"),
			CPUType:        map[string]string{testArchX86_64: "qemu64"},
		},
		VZ: &lima.VZOptsShape{
			Rosetta:         &lima.RosettaShape{Enabled: new(true), BinFmt: new(false)},
			DiskImageFormat: new("raw"),
		},
	}
	cfg.Param = map[string]string{"edition": "stable"}
	cfg.SSH = &lima.SSHShape{
		LocalPort:         new(2222),
		LoadDotSSHPubKeys: new(false),
		ForwardAgent:      new(true),
		ForwardX11:        new(false),
		ForwardX11Trusted: new(true),
		OverVsock:         new(false),
	}
	cfg.MountInotify = new(true)
	cfg.NestedVirtualization = new(false)
	cfg.BlockDevices = []string{"/dev/disk4"}

	return cfg
}

func TestResolve_SetExpressionsA4Attrs(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, routerErr := lima.NewConfigRouter(defaultRouterOptions())
	if routerErr != nil {
		t.Fatalf("NewConfigRouter() error = %v", routerErr)
	}

	resolved, err := router.Resolve(context.Background(), a4FullConfig())
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	// The payloads must carry Lima's exact wire keys: vzNAT (not vznat),
	// binfmt (not binFmt), loadDotSSHPubKeys (not loadDotSshPubKeys). Hand-rolled
	// marshallers emit map keys alphabetically; plain struct tags marshal in
	// field-declaration order. Declaring DNS must also disable the host
	// resolver, or Lima rejects the edited config.
	want := []string{
		`.networks = [{"interface":"br0","lima":"lima-bridge","macAddress":"52:54:00:12:34:56",` +
			`"metric":10,"socket":"/tmp/br.sock","vzNAT":true},{"lima":"lima-nat"}]`,
		`.dns = ["8.8.8.8","1.1.1.1"]`,
		`.video = {"display":"qemu","vnc":{"display":"0.0.0.0:51"}}`,
		`.vmOpts = {"qemu":{"minimumVersion":"8.2.0","cpuType":{"x86_64":"qemu64"}},` +
			`"vz":{"rosetta":{"binfmt":false,"enabled":true},"diskImageFormat":"raw"}}`,
		`.param = {"edition":"stable"}`,
		`.ssh = {"forwardAgent":true,"forwardX11":false,"forwardX11Trusted":true,` +
			`"loadDotSSHPubKeys":false,"localPort":2222,"overVsock":false}`,
		`.blockDevices = ["/dev/disk4"]`,
		`.hostResolver.enabled = false`,
		`.mountInotify = true`,
		`.nestedVirtualization = false`,
	}

	if !slices.Equal(resolved.SetExpressions, want) {
		t.Errorf("SetExpressions = %#v, want %#v", resolved.SetExpressions, want)
	}
}

func TestResolve_SetExpressionsA4Partial(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, routerErr := lima.NewConfigRouter(defaultRouterOptions())
	if routerErr != nil {
		t.Fatalf("NewConfigRouter() error = %v", routerErr)
	}

	cfg := makeTestConfig()
	cfg.Config = testConfigCPUs2
	// Only the blocks the user declared; every other field stays unset and
	// produces no expression, so Lima's defaults fill the rest.
	cfg.DNS = []string{"9.9.9.9"}
	cfg.SSH = &lima.SSHShape{
		LocalPort:         new(3022),
		LoadDotSSHPubKeys: nil,
		ForwardAgent:      nil,
		ForwardX11:        nil,
		ForwardX11Trusted: nil,
		OverVsock:         nil,
	}
	cfg.NestedVirtualization = new(true)

	resolved, err := router.Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	want := []string{
		`.dns = ["9.9.9.9"]`,
		`.ssh = {"localPort":3022}`,
		`.hostResolver.enabled = false`,
		`.nestedVirtualization = true`,
	}

	if !slices.Equal(resolved.SetExpressions, want) {
		t.Errorf("SetExpressions = %#v, want %#v", resolved.SetExpressions, want)
	}
}

// emptySSHShape returns an SSHShape with every field nil: an explicitly empty
// ssh block that still replaces the live one wholesale.
func emptySSHShape() *lima.SSHShape {
	return &lima.SSHShape{
		LocalPort:         nil,
		LoadDotSSHPubKeys: nil,
		ForwardAgent:      nil,
		ForwardX11:        nil,
		ForwardX11Trusted: nil,
		OverVsock:         nil,
	}
}

func TestResolve_SetExpressionsA4Skipped(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	router, routerErr := lima.NewConfigRouter(defaultRouterOptions())
	if routerErr != nil {
		t.Fatalf("NewConfigRouter() error = %v", routerErr)
	}

	t.Run("empty lists and nil pointers", func(t *testing.T) {
		t.Parallel()

		cfg := makeTestConfig()
		cfg.Config = testConfigCPUs2
		cfg.Networks = []lima.InstanceNetwork{}
		cfg.DNS = []string{}
		cfg.BlockDevices = []string{}
		cfg.Param = map[string]string{}
		cfg.Video = nil
		cfg.VMOpts = nil
		cfg.SSH = nil
		cfg.MountInotify = nil
		cfg.NestedVirtualization = nil

		resolved, err := router.Resolve(context.Background(), cfg)
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}

		if len(resolved.SetExpressions) != 0 {
			t.Errorf("SetExpressions = %#v, want empty", resolved.SetExpressions)
		}
	})

	t.Run("empty video and ssh blocks", func(t *testing.T) {
		t.Parallel()

		cfg := makeTestConfig()
		cfg.Config = testConfigCPUs2
		cfg.Video = &lima.VideoShape{Display: nil, VNC: nil}
		cfg.SSH = emptySSHShape()

		resolved, err := router.Resolve(context.Background(), cfg)
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}

		// An empty block still replaces the live one wholesale (an explicit
		// "clear it" declaration), so it must produce an expression.
		want := []string{
			`.video = {}`,
			`.ssh = {}`,
		}

		if !slices.Equal(resolved.SetExpressions, want) {
			t.Errorf("SetExpressions = %#v, want %#v", resolved.SetExpressions, want)
		}
	})
}

func TestSetListExpression(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	got, err := lima.SetListExpressionFunc("mounts", []map[string]string{{"location": "/tmp/x"}})
	if err != nil {
		t.Fatalf("SetListExpression() error = %v", err)
	}

	want := `.mounts = [{"location":"/tmp/x"}]`

	if got != want {
		t.Errorf("SetListExpression() = %q, want %q", got, want)
	}
}

func TestSetListExpressionMarshalError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	_, err := lima.SetListExpressionFunc("mounts", map[string]any{"bad": make(chan int)})
	if err == nil {
		t.Fatal("SetListExpression() expected error for unsupported type, got nil")
	}
}

// ── Controller.EditInstance: --set wiring ──────────────────────────────────

// captureEditArgs builds a fake limactl that records every invocation's
// arguments (one per line) into args.txt.
func captureEditArgs(t *testing.T, tmpDir string) (string, string) {
	t.Helper()

	argsFile := filepath.Join(tmpDir, "args.txt")
	controllerPath := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl",
		"printf '%s\\n' \"$@\" > "+argsFile+"\necho \"instance edited\"\n")

	return controllerPath, argsFile
}

func readEditArgs(t *testing.T, argsFile string) []string {
	t.Helper()

	content, err := os.ReadFile(filepath.Clean(argsFile))
	if err != nil {
		t.Fatalf("failed to read captured args %q: %v", argsFile, err)
	}

	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func TestEditInstance_SetExpressions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl, argsFile := captureEditArgs(t, tmpDir)

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("edited config"),
		OverrideFlags:  []string{testCpus4Flag},
		SetExpressions: []string{".mounts = []", ".portForwards = []"},
	}

	err := client.EditInstance(t.Context(), testEditTargetName, resolved)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}

	want := []string{
		testSubCommandEdit, lima.DefaultTtyFalseFlag, testCpus4Flag,
		"--set", ".mounts = []",
		"--set", ".portForwards = []",
		testEditTargetName,
	}

	got := readEditArgs(t, argsFile)
	if !slices.Equal(got, want) {
		t.Errorf("EditInstance() args = %#v, want %#v", got, want)
	}
}

func TestEditInstance_NoSetExpressions(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl, argsFile := captureEditArgs(t, tmpDir)

	client := newTestController(t, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		ConfigHash:     "",
		YAML:           []byte("edited config"),
		OverrideFlags:  []string{testCpus4Flag},
		SetExpressions: nil,
	}

	err := client.EditInstance(t.Context(), testEditTargetName, resolved)
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}

	want := []string{testSubCommandEdit, lima.DefaultTtyFalseFlag, testCpus4Flag, testEditTargetName}

	got := readEditArgs(t, argsFile)
	if !slices.Equal(got, want) {
		t.Errorf("EditInstance() args = %#v, want %#v", got, want)
	}
}
