package provider_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// Name values used across host ID helper tests.
const (
	testNamePlay     = "playground"
	testSnapshotInst = "runner"
	testSnapshotTag  = "tag1"
)

func TestQualifyResourceID(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		host string
		name string
		want string
	}{
		{host: hostNameLocal, name: testNamePlay, want: "local/playground"},
		{host: hostNameCI, name: "ci-runner", want: "ci/ci-runner"},
	}

	for _, testCase := range tests {
		t.Run(testCase.host+"/"+testCase.name, func(t *testing.T) {
			t.Parallel()

			if got := limaProvider.QualifyResourceID(testCase.host, testCase.name); got != testCase.want {
				t.Errorf("qualifyResourceID(%q, %q) = %q, want %q",
					testCase.host, testCase.name, got, testCase.want)
			}
		})
	}
}

func TestSplitResourceIDValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		resourceID string
		host       string
		name       string
	}{
		{resourceID: "local/playground", host: hostNameLocal, name: testNamePlay},
		{resourceID: "ci/ci-runner", host: hostNameCI, name: "ci-runner"},
	}

	for _, testCase := range tests {
		t.Run(testCase.resourceID, func(t *testing.T) {
			t.Parallel()

			host, name, err := limaProvider.SplitResourceID(testCase.resourceID)
			if err != nil {
				t.Fatalf("splitResourceID(%q) error = %v", testCase.resourceID, err)
			}

			if host != testCase.host || name != testCase.name {
				t.Errorf("splitResourceID(%q) = (%q, %q), want (%q, %q)",
					testCase.resourceID, host, name, testCase.host, testCase.name)
			}
		})
	}
}

func TestSplitResourceIDErrors(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, resourceID := range []string{"nosep", "/x", "x/", ""} {
		t.Run(resourceID, func(t *testing.T) {
			t.Parallel()

			host, name, err := limaProvider.SplitResourceID(resourceID)
			if err == nil {
				t.Errorf("splitResourceID(%q) error = nil, want invalid resource ID", resourceID)

				return
			}

			if host != "" || name != "" {
				t.Errorf("splitResourceID(%q) = (%q, %q), want empty parts on error",
					resourceID, host, name)
			}

			if !errors.Is(err, limaProvider.ErrInvalidResourceID) {
				t.Errorf("splitResourceID(%q) error = %v, want ErrInvalidResourceID", resourceID, err)
			}

			if !strings.Contains(err.Error(), "expected <host>/<name>") {
				t.Errorf("splitResourceID(%q) error = %q, want the expected-ID hint",
					resourceID, err.Error())
			}
		})
	}
}

func TestSplitResourceIDRoundTrip(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	resourceID := limaProvider.QualifyResourceID(hostNameCI, testNamePlay)

	host, name, err := limaProvider.SplitResourceID(resourceID)
	if err != nil {
		t.Fatalf("splitResourceID(%q) error = %v", resourceID, err)
	}

	if host != hostNameCI || name != testNamePlay {
		t.Errorf("round trip %q = (%q, %q), want (%q, %q)",
			resourceID, host, name, hostNameCI, testNamePlay)
	}
}

func TestSplitSnapshotImportIDValid(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	importID := hostNameCI + "/" + testSnapshotInst + "/" + testSnapshotTag

	host, instance, tag, err := limaProvider.SplitSnapshotImportID(importID)
	if err != nil {
		t.Fatalf("splitSnapshotImportID(%q) error = %v", importID, err)
	}

	if host != hostNameCI || instance != testSnapshotInst || tag != testSnapshotTag {
		t.Errorf("splitSnapshotImportID(%q) = (%q, %q, %q), want (%q, %q, %q)",
			importID, host, instance, tag, hostNameCI, testSnapshotInst, testSnapshotTag)
	}
}

func TestSplitSnapshotImportIDErrors(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, importID := range []string{slashedName, "a/b/c/d", "a//c", "/a/b", "a/b/"} {
		t.Run(importID, func(t *testing.T) {
			t.Parallel()

			host, instance, tag, err := limaProvider.SplitSnapshotImportID(importID)
			if err == nil {
				t.Errorf("splitSnapshotImportID(%q) error = nil, want invalid snapshot import ID",
					importID)

				return
			}

			if host != "" || instance != "" || tag != "" {
				t.Errorf("splitSnapshotImportID(%q) returned parts on error", importID)
			}

			if !errors.Is(err, limaProvider.ErrInvalidSnapshotImport) {
				t.Errorf("splitSnapshotImportID(%q) error = %v, want ErrInvalidSnapshotImport",
					importID, err)
			}

			if !strings.Contains(err.Error(), "expected <host>/<instance>/<tag>") {
				t.Errorf("splitSnapshotImportID(%q) error = %q, want the expected-ID hint",
					importID, err.Error())
			}
		})
	}
}

func TestHostFromModel(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if got := limaProvider.HostFromModel(types.StringNull()); got != hostNameLocal {
		t.Errorf("hostFromModel(null) = %q, want %q", got, hostNameLocal)
	}

	if got := limaProvider.HostFromModel(types.StringUnknown()); got != hostNameLocal {
		t.Errorf("hostFromModel(unknown) = %q, want %q", got, hostNameLocal)
	}

	if got := limaProvider.HostFromModel(types.StringValue(hostNameCI)); got != hostNameCI {
		t.Errorf("hostFromModel(%q) = %q, want %q", hostNameCI, got, hostNameCI)
	}
}
