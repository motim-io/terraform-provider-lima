package lima

import "context"

// CreateNetwork runs `Limactl network create`. Empty mode, bridgeAddress and
// interface are omitted from the command line.
func (l Controller) CreateNetwork(ctx context.Context, name string, mode NetworkCreateMode,
	bridgeAddress, iface string) error {
	cmdArgs := []string{"network", defaultSubCommandCreate, defaultTtyFalseFlag, name}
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
	_, err := l.Run(ctx, "network", "delete", "--force", defaultTtyFalseFlag, name)

	return err
}

// ListAllNetworks lists all Lima networks, returning every entry from
// `limactl network list --json`. The CLI accepts positional name args, but we
// list-all and filter in Go for uniformity across list commands.
func (l Controller) ListAllNetworks(ctx context.Context) ([]Network, error) {
	return l.listJSONLines[Network](ctx, "network list", "network", "list", "--json")
}

// ListNetwork looks up a single network by name. We list-all and filter in
// Go (see ListAllNetworks).
func (l Controller) ListNetwork(ctx context.Context, name string) (Network, error) {
	all, err := l.ListAllNetworks(ctx)
	if err != nil {
		return Network{}, err
	}

	idx, ok := findIndexByName(all, name, func(n Network) string { return n.Name })
	if !ok {
		return Network{}, ErrNetworkNotFound
	}

	return all[idx], nil
}
