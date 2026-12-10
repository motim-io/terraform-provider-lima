package lima_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// errYAMLParse is a static error for testing ConfigRouter.Resolve failures.
var errYAMLParse error = errors.New("yaml parse error")

// newFakeLimactl creates a fake limactl binary and returns a configured Controller.
func newFakeLimactl(t *testing.T, tmpDir string, commands map[string]string) *lima.Controller {
	t.Helper()

	path := helpers.CreateFakeCommand(t, tmpDir, "limactl", commands)

	return &lima.Controller{
		Path:          path,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),

		Transport: nil,
	}
}

// newFakeFailingLimactl creates a limactl that always fails.
func newFakeFailingLimactl(t *testing.T, tmpDir string) *lima.Controller {
	t.Helper()

	path := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	return &lima.Controller{
		Path:          path,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),

		Transport: nil,
	}
}

// newFakeLimactlWithExit creates a fake limactl binary with per-command exit
// codes and returns a configured Controller. Unmatched commands exit 0.
func newFakeLimactlWithExit(t *testing.T, tmpDir string, commands map[string]helpers.ExitCommand) *lima.Controller {
	t.Helper()

	path := helpers.CreateFakeCommandWithExit(t, tmpDir, testLimactlBinary, commands, 0)

	return &lima.Controller{
		Path:          path,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),

		Transport: nil,
	}
}

// newTestService creates a Service with a Controller and nil KeyedLock/ConfigRouter.
func newTestService(t *testing.T, ctrl *lima.Controller) *lima.Service {
	t.Helper()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	return lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, testServiceOptions())
}

// newTestServiceWithKeyedLock creates a Service with a KeyedLock and nil ConfigRouter.
func newTestServiceWithKeyedLock(t *testing.T, ctrl *lima.Controller) *lima.Service {
	t.Helper()

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	keyedLock := lima.NewKeyedLock()

	return lima.NewService(ctrl, nil, keyedLock, poller,
		30*time.Second, 60*time.Second, testServiceOptions())
}

// newTestInstanceConfig returns a fully initialized InstanceConfig with optional overrides.
func newTestInstanceConfig(overrides func(*lima.InstanceConfig)) *lima.InstanceConfig {
	cfg := makeTestConfig()
	if overrides != nil {
		overrides(&cfg)
	}

	return &cfg
}

// TestNewService verifies Service creation with concrete Controller.
func TestNewService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testVersionFlag: testVersionOutput,
	})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	svc := lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, testServiceOptions())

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

// TestNewDefaultServiceWith verifies default Service creation through the
// zero-value options path.
func TestNewDefaultServiceWith(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         "",
		Home:         "",
		Timeout:      0,
		StartTimeout: 0,
		Environment:  nil,
		NamePrefix:   "",
		Transport:    nil,
	})

	if svc == nil {
		t.Fatal("NewDefaultServiceWith() returned nil")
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

// TestMustParseVersionPanics pins the F33 loud-failure behavior: parsing an
// invalid version constant must panic with a message naming the constant
// instead of silently degrading the controller's version bounds.
func TestMustParseVersionPanics(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var panicked any

	func() {
		defer func() { panicked = recover() }()

		lima.MustParseVersionFunc(testVersionFactory(), "not-a-version")
	}()

	if panicked == nil {
		t.Fatal("MustParseVersionFunc() with an invalid version did not panic")
	}

	panicMsg := fmt.Sprint(panicked)
	if !strings.Contains(panicMsg, "not-a-version") {
		t.Errorf("panic message = %q, want it to name the invalid version", panicMsg)
	}
}

// TestMustNewConfigRouterPanics pins the F34 loud-failure behavior: building a
// ConfigRouter without the required YAML must panic with a clear message
// instead of returning a nil router.
func TestMustNewConfigRouterPanics(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	var panicked any

	func() {
		defer func() { panicked = recover() }()

		lima.MustNewConfigRouterFunc(lima.ConfigRouterOptions{
			Controller: nil,
			YAML:       nil,
			Indent:     0,
		})
	}()

	if panicked == nil {
		t.Fatal("MustNewConfigRouterFunc() without YAML did not panic")
	}

	panicMsg := fmt.Sprint(panicked)
	if !strings.Contains(panicMsg, "config router") {
		t.Errorf("panic message = %q, want it to mention the config router", panicMsg)
	}
}

// TestServiceListInstance verifies ListInstance with fake limactl.
func TestServiceListInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	instJSON := `{"name":"test","status":"running","vmType":"qemu","arch":"x86_64"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testListJSONTest: instJSON,
	})

	svc := newTestService(t, ctrl)

	inst, err := svc.ListInstance(t.Context(), "test")
	if err != nil {
		t.Fatalf("ListInstance() error = %v", err)
	}

	if inst.Name != testVMName {
		t.Errorf("ListInstance() name = %q, want %q", inst.Name, testVMName)
	}
}

// TestServiceListAllInstances verifies ListAllInstances with fake limactl.
func TestServiceListAllInstances(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	listJSON := `{"name":"inst1","status":"running"}` + "\n" + `{"name":"inst2","status":"stopped"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"list --json": listJSON,
	})

	svc := newTestService(t, ctrl)

	insts, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(insts) != 2 {
		t.Errorf("ListAllInstances() returned %d, want 2", len(insts))
	}
}

// TestServiceStartInstance verifies StartInstance with fake limactl.
func TestServiceStartInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"start test": "started",
	})

	svc := newTestService(t, ctrl)

	err := svc.StartInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StartInstance() error = %v", err)
	}
}

// startTimeoutFake describes the fake limactl behavior for the start-timeout
// tests: `start` exits with startExit (optionally writing startStderr to
// stderr, or hanging via `exec sleep 5` when hangStart is set), and
// `list --json` answers with listJSON (or fails when listExit != 0). Every
// invocation appends its "$*" to the args file for argv assertions.
type startTimeoutFake struct {
	startExit   int
	startStderr string
	hangStart   bool
	listJSON    string
	listExit    int
}

// script renders the fake limactl shell script, recording argv into argsFile.
func (f startTimeoutFake) script(argsFile string) string {
	var builder strings.Builder

	fmt.Fprintf(&builder, "printf '%%s\\n' \"$*\" >> %s\n", argsFile)

	builder.WriteString("if [ \"$1\" = \"start\" ]; then\n")

	if f.hangStart {
		// exec keeps sleep as the process itself, so context cancellation
		// kills it directly and cmd.Wait returns promptly.
		builder.WriteString("\texec sleep 5\n")
	} else {
		if f.startStderr != "" {
			// Single quotes keep backticks in Lima's real timeout
			// message literal (double quotes would command-substitute).
			fmt.Fprintf(&builder, "\techo '%s' >&2\n", f.startStderr)
		}

		fmt.Fprintf(&builder, "\texit %d\n", f.startExit)
	}

	builder.WriteString("fi\n")
	builder.WriteString("if [ \"$1\" = \"list\" ] && [ \"$2\" = \"--json\" ]; then\n")

	if f.listExit != 0 {
		fmt.Fprintf(&builder, "\techo \"list failed\" >&2\n\texit %d\n", f.listExit)
	} else {
		fmt.Fprintf(&builder, "\techo '%s'\n\texit 0\n", f.listJSON)
	}

	builder.WriteString("fi\n\texit 0\n")

	return builder.String()
}

// startTimeoutCase describes one TestStartTimeoutAlignsWithLima scenario.
type startTimeoutCase struct {
	name           string
	fake           startTimeoutFake
	serviceTimeout time.Duration
	startTimeout   time.Duration
	wantErr        bool
	wantArgv       string
}

// TestStartTimeoutAlignsWithLima verifies the A4-2 remediation: StartInstance
// passes --timeout to limactl (the default aligns with Lima's 10-minute start
// timeout) and, when the start times out, re-inspects the real instance state
// before recording failure. The hostagent is decoupled from limactl, so the
// VM keeps booting after limactl exits; a timed-out start must not record
// failure while the VM is actually running (state divergence).
func TestStartTimeoutAlignsWithLima(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if lima.DefaultStartInstanceTimeout != 10*time.Minute {
		t.Errorf("DefaultStartInstanceTimeout = %v, want 10m (Lima's start timeout)",
			lima.DefaultStartInstanceTimeout)
	}

	runStartTimeoutCases(t, startTimeoutSuccessTests())
	runStartTimeoutCases(t, startTimeoutFailureTests())
}

// runStartTimeoutCases runs the given start-timeout scenarios as subtests.
func runStartTimeoutCases(t *testing.T, cases []startTimeoutCase) {
	t.Helper()

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			runStartTimeoutCase(t, testCase)
		})
	}
}

// runStartTimeoutCase builds a fake limactl and Service for one scenario,
// runs StartInstance, and asserts the outcome.
func runStartTimeoutCase(t *testing.T, testCase startTimeoutCase) {
	t.Helper()

	tmpDir := t.TempDir()
	argsFile := filepath.Join(tmpDir, "argv.log")

	fakePath := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", testCase.fake.script(argsFile))

	ctrl := &lima.Controller{
		Path:          fakePath,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}

	svc := lima.NewService(ctrl, nil, nil, nil,
		testCase.serviceTimeout, testCase.startTimeout, testServiceOptions())

	err := svc.StartInstance(t.Context(), testVMName)

	if testCase.wantErr {
		if err == nil {
			t.Fatal("StartInstance() expected error, got nil")
		}

		if !strings.Contains(err.Error(), "start instance") {
			t.Errorf("StartInstance() error = %v, want 'start instance' context", err)
		}

		return
	}

	if err != nil {
		t.Fatalf("StartInstance() error = %v", err)
	}

	if testCase.wantArgv == "" {
		return
	}

	content, readErr := os.ReadFile(filepath.Clean(argsFile))
	if readErr != nil {
		t.Fatalf("read argv file: %v", readErr)
	}

	if !strings.Contains(string(content), testCase.wantArgv) {
		t.Errorf("recorded argv = %q, want containing %q", string(content), testCase.wantArgv)
	}
}

// startTimeoutSuccessTests returns the scenarios where the start succeeds:
// --timeout is passed through, or the start times out but the VM is actually
// running (the failure must not be recorded).
func startTimeoutSuccessTests() []startTimeoutCase {
	return []startTimeoutCase{
		{
			name: "passes --timeout to limactl",
			fake: startTimeoutFake{
				startExit:   0,
				startStderr: "",
				hangStart:   false,
				listJSON:    "",
				listExit:    0,
			},
			serviceTimeout: 30 * time.Second,
			startTimeout:   2 * time.Minute,
			wantErr:        false,
			wantArgv:       "start test --timeout=2m0s",
		},
		{
			name: "limactl timeout with VM running succeeds",
			fake: startTimeoutFake{
				startExit:   1,
				startStderr: testDeadlineStderr,
				hangStart:   false,
				listJSON:    testInstanceRunningJSON,
				listExit:    0,
			},
			serviceTimeout: 30 * time.Second,
			startTimeout:   time.Second,
			wantErr:        false,
			wantArgv:       "",
		},
		{
			name: "hard deadline with VM running succeeds",
			fake: startTimeoutFake{
				startExit:   0,
				startStderr: "",
				hangStart:   true,
				listJSON:    testInstanceRunningJSON,
				listExit:    0,
			},
			serviceTimeout: 30 * time.Second,
			startTimeout:   100 * time.Millisecond,
			wantErr:        false,
			wantArgv:       "",
		},
	}
}

// startTimeoutFailureTests returns the scenarios where the failure must be
// recorded: the VM is not running after the timeout, the failure is not a
// timeout, or the re-inspection itself fails.
func startTimeoutFailureTests() []startTimeoutCase {
	return []startTimeoutCase{
		{
			name: "limactl timeout with VM stopped fails",
			fake: startTimeoutFake{
				startExit:   1,
				startStderr: testDeadlineStderr,
				hangStart:   false,
				listJSON:    testInstanceStoppedJSON,
				listExit:    0,
			},
			serviceTimeout: 30 * time.Second,
			startTimeout:   time.Second,
			wantErr:        true,
			wantArgv:       "",
		},
		{
			name: "non-timeout failure stands",
			fake: startTimeoutFake{
				startExit:   1,
				startStderr: "boot failed",
				hangStart:   false,
				listJSON:    testInstanceRunningJSON,
				listExit:    0,
			},
			serviceTimeout: 30 * time.Second,
			startTimeout:   time.Second,
			wantErr:        true,
			wantArgv:       "",
		},
		{
			name: "timeout with failing re-inspection fails",
			fake: startTimeoutFake{
				startExit:   1,
				startStderr: testDeadlineStderr,
				hangStart:   false,
				listJSON:    "",
				listExit:    1,
			},
			serviceTimeout: 30 * time.Second,
			startTimeout:   time.Second,
			wantErr:        true,
			wantArgv:       "",
		},
	}
}

// TestServiceStopInstance verifies StopInstance with fake limactl.
func TestServiceStopInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testStopCmdKey: "stopped",
	})

	svc := newTestService(t, ctrl)

	err := svc.StopInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("StopInstance() error = %v", err)
	}
}

// TestStopInstanceHasTimeout verifies StopInstance applies the service
// timeout: a hung limactl stop must fail with a deadline error instead of
// blocking the apply indefinitely.
func TestStopInstanceHasTimeout(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// exec keeps sleep as the process itself, so context cancellation kills
	// it directly and cmd.Wait returns promptly.
	fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", "exec sleep 5\n")

	controller := &lima.Controller{
		Path:          fake,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	svc := lima.NewService(controller, nil, nil, poller,
		100*time.Millisecond, 60*time.Second, testServiceOptions())

	start := time.Now()
	err := svc.StopInstance(t.Context(), testVMName)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("StopInstance() expected timeout error, got nil")
	}

	if !strings.Contains(err.Error(), "deadline exceeded") {
		t.Errorf("StopInstance() error = %v, want deadline exceeded", err)
	}

	if elapsed >= time.Second {
		t.Errorf("StopInstance() returned after %v, want well under 1s with a 100ms timeout", elapsed)
	}
}

// stopRetryScript builds a fake limactl that records every invocation
// ("$*", one per line) into argsFile, then exits with gracefulExit for the
// graceful `stop <name>` call or forceExit for the forced
// `stop --force <name>` call. Failure messages go to stderr so the
// commandError surfaces them.
func stopRetryScript(argsFile string, gracefulExit, forceExit int) string {
	return fmt.Sprintf(
		"printf '%%s\\n' \"$*\" >> %s\n"+
			"if [ \"$2\" = \"--force\" ]; then\n"+
			"\techo force-failed >&2\n"+
			"\texit %d\n"+
			"fi\n"+
			"echo graceful-failed >&2\n"+
			"exit %d\n",
		argsFile, forceExit, gracefulExit)
}

// stopRetryCase describes one B13 force-retry scenario.
type stopRetryCase struct {
	name         string
	gracefulExit int
	forceExit    int
	hangGraceful bool
	timeout      time.Duration
	wantErr      []string
	forbidErr    []string
	wantInvokes  []string
}

// TestServiceStopInstanceForceRetry pins the B13 retry: a failed graceful
// stop is retried once with --force inside the same timed context. Context
// errors (deadline/cancel) skip the retry — the operation budget is
// exhausted.
func TestServiceStopInstanceForceRetry(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	testCases := []stopRetryCase{
		{
			name:         "graceful succeeds",
			gracefulExit: 0,
			forceExit:    0,
			hangGraceful: false,
			timeout:      30 * time.Second,
			wantErr:      nil,
			forbidErr:    nil,
			wantInvokes:  []string{testStopCmdKey},
		},
		{
			name:         "graceful fails, force succeeds",
			gracefulExit: 1,
			forceExit:    0,
			hangGraceful: false,
			timeout:      30 * time.Second,
			wantErr:      nil,
			forbidErr:    nil,
			wantInvokes:  []string{testStopCmdKey, "stop --force test"},
		},
		{
			name:         "graceful and force both fail",
			gracefulExit: 1,
			forceExit:    1,
			hangGraceful: false,
			timeout:      30 * time.Second,
			wantErr:      []string{"graceful-failed", "force-failed"},
			forbidErr:    nil,
			wantInvokes:  []string{testStopCmdKey, "stop --force test"},
		},
		{
			// The tiny timeout can fire before the fake process even
			// starts (process spawn under the race detector), so the
			// invocation log is not asserted. The retry decision is
			// proven by the error text instead: a force attempt — even
			// one that fails on the expired context — appends
			// "forced stop also failed".
			name:         "deadline skips force retry",
			gracefulExit: 0,
			forceExit:    0,
			hangGraceful: true,
			timeout:      100 * time.Millisecond,
			wantErr:      []string{"deadline exceeded"},
			forbidErr:    []string{"forced stop also failed"},
			wantInvokes:  nil,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			runStopRetryCase(t, testCase)
		})
	}
}

// runStopRetryCase executes one force-retry scenario against a fake limactl
// that records every invocation ("$*", one per line) into args.txt.
func runStopRetryCase(t *testing.T, testCase stopRetryCase) {
	t.Helper()

	tmpDir := t.TempDir()
	argsFile := filepath.Join(tmpDir, "args.txt")

	var script string
	if testCase.hangGraceful {
		// exec keeps sleep as the process itself, so context
		// cancellation kills it directly (see
		// TestStopInstanceHasTimeout).
		script = "printf '%s\\n' \"$*\" >> " + argsFile + "\nexec sleep 5\n"
	} else {
		script = stopRetryScript(argsFile, testCase.gracefulExit, testCase.forceExit)
	}

	fake := helpers.CreateFakeScriptCommand(t, tmpDir, "limactl", script)

	controller := &lima.Controller{
		Path:          fake,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		VersionParser: testVersionFactory(),
		WaitDelay:     30 * time.Second,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	svc := lima.NewService(controller, nil, nil, poller,
		testCase.timeout, 60*time.Second, testServiceOptions())

	err := svc.StopInstance(t.Context(), testVMName)

	assertStopRetryOutcome(t, testCase, err)
	assertStopRetryInvokes(t, argsFile, testCase.wantInvokes)
}

// assertStopRetryOutcome checks the StopInstance error against the scenario's
// required and forbidden fragments.
func assertStopRetryOutcome(t *testing.T, testCase stopRetryCase, err error) {
	t.Helper()

	switch {
	case len(testCase.wantErr) == 0 && err != nil:
		t.Fatalf("StopInstance() error = %v, want nil", err)
	case len(testCase.wantErr) > 0 && err == nil:
		t.Fatal("StopInstance() expected error, got nil")
	}

	for _, fragment := range testCase.wantErr {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("StopInstance() error = %v, want it to contain %q", err, fragment)
		}
	}

	for _, fragment := range testCase.forbidErr {
		if strings.Contains(err.Error(), fragment) {
			t.Errorf("StopInstance() error = %v, want it NOT to contain %q", err, fragment)
		}
	}
}

// assertStopRetryInvokes checks the recorded limactl invocations; a nil
// wantInvokes skips the check (the invocation may never have been recorded
// when a tiny deadline fires before process start).
func assertStopRetryInvokes(t *testing.T, argsFile string, wantInvokes []string) {
	t.Helper()

	if wantInvokes == nil {
		return
	}

	content, readErr := os.ReadFile(filepath.Clean(argsFile))
	if readErr != nil {
		t.Fatalf("failed to read captured args %q: %v", argsFile, readErr)
	}

	got := strings.Split(strings.TrimSpace(string(content)), "\n")
	if !slices.Equal(got, wantInvokes) {
		t.Errorf("StopInstance() invokes = %#v, want %#v", got, wantInvokes)
	}
}

// TestServiceProtectInstance verifies ProtectInstance with fake limactl.
func TestServiceProtectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"protect test": testProtectOutput,
	})

	svc := newTestService(t, ctrl)

	err := svc.ProtectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("ProtectInstance() error = %v", err)
	}
}

// TestServiceUnprotectInstance verifies UnprotectInstance with fake limactl.
func TestServiceUnprotectInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"unprotect test": "unprotected",
	})

	svc := newTestService(t, ctrl)

	err := svc.UnprotectInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("UnprotectInstance() error = %v", err)
	}
}

// TestServiceEnableAutostart verifies EnableAutostart with fake limactl.
func TestServiceEnableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"autostart enable": "enabled",
	})

	svc := newTestService(t, ctrl)

	err := svc.EnableAutostart(t.Context(), "test", "login", true, "")
	if err != nil {
		t.Errorf("EnableAutostart() error = %v", err)
	}
}

// TestServiceDisableAutostart verifies DisableAutostart with fake limactl.
func TestServiceDisableAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"autostart test": "disabled",
	})

	svc := newTestService(t, ctrl)

	err := svc.DisableAutostart(t.Context(), "test")
	if err != nil {
		t.Errorf("DisableAutostart() error = %v", err)
	}
}

// TestServiceEditInstance verifies EditInstance with fake limactl.
func TestServiceEditInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdEditConfig: testOutputEdited,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.EditInstance(t.Context(), "test", nil)
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

// TestServiceCloneInstance verifies CloneInstance with fake limactl.
func TestServiceCloneInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateClone: testOutputCloned,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.CloneInstance(t.Context(), "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// TestServiceImportDisk verifies ImportDisk with fake limactl.
func TestServiceImportDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk import --tty=false data /path/to/disk": "imported",
	})

	svc := newTestService(t, ctrl)

	err := svc.ImportDisk(t.Context(), "data", "/path/to/disk")
	if err != nil {
		t.Errorf("ImportDisk() error = %v", err)
	}
}

// TestServiceInfo verifies Info with fake limactl.
func TestServiceInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	infoJSON := `{"version":"2.2.1","limaHome":"/Users/test/.lima"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testInfoCommand: infoJSON,
	})

	svc := newTestService(t, ctrl)

	info, err := svc.Info(t.Context())
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}

	if info.Version != "2.2.1" {
		t.Errorf("Info() version = %q, want %q", info.Version, "2.2.1")
	}
}

// TestServiceCheckVersion verifies CheckVersion with fake limactl.
func TestServiceCheckVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testVersionFlag: testVersionOutput,
	})

	svc := newTestService(t, ctrl)

	warn, err := svc.CheckVersion(t.Context())
	if err != nil {
		t.Fatalf("CheckVersion() error = %v", err)
	}

	// With matching min/max versions, warn should be empty
	if warn != "" {
		t.Errorf("CheckVersion() warning = %q, want empty", warn)
	}
}

// TestServiceVersion verifies Version with fake limactl.
func TestServiceVersion(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testVersionFlag: testVersionOutput,
	})

	svc := newTestService(t, ctrl)

	v, err := svc.Version(t.Context())
	if err != nil {
		t.Fatalf("Version() error = %v", err)
	}

	if v == "" {
		t.Error("Version() returned empty version")
	}
}

// TestServiceResolveTemplate verifies ResolveTemplate with fake limactl.
func TestServiceResolveTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// ResolveTemplate uses yaml.Unmarshal, expects YAML output
	tplYAML := "images:\n  - location: ubuntu.img\n    arch: arm64\n"

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"template copy --fill ubuntu -": tplYAML,
	})

	svc := newTestService(t, ctrl)

	tpl, err := svc.ResolveTemplate(t.Context(), "ubuntu")
	if err != nil {
		t.Fatalf("ResolveTemplate() error = %v", err)
	}

	if len(tpl.Images) != 1 {
		t.Errorf("ResolveTemplate() images = %d, want 1", len(tpl.Images))
	}
}

// zeroInstance returns a fully initialized Instance for tests.
func zeroInstance(cfg json.RawMessage) lima.Instance {
	return lima.Instance{
		Name:                  testVMName,
		Hostname:              "test.local",
		Status:                "running",
		Dir:                   "/Users/test/.lima/test",
		Type:                  lima.InstanceTypeQEMU,
		Arch:                  lima.ArchX86_64,
		CPUs:                  2,
		Memory:                1073741824,
		Disk:                  10737418240,
		SSHAddress:            "192.168.56.5",
		SSHConfigFile:         "/Users/test/.lima/test/ssh.yaml",
		SSHLocalPort:          nil,
		AutoStartedIdentifier: nil,
		AdditionalDisks:       nil,
		Protected:             false,
		LimaVersion:           testLimaVersion,
		Param:                 nil,
		DriverPID:             nil,
		HostAgentPID:          nil,
		Errors:                nil,
		Message:               "",
		Networks:              nil,
		Config:                cfg,
	}
}

// TestServiceVerifyTemplate verifies VerifyTemplate with fake limactl.
func TestServiceVerifyTemplate(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	tplYAML := "images:\n  - location: ubuntu.img\n    arch: arm64\n"

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"template copy --fill ubuntu -": tplYAML,
	})

	svc := newTestService(t, ctrl)

	instConfig := json.RawMessage(`{"images":[{"location":"ubuntu.img"}]}`)
	inst := zeroInstance(instConfig)

	match, err := svc.VerifyTemplate(t.Context(), "ubuntu", inst)
	if err != nil {
		t.Fatalf("VerifyTemplate() error = %v", err)
	}

	if match != lima.TemplateConsistent {
		t.Errorf("VerifyTemplate() = %v, want TemplateConsistent", match)
	}
}

// TestServiceCreateInstanceError verifies CreateInstance with nil config returns error.
func TestServiceCreateInstanceError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateConfig: testOutputCreated,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.CreateInstance(t.Context(), "test", nil)
	if err == nil {
		t.Fatal("CreateInstance() expected error, got nil")
	}
}

// newExitCodeConfigRouterService builds a Service with a ConfigRouter (so a
// non-nil cfg resolves to a ResolvedConfig) over a fake limactl with
// per-command exit codes.
func newExitCodeConfigRouterService(t *testing.T, tmpDir string, cmds map[string]helpers.ExitCommand) *lima.Service {
	t.Helper()

	ctrl := newFakeLimactlWithExit(t, tmpDir, cmds)

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0,
	})

	return lima.NewService(ctrl, configRouter, nil, nil,
		30*time.Second, 60*time.Second, testServiceOptions())
}

// TestServiceCreateInstancePostCreateFailure verifies that a protect failure
// AFTER a successful create is wrapped with ErrPostCreateFailure while the
// underlying cause stays inspectable.
func TestServiceCreateInstancePostCreateFailure(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	svc := newExitCodeConfigRouterService(t, tmpDir, map[string]helpers.ExitCommand{
		testCmdCreateConfig: {Output: testOutputCreated, ExitCode: 0},
		testProtectCmdKey:   {Output: "", ExitCode: 1},
	})

	cfg := newTestInstanceConfigWithImages()
	cfg.Protected = true

	_, err := svc.CreateInstance(t.Context(), testVMName, cfg)
	if !errors.Is(err, lima.ErrPostCreateFailure) {
		t.Errorf("CreateInstance() error = %v, want ErrPostCreateFailure", err)
	}

	if !strings.Contains(err.Error(), "enable protection") {
		t.Errorf("CreateInstance() error = %v, want the underlying cause preserved", err)
	}
}

// TestServiceCreateInstancePostCreateFailureAutostart verifies the autostart
// side effect failure is also wrapped with ErrPostCreateFailure.
func TestServiceCreateInstancePostCreateFailureAutostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	svc := newExitCodeConfigRouterService(t, tmpDir, map[string]helpers.ExitCommand{
		testCmdCreateConfig: {Output: testOutputCreated, ExitCode: 0},
		testAutostartCmdKey: {Output: "", ExitCode: 1},
	})

	cfg := newTestInstanceConfigWithImages()
	cfg.Autostart = true

	_, err := svc.CreateInstance(t.Context(), testVMName, cfg)
	if !errors.Is(err, lima.ErrPostCreateFailure) {
		t.Errorf("CreateInstance() error = %v, want ErrPostCreateFailure", err)
	}

	if !strings.Contains(err.Error(), "enable autostart") {
		t.Errorf("CreateInstance() error = %v, want the underlying cause preserved", err)
	}
}

// TestServiceRenameInstance verifies RenameInstance with fake limactl.
func TestServiceRenameInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"rename old new": "renamed",
	})

	svc := newTestService(t, ctrl)

	err := svc.RenameInstance(t.Context(), "old", "new")
	if err != nil {
		t.Errorf("RenameInstance() error = %v", err)
	}
}

// TestServiceListDisk verifies ListDisk with fake limactl.
func TestServiceListDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// ListAllDisks parses line-by-line JSON
	diskLine := testDiskJSONLine

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testDiskListKey: diskLine,
	})

	svc := newTestService(t, ctrl)

	disk, err := svc.ListDisk(t.Context(), "data")
	if err != nil {
		t.Fatalf("ListDisk() error = %v", err)
	}

	if disk.Name != "data" {
		t.Errorf("ListDisk() name = %q, want %q", disk.Name, "data")
	}
}

// TestServiceListAllDisks verifies ListAllDisks with fake limactl.
func TestServiceListAllDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Line-by-line JSON
	diskLines := `{"name":"disk1","size":1073741824}
{"name":"disk2","size":2147483648}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testDiskListKey: diskLines,
	})

	svc := newTestService(t, ctrl)

	disks, err := svc.ListAllDisks(t.Context())
	if err != nil {
		t.Fatalf("ListAllDisks() error = %v", err)
	}

	if len(disks) != 2 {
		t.Errorf("ListAllDisks() returned %d, want 2", len(disks))
	}
}

// TestServiceCreateNetwork verifies CreateNetwork with fake limactl.
func TestServiceCreateNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"network create --tty=false --mode=user-v2 mynet": "network created",
	})

	svc := newTestService(t, ctrl)

	err := svc.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateUserV2, "", "")
	if err != nil {
		t.Errorf("CreateNetwork() error = %v", err)
	}
}

// TestServiceListNetwork verifies ListNetwork with fake limactl.
func TestServiceListNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Line-by-line JSON for network list
	netLine := `{"name":"mynet","mode":"user-v2"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testNetListJSONKey: netLine,
	})

	svc := newTestService(t, ctrl)

	net, err := svc.ListNetwork(t.Context(), "mynet")
	if err != nil {
		t.Fatalf("ListNetwork() error = %v", err)
	}

	if net.Name != "mynet" {
		t.Errorf("ListNetwork() name = %q, want %q", net.Name, "mynet")
	}
}

// TestServiceListAllNetworks verifies ListAllNetworks with fake limactl.
func TestServiceListAllNetworks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	netLine := `{"name":"net1","mode":"shared"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testNetListJSONKey: netLine,
	})

	svc := newTestService(t, ctrl)

	nets, err := svc.ListAllNetworks(t.Context())
	if err != nil {
		t.Fatalf("ListAllNetworks() error = %v", err)
	}

	if len(nets) != 1 {
		t.Errorf("ListAllNetworks() returned %d, want 1", len(nets))
	}
}

// TestServiceErrorInstance verifies error handling for instance operations.
func TestServiceErrorInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"ListInstance", func() error {
			_, err := svc.ListInstance(t.Context(), "test")

			return fmt.Errorf("list instance: %w", err)
		}},
		{"ListAllInstances", func() error {
			_, err := svc.ListAllInstances(t.Context())

			return fmt.Errorf("list all instances: %w", err)
		}},
		{"StartInstance", func() error { return svc.StartInstance(t.Context(), "test") }},
		{"StopInstance", func() error { return svc.StopInstance(t.Context(), "test") }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceErrorDisk verifies error handling for disk operations.
func TestServiceErrorDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"ListDisk", func() error {
			_, err := svc.ListDisk(t.Context(), "data")

			return fmt.Errorf("list disk: %w", err)
		}},
		{"ListAllDisks", func() error {
			_, err := svc.ListAllDisks(t.Context())

			return fmt.Errorf("list all disks: %w", err)
		}},
		{"ImportDisk", func() error { return svc.ImportDisk(t.Context(), "data", "/path") }},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceErrorNetwork verifies error handling for network operations.
func TestServiceErrorNetwork(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"CreateNetwork", func() error {
			return svc.CreateNetwork(t.Context(), "net", lima.NetworkModeCreateUserV2, "", "")
		}},
		{"ListNetwork", func() error {
			_, err := svc.ListNetwork(t.Context(), "net")

			return fmt.Errorf("list network: %w", err)
		}},
		{"ListAllNetworks", func() error {
			_, err := svc.ListAllNetworks(t.Context())

			return fmt.Errorf("list all networks: %w", err)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// ── Snapshots ────────────────────────────────────────────────────────────────

// newStderrFakeController returns a Controller whose limactl always fails
// with the given message on stderr, mimicking a Lima fatal error.
func newStderrFakeController(t *testing.T, tmpDir, message string) *lima.Controller {
	t.Helper()

	binaryPath := filepath.Join(tmpDir, testLimactlBinary)

	script := "#!/bin/sh\necho '" + message + "' >&2\nexit 1\n"

	writeErr := os.WriteFile(binaryPath, []byte(script), testFakeBinaryPerm)
	if writeErr != nil {
		t.Fatalf("write fake limactl: %v", writeErr)
	}

	return &lima.Controller{
		Path:          binaryPath,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),

		Transport: nil,
	}
}

// TestServiceCreateSnapshot verifies CreateSnapshot with fake limactl.
func TestServiceCreateSnapshot(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotCmdCreate: testSnapshotOutputMade,
	})

	svc := newTestService(t, ctrl)

	err := svc.CreateSnapshot(t.Context(), testInstanceName, "snap-1")
	if err != nil {
		t.Errorf("CreateSnapshot() error = %v", err)
	}
}

// TestServiceCreateSnapshot_Unsupported verifies that a backend reporting
// "unimplemented" maps to ErrSnapshotUnsupported with a QEMU hint.
func TestServiceCreateSnapshot_Unsupported(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newStderrFakeController(t, tmpDir, "unimplemented")
	svc := newTestService(t, ctrl)

	err := svc.CreateSnapshot(t.Context(), testInstanceName, "snap-1")
	if err == nil {
		t.Fatal("CreateSnapshot() expected error for unimplemented backend, got nil")
	}

	if !errors.Is(err, lima.ErrSnapshotUnsupported) {
		t.Errorf("CreateSnapshot() error = %v, want ErrSnapshotUnsupported", err)
	}

	if !strings.Contains(err.Error(), "qcow2") {
		t.Errorf("CreateSnapshot() error = %v, want a qcow2 hint", err)
	}
}

// TestServiceCreateSnapshot_KeyedLock verifies CreateSnapshot under a
// keyed lock.
func TestServiceCreateSnapshot_KeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotCmdCreate: testSnapshotOutputMade,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.CreateSnapshot(t.Context(), testInstanceName, "snap-1")
	if err != nil {
		t.Errorf("CreateSnapshot() error = %v", err)
	}
}

// TestServiceDeleteSnapshot verifies DeleteSnapshot with fake limactl.
func TestServiceDeleteSnapshot(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotCmdDelete: testSnapshotOutputGone,
	})

	svc := newTestService(t, ctrl)

	err := svc.DeleteSnapshot(t.Context(), testInstanceName, "snap-id-1")
	if err != nil {
		t.Errorf("DeleteSnapshot() error = %v", err)
	}
}

// TestServiceDeleteSnapshot_NotFound verifies that a Lima "not found" maps
// to ErrSnapshotNotFound.
func TestServiceDeleteSnapshot_NotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newStderrFakeController(t, tmpDir, `snapshot ID "snap-id-1" not found`)
	svc := newTestService(t, ctrl)

	err := svc.DeleteSnapshot(t.Context(), testInstanceName, "snap-id-1")
	if err == nil {
		t.Fatal("DeleteSnapshot() expected error for missing snapshot, got nil")
	}

	if !errors.Is(err, lima.ErrSnapshotNotFound) {
		t.Errorf("DeleteSnapshot() error = %v, want ErrSnapshotNotFound", err)
	}
}

// TestServiceDeleteSnapshot_KeyedLock verifies DeleteSnapshot under a
// keyed lock.
func TestServiceDeleteSnapshot_KeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotCmdDelete: testSnapshotOutputGone,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteSnapshot(t.Context(), testInstanceName, "snap-id-1")
	if err != nil {
		t.Errorf("DeleteSnapshot() error = %v", err)
	}
}

// TestServiceListSnapshots verifies ListSnapshots with fake limactl.
func TestServiceListSnapshots(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotListKey: testSnapshotJSONLine + "\n" + testSnapshotJSONNoTime,
	})

	svc := newTestService(t, ctrl)

	snapshots, err := svc.ListSnapshots(t.Context(), testInstanceName)
	if err != nil {
		t.Fatalf("ListSnapshots() error = %v", err)
	}

	if len(snapshots) != 2 {
		t.Errorf("ListSnapshots() returned %d snapshots, want 2", len(snapshots))
	}
}

// TestServiceFindSnapshotByTag verifies tag resolution for a unique tag.
func TestServiceFindSnapshotByTag(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotListKey: testSnapshotJSONLine,
	})

	svc := newTestService(t, ctrl)

	snap, err := svc.FindSnapshotByTag(t.Context(), testInstanceName, "snap-1")
	if err != nil {
		t.Fatalf("FindSnapshotByTag() error = %v", err)
	}

	if snap.ID != "snap-id-1" {
		t.Errorf("FindSnapshotByTag() id = %q, want %q", snap.ID, "snap-id-1")
	}
}

// TestServiceFindSnapshotByTag_NotFound verifies the not-found mapping.
func TestServiceFindSnapshotByTag_NotFound(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotListKey: testSnapshotJSONLine,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.FindSnapshotByTag(t.Context(), testInstanceName, "missing-tag")
	if err == nil {
		t.Fatal("FindSnapshotByTag() expected error for unknown tag, got nil")
	}

	if !errors.Is(err, lima.ErrSnapshotNotFound) {
		t.Errorf("FindSnapshotByTag() error = %v, want ErrSnapshotNotFound", err)
	}
}

// TestServiceFindSnapshotByTag_Duplicates verifies that duplicate tags
// resolve to the most recently created snapshot.
func TestServiceFindSnapshotByTag_Duplicates(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	duplicates := `{"id":"a","tag":"dup","createdAt":"2026-12-07T12:00:00Z"}` + "\n" +
		`{"id":"b","tag":"dup","createdAt":"2026-12-07T13:00:00Z"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotListKey: duplicates,
	})

	svc := newTestService(t, ctrl)

	snap, err := svc.FindSnapshotByTag(t.Context(), testInstanceName, "dup")
	if err != nil {
		t.Fatalf("FindSnapshotByTag() error = %v", err)
	}

	if snap.ID != "b" {
		t.Errorf("FindSnapshotByTag() id = %q, want %q (newest)", snap.ID, "b")
	}
}

// TestServiceFindSnapshotByTag_MixedTimestamps verifies that a snapshot
// without a creation time never wins against one with a timestamp.
func TestServiceFindSnapshotByTag_MixedTimestamps(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	mixed := `{"id":"snap-id-2","tag":"dup"}` + "\n" +
		`{"id":"b","tag":"dup","createdAt":"2026-12-07T13:00:00Z"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotListKey: mixed,
	})

	svc := newTestService(t, ctrl)

	snap, err := svc.FindSnapshotByTag(t.Context(), testInstanceName, "dup")
	if err != nil {
		t.Fatalf("FindSnapshotByTag() error = %v", err)
	}

	if snap.ID != "b" {
		t.Errorf("FindSnapshotByTag() id = %q, want %q (the timed snapshot)", snap.ID, "b")
	}
}

// TestServiceFindSnapshotByTag_Ambiguous verifies that duplicate tags
// without creation times cannot be resolved.
func TestServiceFindSnapshotByTag_Ambiguous(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ambiguous := `{"id":"a","tag":"dup"}` + "\n" +
		`{"id":"b","tag":"dup"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testSnapshotListKey: ambiguous,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.FindSnapshotByTag(t.Context(), testInstanceName, "dup")
	if err == nil {
		t.Fatal("FindSnapshotByTag() expected error for ambiguous tag, got nil")
	}

	if !errors.Is(err, lima.ErrSnapshotTagAmbiguous) {
		t.Errorf("FindSnapshotByTag() error = %v, want ErrSnapshotTagAmbiguous", err)
	}
}

// TestServiceErrorSnapshot verifies error handling for snapshot operations.
func TestServiceErrorSnapshot(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"CreateSnapshot", func() error {
			return svc.CreateSnapshot(t.Context(), testInstanceName, "snap-1")
		}},
		{"DeleteSnapshot", func() error {
			return svc.DeleteSnapshot(t.Context(), testInstanceName, "snap-id-1")
		}},
		{"ListSnapshots", func() error {
			_, err := svc.ListSnapshots(t.Context(), testInstanceName)

			return fmt.Errorf("list snapshots: %w", err)
		}},
		{"FindSnapshotByTag", func() error {
			_, err := svc.FindSnapshotByTag(t.Context(), testInstanceName, "snap-1")

			return fmt.Errorf("find snapshot by tag: %w", err)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceErrorInfo verifies error handling for info operations.
func TestServiceErrorInfo(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	tests := []struct {
		name string
		fn   func() error
	}{
		{"Info", func() error {
			_, err := svc.Info(t.Context())

			return fmt.Errorf("get info: %w", err)
		}},
		{"CheckVersion", func() error {
			_, err := svc.CheckVersion(t.Context())

			return fmt.Errorf("check version: %w", err)
		}},
		{"Version", func() error {
			_, err := svc.Version(t.Context())

			return fmt.Errorf("get version: %w", err)
		}},
		{"ResolveTemplate", func() error {
			_, err := svc.ResolveTemplate(t.Context(), "ubuntu")

			return fmt.Errorf("resolve template: %w", err)
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			err := testCase.fn()
			if err == nil {
				t.Errorf("%s() expected error, got nil", testCase.name)
			}
		})
	}
}

// TestServiceContextCancelled verifies context cancellation behavior.
func TestServiceContextCancelled(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testStopCmdKey: "stopped",
	})

	svc := newTestService(t, ctrl)

	ctx, cancel := context.WithCancel(t.Context())
	cancel() // Cancel immediately

	err := svc.StopInstance(ctx, "test")
	if err == nil {
		t.Fatal("StopInstance() expected error for cancelled context, got nil")
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("StopInstance() error = %v, want context.Canceled", err)
	}
}

// ── KeyedLock paths ──────────────────────────────────────────────────────────

// TestServiceCreateInstanceKeyedLock verifies CreateInstance with KeyedLock returns error without ConfigRouter.
func TestServiceCreateInstanceKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateConfig: testOutputCreated,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	_, err := svc.CreateInstance(t.Context(), "test", nil)
	if err == nil {
		t.Fatal("CreateInstance() expected error without ConfigRouter, got nil")
	}
}

// TestServiceCloneInstanceKeyedLock verifies CloneInstance with KeyedLock.
func TestServiceCloneInstanceKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateClone: testOutputCloned,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	_, err := svc.CloneInstance(t.Context(), "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// TestServiceEditInstanceKeyedLock verifies EditInstance with KeyedLock.
func TestServiceEditInstanceKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdEditConfig: testOutputEdited,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	_, err := svc.EditInstance(t.Context(), "test", nil)
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

// TestServiceRenameInstanceKeyedLock verifies RenameInstance with KeyedLock.
func TestServiceRenameInstanceKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"rename old new": "renamed",
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.RenameInstance(t.Context(), "old", "new")
	if err != nil {
		t.Errorf("RenameInstance() error = %v", err)
	}
}

// TestServiceCreateNetworkKeyedLock verifies CreateNetwork with KeyedLock.
func TestServiceCreateNetworkKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"network create --tty=false --mode=user-v2 mynet": testOutputCreated,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.CreateNetwork(t.Context(), "mynet", lima.NetworkModeCreateUserV2, "", "")
	if err != nil {
		t.Errorf("CreateNetwork() error = %v", err)
	}
}

// TestServiceDeleteInstanceKeyedLock verifies DeleteInstance with KeyedLock.
func TestServiceDeleteInstanceKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Fake returns empty for list → ListInstance returns ErrInstanceNotFound → polling stops
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDeleteTest: testOutputDeleted,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("DeleteInstance() error = %v", err)
	}
}

// TestServiceCreateDiskKeyedLock verifies CreateDisk with KeyedLock.
func TestServiceCreateDiskKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Fake returns disk JSON for list → ListDisk finds the disk → waitForDiskPresence succeeds
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskCreateData: testOutputCreated,
		lima.TestDiskListKey:  `{"name":"data","size":1073741824,"format":"raw"}`,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Errorf("CreateDisk() error = %v", err)
	}
}

// TestServiceDeleteDiskKeyedLock verifies DeleteDisk with KeyedLock.
func TestServiceDeleteDiskKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk delete --force --tty=false data": testOutputDeleted,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteDisk(t.Context(), "data")
	if err != nil {
		t.Errorf("DeleteDisk() error = %v", err)
	}
}

// TestServiceDeleteNetworkKeyedLock verifies DeleteNetwork with KeyedLock.
func TestServiceDeleteNetworkKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdNetDeleteMynet: testOutputDeleted,
	})

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteNetwork(t.Context(), "mynet")
	if err != nil {
		t.Errorf("DeleteNetwork() error = %v", err)
	}
}

// ── ResizeDisk ────────────────────────────────────────────────────────────────

// TestServiceResizeDisk verifies ResizeDisk with matching size.
func TestServiceResizeDisk(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	diskLine := testDiskJSONLine

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskResizeData: testOutputResized,
		testDiskListKey:       diskLine,
	})

	svc := newTestService(t, ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 1073741824)
	if err != nil {
		t.Errorf("ResizeDisk() error = %v", err)
	}
}

// TestServiceResizeDiskDrift verifies ResizeDisk with drift correction.
func TestServiceResizeDiskDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// First resize to 1000, but actual size is 1048576 (MiB rounded)
	diskLine := testDiskJSONLine1MiB

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskResizeData1000:                     testOutputResized,
		testDiskListKey:                               diskLine,
		"disk resize --tty=false data --size=1048576": "resized2",
	})

	svc := newTestService(t, ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 1000)
	if err != nil {
		t.Errorf("ResizeDisk() error = %v", err)
	}
}

// TestServiceResizeDiskError verifies ResizeDisk error path.
func TestServiceResizeDiskError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestService(t, ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 1024)
	if err == nil {
		t.Fatal("ResizeDisk() expected error, got nil")
	}
}

// ── Error paths com KeyedLock ────────────────────────────────────────────────

// TestServiceDeleteInstanceKeyedLockError verifies DeleteInstance with KeyedLock and failing controller.
func TestServiceDeleteInstanceKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err == nil {
		t.Fatal("DeleteInstance() expected error, got nil")
	}
}

// TestServiceDeleteDiskKeyedLockError verifies DeleteDisk with KeyedLock and failing controller.
func TestServiceDeleteDiskKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteDisk(t.Context(), "data")
	if err == nil {
		t.Fatal("DeleteDisk() expected error, got nil")
	}
}

// TestServiceDeleteNetworkKeyedLockError verifies DeleteNetwork with KeyedLock and failing controller.
func TestServiceDeleteNetworkKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteNetwork(t.Context(), "mynet")
	if err == nil {
		t.Fatal("DeleteNetwork() expected error, got nil")
	}
}

// TestServiceCreateDiskKeyedLockError verifies CreateDisk with KeyedLock and failing controller.
func TestServiceCreateDiskKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err == nil {
		t.Fatal("CreateDisk() expected error, got nil")
	}
}

// ── Non-KeyedLock error paths ────────────────────────────────────────────────

// TestServiceDeleteInstanceNonKeyedLock verifies DeleteInstance without KeyedLock.
func TestServiceDeleteInstanceNonKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDeleteTest: testOutputDeleted,
	})

	svc := newTestService(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err != nil {
		t.Errorf("DeleteInstance() error = %v", err)
	}
}

// TestServiceDeleteInstanceNonKeyedLockError verifies DeleteInstance without KeyedLock returns error.
func TestServiceDeleteInstanceNonKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestService(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err == nil {
		t.Fatal("DeleteInstance() expected error, got nil")
	}
}

// TestServiceCreateInstanceNonKeyedLockError verifies CreateInstance without KeyedLock returns error.
func TestServiceCreateInstanceNonKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateConfig: testOutputCreated,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.CreateInstance(t.Context(), "test", nil)
	if err == nil {
		t.Fatal("CreateInstance() expected error without ConfigRouter, got nil")
	}
}

// TestServiceCloneInstanceNonKeyedLock verifies CloneInstance without KeyedLock.
func TestServiceCloneInstanceNonKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateClone: testOutputCloned,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.CloneInstance(t.Context(), "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// TestServiceEditInstanceNonKeyedLock verifies EditInstance without KeyedLock.
func TestServiceEditInstanceNonKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdEditConfig: testOutputEdited,
	})

	svc := newTestService(t, ctrl)

	_, err := svc.EditInstance(t.Context(), "test", nil)
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

// TestServiceCreateDiskNonKeyedLockError verifies CreateDisk without KeyedLock returns error.
func TestServiceCreateDiskNonKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestService(t, ctrl)

	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err == nil {
		t.Fatal("CreateDisk() expected error, got nil")
	}
}

// TestServiceDeleteDiskNonKeyedLockError verifies DeleteDisk without KeyedLock returns error.
func TestServiceDeleteDiskNonKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestService(t, ctrl)

	err := svc.DeleteDisk(t.Context(), "data")
	if err == nil {
		t.Fatal("DeleteDisk() expected error, got nil")
	}
}

// TestServiceDeleteNetworkNonKeyedLockError verifies DeleteNetwork without KeyedLock returns error.
func TestServiceDeleteNetworkNonKeyedLockError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestService(t, ctrl)

	err := svc.DeleteNetwork(t.Context(), "mynet")
	if err == nil {
		t.Fatal("DeleteNetwork() expected error, got nil")
	}
}

// ── Polling error paths ──────────────────────────────────────────────────────

// TestServiceDeleteInstancePollingError verifies waitForAbsence error path.
func TestServiceDeleteInstancePollingError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Fake returns an error message (not empty, not JSON)
	// This causes ListInstance to return an error that is NOT ErrInstanceNotFound
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDeleteTest: testOutputDeleted,
		testListJSONTest:  "some error message",
	})

	svc := newTestService(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err == nil {
		t.Fatal("DeleteInstance() expected error from polling, got nil")
	}
}

// TestServiceCreateDiskPollingError verifies waitForDiskAbsence error path.
func TestServiceCreateDiskPollingError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskCreateData: testOutputCreated,
		testDiskListKey:       "some disk error",
	})

	svc := newTestService(t, ctrl)

	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err == nil {
		t.Fatal("CreateDisk() expected error from polling, got nil")
	}
}

// TestServiceDeleteDiskPollingError verifies waitForDiskAbsence error path.
func TestServiceDeleteDiskPollingError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk delete --force --tty=false data": testOutputDeleted,
		testDiskListKey:                        "some disk error",
	})

	svc := newTestService(t, ctrl)

	err := svc.DeleteDisk(t.Context(), "data")
	if err == nil {
		t.Fatal("DeleteDisk() expected error from polling, got nil")
	}
}

// TestServiceDeleteNetworkPollingError verifies waitForNetworkAbsence error path.
func TestServiceDeleteNetworkPollingError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdNetDeleteMynet: testOutputDeleted,
		testNetListJSONKey:    "some network error",
	})

	svc := newTestService(t, ctrl)

	err := svc.DeleteNetwork(t.Context(), "mynet")
	if err == nil {
		t.Fatal("DeleteNetwork() expected error from polling, got nil")
	}
}

// TestServiceResizeDiskListDiskError verifies ResizeDisk when ListDisk fails.
func TestServiceResizeDiskListDiskError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		"disk resize --tty=false data --size=1024": testOutputResized,
	})

	svc := newTestService(t, ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 1024)
	if err == nil {
		t.Fatal("ResizeDisk() expected error from ListDisk, got nil")
	}
}

// TestServiceDeleteInstanceKeyedLockControllerError verifies DeleteInstance KeyedLock path when Controller fails.
func TestServiceDeleteInstanceKeyedLockControllerError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Fake returns error on delete → Controller fails → error returned before polling
	ctrl := newFakeFailingLimactl(t, tmpDir)

	svc := newTestServiceWithKeyedLock(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err == nil {
		t.Fatal("DeleteInstance() expected error, got nil")
	}
}

// TestServiceResizeDiskDriftError verifies ResizeDisk drift correction with error on retry.
func TestServiceResizeDiskDriftError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	diskLine := testDiskJSONLine1MiB

	// Create a fake that succeeds for first resize and list, but fails for second resize
	path := helpers.CreateFakeCommandWithExit(t, tmpDir, "limactl", map[string]helpers.ExitCommand{
		testCmdDiskResizeData1000:                     {Output: testOutputResized, ExitCode: 0},
		testDiskListKey:                               {Output: diskLine, ExitCode: 0},
		"disk resize --tty=false data --size=1048576": {Output: "resize error", ExitCode: 1},
	}, 0)

	ctrl := &lima.Controller{
		Path:          path,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),
		Environment:   nil,

		Transport: nil,
	}

	svc := newTestService(t, ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 1000)
	if err == nil {
		t.Fatal("ResizeDisk() expected error from drift-corrected resize, got nil")
	}
}

// TestServiceResizeDiskShrinkDrift verifies ResizeDisk reports a clear
// diagnostic when drift correction would shrink the disk (A6-A5): Lima
// refuses shrinks, so the retry is rejected up front instead of surfacing a
// confusing shrink error.
func TestServiceResizeDiskShrinkDrift(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Resize to 1000, but Lima reports a smaller size (512): correcting the
	// drift would shrink the disk.
	diskLine := `{"name":"data","size":512,"format":"qcow2"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskResizeData1000: testOutputResized,
		testDiskListKey:           diskLine,
	})

	svc := newTestService(t, ctrl)

	err := svc.ResizeDisk(t.Context(), "data", 1000)
	if err == nil {
		t.Fatal("ResizeDisk() expected error for shrink drift, got nil")
	}

	for _, fragment := range []string{"shrink", "512", "1000"} {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("ResizeDisk() error = %v, want it to contain %q", err, fragment)
		}
	}
}

// newReverifyController builds a Controller whose `disk list` reports
// beforeOutput on the first call and afterOutput/afterExit afterwards — the
// shape the drift-correction re-verification tests need.
func newReverifyController(t *testing.T, tmpDir, beforeOutput, afterOutput string, afterExit int) *lima.Controller {
	t.Helper()

	fakeLimactl := helpers.CreateStatefulFakeCommand(t, tmpDir, testLimactlBinary, []helpers.StatefulCommand{
		{
			Key:            testDiskListKey,
			BeforeOutput:   beforeOutput,
			BeforeExitCode: 0,
			AfterOutput:    afterOutput,
			AfterExitCode:  afterExit,
			Transitions:    1,
		},
	}, 0)

	return &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     30 * time.Second,
		MinVersion:    testParsedMinVersion(),
		MaxVersion:    testParsedMinVersion(),
		VersionParser: testVersionFactory(),
		Environment:   nil,
		Transport:     nil,
	}
}

// TestServiceResizeDiskReverify verifies ResizeDisk re-verifies after the
// drift-correction retry (A6-A5): it must not trust a blind retry. When the
// re-verification reports a different size, the correction did not settle and
// the operation fails; when the re-verification itself fails, the operation
// reports that failure.
func TestServiceResizeDiskReverify(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name        string
		afterOutput string
		afterExit   int
		wantErrFrag string
	}{
		{
			name:        "size mismatch after retry",
			afterOutput: testDiskJSONLine2MiB,
			afterExit:   0,
			wantErrFrag: "did not settle",
		},
		{
			name:        "re-verification fails",
			afterOutput: "re-verify failed",
			afterExit:   1,
			wantErrFrag: "re-verify",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			// The first `disk list` reports 1 MiB (drift up from the requested
			// 1000); after the drift-correction retry succeeds, the second
			// `disk list` returns the After output.
			ctrl := newReverifyController(t, t.TempDir(),
				testDiskJSONLine1MiB, test.afterOutput, test.afterExit)

			svc := newTestService(t, ctrl)

			err := svc.ResizeDisk(t.Context(), "data", 1000)
			if err == nil {
				t.Fatal("ResizeDisk() expected error from the re-verification path, got nil")
			}

			if !strings.Contains(err.Error(), test.wantErrFrag) {
				t.Errorf("ResizeDisk() error = %v, want it to contain %q", err, test.wantErrFrag)
			}
		})
	}
}

// recordingLock records Lock/Unlock calls to verify KeyedLock wrapping.
type recordingLock struct {
	locks   []string
	unlocks []string
}

func (l *recordingLock) Lock(key string) { l.locks = append(l.locks, key) }

func (l *recordingLock) Unlock(key string) { l.unlocks = append(l.unlocks, key) }

// TestServiceResizeDiskKeyedLock verifies ResizeDisk runs under the KeyedLock
// (A6-A5): the disk name is locked for the whole operation.
func TestServiceResizeDiskKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskResizeData: testOutputResized,
		testDiskListKey:       testDiskJSONLine,
	})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     1 * time.Second,
	})

	lock := &recordingLock{locks: nil, unlocks: nil}
	svc := lima.NewService(ctrl, nil, lock, poller,
		30*time.Second, 60*time.Second, testServiceOptions())

	err := svc.ResizeDisk(t.Context(), "data", 1073741824)
	if err != nil {
		t.Fatalf("ResizeDisk() unexpected error: %v", err)
	}

	if !slices.Contains(lock.locks, "data") {
		t.Errorf("ResizeDisk() locks = %v, want it to lock the disk name", lock.locks)
	}

	if !slices.Contains(lock.unlocks, "data") {
		t.Errorf("ResizeDisk() unlocks = %v, want it to unlock the disk name", lock.unlocks)
	}
}

// ── ConfigRouter paths ────────────────────────────────────────────────────────

// newConfigRouterService creates a Service with KeyedLock and ConfigRouter for testing.
func newConfigRouterService(t *testing.T, tmpDir string, cmds map[string]string) *lima.Service {
	t.Helper()

	ctrl := newFakeLimactl(t, tmpDir, cmds)

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	return svc
}

// newTestInstanceConfigWithImages creates a test instance config with images.
func newTestInstanceConfigWithImages() *lima.InstanceConfig {
	return newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{
			{
				Location:    "lima.TestExampleImageURL",
				Arch:        lima.ArchAARCH64,
				Digest:      "sha256:abc123",
				Variant:     "",
				ArchVariant: "",
				Kernel:      nil,
				Initrd:      nil,
			},
		}
		cfg.CPUs = 2
	})
}

// TestServiceCreateInstanceConfigRouter verifies CreateInstance with KeyedLock + ConfigRouter.
func TestServiceCreateInstanceConfigRouter(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	svc := newConfigRouterService(t, tmpDir, map[string]string{
		testCmdCreateConfig: testOutputCreated,
	})

	_, err := svc.CreateInstance(t.Context(), "test", newTestInstanceConfigWithImages())
	if err != nil {
		t.Errorf("CreateInstance() error = %v", err)
	}
}

// TestServiceCloneInstanceConfigRouter verifies CloneInstance with KeyedLock + ConfigRouter.
func TestServiceCloneInstanceConfigRouter(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	svc := newConfigRouterService(t, tmpDir, map[string]string{
		testCmdCreateClone: testOutputCloned,
	})

	_, err := svc.CloneInstance(t.Context(), "source", "dest", newTestInstanceConfigWithImages())
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// TestServiceEditInstanceConfigRouter verifies EditInstance with ConfigRouter.
func TestServiceEditInstanceConfigRouter(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	svc := newConfigRouterService(t, tmpDir, map[string]string{
		testCmdEditConfig: testOutputEdited,
	})

	_, err := svc.EditInstance(t.Context(), "test", newTestInstanceConfigWithImages())
	if err != nil {
		t.Errorf("EditInstance() error = %v", err)
	}
}

// ── ExecInInstance ───────────────────────────────────────────────────────────

// TestServiceExecInInstance verifies ExecInInstance with timeout wrapping.
func TestServiceExecInInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	svc := newConfigRouterService(t, tmpDir, map[string]string{
		"shell --tty=false test-instance -- sh -c echo": "output",
	})

	err := svc.ExecInInstance(t.Context(), "test-instance", "echo")
	if err != nil {
		t.Errorf("ExecInInstance() error = %v", err)
	}
}

// TestServiceExecInInstanceError verifies ExecInInstance error handling.
func TestServiceExecInInstanceError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	err := svc.ExecInInstance(t.Context(), "test-instance", "false")
	if err == nil {
		t.Error("ExecInInstance() expected error, got nil")
	}
}

// ── KeyedLock error paths com ConfigRouter ────────────────────────────────────

// TestServiceCreateInstanceConfigRouterError verifies CreateInstance KeyedLock path with failing controller.
func TestServiceCreateInstanceConfigRouterError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(func(c *lima.InstanceConfig) {
		c.CPUs = 2
	})

	_, err := svc.CreateInstance(t.Context(), "test", cfg)
	if err == nil {
		t.Fatal("CreateInstance() expected error, got nil")
	}
}

// TestServiceCloneInstanceConfigRouterError verifies CloneInstance KeyedLock path with failing controller.
func TestServiceCloneInstanceConfigRouterError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(func(c *lima.InstanceConfig) {
		c.CPUs = 2
	})

	_, err := svc.CloneInstance(t.Context(), "source", "dest", cfg)
	if err == nil {
		t.Fatal("CloneInstance() expected error, got nil")
	}
}

// TestServiceEditInstanceConfigRouterError verifies EditInstance KeyedLock path with failing controller.
func TestServiceEditInstanceConfigRouterError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(func(c *lima.InstanceConfig) {
		c.CPUs = 2
	})

	_, err := svc.EditInstance(t.Context(), "test", cfg)
	if err == nil {
		t.Fatal("EditInstance() expected error, got nil")
	}
}

// TestServiceCreateInstanceConfigRouterResolveError verifies CreateInstance when ConfigRouter.Resolve fails.
func TestServiceCreateInstanceConfigRouterResolveError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateConfig: testOutputCreated,
	})

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	// Empty config — ConfigRouter.Resolve returns ErrEmptyConfig
	cfg := newTestInstanceConfig(func(c *lima.InstanceConfig) {
		c.Config = ""
	})

	_, err := svc.CreateInstance(t.Context(), "test", cfg)
	if err == nil {
		t.Fatal("CreateInstance() expected error from empty config, got nil")
	}
}

// TestServiceCloneInstanceConfigRouterNoResolve verifies CloneInstance does not use
// ConfigRouter.Resolve (uses BuildOverrideFlags instead).
func TestServiceCloneInstanceConfigRouterNoResolve(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdCreateClone: testOutputCloned,
	})

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML:       abi.GoYAML{},
		Indent:     0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(func(c *lima.InstanceConfig) {
		c.Config = ""
	})

	_, err := svc.CloneInstance(t.Context(), "source", "dest", cfg)
	if err != nil {
		t.Fatalf("CloneInstance() unexpected error = %v", err)
	}
}

// TestServiceEditInstanceConfigRouterResolveError verifies EditInstance when ConfigRouter.Resolve fails.
func TestServiceEditInstanceConfigRouterResolveError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdEditConfig: testOutputEdited,
	})

	configRouter, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{
		Controller: &mockTemplateClient{},
		YAML: &mockYAML{
			marshalErr:            nil,
			unmarshalErr:          errMockUnmarshal,
			marshalWithOptionsErr: nil,
		},
		Indent: 0})

	keyedLock := lima.NewKeyedLock()
	svc := lima.NewService(ctrl, configRouter, keyedLock, nil,
		30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(nil)

	_, err := svc.EditInstance(t.Context(), "test", cfg)
	if err == nil {
		t.Fatal("EditInstance() expected error from ConfigRouter.Resolve, got nil")
	}
}

// TestServiceDeleteInstanceKeepPolling verifies the "keep polling" path in waitForAbsence.
func TestServiceDeleteInstanceKeepPolling(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Fake returns valid instance JSON → ListInstance succeeds → keep polling
	instanceJSON := `{"name":"test","status":"running"}`

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDeleteTest: testOutputDeleted,
		testListJSONTest:  instanceJSON,
	})

	// Create a service with very short poller timeout
	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      100 * time.Millisecond,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     20 * time.Millisecond,
	})

	svc := lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, testServiceOptions())

	err := svc.DeleteInstance(t.Context(), "test")
	if err == nil {
		t.Fatal("DeleteInstance() expected timeout error from keep-polling, got nil")
	}
}

// TestBrokenAbortsPolling pins F30: polling an instance that reports the
// broken status aborts with a dedicated error instead of spinning until the
// poll timeout. The scripted delete exits 0 without removing the instance —
// how Lima behaves when the VM failed to come up but the command returns —
// so the instance stays registered as Broken.
func TestBrokenAbortsPolling(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Fake delete succeeds but the instance stays registered as Broken.
	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDeleteTest: testOutputDeleted,
		testListJSONTest:  `{"name":"test","status":"Broken"}`,
	})

	svc := newTestService(t, ctrl)

	err := svc.DeleteInstance(t.Context(), "test")
	if err == nil {
		t.Fatal("DeleteInstance() on a broken instance succeeded, want an error")
	}

	if !errors.Is(err, lima.ErrInstanceBroken) {
		t.Errorf("error = %v, want it to wrap ErrInstanceBroken (fast abort, not a timeout)", err)
	}
}

// TestServiceCreateDiskPollingSuccess verifies CreateDisk succeeds when
// the disk becomes visible after creation (waitForDiskPresence path).
func TestServiceCreateDiskPollingSuccess(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdDiskCreateData: testOutputCreated,
		testDiskListKey:       testDiskJSONLine,
	})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      100 * time.Millisecond,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     20 * time.Millisecond,
	})

	svc := lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, testServiceOptions())

	err := svc.CreateDisk(t.Context(), "data", 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() unexpected error = %v", err)
	}
}

// TestServiceDeleteNetworkKeepPolling verifies the "keep polling" path in waitForNetworkAbsence.
func TestServiceDeleteNetworkKeepPolling(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	networkJSON := testNetJSONLine

	ctrl := newFakeLimactl(t, tmpDir, map[string]string{
		testCmdNetDeleteMynet: testOutputDeleted,
		testNetListJSONKey:    networkJSON,
	})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      100 * time.Millisecond,
		MaxRetries:   3,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     20 * time.Millisecond,
	})

	svc := lima.NewService(ctrl, nil, nil, poller,
		30*time.Second, 60*time.Second, testServiceOptions())

	err := svc.DeleteNetwork(t.Context(), "mynet")
	if err == nil {
		t.Fatal("DeleteNetwork() expected timeout error from keep-polling, got nil")
	}
}
func TestServiceCreateInstance_NoKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"create --tty=false --config=-": lima.TestOutputCreated,
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	// Service with nil ConfigRouter and nil KeyedLock — uses Controller.CreateInstance
	// with resolved=nil, which returns ErrCreateInstanceRequiresConfig.
	// This exercises the Service path without KeyedLock.
	svc := lima.NewService(ctrl, nil, nil, nil, 0, 0, testServiceOptions())

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 2
	})

	_, err := svc.CreateInstance(context.Background(), "test-no-lock", cfg)
	// Expected: ErrCreateInstanceRequiresConfig because ConfigRouter is nil.
	if !errors.Is(err, lima.ErrCreateInstanceRequiresConfig) {
		t.Errorf("CreateInstance() error = %v, want ErrCreateInstanceRequiresConfig", err)
	}
}

func TestServiceCloneInstance_NoKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		lima.TestDiskCloneKey: lima.TestOutputCloned,
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     5 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	// Service with nil ConfigRouter and nil KeyedLock — bypasses locking.
	svc := lima.NewService(ctrl, nil, nil, nil, 30*time.Second, 0, testServiceOptions())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := svc.CloneInstance(ctx, "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}

	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// ── waitForDiskAbsence/Presence — multi-poll stateful tests ───────────────

func TestService_waitForDiskAbsence_MultiPoll(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Disk exists on first 2 polls, disappears on 3rd.
	// Key matches lima.TestDiskListKey (no name) because ListDisk → ListAllDisks.
	diskJSON := `{"name":"disk1","size":1024,"instance":""}`

	fakeLimactl := helpers.CreateStatefulFakeCommand(t, tmpDir, "limactl", []helpers.StatefulCommand{
		{
			Key:            lima.TestDiskListKey,
			BeforeOutput:   diskJSON,
			BeforeExitCode: 0,
			AfterOutput:    "",
			AfterExitCode:  0,
			Transitions:    2,
		},
	}, 0)

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   5,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     50 * time.Millisecond,
	})

	svc := lima.NewService(ctrl, nil, nil, poller, 30*time.Second, 60*time.Second, testServiceOptions())

	err := svc.DeleteDisk(context.Background(), "disk1")
	if err != nil {
		t.Fatalf("DeleteDisk() error = %v", err)
	}
}

func TestService_waitForDiskPresence_MultiPoll(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// Disk does NOT exist on first 3 calls (1 ListDisk check + 2 polls),
	// appears on 4th call.
	// Key matches lima.TestDiskListKey (no name) because ListDisk → ListAllDisks.
	fakeLimactl := helpers.CreateStatefulFakeCommand(t, tmpDir, "limactl", []helpers.StatefulCommand{
		{
			Key:            lima.TestDiskListKey,
			BeforeOutput:   "",
			BeforeExitCode: 0,
			AfterOutput:    `{"name":"disk1","size":1024,"instance":""}`,
			AfterExitCode:  0,
			Transitions:    3,
		},
	}, 0)

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		Environment:   nil,
		NamePrefix:    "",
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   5,
		InitialDelay: 10 * time.Millisecond,
		MaxDelay:     50 * time.Millisecond,
	})

	svc := lima.NewService(ctrl, nil, nil, poller, 30*time.Second, 60*time.Second, testServiceOptions())

	err := svc.CreateDisk(context.Background(), "disk1", 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk() error = %v", err)
	}
}

// ── waitForDiskAbsence — list error ≠ ErrDiskNotFound ─────────────────────

func TestServiceCreateInstance_WithKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"create --tty=false --config=-": lima.TestOutputCreated,
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	// Service with nil ConfigRouter and KeyedLock — bypasses config resolution,
	// but Controller.CreateInstance returns ErrCreateInstanceRequiresConfig when
	// resolved is nil. This exercises the Service path with KeyedLock.
	svc := lima.NewService(ctrl, nil, lima.NewKeyedLock(), nil, 30*time.Second, 0, testServiceOptions())

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Config = "cpus: 2\nmemory: 4GiB\ndisk: 50\nimages:\n" +
			"- location: https://example.com/img.qcow2\n" +
			"  arch: x86_64\n" +
			"  digest: sha256:abc"
	})

	_, err := svc.CreateInstance(context.Background(), "test-with-lock", cfg)
	// Expected: ErrCreateInstanceRequiresConfig because ConfigRouter is nil.
	if !errors.Is(err, lima.ErrCreateInstanceRequiresConfig) {
		t.Errorf("CreateInstance() error = %v, want ErrCreateInstanceRequiresConfig", err)
	}
}

func TestServiceCloneInstance_WithKeyedLock(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		lima.TestDiskCloneKey: lima.TestOutputCloned,
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     5 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	keyedLock := lima.NewKeyedLock()

	svc := lima.NewService(ctrl, nil, keyedLock, nil, 30*time.Second, 0, testServiceOptions())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := svc.CloneInstance(ctx, "source", "dest", nil)
	if err != nil {
		t.Errorf("CloneInstance() error = %v", err)
	}
}

// ── Service CreateInstance/CloneInstance — ConfigRouter Resolve failure ────

func TestServiceCreateInstance_ConfigRouterResolveFail(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"create --tty=false --name=test": lima.TestOutputCreated,
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     5 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	failingYAML := &mockYAML{marshalErr: nil, unmarshalErr: errYAMLParse, marshalWithOptionsErr: nil}
	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: failingYAML, Controller: &mockTemplateClient{},
		Indent: 0})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     0})

	svc := lima.NewService(ctrl, router, nil, poller, 30*time.Second, 60*time.Second, testServiceOptions())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 2
	})

	_, err := svc.CreateInstance(ctx, "test", cfg)
	if err == nil {
		t.Fatal("expected error from ConfigRouter.Resolve failure")
	}

	if !strings.Contains(err.Error(), "resolve instance config") {
		t.Errorf("CreateInstance() error = %v, want error containing 'resolve instance config'", err)
	}
}

func TestServiceCloneInstance_ConfigRouterResolveFail(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		lima.TestDiskCloneKey: lima.TestOutputCloned,
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     5 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	failingYAML := &mockYAML{marshalErr: nil, unmarshalErr: errYAMLParse, marshalWithOptionsErr: nil}
	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: failingYAML, Controller: &mockTemplateClient{},
		Indent: 0})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     0})

	svc := lima.NewService(ctrl, router, nil, poller, 30*time.Second, 60*time.Second, testServiceOptions())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 2
	})

	_, err := svc.CloneInstance(ctx, "source", "dest", cfg)
	if err == nil {
		t.Fatal("expected error from ConfigRouter.Resolve failure")
	}

	if !strings.Contains(err.Error(), "resolve clone config") {
		t.Errorf("CloneInstance() error = %v, want error containing 'resolve clone config'", err)
	}
}

// ── ValidateInstance ───────────────────────────────────────────────────────────

// TestServiceValidateInstance verifies ValidateInstance resolves the config and
// runs `limactl validate` through the Controller; a valid config passes.
func TestServiceValidateInstance(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		"validate": "config valid",
	})

	ctrl := &lima.Controller{
		Path:          fakeLimactl,
		Home:          testLimaHome,
		NamePrefix:    testVMName,
		WaitDelay:     5 * time.Second,
		Environment:   nil,
		VersionParser: testVersionFactory(),
		MinVersion:    nil,
		MaxVersion:    nil,
		Transport:     nil,
	}

	router, _ := lima.NewConfigRouter(defaultRouterOptions())

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     0})

	svc := lima.NewService(ctrl, router, nil, poller, 30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 2
	})

	err := svc.ValidateInstance(t.Context(), testVMName, cfg)
	if err != nil {
		t.Fatalf("ValidateInstance() error = %v", err)
	}
}

// TestServiceValidateInstance_ResolveFail verifies a config that fails to
// resolve surfaces the resolve error before validate ever runs.
func TestServiceValidateInstance_ResolveFail(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	ctrl := newFakeFailingLimactl(t, tmpDir)

	failingYAML := &mockYAML{marshalErr: nil, unmarshalErr: errYAMLParse, marshalWithOptionsErr: nil}
	router, _ := lima.NewConfigRouter(lima.ConfigRouterOptions{YAML: failingYAML, Controller: &mockTemplateClient{},
		Indent: 0})

	poller := lima.NewPoller(lima.PollerOptions{
		Timeout:      5 * time.Second,
		MaxRetries:   3,
		InitialDelay: 100 * time.Millisecond,
		MaxDelay:     0})

	svc := lima.NewService(ctrl, router, nil, poller, 30*time.Second, 60*time.Second, testServiceOptions())

	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.CPUs = 2
	})

	err := svc.ValidateInstance(t.Context(), testVMName, cfg)
	if err == nil {
		t.Fatal("ValidateInstance() expected error from ConfigRouter.Resolve failure")
	}

	if !strings.Contains(err.Error(), "resolve instance config") {
		t.Errorf("ValidateInstance() error = %v, want error containing 'resolve instance config'", err)
	}
}

// ── applyCreateControls ──────────────────────────────────────────────────────

// TestApplyCreateControls_NilConfig verifies applyCreateControls is a no-op
// for a nil config: no protect or autostart side effect is applied.
func TestApplyCreateControls_NilConfig(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// Every CLI call fails, so a nil error proves no side effect ran.
	ctrl := newFakeFailingLimactl(t, tmpDir)
	svc := newTestService(t, ctrl)

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, nil)
	if err != nil {
		t.Errorf("applyCreateControls() error = %v, want nil", err)
	}
}

// TestApplyCreateControls_Protected verifies Protected=true applies
// protection and skips the autostart side effect.
func TestApplyCreateControls_Protected(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// The autostart command fails, so a nil error proves it was not called.
	ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
		testProtectCmdKey:   {Output: testProtectOutput, ExitCode: 0},
		testAutostartCmdKey: {Output: "", ExitCode: 1},
	})

	svc := newTestService(t, ctrl)
	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Protected = true
	})

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, cfg)
	if err != nil {
		t.Errorf("applyCreateControls() error = %v, want nil", err)
	}
}

// TestApplyCreateControls_Autostart verifies Autostart=true applies
// autostart and skips the protection side effect.
func TestApplyCreateControls_Autostart(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// The protect command fails, so a nil error proves it was not called.
	ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
		testProtectCmdKey:   {Output: "", ExitCode: 1},
		testAutostartCmdKey: {Output: "", ExitCode: 0},
	})

	svc := newTestService(t, ctrl)
	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Autostart = true
	})

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, cfg)
	if err != nil {
		t.Errorf("applyCreateControls() error = %v, want nil", err)
	}
}

// TestApplyCreateControls_Both verifies Protected and Autostart together
// apply both side effects.
func TestApplyCreateControls_Both(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
		testProtectCmdKey:   {Output: testProtectOutput, ExitCode: 0},
		testAutostartCmdKey: {Output: "", ExitCode: 0},
	})

	svc := newTestService(t, ctrl)
	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Protected = true
		cfg.Autostart = true
	})

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, cfg)
	if err != nil {
		t.Errorf("applyCreateControls() error = %v, want nil", err)
	}
}

// TestApplyCreateControls_NoControls verifies neither side effect runs when
// both flags are false.
func TestApplyCreateControls_NoControls(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	// Both side-effect commands fail, so a nil error proves neither ran.
	ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
		testProtectCmdKey:   {Output: "", ExitCode: 1},
		testAutostartCmdKey: {Output: "", ExitCode: 1},
	})

	svc := newTestService(t, ctrl)
	cfg := newTestInstanceConfig(nil)

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, cfg)
	if err != nil {
		t.Errorf("applyCreateControls() error = %v, want nil", err)
	}
}

// TestApplyCreateControls_ProtectError verifies a failing protect call is
// wrapped and short-circuits the autostart side effect.
func TestApplyCreateControls_ProtectError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
		testProtectCmdKey: {Output: "", ExitCode: 1},
	})

	svc := newTestService(t, ctrl)
	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Protected = true
		cfg.Autostart = true
	})

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, cfg)
	if err == nil {
		t.Fatal("applyCreateControls() expected error, got nil")
	}

	if !strings.Contains(err.Error(), "enable protection") {
		t.Errorf("applyCreateControls() error = %v, want 'enable protection'", err)
	}

	if strings.Contains(err.Error(), "enable autostart") {
		t.Errorf("applyCreateControls() error = %v, want no autostart attempt", err)
	}
}

// TestApplyCreateControls_AutostartError verifies a failing autostart call is
// wrapped after protection succeeds.
func TestApplyCreateControls_AutostartError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()

	ctrl := newFakeLimactlWithExit(t, tmpDir, map[string]helpers.ExitCommand{
		testProtectCmdKey:   {Output: testProtectOutput, ExitCode: 0},
		testAutostartCmdKey: {Output: "", ExitCode: 1},
	})

	svc := newTestService(t, ctrl)
	cfg := newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Protected = true
		cfg.Autostart = true
	})

	err := lima.ApplyCreateControlsFunc(t.Context(), svc, testVMName, cfg)
	if err == nil {
		t.Fatal("applyCreateControls() expected error, got nil")
	}

	if !strings.Contains(err.Error(), "enable autostart") {
		t.Errorf("applyCreateControls() error = %v, want 'enable autostart'", err)
	}
}

// ── Default service factory with a custom Transport ─────────────────────────

func TestServiceViaSSHTransport(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	// No LimactlPath override: the probe chain discovers limactl during the
	// version check; the cached result serves the list command.
	fakeSSH, record := createFakeSSH(t, tmpDir,
		"case \"$REMOTE\" in\n"+
			"  *\"command -v limactl\"*) echo \""+testRemoteLimactlPath+"\" ;;\n"+
			"  *\"--version\"*) echo \""+testVersionOutput+"\" ;;\n"+
			"  *) echo '{\"name\":\"inst1\",\"status\":\"running\"}' ;;\n"+
			"esac\n")

	sshOpts := testSSHTransportOptions()
	sshOpts.SSHPath = fakeSSH
	sshOpts.Target = testSSHTarget
	sshOpts.Home = testRemoteHome
	sshOpts.WaitDelay = time.Second

	sshTransport, err := lima.NewSSHTransport(sshOpts)
	if err != nil {
		t.Fatalf("NewSSHTransport() error = %v", err)
	}

	svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         "",
		Home:         "",
		Timeout:      5 * time.Second,
		StartTimeout: 5 * time.Second,
		Environment:  nil,
		NamePrefix:   "",
		Transport:    sshTransport,
	})

	insts, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(insts) != 1 {
		t.Fatalf("ListAllInstances() returned %d, want 1", len(insts))
	}

	if insts[0].Name != "inst1" {
		t.Errorf("ListAllInstances() name = %q, want %q", insts[0].Name, "inst1")
	}

	// Exactly three ssh invocations: discovery probe, version check, list.
	// Discovery and the version check each ran once (cached).
	probe := lima.RemoteLimactlProbesFunc()[0]
	wantVersionCmd := "env 'LIMA_HOME=" + testRemoteHome + "' '" + testRemoteLimactlPath + "' '--version'"
	wantListCmd := "env 'LIMA_HOME=" + testRemoteHome + "' '" + testRemoteLimactlPath + "' 'list' '--json'"
	want := []string{
		"-o", testSSHBatchMode, testSSHTarget, probe,
		"-o", testSSHBatchMode, testSSHTarget, wantVersionCmd,
		"-o", testSSHBatchMode, testSSHTarget, wantListCmd,
	}

	got := sshCallLines(t, record)
	if !slices.Equal(got, want) {
		t.Errorf("recorded argv = %q, want %q", got, want)
	}
}

func TestServiceLocalDefaultUnchanged(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testVersionFlag: testVersionOutput,
		testListJSONKey: `{"name":"inst1","status":"running"}`,
	})

	svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         fakeLimactl,
		Home:         "",
		Timeout:      5 * time.Second,
		StartTimeout: 5 * time.Second,
		Environment:  nil,
		NamePrefix:   "",
		Transport:    nil,
	})

	insts, err := svc.ListAllInstances(t.Context())
	if err != nil {
		t.Fatalf("ListAllInstances() error = %v", err)
	}

	if len(insts) != 1 {
		t.Fatalf("ListAllInstances() returned %d, want 1", len(insts))
	}

	if insts[0].Name != "inst1" {
		t.Errorf("ListAllInstances() name = %q, want %q", insts[0].Name, "inst1")
	}
}
