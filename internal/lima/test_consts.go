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
)
