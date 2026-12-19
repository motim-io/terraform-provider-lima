package provider

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Environment variable fallbacks for provider attributes. Attributes always
// win; an empty env value counts as unset. TF_LIMA_* covers the provider's
// own attributes; LIMA_HOME is Lima's own variable and is honored as-is for
// the local host default. The hosts map has no env support: local env values
// must not leak into remote host resolution.
const (
	envLimactlPath         = "TF_LIMA_LIMACTL_PATH"
	envSSHPath             = "TF_LIMA_SSH_PATH"
	envTimeoutSeconds      = "TF_LIMA_TIMEOUT_SECONDS"
	envStartTimeoutSeconds = "TF_LIMA_START_TIMEOUT_SECONDS"
	envNamePrefix          = "TF_LIMA_NAME_PREFIX"
	envLimaHome            = "LIMA_HOME"
)

// stringOrEnv returns the attribute value when set (non-null, non-unknown,
// non-empty), otherwise the environment value ("" when unset or empty).
func stringOrEnv(attr types.String, envKey string) string {
	if !attr.IsNull() && !attr.IsUnknown() && attr.ValueString() != "" {
		return attr.ValueString()
	}

	return os.Getenv(envKey)
}

// int64OrEnv returns the attribute value when positive, otherwise the parsed
// environment value. A negative attribute or a malformed/negative env value is
// an error; 0 (from attribute, env, or unset) means "no preference".
func int64OrEnv(attr types.Int64, envKey string) (int64, error) {
	attrValue := attr.ValueInt64()
	if attrValue < 0 {
		return 0, fmt.Errorf("invalid attribute value %d: %w", attrValue, errNegativeValue)
	}

	if attrValue > 0 {
		return attrValue, nil
	}

	raw := os.Getenv(envKey)
	if raw == "" {
		return 0, nil
	}

	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid %s=%q: %w", envKey, raw, err)
	}

	if value < 0 {
		return 0, fmt.Errorf("invalid %s=%d: %w", envKey, value, errNegativeValue)
	}

	return value, nil
}

// resolveTimeout returns the effective timeout: positive attribute, else
// positive env value, else the fallback default.
func resolveTimeout(attr types.Int64, envKey string, fallback time.Duration) (time.Duration, error) {
	secs, err := int64OrEnv(attr, envKey)
	if err != nil {
		return 0, err
	}

	if secs <= 0 {
		return fallback, nil
	}

	return time.Duration(secs) * time.Second, nil
}

// resolveDefaultTimeout parses the provider default_timeout attribute, a Go
// duration string such as "20m". Empty or null yields 0, meaning "unset":
// each operation falls back to its built-in default. Unlike timeout_seconds
// this attribute has no env fallback — it is a pure per-config override.
func resolveDefaultTimeout(attr types.String) (time.Duration, error) {
	if attr.IsNull() || attr.IsUnknown() || attr.ValueString() == "" {
		return 0, nil
	}

	duration, err := time.ParseDuration(attr.ValueString())
	if err != nil {
		return 0, fmt.Errorf("invalid default_timeout=%q: %w", attr.ValueString(), err)
	}

	if duration < 0 {
		return 0, fmt.Errorf("invalid default_timeout=%q: %w", attr.ValueString(), errNegativeValue)
	}

	return duration, nil
}

// resolveTimeouts resolves the three provider timeout settings —
// timeout_seconds, start_timeout_seconds, and default_timeout — returning
// (timeout, startTimeout, defaultTimeout). Attributes win over environment
// fallbacks; empty env values count as unset.
func resolveTimeouts(model providerModel) (time.Duration, time.Duration, time.Duration, error) {
	timeout, err := resolveTimeout(model.TimeoutSeconds, envTimeoutSeconds, defaultTimeout)
	if err != nil {
		return 0, 0, 0, err
	}

	startTimeout, err := resolveTimeout(model.StartTimeoutSec, envStartTimeoutSeconds, defaultStartTimeout)
	if err != nil {
		return 0, 0, 0, err
	}

	providerDefault, err := resolveDefaultTimeout(model.DefaultTimeout)
	if err != nil {
		return 0, 0, 0, err
	}

	return timeout, startTimeout, providerDefault, nil
}

// resolveProviderStrings applies the env fallbacks to the string provider
// attributes, returning (limactlPath, limaHome, sshPath) in that order.
func resolveProviderStrings(model providerModel) (string, string, string) {
	return stringOrEnv(model.LimactlPath, envLimactlPath),
		stringOrEnv(model.LimaHome, envLimaHome),
		stringOrEnv(model.SSHPath, envSSHPath)
}

// resolveNamePrefix returns the effective instance name prefix: the attribute
// value when set, otherwise the environment value ("" when unset or empty),
// and validates that it can become part of a real Lima instance name.
func resolveNamePrefix(model providerModel) (string, error) {
	prefix := stringOrEnv(model.NamePrefix, envNamePrefix)

	err := validateNamePrefix(prefix)
	if err != nil {
		return "", err
	}

	return prefix, nil
}

// validateNamePrefix checks that the prefix can become part of a real Lima
// instance name. The prefix is prepended to instance names and ends up inside
// <host>/<name> resource IDs, so it must not contain the characters that carry
// special meaning in IDs and SSH targets: '/', ':' and whitespace. The rules
// mirror the host-name check in hosts.go.
func validateNamePrefix(prefix string) error {
	if prefix == "" {
		return nil
	}

	if strings.ContainsAny(prefix, ":/") || strings.IndexFunc(prefix, unicode.IsSpace) >= 0 {
		return fmt.Errorf("invalid name_prefix %q: %w", prefix, errInvalidNamePrefix)
	}

	return nil
}
