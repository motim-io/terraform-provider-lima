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

// buildSetExpressions renders the `limactl edit --set` yq expressions for the
// list fields that have no dedicated edit flags. nil and empty lists are
// equivalent ("no declared entries", mirroring create-time semantics) and
// produce no expression. Order: mounts, portForwards, additionalDisks.
func buildSetExpressions(cfg InstanceConfig) ([]string, error) {
	type listEntries struct {
		field   string
		entries any
	}

	var lists []listEntries

	if len(cfg.Mounts) > 0 {
		mounts := make([]setMount, 0, len(cfg.Mounts))

		for _, mount := range cfg.Mounts {
			mounts = append(mounts, toSetMount(mount))
		}

		lists = append(lists, listEntries{field: "mounts", entries: mounts})
	}

	if len(cfg.PortForwards) > 0 {
		forwards := make([]setPortForward, 0, len(cfg.PortForwards))

		for _, forward := range cfg.PortForwards {
			forwards = append(forwards, toSetPortForward(forward))
		}

		lists = append(lists, listEntries{field: "portForwards", entries: forwards})
	}

	if len(cfg.AdditionalDisks) > 0 {
		// domain.AdditionalDisk's json tags already match Lima's wire
		// format exactly, so it marshals directly.
		lists = append(lists, listEntries{field: "additionalDisks", entries: cfg.AdditionalDisks})
	}

	expressions := make([]string, 0, len(lists))

	for _, list := range lists {
		expr, err := setListExpression(list.field, list.entries)
		if err != nil {
			// coverage: the entries are concrete JSON-safe shapes; encoding
			// only fails on unsupported types, which cannot occur here.
			return nil, err
		}

		expressions = append(expressions, expr)
	}

	return expressions, nil
}

// setListExpression renders one `.field = <json>` yq assignment expression.
func setListExpression(field string, entries any) (string, error) {
	payload, err := json.Marshal(entries)
	if err != nil {
		return "", fmt.Errorf("encode set expression for %s: %w", field, err)
	}

	return fmt.Sprintf(".%s = %s", field, payload), nil
}
