package lima_test

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// Acceptance coverage for in-place list edits (mounts, port_forwards,
// additional_disks). `limactl edit --set` replaces whole lists, so these
// tests build the merged lists the way the provider does in Update: the new
// declared entries plus the live entries preserved from the base config.
//
// A hermetic test home has no `_config/default.yaml` layer, so Lima adds no
// default "~" mount of its own; on real hosts that layer contributes entries
// the provider never declared (the "~" home mount), and the provider's Update
// merge must carry them across. The foreign-entry test simulates exactly that
// contribution with an out-of-band edit. Provider-side merge/reconcile logic
// is unit-tested in internal/provider; here we only prove the Lima mechanics
// against real Lima VMs.

const (
	// accProtoTCP is the port-forward protocol used by the list-edit tests.
	accProtoTCP = "tcp"

	// accStatusStopped is the status the list-edit instances keep: they are
	// never started, and `limactl edit` must not change that.
	accStatusStopped = "Stopped"

	// accHandMountLocation is the out-of-band mount the drift test adds with
	// a raw `limactl edit --set`.
	accHandMountLocation = "/tmp/hand"

	// accRawEditTTYFlag keeps the raw edits non-interactive, matching the
	// Controller's own edit invocation.
	accRawEditTTYFlag = "--tty=false"
)

// ── shared builders ─────────────────────────────────────────────────────────

// accServiceWithHome returns a Service bound to a private Lima home plus the
// home path itself; the raw-edit tests need the path to build a Controller
// against the same home.
func accServiceWithHome(t *testing.T) (*lima.Service, string) {
	t.Helper()

	home := accHome(t)

	svc := lima.NewDefaultServiceWith(lima.NewDefaultServiceOptions{
		Path:         "",
		Home:         home,
		Timeout:      0,
		StartTimeout: 0,
		Environment:  nil,
		NamePrefix:   "",
		Transport:    nil,
	})

	return svc, home
}

// accBaseInstanceConfig returns the shared base config for the list-edit
// tests (alpine images, small resources) with the given overrides applied.
func accBaseInstanceConfig(overrides func(*lima.InstanceConfig)) *lima.InstanceConfig {
	return newTestInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Images = []lima.InstanceImage{testImage()}
		cfg.CPUs = 1
		cfg.Memory = lima.TestMemorySize
		cfg.Disk = lima.TestDiskSize

		if overrides != nil {
			overrides(cfg)
		}
	})
}

// accMountShape returns an exhaustively zeroed mount shape (exhaustruct).
func accMountShape(location string) lima.MountShape {
	return lima.MountShape{
		Location:   location,
		MountPoint: nil,
		Writable:   nil,
		SSHFS:      nil,
		NineP:      nil,
		Virtiofs:   nil,
	}
}

// accPortForward returns an exhaustively zeroed TCP port-forward shape
// (exhaustruct) with the given guest and host ports.
func accPortForward(guestPort, hostPort int) lima.PortForwardShape {
	return lima.PortForwardShape{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         new(guestPort),
		GuestPortRange:    nil,
		GuestSocket:       "",
		HostIP:            "",
		HostPort:          new(hostPort),
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             accProtoTCP,
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}
}

// accDiskShape returns an exhaustively zeroed additional-disk shape
// (exhaustruct) for the given disk name.
func accDiskShape(name string) lima.AdditionalDisk {
	return lima.AdditionalDisk{
		Name:       name,
		Format:     nil,
		FSType:     nil,
		FSArgs:     nil,
		Mount:      nil,
		MountPoint: nil,
	}
}

// ── config-view helpers ─────────────────────────────────────────────────────

// accConfigView parses the defaulted config Lima reports for an instance.
func accConfigView(t *testing.T, inst lima.Instance) domain.InstanceConfigView {
	t.Helper()

	var view domain.InstanceConfigView

	err := json.Unmarshal(inst.Config, &view)
	if err != nil {
		t.Fatalf("unmarshal instance config: %v", err)
	}

	return view
}

// accFindMountByLocation returns the live mount entry at the exact location.
func accFindMountByLocation(view domain.InstanceConfigView, location string) *domain.MountView {
	for i := range view.Mounts {
		if view.Mounts[i].Location == location {
			return &view.Mounts[i]
		}
	}

	return nil
}

// accSortedMountLocations returns the live mount locations as a sorted,
// deduplicated set for order-insensitive comparisons.
func accSortedMountLocations(view domain.InstanceConfigView) []string {
	out := make([]string, 0, len(view.Mounts))

	for _, mount := range view.Mounts {
		out = append(out, mount.Location)
	}

	slices.Sort(out)

	return slices.Compact(out)
}

// accFindPortForward returns the live port-forward entry with the guest port.
func accFindPortForward(view domain.InstanceConfigView, guestPort int) *domain.PortForwardView {
	for i := range view.PortForwards {
		forward := view.PortForwards[i]

		if forward.GuestPort != nil && *forward.GuestPort == guestPort {
			return &view.PortForwards[i]
		}
	}

	return nil
}

// ── raw-edit helpers ────────────────────────────────────────────────────────

// accRawController returns a Controller against the test home with the binary
// resolved. Min/Max versions stay nil, so the Controller skips its version
// gate — the Service already validated the binary; a raw actor is a plain
// `limactl` invocation.
func accRawController(t *testing.T, home string) *lima.Controller {
	t.Helper()

	opts := testControllerOptions()
	opts.Path = lima.TestLimactlBinary
	opts.Home = home

	return lima.NewController(opts)
}

// accRawEditSet runs an out-of-band `limactl edit --set` — the drift a user
// editing outside Terraform produces, bypassing the Service entirely.
func accRawEditSet(t *testing.T, home, name, expr string) {
	t.Helper()

	ctrl := accRawController(t, home)

	_, err := ctrl.Run(t.Context(), "edit", accRawEditTTYFlag, "--set", expr, name)
	if err != nil {
		t.Fatalf("raw limactl edit --set error = %v", err)
	}
}

// ── TestAccServiceEditListsInPlace ──────────────────────────────────────────

// TestAccServiceEditListsInPlace edits mounts and port forwards in place and
// proves the edited instance matches a fresh create of the final declared
// lists (the reference provider's fresh-create equivalence pattern).
func TestAccServiceEditListsInPlace(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)
	name := "tf-lima-instance-" + suffix
	src := "/tmp/acc-" + suffix + "-src"
	dst := "/tmp/acc-" + suffix + "-dst"

	createTestInstance(t, svc, name, accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Mounts = []lima.MountShape{accMountShape(src)}
		cfg.PortForwards = []lima.PortForwardShape{accPortForward(8080, 8080)}
	}))

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance() after create error = %v", err)
	}

	dirBefore := inst.Dir
	view := accConfigView(t, inst)

	if len(view.Mounts) != 1 || view.Mounts[0].Location != src {
		t.Fatalf("live mounts = %+v, want exactly the declared %q entry", view.Mounts, src)
	}

	_, err = svc.EditInstance(t.Context(), name, accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Mounts = []lima.MountShape{accMountShape(dst)}
		cfg.PortForwards = []lima.PortForwardShape{accPortForward(9090, 9090)}
	}))
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}

	edited := assertListsEditedInPlace(t, svc, name, dirBefore, dst)

	// Equivalence guard: a fresh instance created with the final declared
	// lists must end up with the same live mounts as the edited one.
	fresh := "tf-lima-instance-" + suffix + "-fresh"
	createTestInstance(t, svc, fresh, accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Mounts = []lima.MountShape{accMountShape(dst)}
		cfg.PortForwards = []lima.PortForwardShape{accPortForward(9090, 9090)}
	}))

	assertFreshCreateEquivalence(t, svc, fresh, edited)
}

// assertListsEditedInPlace re-lists the instance and asserts the edit landed:
// same instance dir (edit never replaces), unchanged status, the new declared
// mount, and the port forward replaced by 9090. It returns the post-edit
// config view for the equivalence guard.
func assertListsEditedInPlace(t *testing.T, svc *lima.Service, name,
	dirBefore, dst string,
) domain.InstanceConfigView {
	t.Helper()

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance() after edit error = %v", err)
	}

	if inst.Dir != dirBefore {
		t.Errorf("instance dir = %q after edit, want unchanged %q (edit must not replace)",
			inst.Dir, dirBefore)
	}

	if inst.Status != accStatusStopped {
		t.Errorf("status = %q after edit, want %q (the instance is never started here)",
			inst.Status, accStatusStopped)
	}

	view := accConfigView(t, inst)

	if len(view.Mounts) != 1 || view.Mounts[0].Location != dst {
		t.Errorf("live mounts = %+v, want exactly the new declared %q entry", view.Mounts, dst)
	}

	assertPortForwardReplaced(t, view)

	return view
}

// assertPortForwardReplaced asserts the port-forward list holds exactly the
// new 9090/tcp entry: `--set` replaced the whole list, so the old 8080
// forward must be gone.
func assertPortForwardReplaced(t *testing.T, view domain.InstanceConfigView) {
	t.Helper()

	if len(view.PortForwards) != 1 {
		t.Fatalf("live port forwards = %+v, want exactly one entry", view.PortForwards)
	}

	forward := accFindPortForward(view, 9090)
	if forward == nil {
		t.Fatalf("live port forwards = %+v, want guest port 9090", view.PortForwards)
	}

	if forward.Proto != accProtoTCP {
		t.Errorf("proto = %q, want %q", forward.Proto, accProtoTCP)
	}

	if forward.HostPort == nil || *forward.HostPort != 9090 {
		t.Errorf("host port = %v, want 9090", forward.HostPort)
	}
}

// assertFreshCreateEquivalence proves the edited instance's live mounts equal
// a fresh instance created with the final declared lists.
func assertFreshCreateEquivalence(t *testing.T, svc *lima.Service, fresh string,
	edited domain.InstanceConfigView,
) {
	t.Helper()

	inst, err := svc.ListInstance(t.Context(), fresh)
	if err != nil {
		t.Fatalf("ListInstance(%s) error = %v", fresh, err)
	}

	got := accSortedMountLocations(accConfigView(t, inst))
	want := accSortedMountLocations(edited)

	if !slices.Equal(got, want) {
		t.Errorf("fresh-create mounts = %v, want equal to the edited instance's %v",
			got, want)
	}
}

// ── TestAccServiceEditPreservesForeignEntries ───────────────────────────────

// TestAccServiceEditPreservesForeignEntries proves the merge semantics that
// make in-place edits safe on real hosts: `--set` replaces whole lists, so an
// entry Lima knows about but Terraform never declared must be carried across
// by the edit. On real hosts the user's `_config/default.yaml` contributes
// such entries (the "~" home mount); a hermetic test home has no default
// config layer, so the foreign entry is simulated with an out-of-band edit —
// the merged list below is exactly what the provider's Update merge produces
// (new declared entries plus the preserved live entries).
func TestAccServiceEditPreservesForeignEntries(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc, home := accServiceWithHome(t)
	name := "tf-lima-instance-" + suffix
	src := "/tmp/acc-" + suffix + "-src"
	dst := "/tmp/acc-" + suffix + "-dst"
	inherited := "/tmp/acc-" + suffix + "-inherited"

	createTestInstance(t, svc, name, accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Mounts = []lima.MountShape{accMountShape(src)}
	}))

	accRawEditSet(t, home, name, `.mounts += [{"location": "`+inherited+`"}]`)

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance() after raw edit error = %v", err)
	}

	view := accConfigView(t, inst)

	foreign := accFindMountByLocation(view, inherited)
	if foreign == nil {
		t.Fatalf("live mounts = %+v, want the simulated foreign entry", view.Mounts)
	}

	_, err = svc.EditInstance(t.Context(), name, accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.Mounts = []lima.MountShape{
			accMountShape(dst),
			// MountView and MountShape have identical fields (different
			// tags); the conversion copies the defaulted live entry across.
			lima.MountShape(*foreign),
		}
	}))
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}

	inst, err = svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance() after edit error = %v", err)
	}

	edited := accConfigView(t, inst)

	if len(edited.Mounts) != 2 {
		t.Errorf("live mounts = %+v, want exactly two entries", edited.Mounts)
	}

	assertMountLocations(t, edited, dst, inherited)
}

// assertMountLocations asserts the live mount locations equal the want set
// (order-insensitive, duplicates visible via the count checks).
func assertMountLocations(t *testing.T, view domain.InstanceConfigView, want ...string) {
	t.Helper()

	got := accSortedMountLocations(view)

	sorted := slices.Clone(want)
	slices.Sort(sorted)

	if !slices.Equal(got, sorted) {
		t.Errorf("live mounts = %v, want %v", got, sorted)
	}
}

// ── TestAccServiceEditAdditionalDisksInPlace ────────────────────────────────

// TestAccServiceEditAdditionalDisksInPlace edits additionalDisks in place. It
// doubles as the verification point for whether `limactl create` tolerates an
// additionalDisks entry whose disk does not exist yet. VERIFIED on Lima
// 2.3.1: create tolerates the entry (the branch taken is logged); the
// create-the-disk-first fallback stays as a safety net for older Lima.
func TestAccServiceEditAdditionalDisksInPlace(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	suffix := randomSuffix()
	svc := accService(t)
	name := "tf-lima-instance-" + suffix
	disk := "tf-lima-disk-" + suffix
	second := "tf-lima-disk-" + suffix + "-2"

	registerDiskCleanup(t, svc, &disk)
	registerDiskCleanup(t, svc, &second)

	cfg := accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.AdditionalDisks = []lima.AdditionalDisk{accDiskShape(disk)}
	})

	_, err := svc.CreateInstance(t.Context(), name, cfg)
	if err != nil {
		// VERIFICATION POINT — create rejects the entry for a disk that does
		// not exist yet: create the disk first, then retry.
		t.Logf("create rejected the additionalDisks entry for a missing disk (%v); creating the disk first", err)
		createAccDisk(t, svc, disk)

		_, err = svc.CreateInstance(t.Context(), name, cfg)
	} else {
		t.Log("create tolerates an additionalDisks entry for a missing disk")
	}

	if err != nil {
		t.Fatalf("CreateInstance() error = %v", err)
	}

	registerInstanceCleanup(t, svc, &name)

	// The second disk must exist before the edit references it.
	createAccDisk(t, svc, second)

	_, err = svc.EditInstance(t.Context(), name, accBaseInstanceConfig(func(cfg *lima.InstanceConfig) {
		cfg.AdditionalDisks = []lima.AdditionalDisk{accDiskShape(disk), accDiskShape(second)}
	}))
	if err != nil {
		t.Fatalf("EditInstance() error = %v", err)
	}

	assertAdditionalDisksEdited(t, svc, name, disk, second)
}

// createAccDisk creates a small raw disk, failing the test on error.
func createAccDisk(t *testing.T, svc *lima.Service, name string) {
	t.Helper()

	err := svc.CreateDisk(t.Context(), name, 1024, lima.DiskFormatRaw)
	if err != nil {
		t.Fatalf("CreateDisk(%s) error = %v", name, err)
	}
}

// assertAdditionalDisksEdited asserts the live config lists both disks after
// the in-place edit.
func assertAdditionalDisksEdited(t *testing.T, svc *lima.Service, name,
	disk, second string,
) {
	t.Helper()

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance() after edit error = %v", err)
	}

	view := accConfigView(t, inst)

	got := make([]string, 0, len(view.AdditionalDisks))

	for _, entry := range view.AdditionalDisks {
		got = append(got, entry.Name)
	}

	slices.Sort(got)

	want := []string{disk, second}
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Errorf("live additional disks = %v, want %v", got, want)
	}
}

// ── TestAccServiceEditListsDriftVisible ─────────────────────────────────────

// TestAccServiceEditListsDriftVisible proves the Lima-side mechanics behind
// drift reconciliation: an out-of-band `limactl edit --set` — exactly what a
// user editing outside Terraform does — is visible through ListInstance's
// config. Provider-side reconciliation of that drift (the state/plan flow)
// is unit-tested in internal/provider; there is no TF acceptance harness
// here, so this test covers the Lima mechanics only.
func TestAccServiceEditListsDriftVisible(t *testing.T) {
	helpers.SkipTestAcc(t)
	t.Parallel()

	svc, home := accServiceWithHome(t)
	name := "tf-lima-instance-" + randomSuffix()

	createTestInstance(t, svc, name, accBaseInstanceConfig(nil))

	accRawEditSet(t, home, name, `.mounts += [{"location": "`+accHandMountLocation+`"}]`)

	inst, err := svc.ListInstance(t.Context(), name)
	if err != nil {
		t.Fatalf("ListInstance() after hand edit error = %v", err)
	}

	view := accConfigView(t, inst)

	if accFindMountByLocation(view, accHandMountLocation) == nil {
		t.Errorf("live mounts = %+v, want the hand-added %q entry",
			view.Mounts, accHandMountLocation)
	}
}
