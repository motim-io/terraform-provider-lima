package lima_test

import (
	"github.com/motim/terraform-provider-lima/internal/abi"
)

const (
	// testInstanceName is the default VM/instance name used across tests.
	testInstanceName = "my-instance"

	// testVMName is the short instance name used for limactl NamePrefix.
	testVMName = "test"

	// testEnvKey and testEnvValue are an environment variable name/value pair
	// used in tests that exercise the Environment map.
	testEnvKey   = "FOO"
	testEnvValue = "bar"

	// testMinVersion is the minimum supported Lima CLI version.
	testMinVersion = "2.3.0"

	// testArchX86_64 is the host architecture used in test data.
	testArchX86_64 = "x86_64"

	// testArchAARCH64 is the arm64 architecture as QEMU names it
	// (qemu-system-aarch64, not qemu-system-arm64).
	testArchAARCH64 = "aarch64"

	// testGoArchAMD64 and testGoArchARM64 are the Go architecture names
	// (runtime.GOARCH values) used by the arch-mapping helpers and tests.
	testGoArchAMD64 = "amd64"
	testGoArchARM64 = "arm64"

	// testGoOSDarwin is the Go OS name (runtime.GOOS value) for macOS hosts,
	// used by the VZ skip guard and the host-edit VM/mount type helpers.
	testGoOSDarwin = "darwin"

	// testVMTypeQEMU and testVMTypeVZ are VM backend types used in test data.
	testVMTypeQEMU = "qemu"
	testVMTypeVZ   = "vz"

	// testHostArch is the host architecture used in test data.
	testHostArch = "aarch64"

	// testHostOS is the host OS string used in test data.
	testHostOS = "macOS"

	// testLimaHome is the LIMA_HOME directory used in test data.
	testLimaHome = "/Users/test/.lima"

	// testExplicitHome and testMapHome are distinctive LIMA_HOME values used
	// in the LocalTransport env precedence tests.
	testExplicitHome = "/explicit"
	testMapHome      = "/map"

	// testLimaVersion is the Lima version string used in test data.
	testLimaVersion = "2.2.1"

	// testRedactedArg is the expected redacted form of a sensitive CLI argument.
	testRedactedArg = "--token=(redacted)"

	// testCPUSFlag and testMemoryFlag are CLI flags used in test data.
	testCPUSFlag   = "--cpus"
	testMemoryFlag = "--memory"

	// testSubCommandCreate is the limactl create subcommand.
	testSubCommandCreate = "create"

	// testSubCommandEdit is the limactl edit subcommand.
	testSubCommandEdit = "edit"

	// testCpus4Flag is the --cpus override flag value used in edit tests.
	testCpus4Flag = "--cpus=4"

	// testEditTargetName is the instance name used in edit controller tests.
	testEditTargetName = "test-instance"

	// testConfigCPUs2 is a minimal YAML config string used in config tests.
	testConfigCPUs2 = "cpus: 2"

	// testLimactlBinary is the limactl binary name.
	testLimactlBinary = "limactl"

	// testTemplateName is a Lima template reference used in config tests.
	testTemplateName = "template:default"

	// testMemorySize is a memory size string used in config tests.
	testMemorySize = "4GiB"

	// testDiskName is a disk name used in config tests.
	testDiskName = "data"

	// testConfigCPUs is a YAML config string used in config tests.
	testConfigCPUs = "cpus: 4"

	// testMountHome and testMountDownloads are mount paths used in config tests.
	testMountHome      = "/home"
	testMountDownloads = "/downloads"

	// testNetworkKey is the singular networks YAML key used in merge tests.
	testNetworkKey = "network"

	// testNetworkName is a network name used in config tests.
	testNetworkName = "lan"

	// testDiskSubcommand, testNetSubcommand and testDeleteSubcommand are
	// limactl subcommands.
	testDiskSubcommand   = "disk"
	testNetSubcommand    = "network"
	testDeleteSubcommand = "delete"

	// testDiskListKey and testNetListJSONKey are fake limactl command keys.
	testDiskListKey    = "disk list --json"
	testNetListJSONKey = "network list --json"

	// testListJSONKey is the fake limactl command key for list operations.
	testListJSONKey = "list --json"

	// testInvalidJSON is the invalid JSON string used across tests.
	testInvalidJSON = "not valid json {"

	// testNetOutputCreated is the output for a successful network create.
	testNetOutputCreated = "network created"

	// testErrUnrelated and testErrNil are string labels for error test cases.
	testErrUnrelated = "unrelated error"
	testErrNil       = "nil error"

	// lockTestInstance is the shared instance name used in lock tests.
	testLockInstance = "instance1"

	// testPollReady and testPollWaiting are poll state strings.
	testPollReady   = "ready"
	testPollWaiting = "waiting"

	// testInfoTemplateName is a template name used in info tests.
	testInfoTemplateName = "ubuntu"

	// testUbuntuImage, testK0sImage, etc. are image URLs used in template tests.
	testUbuntuImage      = "https://example.com/ubuntu"
	testK0sImage         = "https://example.com/k0s"
	testDefaultImage     = "https://example.com"
	testCompositionImage = "https://example.com/_composition"
	testUserImage        = "https://example.com/_user"
	testInternalImage    = "https://example.com/_internal"

	// testHello and testHelloWorld are string constants used in tests.
	testHello      = "hello"
	testHelloWorld = "hello world"

	// config-router_test.go keys and values.
	testKey           = "key"
	testValue         = "value"
	testMountsKey     = "mounts"
	testNetworksKey   = "networks"
	testCPUsKey       = "cpus"
	testMemoryKey     = "memory"
	testDataPath      = "/data"
	testDeepKey       = "deep"
	testLevel1Key     = "level1"
	testLevel2Key     = "level2"
	testStringType    = "string"
	testDirKey        = "dir"
	testDownloadsName = "downloads"
	testHomeName      = "home"
	testNameKey       = "name"
	testWritableKey   = "writable"

	// Fake limactl command keys and outputs used across service tests.
	testVersionFlag   = "--version"
	testInfoCommand   = "info"
	testProtectOutput = "protected"
	testVersionOutput = "Limactl version 2.3.0"

	// Start-timeout test fixtures: the stderr limactl writes when its
	// --timeout expires (Lima's real message — the hostagent watch ends
	// without a running event), and `list --json` lines for the
	// re-inspection.
	testDeadlineStderr      = "did not receive an event with the `running` status"
	testInstanceRunningJSON = `{"name":"test","status":"Running"}`
	testInstanceStoppedJSON = `{"name":"test","status":"Stopped"}`

	// Fake limactl command keys and outputs used across transport tests.
	testListCommand = "list"
	testListOutput  = "list-output"

	// testShimDispatcherName and testShimDispatchOutput are the fake mise
	// dispatcher's name and stdout used in the shim dispatch tests.
	testShimDispatcherName = "mise"
	testShimDispatchOutput = "shim-dispatched"

	// testShimWarningFragment is the distinctive substring of the mise shim
	// dispatch warning. Transport-level tests assert its presence (dispatcher
	// case) or absence (non-dispatcher case) in captured log output; matching
	// on the fragment keeps assertions immune to other parallel tests' log
	// output interleaving into the shared logger buffer.
	testShimWarningFragment = "mise multi-call dispatcher"

	// Remote host names used across SSH transport tests.
	testRemoteHost = "host"

	// Remote host values used across SSH transport Run tests.
	testSSHTarget         = "ci@example.com"
	testRemoteHome        = "/home/ci/.lima"
	testRemoteLimactlPath = "/opt/homebrew/bin/limactl"

	// testMissingBinary is a binary name that never resolves via PATH.
	testMissingBinary = "definitely-not-a-real-binary-xyz"

	// testSSHBinary is the fake ssh binary name used across SSH transport tests.
	testSSHBinary = "ssh"

	// SSH arguments asserted in recorded argv.
	testSSHBatchMode = "BatchMode=yes"

	// Fake limactl command keys for the protect/autostart side effects applied
	// by applyCreateControls after a successful create. The autostart key
	// matches on the subcommand only: enable now carries --condition and
	// --keep-alive flags before the instance name.
	testProtectCmdKey   = "protect test"
	testAutostartCmdKey = "autostart enable"

	// Fake limactl command keys and recorded argv fragments reused by the
	// autostart/stop controller tests.
	testAutostartSubcommand = "autostart"
	testStopCmdKey          = "stop test"

	// Recorded autostart enable argv fragments shared by the
	// condition/keep-alive flag tests and the F28 --user tests.
	testAutostartEnableAction  = "enable"
	testAutostartBootFlag      = "--condition=boot"
	testAutostartKeepAliveFlag = "--keep-alive=true"

	// Fake limactl JSON outputs reused by multiple tests.
	testDiskJSONLine     = `{"name":"data","size":1073741824,"format":"qcow2"}`
	testDiskJSONLine1MiB = `{"name":"data","size":1048576,"format":"qcow2"}`
	testDiskJSONLine2MiB = `{"name":"data","size":2097152,"format":"qcow2"}`
	testNetJSONLine      = `{"name":"mynet","mode":"nat"}`

	// Fake limactl command keys and outputs reused by multiple tests.
	testCmdEditConfig         = "edit --tty=false --config=-"
	testCmdCreateConfig       = "create --tty=false --config=-"
	testCmdCreateClone        = "create --tty=false source dest"
	testOutputCreated         = "created"
	testOutputCloned          = "cloned"
	testOutputEdited          = "edited"
	testOutputDeleted         = "deleted"
	testOutputResized         = "resized"
	testCmdDeleteTest         = "delete test"
	testCmdDiskCreateData     = "disk create --tty=false data"
	testCmdDiskResizeData     = "disk resize --tty=false data --size=1073741824"
	testCmdDiskResizeData1000 = "disk resize --tty=false data --size=1000"
	testCmdNetDeleteMynet     = "network delete --force --tty=false mynet"
	testListJSONTest          = "list --json test"

	// Fake limactl command keys and outputs for snapshot tests.
	testSnapshotCmdCreate  = "snapshot create --tty=false my-instance --tag=snap-1"
	testSnapshotCmdDelete  = "snapshot delete --tty=false my-instance --id=snap-id-1"
	testSnapshotListKey    = "snapshot list --tty=false my-instance --json"
	testSnapshotJSONLine   = `{"id":"snap-id-1","tag":"snap-1","createdAt":"2026-12-07T12:00:00Z"}`
	testSnapshotJSONNoTime = `{"id":"snap-id-2","tag":"snap-2"}`
	testSnapshotOutputMade = "snapshot created"
	testSnapshotOutputGone = "snapshot deleted"
)

// testParsedMinVersion returns testMinVersion pre-parsed as abi.GoVersion.
func testParsedMinVersion() abi.GoVersion {
	v, _ := abi.GoVersion{}.Parse(testMinVersion)

	return v
}

// mustParseVersion parses a version string and panics on error.
func mustParseVersion(s string) abi.GoVersion {
	v, err := abi.GoVersion{}.Parse(s)
	if err != nil {
		panic(err)
	}

	return v
}
