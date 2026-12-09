package provider_test

import (
	"reflect"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/provider"
)

// Characterization and agreement tests for the declared-vs-live comparison
// shared by the edit no-op guard (…MatchesLive) and drift reconciliation
// (reconcile…Fields) — audit M9. The characterization tables pin the current
// reconciled output (golden: input → output) for every compared field; the
// agreement test pins that the two paths never diverge: matchesLive ⟺
// changed=false.

// Shared table values.
const (
	cmpAllMatch     = "all match"
	cmpBaseGuestIP  = "192.0.2.10"
	cmpBaseHostIP   = "127.0.0.1"
	cmpBaseHostSock = "/tmp/host.sock"
)

// Drift values used across the comparison tables.
const (
	cmpDriftMountPoint  = "/mnt/drift"
	cmpDriftSSHFSDriver = "ssh"
	cmpDriftNinePModel  = "none"
	cmpDriftNinePVer    = "9p2.6"
	cmpDriftNinePMsize  = "256K"
	cmpDriftNinePCache  = "nocache"
	cmpDriftGuestIP     = "192.0.2.11"
	cmpDriftHostIP      = "127.0.0.2"
	cmpDriftSocket      = "/tmp/drift.sock"
	cmpDriftProto       = "udp"
	cmpDriftDiskArgs    = "-o dio=ext4"
	cmpDriftDiskPoint   = "/mnt/disk-drift"
)

// ── pair types ────────────────────────────────────────────────────────────────

type mountComparePair struct {
	name     string
	declared domain.MountShape
	live     domain.MountView
	want     domain.MountShape
	changed  bool
}

type portForwardComparePair struct {
	name     string
	declared domain.PortForwardShape
	live     domain.PortForwardView
	want     domain.PortForwardShape
	changed  bool
}

type diskComparePair struct {
	name     string
	declared domain.AdditionalDisk
	live     domain.AdditionalDisk
	want     domain.AdditionalDisk
	changed  bool
}

// ── mount builders and tables ────────────────────────────────────────────────

// mountFullDeclared builds a mount shape with every compared field declared.
func mountFullDeclared() domain.MountShape {
	return domain.MountShape{
		Location:   listMountSrc,
		MountPoint: new(listMountForeign),
		Writable:   new(true),
		SSHFS: &domain.SSHFSShape{
			Cache:          new(true),
			FollowSymlinks: new(false),
			SFTPDriver:     new("builtin"),
		},
		NineP: &domain.NinePShape{
			SecurityModel:   new("passthrough"),
			ProtocolVersion: new("9p2.0"),
			Msize:           new("128K"),
			Cache:           new("fscache"),
		},
		Virtiofs: &domain.VirtiofsShape{QueueSize: new(256)},
	}
}

// mountFullLive builds the live view carrying the same values as
// mountFullDeclared (separate pointers, equal values).
func mountFullLive() domain.MountView {
	return domain.MountView{
		Location:   listMountSrc,
		MountPoint: new(listMountForeign),
		Writable:   new(true),
		SSHFS: &domain.SSHFSShape{
			Cache:          new(true),
			FollowSymlinks: new(false),
			SFTPDriver:     new("builtin"),
		},
		NineP: &domain.NinePShape{
			SecurityModel:   new("passthrough"),
			ProtocolVersion: new("9p2.0"),
			Msize:           new("128K"),
			Cache:           new("fscache"),
		},
		Virtiofs: &domain.VirtiofsShape{QueueSize: new(256)},
	}
}

// mountScalarComparePairs covers the scalar mount fields: matching, drifted,
// declared-set against nil live, and declared-nil.
func mountScalarComparePairs() []mountComparePair {
	base := mountFullDeclared()
	live := mountFullLive()

	pointDriftLive := mountFullLive()
	pointDriftLive.MountPoint = new(cmpDriftMountPoint)
	pointDriftWant := base
	pointDriftWant.MountPoint = new(cmpDriftMountPoint)

	pointNilLive := mountFullLive()
	pointNilLive.MountPoint = nil
	pointNilWant := base
	pointNilWant.MountPoint = nil

	pointUndeclared := base
	pointUndeclared.MountPoint = nil

	writableDriftLive := mountFullLive()
	writableDriftLive.Writable = new(false)
	writableDriftWant := base
	writableDriftWant.Writable = new(false)

	writableNilLive := mountFullLive()
	writableNilLive.Writable = nil
	writableNilWant := base
	writableNilWant.Writable = nil

	writableUndeclared := base
	writableUndeclared.Writable = nil

	return []mountComparePair{
		{name: cmpAllMatch, declared: base, live: live, want: base, changed: false},
		{name: "mountPoint drift", declared: base, live: pointDriftLive, want: pointDriftWant, changed: true},
		{name: "mountPoint live nil", declared: base, live: pointNilLive, want: pointNilWant, changed: true},
		{name: "mountPoint declared nil", declared: pointUndeclared, live: live, want: pointUndeclared, changed: false},
		{name: "writable drift", declared: base, live: writableDriftLive, want: writableDriftWant, changed: true},
		{name: "writable live nil", declared: base, live: writableNilLive, want: writableNilWant, changed: true},
		{name: "writable declared nil", declared: writableUndeclared, live: live, want: writableUndeclared, changed: false},
	}
}

// mountSSHFSComparePairs covers the sshfs block: subfield drifts and nil
// blocks on either side.
func mountSSHFSComparePairs() []mountComparePair {
	base := mountFullDeclared()
	live := mountFullLive()

	cacheDriftLive := mountFullLive()
	cacheDriftLive.SSHFS.Cache = new(false)
	cacheDriftBlock := *base.SSHFS
	cacheDriftBlock.Cache = new(false)
	cacheDriftWant := base
	cacheDriftWant.SSHFS = &cacheDriftBlock

	followDriftLive := mountFullLive()
	followDriftLive.SSHFS.FollowSymlinks = new(true)
	followDriftBlock := *base.SSHFS
	followDriftBlock.FollowSymlinks = new(true)
	followDriftWant := base
	followDriftWant.SSHFS = &followDriftBlock

	driverDriftLive := mountFullLive()
	driverDriftLive.SSHFS.SFTPDriver = new(cmpDriftSSHFSDriver)
	driverDriftBlock := *base.SSHFS
	driverDriftBlock.SFTPDriver = new(cmpDriftSSHFSDriver)
	driverDriftWant := base
	driverDriftWant.SSHFS = &driverDriftBlock

	liveNil := mountFullLive()
	liveNil.SSHFS = nil

	declaredNil := base
	declaredNil.SSHFS = nil

	return []mountComparePair{
		{name: "sshfs cache drift", declared: base, live: cacheDriftLive, want: cacheDriftWant, changed: true},
		{name: "sshfs followSymlinks drift", declared: base, live: followDriftLive, want: followDriftWant, changed: true},
		{name: "sshfs sftpDriver drift", declared: base, live: driverDriftLive, want: driverDriftWant, changed: true},
		{name: "sshfs live nil block", declared: base, live: liveNil, want: base, changed: false},
		{name: "sshfs declared nil block", declared: declaredNil, live: live, want: declaredNil, changed: false},
	}
}

// mountNinePComparePairs covers the 9p block: every subfield drift and nil
// blocks on either side.
func mountNinePComparePairs() []mountComparePair {
	base := mountFullDeclared()
	live := mountFullLive()

	modelDriftLive := mountFullLive()
	modelDriftLive.NineP.SecurityModel = new(cmpDriftNinePModel)
	modelDriftBlock := *base.NineP
	modelDriftBlock.SecurityModel = new(cmpDriftNinePModel)
	modelDriftWant := base
	modelDriftWant.NineP = &modelDriftBlock

	versionDriftLive := mountFullLive()
	versionDriftLive.NineP.ProtocolVersion = new(cmpDriftNinePVer)
	versionDriftBlock := *base.NineP
	versionDriftBlock.ProtocolVersion = new(cmpDriftNinePVer)
	versionDriftWant := base
	versionDriftWant.NineP = &versionDriftBlock

	msizeDriftLive := mountFullLive()
	msizeDriftLive.NineP.Msize = new(cmpDriftNinePMsize)
	msizeDriftBlock := *base.NineP
	msizeDriftBlock.Msize = new(cmpDriftNinePMsize)
	msizeDriftWant := base
	msizeDriftWant.NineP = &msizeDriftBlock

	cacheDriftLive := mountFullLive()
	cacheDriftLive.NineP.Cache = new(cmpDriftNinePCache)
	cacheDriftBlock := *base.NineP
	cacheDriftBlock.Cache = new(cmpDriftNinePCache)
	cacheDriftWant := base
	cacheDriftWant.NineP = &cacheDriftBlock

	liveNil := mountFullLive()
	liveNil.NineP = nil

	declaredNil := base
	declaredNil.NineP = nil

	return []mountComparePair{
		{name: "9p securityModel drift", declared: base, live: modelDriftLive, want: modelDriftWant, changed: true},
		{name: "9p protocolVersion drift", declared: base, live: versionDriftLive, want: versionDriftWant, changed: true},
		{name: "9p msize drift", declared: base, live: msizeDriftLive, want: msizeDriftWant, changed: true},
		{name: "9p cache drift", declared: base, live: cacheDriftLive, want: cacheDriftWant, changed: true},
		{name: "9p live nil block", declared: base, live: liveNil, want: base, changed: false},
		{name: "9p declared nil block", declared: declaredNil, live: live, want: declaredNil, changed: false},
	}
}

// mountVirtiofsComparePairs covers the virtiofs block: queueSize drift and
// nil blocks on either side.
func mountVirtiofsComparePairs() []mountComparePair {
	base := mountFullDeclared()
	live := mountFullLive()

	queueDriftLive := mountFullLive()
	queueDriftLive.Virtiofs.QueueSize = new(128)
	queueDriftWant := base
	queueDriftWant.Virtiofs = &domain.VirtiofsShape{QueueSize: new(128)}

	liveNil := mountFullLive()
	liveNil.Virtiofs = nil

	declaredNil := base
	declaredNil.Virtiofs = nil

	return []mountComparePair{
		{name: "virtiofs queueSize drift", declared: base, live: queueDriftLive, want: queueDriftWant, changed: true},
		{name: "virtiofs live nil block", declared: base, live: liveNil, want: base, changed: false},
		{name: "virtiofs declared nil block", declared: declaredNil, live: live, want: declaredNil, changed: false},
	}
}

// mountComparePairs returns every mount comparison pair.
func mountComparePairs() []mountComparePair {
	pairs := mountScalarComparePairs()
	pairs = append(pairs, mountSSHFSComparePairs()...)
	pairs = append(pairs, mountNinePComparePairs()...)
	pairs = append(pairs, mountVirtiofsComparePairs()...)

	return pairs
}

// ── port-forward builders and tables ─────────────────────────────────────────

// portForwardFullDeclared builds a port-forward shape with every compared
// field declared (ranges included, to pin that they are never compared).
func portForwardFullDeclared() domain.PortForwardShape {
	return domain.PortForwardShape{
		GuestIPMustBeZero: new(true),
		GuestIP:           cmpBaseGuestIP,
		GuestPort:         new(8080),
		GuestPortRange:    []int{5000, 5100},
		GuestSocket:       listGuestSocket,
		HostIP:            cmpBaseHostIP,
		HostPort:          new(9090),
		HostPortRange:     []int{9100, 9200},
		HostSocket:        cmpBaseHostSock,
		Proto:             listProtoTCP,
		Reverse:           true,
		Ignore:            true,
		Static:            true,
	}
}

// portForwardFullLive builds the live view carrying the same values as
// portForwardFullDeclared.
func portForwardFullLive() domain.PortForwardView {
	return domain.PortForwardView{
		GuestIPMustBeZero: new(true),
		GuestIP:           cmpBaseGuestIP,
		GuestPort:         new(8080),
		GuestPortRange:    []int{5000, 5100},
		GuestSocket:       listGuestSocket,
		HostIP:            cmpBaseHostIP,
		HostPort:          new(9090),
		HostPortRange:     []int{9100, 9200},
		HostSocket:        cmpBaseHostSock,
		Proto:             listProtoTCP,
		Reverse:           true,
		Ignore:            true,
		Static:            true,
	}
}

// pfGuestComparePairs covers the guest-side port-forward fields.
func pfGuestComparePairs() []portForwardComparePair {
	base := portForwardFullDeclared()
	live := portForwardFullLive()

	zeroDriftLive := portForwardFullLive()
	zeroDriftLive.GuestIPMustBeZero = new(false)
	zeroDriftWant := base
	zeroDriftWant.GuestIPMustBeZero = new(false)

	zeroNilLive := portForwardFullLive()
	zeroNilLive.GuestIPMustBeZero = nil
	zeroNilWant := base
	zeroNilWant.GuestIPMustBeZero = nil

	zeroUndeclared := base
	zeroUndeclared.GuestIPMustBeZero = nil

	ipDriftLive := portForwardFullLive()
	ipDriftLive.GuestIP = cmpDriftGuestIP
	ipDriftWant := base
	ipDriftWant.GuestIP = cmpDriftGuestIP

	ipUndeclared := base
	ipUndeclared.GuestIP = ""

	portDriftLive := portForwardFullLive()
	portDriftLive.GuestPort = new(9090)
	portDriftWant := base
	portDriftWant.GuestPort = new(9090)

	portNilLive := portForwardFullLive()
	portNilLive.GuestPort = nil
	portNilWant := base
	portNilWant.GuestPort = nil

	portUndeclared := base
	portUndeclared.GuestPort = nil

	socketDriftLive := portForwardFullLive()
	socketDriftLive.GuestSocket = cmpDriftSocket
	socketDriftWant := base
	socketDriftWant.GuestSocket = cmpDriftSocket

	socketUndeclared := base
	socketUndeclared.GuestSocket = ""

	return []portForwardComparePair{
		{name: cmpAllMatch, declared: base, live: live, want: base, changed: false},
		{name: "guestIpMustBeZero drift", declared: base, live: zeroDriftLive, want: zeroDriftWant, changed: true},
		{name: "guestIpMustBeZero live nil", declared: base, live: zeroNilLive, want: zeroNilWant, changed: true},
		{name: "guestIpMustBeZero declared nil", declared: zeroUndeclared, live: live, want: zeroUndeclared, changed: false},
		{name: "guestIP drift", declared: base, live: ipDriftLive, want: ipDriftWant, changed: true},
		{name: "guestIP declared empty", declared: ipUndeclared, live: live, want: ipUndeclared, changed: false},
		{name: "guestPort drift", declared: base, live: portDriftLive, want: portDriftWant, changed: true},
		{name: "guestPort live nil", declared: base, live: portNilLive, want: portNilWant, changed: true},
		{name: "guestPort declared nil", declared: portUndeclared, live: live, want: portUndeclared, changed: false},
		{name: "guestSocket drift", declared: base, live: socketDriftLive, want: socketDriftWant, changed: true},
		{name: "guestSocket declared empty", declared: socketUndeclared, live: live, want: socketUndeclared, changed: false},
	}
}

// pfHostComparePairs covers the host-side port-forward fields.
func pfHostComparePairs() []portForwardComparePair {
	base := portForwardFullDeclared()
	live := portForwardFullLive()

	ipDriftLive := portForwardFullLive()
	ipDriftLive.HostIP = cmpDriftHostIP
	ipDriftWant := base
	ipDriftWant.HostIP = cmpDriftHostIP

	ipUndeclared := base
	ipUndeclared.HostIP = ""

	portDriftLive := portForwardFullLive()
	portDriftLive.HostPort = new(9091)
	portDriftWant := base
	portDriftWant.HostPort = new(9091)

	portNilLive := portForwardFullLive()
	portNilLive.HostPort = nil
	portNilWant := base
	portNilWant.HostPort = nil

	portUndeclared := base
	portUndeclared.HostPort = nil

	socketDriftLive := portForwardFullLive()
	socketDriftLive.HostSocket = cmpDriftSocket
	socketDriftWant := base
	socketDriftWant.HostSocket = cmpDriftSocket

	socketUndeclared := base
	socketUndeclared.HostSocket = ""

	return []portForwardComparePair{
		{name: "hostIP drift", declared: base, live: ipDriftLive, want: ipDriftWant, changed: true},
		{name: "hostIP declared empty", declared: ipUndeclared, live: live, want: ipUndeclared, changed: false},
		{name: "hostPort drift", declared: base, live: portDriftLive, want: portDriftWant, changed: true},
		{name: "hostPort live nil", declared: base, live: portNilLive, want: portNilWant, changed: true},
		{name: "hostPort declared nil", declared: portUndeclared, live: live, want: portUndeclared, changed: false},
		{name: "hostSocket drift", declared: base, live: socketDriftLive, want: socketDriftWant, changed: true},
		{name: "hostSocket declared empty", declared: socketUndeclared, live: live, want: socketUndeclared, changed: false},
	}
}

// pfFlagsComparePairs covers proto, the three flags, and the never-compared
// port ranges.
func pfFlagsComparePairs() []portForwardComparePair {
	base := portForwardFullDeclared()
	live := portForwardFullLive()

	protoDriftLive := portForwardFullLive()
	protoDriftLive.Proto = cmpDriftProto
	protoDriftWant := base
	protoDriftWant.Proto = cmpDriftProto

	protoUndeclared := base
	protoUndeclared.Proto = ""

	reverseDriftLive := portForwardFullLive()
	reverseDriftLive.Reverse = false
	reverseDriftWant := base
	reverseDriftWant.Reverse = false

	reverseUndeclared := base
	reverseUndeclared.Reverse = false

	ignoreDriftLive := portForwardFullLive()
	ignoreDriftLive.Ignore = false
	ignoreDriftWant := base
	ignoreDriftWant.Ignore = false

	ignoreUndeclared := base
	ignoreUndeclared.Ignore = false

	staticDriftLive := portForwardFullLive()
	staticDriftLive.Static = false
	staticDriftWant := base
	staticDriftWant.Static = false

	staticUndeclared := base
	staticUndeclared.Static = false

	rangesDrifted := base
	rangesDrifted.GuestPortRange = []int{6000, 6100}
	rangesDrifted.HostPortRange = []int{9300, 9400}

	return []portForwardComparePair{
		{name: "proto drift", declared: base, live: protoDriftLive, want: protoDriftWant, changed: true},
		{name: "proto declared empty", declared: protoUndeclared, live: live, want: protoUndeclared, changed: false},
		{name: "reverse drift", declared: base, live: reverseDriftLive, want: reverseDriftWant, changed: true},
		{name: "reverse declared false", declared: reverseUndeclared, live: live, want: reverseUndeclared, changed: false},
		{name: "ignore drift", declared: base, live: ignoreDriftLive, want: ignoreDriftWant, changed: true},
		{name: "ignore declared false", declared: ignoreUndeclared, live: live, want: ignoreUndeclared, changed: false},
		{name: "static drift", declared: base, live: staticDriftLive, want: staticDriftWant, changed: true},
		{name: "static declared false", declared: staticUndeclared, live: live, want: staticUndeclared, changed: false},
		{name: "ranges never compared", declared: rangesDrifted, live: live, want: rangesDrifted, changed: false},
	}
}

// portForwardComparePairs returns every port-forward comparison pair.
func portForwardComparePairs() []portForwardComparePair {
	pairs := pfGuestComparePairs()
	pairs = append(pairs, pfHostComparePairs()...)
	pairs = append(pairs, pfFlagsComparePairs()...)

	return pairs
}

// ── disk builders and tables ─────────────────────────────────────────────────

// diskFull builds an additional disk with every compared field declared.
// Declared and live share the type, so both sides use this builder.
func diskFull() domain.AdditionalDisk {
	return domain.AdditionalDisk{
		Name:       listDiskData,
		Format:     new(true),
		FSType:     new(diskFS),
		FSArgs:     []string{listFSArgs},
		Mount:      new(true),
		MountPoint: new(diskMount),
	}
}

// diskScalarComparePairs covers format, fsType and fsArgs.
func diskScalarComparePairs() []diskComparePair {
	base := diskFull()
	live := diskFull()

	formatDrift := diskFull()
	formatDrift.Format = new(false)
	formatDriftWant := base
	formatDriftWant.Format = new(false)

	formatNil := diskFull()
	formatNil.Format = nil
	formatNilWant := base
	formatNilWant.Format = nil

	formatUndeclared := base
	formatUndeclared.Format = nil

	fsTypeDrift := diskFull()
	fsTypeDrift.FSType = new(fsTypeXFS)
	fsTypeDriftWant := base
	fsTypeDriftWant.FSType = new(fsTypeXFS)

	fsTypeUndeclared := base
	fsTypeUndeclared.FSType = nil

	argsDrift := diskFull()
	argsDrift.FSArgs = []string{cmpDriftDiskArgs}
	argsDriftWant := base
	argsDriftWant.FSArgs = []string{cmpDriftDiskArgs}

	argsUndeclared := base
	argsUndeclared.FSArgs = nil

	return []diskComparePair{
		{name: cmpAllMatch, declared: base, live: live, want: base, changed: false},
		{name: "format drift", declared: base, live: formatDrift, want: formatDriftWant, changed: true},
		{name: "format live nil", declared: base, live: formatNil, want: formatNilWant, changed: true},
		{name: "format declared nil", declared: formatUndeclared, live: live, want: formatUndeclared, changed: false},
		{name: "fsType drift", declared: base, live: fsTypeDrift, want: fsTypeDriftWant, changed: true},
		{name: "fsType declared nil", declared: fsTypeUndeclared, live: live, want: fsTypeUndeclared, changed: false},
		{name: "fsArgs drift", declared: base, live: argsDrift, want: argsDriftWant, changed: true},
		{name: "fsArgs declared empty", declared: argsUndeclared, live: live, want: argsUndeclared, changed: false},
	}
}

// diskMountComparePairs covers the mount and mountPoint fields.
func diskMountComparePairs() []diskComparePair {
	base := diskFull()
	live := diskFull()

	mountDrift := diskFull()
	mountDrift.Mount = new(false)
	mountDriftWant := base
	mountDriftWant.Mount = new(false)

	mountUndeclared := base
	mountUndeclared.Mount = nil

	pointDrift := diskFull()
	pointDrift.MountPoint = new(cmpDriftDiskPoint)
	pointDriftWant := base
	pointDriftWant.MountPoint = new(cmpDriftDiskPoint)

	pointUndeclared := base
	pointUndeclared.MountPoint = nil

	return []diskComparePair{
		{name: "mount drift", declared: base, live: mountDrift, want: mountDriftWant, changed: true},
		{name: "mount declared nil", declared: mountUndeclared, live: live, want: mountUndeclared, changed: false},
		{name: "mountPoint drift", declared: base, live: pointDrift, want: pointDriftWant, changed: true},
		{name: "mountPoint declared nil", declared: pointUndeclared, live: live, want: pointUndeclared, changed: false},
	}
}

// diskComparePairs returns every disk comparison pair.
func diskComparePairs() []diskComparePair {
	pairs := diskScalarComparePairs()
	pairs = append(pairs, diskMountComparePairs()...)

	return pairs
}

// ── characterization tests (golden: input → current output) ─────────────────

func TestReconcileMountFieldsCharacterization(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, pair := range mountComparePairs() {
		t.Run(pair.name, func(t *testing.T) {
			t.Parallel()

			got, changed := provider.ReconcileMountFields(pair.declared, pair.live)

			if changed != pair.changed {
				t.Errorf("changed = %v, want %v", changed, pair.changed)
			}

			if !reflect.DeepEqual(got, pair.want) {
				t.Errorf("reconciled mount = %+v, want %+v", got, pair.want)
			}
		})
	}
}

func TestReconcilePortForwardFieldsCharacterization(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, pair := range portForwardComparePairs() {
		t.Run(pair.name, func(t *testing.T) {
			t.Parallel()

			got, changed := provider.ReconcilePortForwardFields(pair.declared, pair.live)

			if changed != pair.changed {
				t.Errorf("changed = %v, want %v", changed, pair.changed)
			}

			if !reflect.DeepEqual(got, pair.want) {
				t.Errorf("reconciled port forward = %+v, want %+v", got, pair.want)
			}
		})
	}
}

func TestReconcileDiskFieldsCharacterization(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, pair := range diskComparePairs() {
		t.Run(pair.name, func(t *testing.T) {
			t.Parallel()

			got, changed := provider.ReconcileDiskFields(pair.declared, pair.live)

			if changed != pair.changed {
				t.Errorf("changed = %v, want %v", changed, pair.changed)
			}

			if !reflect.DeepEqual(got, pair.want) {
				t.Errorf("reconciled disk = %+v, want %+v", got, pair.want)
			}
		})
	}
}

// ── agreement test (audit M9: the two comparison paths must never diverge) ──

func assertMountAgreement(t *testing.T) {
	t.Helper()

	for _, pair := range mountComparePairs() {
		matches := provider.MountMatchesLive(pair.live, pair.declared)
		_, changed := provider.ReconcileMountFields(pair.declared, pair.live)

		if matches == changed {
			t.Errorf("%s: MountMatchesLive() = %v, reconcile changed = %v, want opposite",
				pair.name, matches, changed)
		}
	}
}

func assertPortForwardAgreement(t *testing.T) {
	t.Helper()

	for _, pair := range portForwardComparePairs() {
		matches := provider.PortForwardMatchesLive(pair.live, pair.declared)
		_, changed := provider.ReconcilePortForwardFields(pair.declared, pair.live)

		if matches == changed {
			t.Errorf("%s: PortForwardMatchesLive() = %v, reconcile changed = %v, want opposite",
				pair.name, matches, changed)
		}
	}
}

func assertDiskAgreement(t *testing.T) {
	t.Helper()

	for _, pair := range diskComparePairs() {
		matches := provider.DiskMatchesLive(pair.live, pair.declared)
		_, changed := provider.ReconcileDiskFields(pair.declared, pair.live)

		if matches == changed {
			t.Errorf("%s: DiskMatchesLive() = %v, reconcile changed = %v, want opposite",
				pair.name, matches, changed)
		}
	}
}

func TestMatchesLiveAgreesWithReconcile(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("mounts", func(t *testing.T) {
		t.Parallel()

		assertMountAgreement(t)
	})

	t.Run("port_forwards", func(t *testing.T) {
		t.Parallel()

		assertPortForwardAgreement(t)
	})

	t.Run("disks", func(t *testing.T) {
		t.Parallel()

		assertDiskAgreement(t)
	})
}
