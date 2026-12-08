package provider_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	"github.com/motim/terraform-provider-lima/internal/provider"
)

// newMountShape / newMountView / newPortForwardShape / newPortForwardView /
// newAdditionalDisk build exhaustively zeroed shapes (exhaustruct); tests set
// only the fields they care about afterwards.

func newMountShape(location string) domain.MountShape {
	return domain.MountShape{
		Location:   location,
		MountPoint: nil,
		Writable:   nil,
		SSHFS:      nil,
		NineP:      nil,
		Virtiofs:   nil,
	}
}

func newMountView(location string) domain.MountView {
	return domain.MountView{
		Location:   location,
		MountPoint: nil,
		Writable:   nil,
		SSHFS:      nil,
		NineP:      nil,
		Virtiofs:   nil,
	}
}

func newPortForwardShape() domain.PortForwardShape {
	return domain.PortForwardShape{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         nil,
		GuestPortRange:    nil,
		GuestSocket:       "",
		HostIP:            "",
		HostPort:          nil,
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             "",
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}
}

func newPortForwardView() domain.PortForwardView {
	return domain.PortForwardView{
		GuestIPMustBeZero: nil,
		GuestIP:           "",
		GuestPort:         nil,
		GuestPortRange:    nil,
		GuestSocket:       "",
		HostIP:            "",
		HostPort:          nil,
		HostPortRange:     nil,
		HostSocket:        "",
		Proto:             "",
		Reverse:           false,
		Ignore:            false,
		Static:            false,
	}
}

func newAdditionalDisk(name string) domain.AdditionalDisk {
	return domain.AdditionalDisk{
		Name:       name,
		Format:     nil,
		FSType:     nil,
		FSArgs:     nil,
		Mount:      nil,
		MountPoint: nil,
	}
}

func testHome(t *testing.T) string {
	t.Helper()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir() error = %v", err)
	}

	return home
}

func TestNormalizeMountLocation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	home := testHome(t)

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "tilde expands", in: "~/x", want: filepath.Join(home, "x")},
		{name: "bare tilde", in: "~", want: home},
		{name: "double slash cleans", in: "/Users//tester///src", want: listMountSrc},
		{name: "dot segment cleans", in: "/Users/tester/./src", want: listMountSrc},
		{name: "plain path unchanged", in: listMountForeign, want: listMountForeign},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := provider.NormalizeMountLocation(testCase.in)
			if got != testCase.want {
				t.Errorf("NormalizeMountLocation(%q) = %q, want %q", testCase.in, got, testCase.want)
			}
		})
	}
}

func TestPreservedMounts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	live := []domain.MountView{
		newMountView(listMountSrc),
		newMountView(listMountForeign),
		newMountView(listTildeMount),
	}
	previous := []domain.MountShape{newMountShape(listMountSrc)}

	got := provider.PreservedMounts(live, previous)

	if len(got) != 2 {
		t.Fatalf("PreservedMounts() returned %d entries, want 2", len(got))
	}

	if got[0].Location != listMountForeign || got[1].Location != listTildeMount {
		t.Errorf("PreservedMounts() = %+v, want foreign then tilde", got)
	}
}

func TestPreservedMountsEmptyInputs(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	if got := provider.PreservedMounts(nil, nil); len(got) != 0 {
		t.Errorf("PreservedMounts(nil, nil) = %+v, want empty", got)
	}

	live := []domain.MountView{newMountView(listMountForeign)}
	if got := provider.PreservedMounts(live, nil); len(got) != 1 {
		t.Errorf("PreservedMounts(live, nil) = %+v, want all live preserved", got)
	}

	previous := []domain.MountShape{newMountShape(listMountSrc)}
	if got := provider.PreservedMounts(nil, previous); len(got) != 0 {
		t.Errorf("PreservedMounts(nil, previous) = %+v, want empty", got)
	}
}

func TestPreservedMountsNormalizedIdentity(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Declared "~/src" must match the live expanded "<home>/src" entry when
	// the tilde expands to the test home.
	home := testHome(t)
	live := []domain.MountView{newMountView(filepath.Join(home, "src"))}
	previous := []domain.MountShape{newMountShape("~/src")}

	got := provider.PreservedMounts(live, previous)

	if len(got) != 0 {
		t.Errorf("PreservedMounts() = %+v, want empty (normalized identity match)", got)
	}
}

func TestPreservedPortForwards(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080
	newPort := 9090

	previousEntry := newPortForwardShape()
	previousEntry.GuestPort = &guestPort
	previousEntry.Proto = listProtoTCP

	livePort := newPortForwardView()
	livePort.GuestPort = &guestPort
	livePort.Proto = listProtoTCP

	liveNew := newPortForwardView()
	liveNew.GuestPort = &newPort
	liveNew.Proto = listProtoTCP

	liveSocket := newPortForwardView()
	liveSocket.GuestSocket = listGuestSocket

	live := []domain.PortForwardView{livePort, liveNew, liveSocket}
	previous := []domain.PortForwardShape{previousEntry}

	got := provider.PreservedPortForwards(live, previous)

	if len(got) != 2 {
		t.Fatalf("PreservedPortForwards() returned %d entries, want 2", len(got))
	}

	if *got[0].GuestPort != newPort || got[1].GuestSocket != listGuestSocket {
		t.Errorf("PreservedPortForwards() = %+v, want new port then socket", got)
	}
}

func TestPreservedPortForwardsRangeIdentity(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// Ranges identify by their first port; an entry with no guest identity
	// at all can never match and is always preserved.
	rangeView := newPortForwardView()
	rangeView.GuestPortRange = []int{5000, 5100}

	live := []domain.PortForwardView{rangeView}

	got := provider.PreservedPortForwards(live, nil)
	if len(got) != 1 {
		t.Errorf("PreservedPortForwards(rangeLive, nil) = %+v, want preserved", got)
	}

	previousEntry := newPortForwardShape()
	previousEntry.GuestPortRange = []int{5000, 5100}

	got = provider.PreservedPortForwards(live, []domain.PortForwardShape{previousEntry})

	if len(got) != 0 {
		t.Errorf("PreservedPortForwards(rangeLive, sameRange) = %+v, want empty", got)
	}

	emptyLive := []domain.PortForwardView{newPortForwardView()}
	got = provider.PreservedPortForwards(emptyLive, nil)

	if len(got) != 1 {
		t.Errorf("PreservedPortForwards(emptyLive, nil) = %+v, want preserved (no identity)", got)
	}
}

func TestPreservedDisks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	live := []domain.AdditionalDisk{
		newAdditionalDisk(listDiskData),
		newAdditionalDisk(listDiskLogs),
	}
	previous := []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}

	got := provider.PreservedDisks(live, previous)

	if len(got) != 1 || got[0].Name != listDiskLogs {
		t.Errorf("PreservedDisks() = %+v, want logs only", got)
	}
}

func TestMountMatchesLiveScalars(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	writable := true

	live := newMountView(listMountSrc)
	live.Writable = &writable

	t.Run("declared nil never compared", func(t *testing.T) {
		t.Parallel()

		if !provider.MountMatchesLive(live, newMountShape(listMountSrc)) {
			t.Error("MountMatchesLive() = false, want true (declared nil fields skipped)")
		}
	})

	t.Run("declared matches live", func(t *testing.T) {
		t.Parallel()

		declared := newMountShape(listMountSrc)
		declared.Writable = &writable

		if !provider.MountMatchesLive(live, declared) {
			t.Error("MountMatchesLive() = false, want true")
		}
	})

	t.Run("declared differs from live", func(t *testing.T) {
		t.Parallel()

		falseValue := false
		declared := newMountShape(listMountSrc)
		declared.Writable = &falseValue

		if provider.MountMatchesLive(live, declared) {
			t.Error("MountMatchesLive() = true, want false (writable drifted)")
		}
	})

	t.Run("declared set, live nil", func(t *testing.T) {
		t.Parallel()

		declared := newMountShape(listMountSrc)
		declared.Writable = &writable

		if provider.MountMatchesLive(newMountView(listMountSrc), declared) {
			t.Error("MountMatchesLive() = true, want false (live nil vs declared set)")
		}
	})
}

func TestMountMatchesLiveBlocks(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	writable := true

	t.Run("declared block, live nil keeps declared", func(t *testing.T) {
		t.Parallel()

		declared := newMountShape(listMountSrc)
		declared.SSHFS = &domain.SSHFSShape{
			Cache: &writable, FollowSymlinks: nil, SFTPDriver: nil,
		}

		if !provider.MountMatchesLive(newMountView(listMountSrc), declared) {
			t.Error("MountMatchesLive() = false, want true (nil live block keeps declared)")
		}
	})

	t.Run("declared sshfs subfield drift", func(t *testing.T) {
		t.Parallel()

		cache := false
		declared := newMountShape(listMountSrc)
		declared.SSHFS = &domain.SSHFSShape{
			Cache: &cache, FollowSymlinks: nil, SFTPDriver: nil,
		}

		liveBlock := newMountView(listMountSrc)
		liveBlock.SSHFS = &domain.SSHFSShape{
			Cache: &writable, FollowSymlinks: nil, SFTPDriver: nil,
		}

		if provider.MountMatchesLive(liveBlock, declared) {
			t.Error("MountMatchesLive() = true, want false (sshfs cache drifted)")
		}
	})

	t.Run("mountPoint drift", func(t *testing.T) {
		t.Parallel()

		declaredPoint := "/mnt/a"
		livePoint := "/mnt/b"

		declared := newMountShape(listMountSrc)
		declared.MountPoint = &declaredPoint

		liveBlock := newMountView(listMountSrc)
		liveBlock.MountPoint = &livePoint

		if provider.MountMatchesLive(liveBlock, declared) {
			t.Error("MountMatchesLive() = true, want false (mountPoint drifted)")
		}
	})
}

func TestMountMatchesLiveBlockDrifts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("sshfs followSymlinks and sftpDriver drift", func(t *testing.T) {
		t.Parallel()

		follow := true
		driver := "builtin"
		declared := newMountShape(listMountSrc)
		declared.SSHFS = &domain.SSHFSShape{
			Cache: nil, FollowSymlinks: &follow, SFTPDriver: &driver,
		}

		liveBlock := newMountView(listMountSrc)
		liveBlock.SSHFS = &domain.SSHFSShape{
			Cache: nil, FollowSymlinks: &follow, SFTPDriver: nil,
		}

		if provider.MountMatchesLive(liveBlock, declared) {
			t.Error("MountMatchesLive() = true, want false (sftpDriver missing live)")
		}
	})

	t.Run("sshfs followSymlinks drift", func(t *testing.T) {
		t.Parallel()

		follow := true
		declared := newMountShape(listMountSrc)
		declared.SSHFS = &domain.SSHFSShape{
			Cache: nil, FollowSymlinks: &follow, SFTPDriver: nil,
		}

		liveBlock := newMountView(listMountSrc)
		liveBlock.SSHFS = &domain.SSHFSShape{
			Cache: nil, FollowSymlinks: nil, SFTPDriver: nil,
		}

		if provider.MountMatchesLive(liveBlock, declared) {
			t.Error("MountMatchesLive() = true, want false (followSymlinks missing live)")
		}
	})

	t.Run("sshfs cache set, live nil", func(t *testing.T) {
		t.Parallel()

		cache := true
		declared := newMountShape(listMountSrc)
		declared.SSHFS = &domain.SSHFSShape{
			Cache: &cache, FollowSymlinks: nil, SFTPDriver: nil,
		}

		liveBlock := newMountView(listMountSrc)
		liveBlock.SSHFS = &domain.SSHFSShape{
			Cache: nil, FollowSymlinks: nil, SFTPDriver: nil,
		}

		if provider.MountMatchesLive(liveBlock, declared) {
			t.Error("MountMatchesLive() = true, want false (sshfs cache missing live)")
		}
	})
}

func TestMountMatchesLiveNinePVirtiofs(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("9p subfields", func(t *testing.T) {
		t.Parallel()

		model := "none"
		other := "legacy"

		declared := newMountShape(listMountSrc)
		declared.NineP = &domain.NinePShape{
			SecurityModel: &model, ProtocolVersion: nil, Msize: nil, Cache: nil,
		}

		liveMatch := newMountView(listMountSrc)
		liveMatch.NineP = &domain.NinePShape{
			SecurityModel: &model, ProtocolVersion: nil, Msize: nil, Cache: nil,
		}

		liveDrift := newMountView(listMountSrc)
		liveDrift.NineP = &domain.NinePShape{
			SecurityModel: &other, ProtocolVersion: nil, Msize: nil, Cache: nil,
		}

		if !provider.MountMatchesLive(liveMatch, declared) {
			t.Error("MountMatchesLive() = false, want true (9p matches)")
		}

		if provider.MountMatchesLive(liveDrift, declared) {
			t.Error("MountMatchesLive() = true, want false (9p securityModel drifted)")
		}
	})

	t.Run("virtiofs queue drift", func(t *testing.T) {
		t.Parallel()

		queue := 256
		liveQueue := 128

		declared := newMountShape(listMountSrc)
		declared.Virtiofs = &domain.VirtiofsShape{QueueSize: &queue}

		liveBlock := newMountView(listMountSrc)
		liveBlock.Virtiofs = &domain.VirtiofsShape{QueueSize: &liveQueue}

		if provider.MountMatchesLive(liveBlock, declared) {
			t.Error("MountMatchesLive() = true, want false (queueSize drifted)")
		}

		liveSame := newMountView(listMountSrc)
		liveSame.Virtiofs = &domain.VirtiofsShape{QueueSize: &queue}

		if !provider.MountMatchesLive(liveSame, declared) {
			t.Error("MountMatchesLive() = false, want true (queueSize matches)")
		}
	})
}

func TestPortForwardMatchesLiveBasic(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	live := newPortForwardView()
	live.GuestPort = &guestPort
	live.Proto = listProtoTCP
	live.Static = true

	t.Run("declared matches", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.GuestPort = &guestPort
		declared.Proto = listProtoTCP
		declared.Static = true

		if !provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = false, want true")
		}
	})

	t.Run("proto drift", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.GuestPort = &guestPort
		declared.Proto = listProtoUDP

		if provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (proto drifted)")
		}
	})

	t.Run("ranges skipped", func(t *testing.T) {
		t.Parallel()

		// Lima expands ranges into individual entries; a declared range is
		// never compared against the live expansion.
		declared := newPortForwardShape()
		declared.GuestPort = &guestPort
		declared.GuestPortRange = []int{5000, 5100}

		if !provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = false, want true (range not compared)")
		}
	})
}

func TestPortForwardMatchesLiveIgnoreReverse(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	live := newPortForwardView()
	live.GuestPort = &guestPort
	live.Proto = listProtoTCP
	live.Static = true

	t.Run("bool drift", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.GuestPort = &guestPort
		declared.Ignore = true

		if provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (ignore not in live)")
		}
	})

	t.Run("reverse drift", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.Reverse = true

		if provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (reverse not in live)")
		}
	})
}

func TestPortForwardMatchesLiveIdentities(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	live := newPortForwardView()
	live.GuestPort = &guestPort
	live.Proto = listProtoTCP
	live.Static = true

	t.Run("guest identity drift", func(t *testing.T) {
		t.Parallel()

		otherSocket := "/tmp/other.sock"
		guestIP := "192.0.2.10"
		mustBeZero := true

		declared := newPortForwardShape()
		declared.GuestSocket = otherSocket
		declared.GuestIP = guestIP
		declared.GuestIPMustBeZero = &mustBeZero

		if provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (guest socket/IP drifted)")
		}
	})

	t.Run("guest identity matches", func(t *testing.T) {
		t.Parallel()

		guestIP := "192.0.2.10"
		mustBeZero := true

		liveGuest := newPortForwardView()
		liveGuest.GuestIP = guestIP
		liveGuest.GuestIPMustBeZero = &mustBeZero

		declared := newPortForwardShape()
		declared.GuestIP = guestIP
		declared.GuestIPMustBeZero = &mustBeZero

		if !provider.PortForwardMatchesLive(liveGuest, declared) {
			t.Error("PortForwardMatchesLive() = false, want true")
		}
	})

	t.Run("guest port set, live nil", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.GuestPort = &guestPort

		liveNoPort := newPortForwardView()

		if provider.PortForwardMatchesLive(liveNoPort, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (live guest port nil)")
		}
	})
}

func TestPortForwardMatchesLiveHostPortStatic(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	live := newPortForwardView()
	live.GuestPort = &guestPort
	live.Proto = listProtoTCP
	live.Static = true

	t.Run("host port set, live nil", func(t *testing.T) {
		t.Parallel()

		hostPort := 9090
		declared := newPortForwardShape()
		declared.HostPort = &hostPort

		if provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (live host port nil)")
		}
	})

	t.Run("static drift", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.Static = false
		declared.Proto = listProtoTCP

		liveNoStatic := newPortForwardView()
		liveNoStatic.Proto = listProtoTCP

		if !provider.PortForwardMatchesLive(liveNoStatic, declared) {
			t.Error("PortForwardMatchesLive() = false, want true (declared false not compared)")
		}

		declared.Static = true

		if provider.PortForwardMatchesLive(liveNoStatic, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (static not in live)")
		}
	})
}

func TestPortForwardMatchesLiveDrifts(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	live := newPortForwardView()
	live.GuestPort = &guestPort
	live.Proto = listProtoTCP
	live.Static = true

	t.Run("guest IP only drift", func(t *testing.T) {
		t.Parallel()

		guestIP := "192.0.2.20"
		declared := newPortForwardShape()
		declared.GuestIP = guestIP

		liveIP := newPortForwardView()
		liveIP.GuestIP = "192.0.2.21"

		if provider.PortForwardMatchesLive(liveIP, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (guest IP drifted)")
		}
	})

	t.Run("guest socket only drift", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.GuestSocket = "/tmp/declared.sock"

		liveSocketView := newPortForwardView()
		liveSocketView.GuestSocket = "/tmp/live.sock"

		if provider.PortForwardMatchesLive(liveSocketView, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (guest socket drifted)")
		}
	})

	t.Run("host socket only drift", func(t *testing.T) {
		t.Parallel()

		declared := newPortForwardShape()
		declared.HostSocket = "/tmp/declared.sock"

		liveHostSocket := newPortForwardView()
		liveHostSocket.HostSocket = "/tmp/live.sock"

		if provider.PortForwardMatchesLive(liveHostSocket, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (host socket drifted)")
		}
	})
}

func TestPortForwardMatchesLiveHostFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	live := newPortForwardView()
	live.GuestPort = &guestPort
	live.Proto = listProtoTCP
	live.Static = true

	t.Run("host fields drift", func(t *testing.T) {
		t.Parallel()

		hostIP := "192.0.2.11"
		hostPort := 9090
		hostSocket := "/tmp/host.sock"

		declared := newPortForwardShape()
		declared.HostIP = hostIP
		declared.HostPort = &hostPort
		declared.HostSocket = hostSocket

		if provider.PortForwardMatchesLive(live, declared) {
			t.Error("PortForwardMatchesLive() = true, want false (host fields missing live)")
		}
	})

	t.Run("host fields match", func(t *testing.T) {
		t.Parallel()

		hostIP := "192.0.2.11"
		hostPort := 9090
		hostSocket := "/tmp/host.sock"

		liveHost := newPortForwardView()
		liveHost.HostIP = hostIP
		liveHost.HostPort = &hostPort
		liveHost.HostSocket = hostSocket

		declared := newPortForwardShape()
		declared.HostIP = hostIP
		declared.HostPort = &hostPort
		declared.HostSocket = hostSocket

		if !provider.PortForwardMatchesLive(liveHost, declared) {
			t.Error("PortForwardMatchesLive() = false, want true")
		}
	})
}

func TestDiskMatchesLiveScalarFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mounted := true
	fsType := diskFS

	live := newAdditionalDisk(listDiskData)
	live.FSType = &fsType
	live.Mount = &mounted

	t.Run("declared matches", func(t *testing.T) {
		t.Parallel()

		declared := newAdditionalDisk(listDiskData)
		declared.FSType = &fsType

		if !provider.DiskMatchesLive(live, declared) {
			t.Error("DiskMatchesLive() = false, want true")
		}
	})

	t.Run("fsType drift", func(t *testing.T) {
		t.Parallel()

		xfs := fsTypeXFS
		declared := newAdditionalDisk(listDiskData)
		declared.FSType = &xfs

		if provider.DiskMatchesLive(live, declared) {
			t.Error("DiskMatchesLive() = true, want false (fsType drifted)")
		}
	})

	t.Run("fsArgs drift", func(t *testing.T) {
		t.Parallel()

		declared := newAdditionalDisk(listDiskData)
		declared.FSArgs = []string{listFSArgs}

		if provider.DiskMatchesLive(live, declared) {
			t.Error("DiskMatchesLive() = true, want false (fsArgs missing live)")
		}
	})

	t.Run("fsArgs match", func(t *testing.T) {
		t.Parallel()

		declared := newAdditionalDisk(listDiskData)
		declared.FSArgs = []string{listFSArgs}

		liveArgs := newAdditionalDisk(listDiskData)
		liveArgs.FSArgs = []string{listFSArgs}

		if !provider.DiskMatchesLive(liveArgs, declared) {
			t.Error("DiskMatchesLive() = false, want true")
		}
	})
}

func TestDiskMatchesLiveMountFields(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	mounted := true
	fsType := diskFS

	live := newAdditionalDisk(listDiskData)
	live.FSType = &fsType
	live.Mount = &mounted

	t.Run("mount set, live nil", func(t *testing.T) {
		t.Parallel()

		declared := newAdditionalDisk(listDiskData)
		declared.FSType = &fsType
		declared.Mount = &mounted

		liveNoMount := newAdditionalDisk(listDiskData)
		liveNoMount.FSType = &fsType

		if provider.DiskMatchesLive(liveNoMount, declared) {
			t.Error("DiskMatchesLive() = true, want false (mount missing live)")
		}
	})

	t.Run("format and mount drift", func(t *testing.T) {
		t.Parallel()

		format := true
		declared := newAdditionalDisk(listDiskData)
		declared.Format = &format
		declared.Mount = &mounted

		if provider.DiskMatchesLive(live, declared) {
			t.Error("DiskMatchesLive() = true, want false (format missing live)")
		}

		declared.Format = nil

		mountPoint := diskMount
		declared.MountPoint = &mountPoint

		if provider.DiskMatchesLive(live, declared) {
			t.Error("DiskMatchesLive() = true, want false (mountPoint missing live)")
		}
	})
}

func TestMountsEditIsNoOp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	writable := true

	srcFinal := newMountShape(listMountSrc)
	srcFinal.Writable = &writable
	srcLive := newMountView(listMountSrc)
	srcLive.Writable = &writable

	final := []domain.MountShape{srcFinal, newMountShape(listTildeMount)}
	live := []domain.MountView{srcLive, newMountView(listTildeMount)}

	t.Run("final equals live", func(t *testing.T) {
		t.Parallel()

		if !provider.MountsEditIsNoOp(final, live) {
			t.Error("MountsEditIsNoOp() = false, want true")
		}
	})

	t.Run("drifted field", func(t *testing.T) {
		t.Parallel()

		falseValue := false
		drifted := newMountView(listMountSrc)
		drifted.Writable = &falseValue

		if provider.MountsEditIsNoOp(final, []domain.MountView{drifted, newMountView(listTildeMount)}) {
			t.Error("MountsEditIsNoOp() = true, want false (writable drifted)")
		}
	})

	t.Run("live has extra entry", func(t *testing.T) {
		t.Parallel()

		extra := append(slices.Clone(live), newMountView(listMountForeign))
		if provider.MountsEditIsNoOp(final, extra) {
			t.Error("MountsEditIsNoOp() = true, want false (count mismatch)")
		}
	})

	t.Run("both empty", func(t *testing.T) {
		t.Parallel()

		if !provider.MountsEditIsNoOp(nil, nil) {
			t.Error("MountsEditIsNoOp(nil, nil) = false, want true")
		}
	})
}

func TestPortForwardsEditIsNoOp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 8080

	finalEntry := newPortForwardShape()
	finalEntry.GuestPort = &guestPort
	finalEntry.Proto = listProtoTCP

	liveEntry := newPortForwardView()
	liveEntry.GuestPort = &guestPort
	liveEntry.Proto = listProtoTCP

	final := []domain.PortForwardShape{finalEntry}
	live := []domain.PortForwardView{liveEntry}

	if !provider.PortForwardsEditIsNoOp(final, live) {
		t.Error("PortForwardsEditIsNoOp() = false, want true")
	}

	drifted := newPortForwardView()
	drifted.GuestPort = &guestPort
	drifted.Proto = listProtoUDP

	if provider.PortForwardsEditIsNoOp(final, []domain.PortForwardView{drifted}) {
		t.Error("PortForwardsEditIsNoOp() = true, want false (proto drifted)")
	}

	extra := append(slices.Clone(live), newPortForwardView())
	if provider.PortForwardsEditIsNoOp(final, extra) {
		t.Error("PortForwardsEditIsNoOp() = true, want false (count mismatch)")
	}
}

func TestDisksEditIsNoOp(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	final := []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}
	live := []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}

	if !provider.DisksEditIsNoOp(final, live) {
		t.Error("DisksEditIsNoOp() = false, want true")
	}

	finalDrift := newAdditionalDisk(listDiskData)
	xfs := fsTypeXFS
	finalDrift.FSType = &xfs

	if provider.DisksEditIsNoOp([]domain.AdditionalDisk{finalDrift}, live) {
		t.Error("DisksEditIsNoOp() = true, want false (fsType drifted)")
	}

	extra := append(slices.Clone(live), newAdditionalDisk(listDiskLogs))
	if provider.DisksEditIsNoOp(final, extra) {
		t.Error("DisksEditIsNoOp() = true, want false (count mismatch)")
	}
}

func TestMergeMountsForEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	writable := true
	mountPoint := "/mnt/point"

	declaredEntry := newMountShape(listMountSrc)
	declaredEntry.Writable = &writable

	preservedEntry := newMountView(listTildeMount)
	preservedEntry.MountPoint = &mountPoint

	got := provider.MergeMountsForEdit(
		[]domain.MountShape{declaredEntry},
		[]domain.MountView{preservedEntry},
	)

	if len(got) != 2 {
		t.Fatalf("MergeMountsForEdit() returned %d entries, want 2", len(got))
	}

	// Declared entries come first (limactl create order), then preserved.
	if got[0].Location != listMountSrc || got[0].Writable != &writable {
		t.Errorf("MergeMountsForEdit()[0] = %+v, want declared src", got[0])
	}

	if got[1].Location != listTildeMount || got[1].MountPoint != &mountPoint {
		t.Errorf("MergeMountsForEdit()[1] = %+v, want preserved tilde", got[1])
	}
}

func TestMergePortForwardsForEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	guestPort := 9090

	declaredEntry := newPortForwardShape()
	declaredEntry.GuestPort = &guestPort
	declaredEntry.Proto = listProtoTCP

	preservedEntry := newPortForwardView()
	preservedEntry.GuestSocket = listGuestSocket
	preservedEntry.Proto = listProtoTCP

	got := provider.MergePortForwardsForEdit(
		[]domain.PortForwardShape{declaredEntry},
		[]domain.PortForwardView{preservedEntry},
	)

	if len(got) != 2 {
		t.Fatalf("MergePortForwardsForEdit() returned %d entries, want 2", len(got))
	}

	if *got[0].GuestPort != guestPort || got[0].Proto != listProtoTCP {
		t.Errorf("MergePortForwardsForEdit()[0] = %+v, want declared", got[0])
	}

	if got[1].GuestSocket != listGuestSocket {
		t.Errorf("MergePortForwardsForEdit()[1] = %+v, want preserved socket", got[1])
	}
}

func TestMergeDisksForEdit(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	declared := []domain.AdditionalDisk{newAdditionalDisk(listDiskData)}
	preserved := []domain.AdditionalDisk{newAdditionalDisk("template-disk")}

	got := provider.MergeDisksForEdit(declared, preserved)

	if len(got) != 2 || got[0].Name != listDiskData || got[1].Name != "template-disk" {
		t.Errorf("MergeDisksForEdit() = %+v, want data then template-disk", got)
	}
}

func TestMergeDropsPreservedCollidingWithDeclared(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	// An identity the user now declares must not also survive as an
	// inherited entry, or it would be mounted/forwarded twice.
	writable := true

	declaredMount := newMountShape(listMountSrc)
	declaredMount.Writable = &writable

	preservedMount := newMountView(listMountSrc)
	preservedMount.Writable = nil

	mounts := provider.MergeMountsForEdit([]domain.MountShape{declaredMount},
		[]domain.MountView{preservedMount})

	if len(mounts) != 1 || mounts[0].Writable != &writable {
		t.Errorf("MergeMountsForEdit() = %+v, want only the declared entry", mounts)
	}

	guestPort := 9090

	declaredForward := newPortForwardShape()
	declaredForward.GuestPort = &guestPort

	preservedForward := newPortForwardView()
	preservedForward.GuestPort = &guestPort

	forwards := provider.MergePortForwardsForEdit(
		[]domain.PortForwardShape{declaredForward},
		[]domain.PortForwardView{preservedForward},
	)

	if len(forwards) != 1 {
		t.Errorf("MergePortForwardsForEdit() = %+v, want only the declared entry", forwards)
	}

	disks := provider.MergeDisksForEdit(
		[]domain.AdditionalDisk{newAdditionalDisk(listDiskData)},
		[]domain.AdditionalDisk{newAdditionalDisk(listDiskData)},
	)

	if len(disks) != 1 || disks[0].Name != listDiskData {
		t.Errorf("MergeDisksForEdit() = %+v, want only the declared entry", disks)
	}
}
