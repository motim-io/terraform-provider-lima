package provider_test

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// Environment variable names used by the provider configuration fallbacks.
// Duplicated as literals here because the test package cannot see the
// private constants in internal/provider.
const (
	envLimactlPath         = "TF_LIMA_LIMACTL_PATH"
	envSSHPath             = "TF_LIMA_SSH_PATH"
	envTimeoutSeconds      = "TF_LIMA_TIMEOUT_SECONDS"
	envStartTimeoutSeconds = "TF_LIMA_START_TIMEOUT_SECONDS"
	envLimaHome            = "LIMA_HOME"
)

// testAttrLimactlPath is a distinctive attribute value used across the env
// configuration tests.
const testAttrLimactlPath = "/attr/limactl"

// providerEnvKeys lists every provider env fallback key. Tests clear them
// with direct t.Setenv calls (paralleltest only detects Setenv calls made
// within the test function itself).
func providerEnvKeys() []string {
	return []string{
		envLimactlPath, envSSHPath, envTimeoutSeconds, envStartTimeoutSeconds, envLimaHome,
	}
}

func TestStringOrEnv(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	t.Run("attribute wins over env", func(t *testing.T) {
		t.Setenv(envLimactlPath, "/env/limactl")

		got := limaProvider.StringOrEnv(types.StringValue(testAttrLimactlPath), envLimactlPath)
		if got != testAttrLimactlPath {
			t.Errorf("StringOrEnv() = %q, want %q", got, testAttrLimactlPath)
		}
	})

	t.Run("null attribute falls back to env", func(t *testing.T) {
		t.Setenv(envSSHPath, "/env/ssh")

		got := limaProvider.StringOrEnv(types.StringNull(), envSSHPath)
		if got != "/env/ssh" {
			t.Errorf("StringOrEnv() = %q, want %q", got, "/env/ssh")
		}
	})

	t.Run("unset env yields empty string", func(t *testing.T) {
		for _, key := range providerEnvKeys() {
			t.Setenv(key, "")
		}

		got := limaProvider.StringOrEnv(types.StringNull(), envSSHPath)
		if got != "" {
			t.Errorf("StringOrEnv() = %q, want %q", got, "")
		}
	})

	t.Run("empty attribute value falls back to env", func(t *testing.T) {
		t.Setenv(envLimaHome, "/env/home")

		got := limaProvider.StringOrEnv(types.StringValue(""), envLimaHome)
		if got != "/env/home" {
			t.Errorf("StringOrEnv() = %q, want %q", got, "/env/home")
		}
	})

	t.Run("attribute wins when env unset", func(t *testing.T) {
		for _, key := range providerEnvKeys() {
			t.Setenv(key, "")
		}

		got := limaProvider.StringOrEnv(types.StringValue(testAttrLimactlPath), envLimactlPath)
		if got != testAttrLimactlPath {
			t.Errorf("StringOrEnv() = %q, want %q", got, testAttrLimactlPath)
		}
	})
}

func TestInt64OrEnvPrecedence(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	t.Run("positive attribute wins over env", func(t *testing.T) {
		t.Setenv(envTimeoutSeconds, "7")

		got, err := limaProvider.Int64OrEnv(types.Int64Value(42), envTimeoutSeconds)
		if err != nil {
			t.Fatalf("Int64OrEnv() unexpected error: %v", err)
		}

		if got != 42 {
			t.Errorf("Int64OrEnv() = %d, want %d", got, 42)
		}
	})

	t.Run("null attribute falls back to env", func(t *testing.T) {
		t.Setenv(envStartTimeoutSeconds, "30")

		got, err := limaProvider.Int64OrEnv(types.Int64Null(), envStartTimeoutSeconds)
		if err != nil {
			t.Fatalf("Int64OrEnv() unexpected error: %v", err)
		}

		if got != 30 {
			t.Errorf("Int64OrEnv() = %d, want %d", got, 30)
		}
	})

	t.Run("zero attribute falls back to env", func(t *testing.T) {
		t.Setenv(envTimeoutSeconds, "60")

		got, err := limaProvider.Int64OrEnv(types.Int64Value(0), envTimeoutSeconds)
		if err != nil {
			t.Fatalf("Int64OrEnv() unexpected error: %v", err)
		}

		if got != 60 {
			t.Errorf("Int64OrEnv() = %d, want %d", got, 60)
		}
	})
}

func TestInt64OrEnvDefaults(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	t.Run("unset env yields zero", func(t *testing.T) {
		for _, key := range providerEnvKeys() {
			t.Setenv(key, "")
		}

		got, err := limaProvider.Int64OrEnv(types.Int64Null(), envTimeoutSeconds)
		if err != nil {
			t.Fatalf("Int64OrEnv() unexpected error: %v", err)
		}

		if got != 0 {
			t.Errorf("Int64OrEnv() = %d, want %d", got, 0)
		}
	})

	t.Run("zero env value yields zero", func(t *testing.T) {
		t.Setenv(envTimeoutSeconds, "0")

		got, err := limaProvider.Int64OrEnv(types.Int64Null(), envTimeoutSeconds)
		if err != nil {
			t.Fatalf("Int64OrEnv() unexpected error: %v", err)
		}

		if got != 0 {
			t.Errorf("Int64OrEnv() = %d, want %d", got, 0)
		}
	})
}

func TestInt64OrEnvInvalid(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	t.Run("malformed env value errors", func(t *testing.T) {
		t.Setenv(envTimeoutSeconds, "abc")

		_, err := limaProvider.Int64OrEnv(types.Int64Null(), envTimeoutSeconds)
		if err == nil {
			t.Fatal("Int64OrEnv() expected error for malformed env value, got none")
		}

		if !strings.Contains(err.Error(), envTimeoutSeconds) {
			t.Errorf("error = %q, want it to name the env key %q", err.Error(), envTimeoutSeconds)
		}
	})

	t.Run("negative env value errors", func(t *testing.T) {
		t.Setenv(envStartTimeoutSeconds, "-5")

		_, err := limaProvider.Int64OrEnv(types.Int64Null(), envStartTimeoutSeconds)
		if err == nil {
			t.Fatal("Int64OrEnv() expected error for negative env value, got none")
		}

		if !strings.Contains(err.Error(), envStartTimeoutSeconds) {
			t.Errorf("error = %q, want it to name the env key %q", err.Error(), envStartTimeoutSeconds)
		}
	})
}

func TestInt64OrEnvNegative(t *testing.T) {
	helpers.SkipTestUnit(t)
	// Not parallel: uses t.Setenv.

	t.Run("negative attribute errors", func(t *testing.T) {
		t.Setenv(envTimeoutSeconds, "")

		_, err := limaProvider.Int64OrEnv(types.Int64Value(-5), envTimeoutSeconds)
		if err == nil {
			t.Fatal("Int64OrEnv() expected error for negative attribute, got none")
		}

		if !strings.Contains(err.Error(), "-5") {
			t.Errorf("error = %q, want it to name the negative attribute value", err.Error())
		}

		if !strings.Contains(err.Error(), "must not be negative") {
			t.Errorf("error = %q, want it to report the negative value", err.Error())
		}
	})

	t.Run("negative env errors", func(t *testing.T) {
		t.Setenv(envStartTimeoutSeconds, "-5")

		_, err := limaProvider.Int64OrEnv(types.Int64Null(), envStartTimeoutSeconds)
		if err == nil {
			t.Fatal("Int64OrEnv() expected error for negative env value, got none")
		}

		if !strings.Contains(err.Error(), envStartTimeoutSeconds) {
			t.Errorf("error = %q, want it to name the env key %q", err.Error(), envStartTimeoutSeconds)
		}
	})
}
