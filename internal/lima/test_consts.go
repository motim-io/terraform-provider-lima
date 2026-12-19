package lima

// Test constants used across test files.
const (
	// TestAlpineImageURL is the Alpine Linux cloud image URL used in tests.
	TestAlpineImageURL = "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/" +
		"nocloud_alpine-3.23.4-aarch64-uefi-cloudinit-r0.qcow2"

	// TestAlpineImageDigest is the SHA512 digest for the Alpine Linux cloud image.
	TestAlpineImageDigest = "sha512:" +
		"737b0eb365944ffcf6da477c059c105bbde222942fd5a8380c07db088365b18dbc60a0" +
		"f2824ea9a3904d57e194e0d05a7074302c3ebc104d0aecb6ddc6ffd91c"

	// TestAlpineImageURLX8664 is the Alpine Linux x86_64 cloud image URL used
	// in acceptance tests on amd64 hosts.
	TestAlpineImageURLX8664 = "https://dl-cdn.alpinelinux.org/alpine/v3.23/releases/cloud/" +
		"nocloud_alpine-3.23.4-x86_64-uefi-cloudinit-r0.qcow2"

	// TestAlpineImageDigestX8664 is the SHA512 digest for the image above.
	TestAlpineImageDigestX8664 = "sha512:" +
		"849196e26640b33fb1f106d46cebdf341c715f7f49363564eacece8097464b6a" +
		"f7041618e94c4eb1a006394663252a86c0fb3158fee5d0ffb094899730679a71"

	// TestExampleImageURL is a placeholder image URL used in tests.
	TestExampleImageURL = "https://example.com/image.qcow2"

	// TestMemorySize is the default memory size used in tests.
	TestMemorySize = "4GiB"

	// TestLargeMemorySize is a larger memory size used in tests.
	TestLargeMemorySize = "10GiB"

	// TestDiskSize is a default disk size used in tests.
	TestDiskSize = "20GiB"

	// TestLargeDiskSize is a larger disk size used in tests.
	TestLargeDiskSize = "50GiB"

	// TestExtraLargeDiskSize is an extra large disk size used in tests.
	TestExtraLargeDiskSize = "100GiB"

	// TestSmallDiskSize is a small disk size used in tests.
	TestSmallDiskSize = "8GiB"

	// TestCPUKey is the YAML key for CPU count.
	TestCPUKey = "cpus"

	// TestMemoryKey is the YAML key for memory size.
	TestMemoryKey = "memory"

	// TestNameKey is the YAML key for resource names.
	TestNameKey = "name"

	// TestDiskKey is the YAML key for disk operations.
	TestDiskKey = "disk"

	// TestImagesKey is the YAML key for image lists.
	TestImagesKey = "images"

	// TestLocationKey is the YAML key for image locations.
	TestLocationKey = "location"

	// TestArchKey is the YAML key for architecture.
	TestArchKey = "arch"

	// TestDigestKey is the YAML key for image digests.
	TestDigestKey = "digest"

	// TestValueKey is a generic YAML key for test values.
	TestValueKey = "value"

	// TestSharedMode is the YAML value for shared mount mode.
	TestSharedMode = "shared"

	// TestTemplateName is the default template name used in tests.
	TestTemplateName = "template:default"

	// TestInfoCommand is the limactl subcommand for info.
	TestInfoCommand = "info"

	// TestVersionCommand is the limactl subcommand for version.
	TestVersionCommand = "version"

	// TestPlainMessage is a plain text message used in tests.
	TestPlainMessage = "plain message"

	// TestImageLocation is a placeholder image location for tests.
	TestImageLocation = "https://example.com/image.qcow2"

	// TestArchX86_64 is the x86_64 architecture string.
	TestArchX86_64 = "x86_64"

	// TestImgPath is a placeholder image path for tests.
	TestImgPath = "/img.qcow2"

	// TestNotASize is an invalid size string for error tests.
	TestNotASize = "not-a-size"

	// TestFloatValue is a float value used in tests.
	TestFloatValue = "0.5"

	// Test30GiB is a disk size of 30GiB used in tests.
	Test30GiB = "30GiB"

	// TestLimactlBinary is the limactl binary name used in tests.
	TestLimactlBinary = "limactl"

	// TestDiskListKey is the disk list command key used in tests.
	TestDiskListKey = "disk list --json"

	// TestDiskCloneKey is the disk clone command key used in tests.
	TestDiskCloneKey = "disk clone --tty=false source dest"

	// TestOutputCreated is the "created" output string used in tests.
	TestOutputCreated = "created"

	// TestKey is a generic test key used in maps.
	TestKey = "key"

	// TestEmpty is the empty string used in test names.
	TestEmpty = "empty"

	// TestUnit is the "unit" test mode string.
	TestUnit = "unit"

	// TestAccMode is the "acc" acceptance test mode string.
	TestAccMode = "acc"

	// TestInvalid is the "invalid" string used in error test names.
	TestInvalid = "invalid"

	// TestHello is the "hello" string used in test inputs.
	TestHello = "hello"

	// TestString is the "string" type name used in tests.
	TestString = "string"

	// TestName is the generic "test" name used in tests.
	TestName = "test"

	// TestVersionString is the "1.2.3" version string used in tests.
	TestVersionString = "1.2.3"

	// TestSimpleMapName is the "simple map" test name.
	TestSimpleMapName = "simple map"

	// TestEmptyStringName is the "empty string" test name.
	TestEmptyStringName = "empty string"

	// Test1MiBName is the "1 MiB" test name.
	Test1MiBName = "1 MiB"

	// Test1GiBName is the "1 GiB" test name.
	Test1GiBName = "1 GiB"

	// Test50GiBName is the "50 GiB" test name.
	Test50GiBName = "50 GiB"

	// TestSha256ABC is the SHA256 digest used in tests.
	TestSha256ABC = "sha256:abc"

	// TestOutputCloned is the "cloned" output string used in tests.
	TestOutputCloned = "cloned"
)
