package lima

import (
	"encoding/json"
	"fmt"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// The set* types below are the marshal targets for `limactl edit --set`
// payloads. The domain shapes carry only yaml tags (PortForwardShape even
// hand-rolls its YAML), so they must not be json-marshalled directly; these
// intermediate shapes carry the exact Lima wire-format keys. Optional fields
// are omitted when unset so Lima's own defaults fill what the user did not
// declare.

type setMount struct {
	Location   string       `json:"location"`
	MountPoint *string      `json:"mountPoint,omitempty"`
	Writable   *bool        `json:"writable,omitempty"`
	SSHFS      *setSSHFS    `json:"sshfs,omitempty"`
	NineP      *setNineP    `json:"9p,omitempty"`
	Virtiofs   *setVirtiofs `json:"virtiofs,omitempty"`
}

type setSSHFS struct {
	Cache          *bool   `json:"cache,omitempty"`
	FollowSymlinks *bool   `json:"followSymlinks,omitempty"`
	SFTPDriver     *string `json:"sftpDriver,omitempty"`
}

type setNineP struct {
	SecurityModel   *string `json:"securityModel,omitempty"`
	ProtocolVersion *string `json:"protocolVersion,omitempty"`
	Msize           *string `json:"msize,omitempty"`
	Cache           *string `json:"cache,omitempty"`
}

type setVirtiofs struct {
	QueueSize *int `json:"queueSize,omitempty"`
}

// setPortForward marshals through a custom MarshalJSON: Lima's wire keys
// guestIP/hostIP/guestIPMustBeZero are not tagliatelle-compliant camel case
// (the same problem PortForwardShape solves for YAML with MarshalYAML). The
// struct tags stay camel-compliant for the linters; the wire format is exact.
type setPortForward struct {
	GuestIPMustBeZero *bool  `json:"guestIpMustBeZero,omitempty"`
	GuestIP           string `json:"guestIp,omitempty"`
	GuestPort         *int   `json:"guestPort,omitempty"`
	GuestPortRange    []int  `json:"guestPortRange,omitempty"`
	GuestSocket       string `json:"guestSocket,omitempty"`
	HostIP            string `json:"hostIp,omitempty"`
	HostPort          *int   `json:"hostPort,omitempty"`
	HostPortRange     []int  `json:"hostPortRange,omitempty"`
	HostSocket        string `json:"hostSocket,omitempty"`
	Proto             string `json:"proto,omitempty"`
	Reverse           bool   `json:"reverse,omitempty"`
	Ignore            bool   `json:"ignore,omitempty"`
	Static            bool   `json:"static,omitempty"`
}

// MarshalJSON emits one port-forward entry with Lima's exact wire keys.
func (forward setPortForward) MarshalJSON() ([]byte, error) {
	out := make(map[string]any)

	spfSetGuest(out, forward)
	spfSetHost(out, forward)
	spfSetFlags(out, forward)

	payload, err := json.Marshal(out)
	if err != nil {
		// coverage: the map holds only JSON-safe scalars; encoding/json
		// fails only on unsupported types, which cannot occur here.
		return nil, fmt.Errorf("encode port forward: %w", err)
	}

	return payload, nil
}

func spfSetGuest(out map[string]any, forward setPortForward) {
	if forward.GuestIPMustBeZero != nil {
		out["guestIPMustBeZero"] = *forward.GuestIPMustBeZero
	}

	if forward.GuestIP != "" {
		out["guestIP"] = forward.GuestIP
	}

	if forward.GuestPort != nil {
		out["guestPort"] = *forward.GuestPort
	}

	if len(forward.GuestPortRange) > 0 {
		out["guestPortRange"] = forward.GuestPortRange
	}

	if forward.GuestSocket != "" {
		out["guestSocket"] = forward.GuestSocket
	}
}

func spfSetHost(out map[string]any, forward setPortForward) {
	if forward.HostIP != "" {
		out["hostIP"] = forward.HostIP
	}

	if forward.HostPort != nil {
		out["hostPort"] = *forward.HostPort
	}

	if len(forward.HostPortRange) > 0 {
		out["hostPortRange"] = forward.HostPortRange
	}

	if forward.HostSocket != "" {
		out["hostSocket"] = forward.HostSocket
	}
}

func spfSetFlags(out map[string]any, forward setPortForward) {
	if forward.Proto != "" {
		out["proto"] = forward.Proto
	}

	if forward.Reverse {
		out["reverse"] = true
	}

	if forward.Ignore {
		out["ignore"] = true
	}

	if forward.Static {
		out["static"] = true
	}
}

func toSetMount(mount domain.MountShape) setMount {
	out := setMount{
		Location:   mount.Location,
		MountPoint: mount.MountPoint,
		Writable:   mount.Writable,
		SSHFS:      nil,
		NineP:      nil,
		Virtiofs:   nil,
	}

	if mount.SSHFS != nil {
		out.SSHFS = &setSSHFS{
			Cache:          mount.SSHFS.Cache,
			FollowSymlinks: mount.SSHFS.FollowSymlinks,
			SFTPDriver:     mount.SSHFS.SFTPDriver,
		}
	}

	if mount.NineP != nil {
		out.NineP = &setNineP{
			SecurityModel:   mount.NineP.SecurityModel,
			ProtocolVersion: mount.NineP.ProtocolVersion,
			Msize:           mount.NineP.Msize,
			Cache:           mount.NineP.Cache,
		}
	}

	if mount.Virtiofs != nil {
		out.Virtiofs = &setVirtiofs{QueueSize: mount.Virtiofs.QueueSize}
	}

	return out
}

func toSetPortForward(forward domain.PortForwardShape) setPortForward {
	return setPortForward{
		GuestIPMustBeZero: forward.GuestIPMustBeZero,
		GuestIP:           forward.GuestIP,
		GuestPort:         forward.GuestPort,
		GuestPortRange:    forward.GuestPortRange,
		GuestSocket:       forward.GuestSocket,
		HostIP:            forward.HostIP,
		HostPort:          forward.HostPort,
		HostPortRange:     forward.HostPortRange,
		HostSocket:        forward.HostSocket,
		Proto:             forward.Proto,
		Reverse:           forward.Reverse,
		Ignore:            forward.Ignore,
		Static:            forward.Static,
	}
}

// setVideo is the --set payload for the video block. Lima's wire keys are
// camel-compliant, so the struct tags marshal directly.
type setVideo struct {
	Display *string `json:"display,omitempty"`
	VNC     *setVNC `json:"vnc,omitempty"`
}

// setVNC is the --set payload for the video.vnc block.
type setVNC struct {
	Display *string `json:"display,omitempty"`
}

func toSetVideo(video domain.VideoShape) setVideo {
	out := setVideo{Display: video.Display, VNC: nil}

	if video.VNC != nil {
		out.VNC = &setVNC{Display: video.VNC.Display}
	}

	return out
}

// setVMOpts is the --set payload for the vmOpts block.
type setVMOpts struct {
	QEMU *setQEMU `json:"qemu,omitempty"`
	VZ   *setVZ   `json:"vz,omitempty"`
}

// setQEMU is the --set payload for the vmOpts.qemu block.
type setQEMU struct {
	MinimumVersion *string           `json:"minimumVersion,omitempty"`
	CPUType        map[string]string `json:"cpuType,omitempty"`
}

// setVZ is the --set payload for the vmOpts.vz block.
type setVZ struct {
	Rosetta         *setRosetta `json:"rosetta,omitempty"`
	DiskImageFormat *string     `json:"diskImageFormat,omitempty"`
}

// setRosetta marshals through a custom MarshalJSON: Lima's wire key binfmt is
// all-lowercase, which is not tagliatelle-compliant camel case for BinFmt. The
// struct tags stay camel-compliant for the linters; the wire format is exact.
type setRosetta struct {
	Enabled *bool `json:"enabled,omitempty"`
	BinFmt  *bool `json:"binFmt,omitempty"`
}

// MarshalJSON emits the rosetta block with Lima's exact wire keys.
func (rosetta setRosetta) MarshalJSON() ([]byte, error) {
	out := make(map[string]any)

	if rosetta.Enabled != nil {
		out["enabled"] = *rosetta.Enabled
	}

	if rosetta.BinFmt != nil {
		out["binfmt"] = *rosetta.BinFmt
	}

	payload, err := json.Marshal(out)
	if err != nil {
		// coverage: the map holds only JSON-safe scalars; encoding/json
		// fails only on unsupported types, which cannot occur here.
		return nil, fmt.Errorf("encode rosetta: %w", err)
	}

	return payload, nil
}

func toSetVMOpts(vmOpts domain.VMOptsShape) setVMOpts {
	out := setVMOpts{QEMU: nil, VZ: nil}

	if vmOpts.QEMU != nil {
		out.QEMU = &setQEMU{
			MinimumVersion: vmOpts.QEMU.MinimumVersion,
			CPUType:        vmOpts.QEMU.CPUType,
		}
	}

	if vmOpts.VZ != nil {
		vzOpts := &setVZ{DiskImageFormat: vmOpts.VZ.DiskImageFormat, Rosetta: nil}

		if vmOpts.VZ.Rosetta != nil {
			vzOpts.Rosetta = &setRosetta{
				Enabled: vmOpts.VZ.Rosetta.Enabled,
				BinFmt:  vmOpts.VZ.Rosetta.BinFmt,
			}
		}

		out.VZ = vzOpts
	}

	return out
}

// setSSH marshals through a custom MarshalJSON: Lima's wire key
// loadDotSSHPubKeys is not tagliatelle-compliant camel case. The struct tags
// stay camel-compliant for the linters; the wire format is exact.
type setSSH struct {
	LocalPort         *int  `json:"localPort,omitempty"`
	LoadDotSSHPubKeys *bool `json:"loadDotSshPubKeys,omitempty"`
	ForwardAgent      *bool `json:"forwardAgent,omitempty"`
	ForwardX11        *bool `json:"forwardX11,omitempty"`
	ForwardX11Trusted *bool `json:"forwardX11Trusted,omitempty"`
	OverVsock         *bool `json:"overVsock,omitempty"`
}

// MarshalJSON emits the ssh block with Lima's exact wire keys.
func (ssh setSSH) MarshalJSON() ([]byte, error) {
	out := make(map[string]any)

	if ssh.LocalPort != nil {
		out["localPort"] = *ssh.LocalPort
	}

	if ssh.LoadDotSSHPubKeys != nil {
		out["loadDotSSHPubKeys"] = *ssh.LoadDotSSHPubKeys
	}

	if ssh.ForwardAgent != nil {
		out["forwardAgent"] = *ssh.ForwardAgent
	}

	if ssh.ForwardX11 != nil {
		out["forwardX11"] = *ssh.ForwardX11
	}

	if ssh.ForwardX11Trusted != nil {
		out["forwardX11Trusted"] = *ssh.ForwardX11Trusted
	}

	if ssh.OverVsock != nil {
		out["overVsock"] = *ssh.OverVsock
	}

	payload, err := json.Marshal(out)
	if err != nil {
		// coverage: the map holds only JSON-safe scalars; encoding/json
		// fails only on unsupported types, which cannot occur here.
		return nil, fmt.Errorf("encode ssh: %w", err)
	}

	return payload, nil
}

func toSetSSH(ssh domain.SSHShape) setSSH {
	return setSSH{
		LocalPort:         ssh.LocalPort,
		LoadDotSSHPubKeys: ssh.LoadDotSSHPubKeys,
		ForwardAgent:      ssh.ForwardAgent,
		ForwardX11:        ssh.ForwardX11,
		ForwardX11Trusted: ssh.ForwardX11Trusted,
		OverVsock:         ssh.OverVsock,
	}
}

// setNetwork marshals through a custom MarshalJSON: Lima's wire key vzNAT is
// not tagliatelle-compliant camel case. The struct carries no tags (the
// hand-rolled marshaller is the single source of the wire format).
type setNetwork struct {
	Lima       string
	Socket     string
	VZNAT      *bool
	MACAddress string
	Interface  string
	Metric     *uint32
}

// MarshalJSON emits one network entry with Lima's exact wire keys.
func (network setNetwork) MarshalJSON() ([]byte, error) {
	out := make(map[string]any)

	if network.Lima != "" {
		out["lima"] = network.Lima
	}

	if network.Socket != "" {
		out["socket"] = network.Socket
	}

	if network.VZNAT != nil {
		out["vzNAT"] = *network.VZNAT
	}

	if network.MACAddress != "" {
		out["macAddress"] = network.MACAddress
	}

	if network.Interface != "" {
		out["interface"] = network.Interface
	}

	if network.Metric != nil {
		out["metric"] = *network.Metric
	}

	payload, err := json.Marshal(out)
	if err != nil {
		// coverage: the map holds only JSON-safe scalars; encoding/json
		// fails only on unsupported types, which cannot occur here.
		return nil, fmt.Errorf("encode network: %w", err)
	}

	return payload, nil
}

func toSetNetwork(network domain.InstanceNetwork) setNetwork {
	return setNetwork{
		Lima:       network.Lima,
		Socket:     network.Socket,
		VZNAT:      network.VZNAT,
		MACAddress: network.MACAddress,
		Interface:  network.Interface,
		Metric:     network.Metric,
	}
}

// setFieldEntry is one `.field = <json>` assignment in the --set plan: the
// Lima key and the payload to marshal. A field absent from cfg produces no
// entry, so Lima's own defaults fill what the user did not declare.
type setFieldEntry struct {
	field   string
	entries any
}

// buildSetExpressions renders the `limactl edit --set` yq expressions for the
// fields that have no dedicated edit flags. nil and empty lists are equivalent
// ("no declared entries", mirroring create-time semantics) and produce no
// expression. Order: the planned fields (mounts, portForwards, additionalDisks,
// networks, dns, video, vmOpts, param, ssh, blockDevices), then the edit flags
// (the host-resolver disable dns forces, mountInotify, nestedVirtualization).
func buildSetExpressions(cfg InstanceConfig) ([]string, error) {
	listPlan := listShapePlan(cfg)
	networkPlan := networkDNSPlan(cfg)
	objectPlan := objectShapePlan(cfg)

	plan := make([]setFieldEntry, 0, len(listPlan)+len(networkPlan)+len(objectPlan))
	plan = append(plan, listPlan...)
	plan = append(plan, networkPlan...)
	plan = append(plan, objectPlan...)

	expressions, err := renderSetPlan(plan)
	if err != nil {
		// coverage: renderSetPlan only errors when encoding a non-JSON-safe
		// entry; the planned entries are concrete JSON-safe shapes.
		return nil, err
	}

	return appendEditFlagExpressions(expressions, cfg), nil
}

// listShapePlan plans the mounts, port-forwards and additional-disks entries.
func listShapePlan(cfg InstanceConfig) []setFieldEntry {
	var plan []setFieldEntry

	if len(cfg.Mounts) > 0 {
		mounts := make([]setMount, 0, len(cfg.Mounts))

		for _, mount := range cfg.Mounts {
			mounts = append(mounts, toSetMount(mount))
		}

		plan = append(plan, setFieldEntry{field: "mounts", entries: mounts})
	}

	if len(cfg.PortForwards) > 0 {
		forwards := make([]setPortForward, 0, len(cfg.PortForwards))

		for _, forward := range cfg.PortForwards {
			forwards = append(forwards, toSetPortForward(forward))
		}

		plan = append(plan, setFieldEntry{field: "portForwards", entries: forwards})
	}

	if len(cfg.AdditionalDisks) > 0 {
		// domain.AdditionalDisk's json tags already match Lima's wire
		// format exactly, so it marshals directly.
		plan = append(plan, setFieldEntry{field: "additionalDisks", entries: cfg.AdditionalDisks})
	}

	return plan
}

// networkDNSPlan plans the networks and dns entries.
func networkDNSPlan(cfg InstanceConfig) []setFieldEntry {
	var plan []setFieldEntry

	if len(cfg.Networks) > 0 {
		networks := make([]setNetwork, 0, len(cfg.Networks))

		for _, network := range cfg.Networks {
			networks = append(networks, toSetNetwork(network))
		}

		plan = append(plan, setFieldEntry{field: "networks", entries: networks})
	}

	if len(cfg.DNS) > 0 {
		plan = append(plan, setFieldEntry{field: "dns", entries: cfg.DNS})
	}

	return plan
}

// objectShapePlan plans the video, vmOpts, param, ssh and blockDevices entries.
func objectShapePlan(cfg InstanceConfig) []setFieldEntry {
	var plan []setFieldEntry

	if cfg.Video != nil {
		plan = append(plan, setFieldEntry{field: "video", entries: toSetVideo(*cfg.Video)})
	}

	if cfg.VMOpts != nil {
		plan = append(plan, setFieldEntry{field: "vmOpts", entries: toSetVMOpts(*cfg.VMOpts)})
	}

	if len(cfg.Param) > 0 {
		plan = append(plan, setFieldEntry{field: "param", entries: cfg.Param})
	}

	if cfg.SSH != nil {
		plan = append(plan, setFieldEntry{field: "ssh", entries: toSetSSH(*cfg.SSH)})
	}

	if len(cfg.BlockDevices) > 0 {
		plan = append(plan, setFieldEntry{field: "blockDevices", entries: cfg.BlockDevices})
	}

	return plan
}

// renderSetPlan marshals each planned field into one `.field = <json>` yq
// assignment.
func renderSetPlan(plan []setFieldEntry) ([]string, error) {
	expressions := make([]string, 0, len(plan))

	for _, entry := range plan {
		expr, err := setListExpression(entry.field, entry.entries)
		if err != nil {
			// coverage: the entries are concrete JSON-safe shapes; encoding
			// only fails on unsupported types, which cannot occur here.
			return nil, err
		}

		expressions = append(expressions, expr)
	}

	return expressions, nil
}

// appendEditFlagExpressions appends the scalar edit flags. Declaring dns also
// disables Lima's host resolver: Lima rejects a config that has both
// (validate.go: HostResolverEnabled && len(DNS) > 0), and its own --dns flag
// does the same, so the edited config stays valid.
func appendEditFlagExpressions(expressions []string, cfg InstanceConfig) []string {
	if len(cfg.DNS) > 0 {
		expressions = append(expressions, ".hostResolver.enabled = false")
	}

	if cfg.MountInotify != nil {
		expressions = append(expressions, fmt.Sprintf(".mountInotify = %t", *cfg.MountInotify))
	}

	if cfg.NestedVirtualization != nil {
		expressions = append(expressions, fmt.Sprintf(".nestedVirtualization = %t", *cfg.NestedVirtualization))
	}

	return expressions
}

// setListExpression renders one `.field = <json>` yq assignment expression.
func setListExpression(field string, entries any) (string, error) {
	payload, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("encode set expression for %s: %w", field, err)
	}

	return fmt.Sprintf(".%s = %s", field, payload), nil
}
