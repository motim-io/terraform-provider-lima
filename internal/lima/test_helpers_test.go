package lima_test

import (
	"github.com/motim/terraform-provider-lima/internal/abi"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// This file holds fully initialized constructors for the test structs.
// Tests use these and mutate only the fields they care about, so no test
// file spells out the zero values of every field.

// testVersionFactory returns an initialized abi.VersionFactory.
func testVersionFactory() abi.VersionFactory {
	return abi.VersionFactory{GoVersion: abi.GoVersion{}}
}

// testControllerOptions returns an initialized ControllerOptions with zero values.
func testControllerOptions() lima.ControllerOptions {
	return lima.ControllerOptions{
		Path:          "",
		Home:          "",
		Environment:   nil,
		NamePrefix:    "",
		WaitDelay:     0,
		MinVersion:    nil,
		MaxVersion:    nil,
		VersionParser: testVersionFactory(),
		Transport:     nil,
	}
}

// testSSHTransportOptions returns an initialized SSHTransportOptions with zero values.
func testSSHTransportOptions() lima.SSHTransportOptions {
	return lima.SSHTransportOptions{
		SSHPath:      "",
		Target:       "",
		User:         "",
		Port:         0,
		IdentityFile: "",
		LimactlPath:  "",
		Home:         "",
		Environment:  nil,
		WaitDelay:    0,
	}
}

// testKeyedLockOptions returns an initialized KeyedLockOptions with zero values.
func testKeyedLockOptions() lima.KeyedLockOptions {
	return lima.KeyedLockOptions{
		DefaultSharedSetupKey: "",
	}
}

// testServiceOptions returns an initialized ServiceOptions with zero values.
func testServiceOptions() lima.ServiceOptions {
	return lima.ServiceOptions{
		KeyedLock: testKeyedLockOptions(),
	}
}
