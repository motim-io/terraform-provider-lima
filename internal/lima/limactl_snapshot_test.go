package lima_test

import (
	"strings"
	"testing"
	"time"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// ── CreateSnapshot ───────────────────────────────────────────────────────────

func TestCreateSnapshot(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSnapshotCmdCreate: testSnapshotOutputMade,
	})

	client := newTestController(t, tmpDir, fakeLimactl)

	err := client.CreateSnapshot(t.Context(), testInstanceName, "snap-1")
	if err != nil {
		t.Fatalf("CreateSnapshot() error = %v", err)
	}
}

func TestCreateSnapshot_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, tmpDir, fakeLimactl)

	err := client.CreateSnapshot(t.Context(), testInstanceName, "snap-1")
	if err == nil {
		t.Fatal("CreateSnapshot() expected error for failing limactl, got nil")
	}
}

// ── DeleteSnapshot ───────────────────────────────────────────────────────────

func TestDeleteSnapshot(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSnapshotCmdDelete: testSnapshotOutputGone,
	})

	client := newTestController(t, tmpDir, fakeLimactl)

	err := client.DeleteSnapshot(t.Context(), testInstanceName, "snap-id-1")
	if err != nil {
		t.Fatalf("DeleteSnapshot() error = %v", err)
	}
}

func TestDeleteSnapshot_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, tmpDir, fakeLimactl)

	err := client.DeleteSnapshot(t.Context(), testInstanceName, "snap-id-1")
	if err == nil {
		t.Fatal("DeleteSnapshot() expected error for failing limactl, got nil")
	}
}

// ── ListSnapshots ────────────────────────────────────────────────────────────

func TestListSnapshots(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	listJSON := testSnapshotJSONLine + "\n" + testSnapshotJSONNoTime

	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSnapshotListKey: listJSON,
	})

	client := newTestController(t, tmpDir, fakeLimactl)

	snapshots, err := client.ListSnapshots(t.Context(), testInstanceName)
	if err != nil {
		t.Fatalf("ListSnapshots() error = %v", err)
	}

	if len(snapshots) != 2 {
		t.Fatalf("ListSnapshots() returned %d snapshots, want 2", len(snapshots))
	}

	if snapshots[0].ID != "snap-id-1" || snapshots[0].Tag != "snap-1" {
		t.Errorf("snapshots[0] = %+v, want id snap-id-1 tag snap-1", snapshots[0])
	}

	if snapshots[0].CreatedAt == nil {
		t.Fatal("snapshots[0].CreatedAt = nil, want a timestamp")
	}

	if !snapshots[0].CreatedAt.Equal(time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("snapshots[0].CreatedAt = %v, want 2026-12-07T12:00:00Z", snapshots[0].CreatedAt)
	}

	if snapshots[1].CreatedAt != nil {
		t.Errorf("snapshots[1].CreatedAt = %v, want nil", snapshots[1].CreatedAt)
	}
}

func TestListSnapshots_Empty(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSnapshotListKey: "",
	})

	client := newTestController(t, tmpDir, fakeLimactl)

	snapshots, err := client.ListSnapshots(t.Context(), testInstanceName)
	if err != nil {
		t.Fatalf("ListSnapshots() error = %v", err)
	}

	if len(snapshots) != 0 {
		t.Errorf("ListSnapshots() returned %d snapshots, want 0", len(snapshots))
	}
}

func TestListSnapshots_InvalidJSON(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFakeCommand(t, tmpDir, "limactl", map[string]string{
		testSnapshotListKey: testInvalidJSON,
	})

	client := newTestController(t, tmpDir, fakeLimactl)

	_, err := client.ListSnapshots(t.Context(), testInstanceName)
	if err == nil {
		t.Fatal("ListSnapshots() expected error for invalid JSON, got nil")
	}

	if !strings.Contains(err.Error(), "parse Limactl snapshot list output") {
		t.Errorf("ListSnapshots() error = %v, want error containing 'parse Limactl snapshot list output'", err)
	}
}

func TestListSnapshots_Error(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tmpDir := t.TempDir()
	fakeLimactl := helpers.CreateFailingCommand(t, tmpDir, "limactl")

	client := newTestController(t, tmpDir, fakeLimactl)

	_, err := client.ListSnapshots(t.Context(), testInstanceName)
	if err == nil {
		t.Fatal("ListSnapshots() expected error for failing limactl, got nil")
	}
}

// ── QEMU Probe ───────────────────────────────────────────────────────────────

func TestTestQemuArch(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		goarch string
		want   string
	}{
		{"amd64", testArchX86_64},
		{"arm64", testArchAARCH64},
		{"s390x", "s390x"},
	}

	for _, tc := range tests {
		if got := testQemuArch(tc.goarch); got != tc.want {
			t.Errorf("testQemuArch(%q) = %q, want %q", tc.goarch, got, tc.want)
		}
	}
}
