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

// UserTemplates returns only templates a user would instantiate, filtering out
// Lima's internal composition fragments (names starting with _).
func (h HostInfo) UserTemplates() []TemplateInfo {
	out := make([]TemplateInfo, 0, len(h.Templates))
	for _, t := range h.Templates {
		if strings.HasPrefix(t.Name, "_") {
			continue
		}

		out = append(out, t)
	}

	return out
}

// TemplateNames returns the names of UserTemplates.
func (h HostInfo) TemplateNames() []string {
	ts := h.UserTemplates()

	out := make([]string, 0, len(ts))
	for _, t := range ts {
		out = append(out, t.Name)
	}

	return out
}

// Info returns host capabilities from `limactl info`.
func (l Controller) Info(ctx context.Context) (HostInfo, error) {
	stdout, err := l.Run(ctx, "info")
	if err != nil {
		return HostInfo{}, err
	}

	return ParseHostInfo(strings.NewReader(stdout))
}

// ParseHostInfo decodes `limactl info --json` output.
func ParseHostInfo(r io.Reader) (HostInfo, error) {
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
