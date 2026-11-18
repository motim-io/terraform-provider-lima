package lima

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// HostInfo is the decoded subset of `limactl info`.
type HostInfo struct {
	Version   string         `json:"version"`
	LimaHome  string         `json:"limaHome"`
	VMTypes   []string       `json:"vmTypes"`
	HostOS    string         `json:"hostOs"`
	HostArch  string         `json:"hostArch"`
	Templates []TemplateInfo `json:"templates"`
}

// TemplateInfo is one entry of the template catalogue.
type TemplateInfo struct {
	Name     string `json:"name"`
	Location string `json:"location"`
}

// Info returns host capabilities from `limactl info`.
func (l Controller) Info(ctx context.Context) (HostInfo, error) {
	stdout, err := l.Run(ctx, "info")
	if err != nil {
		return HostInfo{}, err
	}

	return parseHostInfo(strings.NewReader(stdout))
}

// parseHostInfo decodes `limactl info --json` output.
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
