package provider

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// validateHosts converts the provider's hosts map into a slice of validated
// HostConfig values sorted by name, so service construction is deterministic.
// An empty (or absent) hosts map yields a nil slice: only the implicit local
// host exists.
func validateHosts(model *providerModel) ([]HostConfig, error) {
	if len(model.Hosts) == 0 {
		return nil, nil
	}

	names := slices.Sorted(maps.Keys(model.Hosts))

	hosts := make([]HostConfig, 0, len(names))

	for _, name := range names {
		host, err := validateHost(name, model.Hosts[name])
		if err != nil {
			return nil, err
		}

		hosts = append(hosts, host)
	}

	return hosts, nil
}

// validateHost validates one hosts map entry and maps it to a HostConfig.
// The rules are checked in order; each failure wraps its sentinel error.
func validateHost(name string, cfg hostConfigModel) (HostConfig, error) {
	if name == "" {
		return HostConfig{}, fmt.Errorf("%w: hosts key must not be empty", ErrInvalidHostName)
	}

	if name == localHostName {
		return HostConfig{}, fmt.Errorf("%w: hosts.%s is reserved for the implicit local host",
			ErrReservedHostName, name)
	}

	// '/', ':' and whitespace carry special meaning in SSH targets and
	// <host>/<name> resource IDs, so they can never appear in a host name.
	if strings.ContainsAny(name, ":/") || strings.IndexFunc(name, unicode.IsSpace) >= 0 {
		return HostConfig{}, fmt.Errorf("%w: hosts.%s must not contain '/', ':', or whitespace "+
			"(IDs are <host>/<name>)", ErrInvalidHostName, name)
	}

	target := cfg.Host.ValueString()
	if target == "" {
		return HostConfig{}, fmt.Errorf("%w: hosts.%s.host is required", ErrInvalidHostName, name)
	}

	user := cfg.User.ValueString()
	if user != "" && strings.Contains(target, "@") {
		return HostConfig{}, fmt.Errorf("%w: hosts.%s conflicts user %q with user@host target %q",
			ErrInvalidHostName, name, user, target)
	}

	port := cfg.Port.ValueInt64()
	if port < 0 || port > 65535 {
		return HostConfig{}, fmt.Errorf("%w: hosts.%s port must be between 0 and 65535 "+
			"(0 uses the ssh default)", ErrInvalidHostName, name)
	}

	return HostConfig{
		Name:         name,
		Target:       target,
		User:         user,
		Port:         int(port),
		IdentityFile: cfg.IdentityFile.ValueString(),
		LimactlPath:  cfg.LimactlPath.ValueString(),
		LimaHome:     cfg.LimaHome.ValueString(),
	}, nil
}
