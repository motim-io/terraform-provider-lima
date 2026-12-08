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

	client := newTestController(t, tmpDir, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		RequiredFlags:  nil,
		YAML:           []byte("edited config"),
		OverrideFlags:  []string{testCpus4Flag},
		SetExpressions: []string{".mounts = []", ".portForwards = []"},
		Hash:           testConfigHash,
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

	client := newTestController(t, tmpDir, fakeLimactl)

	resolved := &lima.ResolvedConfig{
		RequiredFlags:  nil,
		YAML:           []byte("edited config"),
		OverrideFlags:  []string{testCpus4Flag},
		SetExpressions: nil,
		Hash:           testConfigHash,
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
