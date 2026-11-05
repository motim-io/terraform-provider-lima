package lima

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// CreateNetwork runs `Limactl network create`. Empty mode, bridgeAddress and
// interface are omitted from the command line.
func (l Controller) CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
	bridgeAddress, iface string) error {
	cmdArgs := []string{"network", DefaultSubCommandCreate, DefaultTtyFalseFlag, name}
	if mode != "" {
		cmdArgs = append(cmdArgs, "--mode="+string(mode))
	}

	if bridgeAddress != "" {
		cmdArgs = append(cmdArgs, "--gateway="+bridgeAddress)
	}

	if iface != "" {
		cmdArgs = append(cmdArgs, "--interface="+iface)
	}

	_, err := l.Run(ctx, cmdArgs...)

	return err
}

// DeleteNetwork runs `Limactl network delete`.
func (l Controller) DeleteNetwork(ctx context.Context, name string) error {
	_, err := l.Run(ctx, "network", "delete", "--force", DefaultTtyFalseFlag, name)

	return err
}

// ListAllNetworks lists all Lima networks, returning every entry from
// `limactl network list --json`. Lima network list has no name filter,
// so no filtering is applied.
func (l Controller) ListAllNetworks(ctx context.Context) ([]Network, error) {
	out, err := l.Run(ctx, "network", "list", "--json")
	if err != nil {
		return nil, err
	}

	var networks []Network

	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var net Network

		err := json.Unmarshal([]byte(line), &net)
		if err != nil {
			return nil, fmt.Errorf("parse Limactl network list output: %w: %s", err, line)
		}

		networks = append(networks, net)
	}

	return networks, nil
}

// ListNetwork looks up a single network by name. `Limactl network list`
// has no name filter, so the one-object-per-line JSON output is filtered
// here.
func (l Controller) ListNetwork(ctx context.Context, name string) (Network, error) {
	all, err := l.ListAllNetworks(ctx)
	if err != nil {
		return Network{}, err
	}

	for _, net := range all {
		if net.Name == name {
			return net, nil
		}
	}

	return Network{}, ErrNetworkNotFound
}

// Network mirrors one line of `Limactl network list --json` output.
type Network struct {
	Name      string            `json:"name"`
	Mode      NetworkCreateMode `json:"mode"`
	Gateway   string            `json:"gateway"`
	Netmask   string            `json:"netmask"`
	Interface string            `json:"interface"`
}

// IsNetworkReserved reports whether err indicates a reserved network name.
func IsNetworkReserved(err error) bool {
	if errors.Is(err, ErrNetworkReserved) {
		return true
	}

	return HasCommandErrorReason(err, "conflicts with a lima default network")
}
