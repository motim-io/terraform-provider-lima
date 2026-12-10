package lima

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Info returns host capabilities from `limactl info`.
func (l Controller) Info(ctx context.Context) (HostInfo, error) {
	stdout, err := l.Run(ctx, "info")
	if err != nil {
		return HostInfo{}, err
	}

	return parseHostInfo(strings.NewReader(stdout))
}

// parseHostInfo decodes `limactl info` output (JSON by default; the command
// has no --json flag, only --yq).
func parseHostInfo(r io.Reader) (HostInfo, error) {
	var info HostInfo

	err := json.NewDecoder(r).Decode(&info)
	if err != nil {
		return HostInfo{}, fmt.Errorf("parsing limactl info output: %w", err)
	}

	if info.Version == "" {
		return HostInfo{}, ErrMissingVersionField
	}

	return info, nil
}
