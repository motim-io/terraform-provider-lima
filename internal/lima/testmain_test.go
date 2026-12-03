package lima_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// errSweepCommandFailed is the static error wrapped when a sweep command runs.
var errSweepCommandFailed = errors.New("TestMain sweep command failed")

// sweepListTimeout bounds a single list command in the sweep.
const sweepListTimeout = 20 * time.Second

// sweepDeleteTimeout bounds a single delete command in the sweep.
const sweepDeleteTimeout = 25 * time.Second

// printSweepLogf writes one sweep message to stdout. The sweep is best-effort,
// so a write failure is silently ignored.
func printSweepLogf(format string, args ...any) {
	_, _ = fmt.Fprintf(os.Stdout, format+"\n", args...)
}

// TestMain is the acceptance-test safety net. After the test run it removes
// stray tf-lima-* resources from the real Lima home and any leftover
// /tmp/lima-test-* directories. It is best-effort and never masks the
// test result: every failure is logged to stdout with a "TestMain sweep:"
// prefix, and the exit code from m.Run() is always preserved.
//
// The sweep only runs when the suite is not in unit mode (TF_TEST_TARGET !=
// "unit"). Unit mode must not touch the real home at all.
//
// Known limitation: a test that panics or hits the go test timeout kills
// the test binary before this function returns, so the sweep cannot run.
// The per-test t.Cleanup registrations (acc_helpers_test.go) are the primary
// line of defense; this sweep is the backstop for resources orphaned by a
// pre-fix run or a kill mid-test.
func TestMain(m *testing.M) {
	code := m.Run()

	if strings.ToLower(strings.TrimSpace(os.Getenv("TF_TEST_TARGET"))) != "unit" {
		sweepStrayTestResources()
	}

	os.Exit(code)
}

// sweepStrayTestResources best-effort removes stray tf-lima-* resources and
// /tmp/lima-test-* directories.
func sweepStrayTestResources() {
	printSweepLogf("TestMain sweep: collecting stray tf-lima-* resources and /tmp/lima-test-* dirs")

	sweepOrphanTempDirs()
	sweepRealHomeResources("instances", "list", func(name string) []string {
		return []string{testDeleteSubcommand, "-f", name}
	})
	sweepRealHomeResources("disks", "disk list", func(name string) []string {
		return []string{testDiskSubcommand, testDeleteSubcommand, "-f", name}
	})
	sweepRealHomeResources("networks", "network list", func(name string) []string {
		return []string{testNetSubcommand, testDeleteSubcommand, "-f", name}
	})
}

// sweepOrphanTempDirs removes leftover /tmp/lima-test-* directories. The
// per-test homes (accHome) are removed by their t.Cleanup registrations; this
// is the backstop for any directory left behind because a test failed before
// its cleanup could remove it.
func sweepOrphanTempDirs() {
	matches, err := filepath.Glob(filepath.Join("/tmp", "lima-test-*"))
	if err != nil {
		printSweepLogf("TestMain sweep: /tmp/lima-test-* glob failed: %v", err)

		return
	}

	for _, path := range matches {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue
		}

		err = os.RemoveAll(path)
		if err != nil {
			printSweepLogf("TestMain sweep: removing %s failed: %v", path, err)
		} else {
			printSweepLogf("TestMain sweep: removed %s", path)
		}
	}
}

// sweepEntry is one line of a `limactl ... list --json` output.
type sweepEntry struct {
	Name string `json:"name"`
}

// sweepRealHomeResources deletes every tf-lima-* resource of the given kind.
// listPrefix is passed to the list command (e.g. "list", "disk list");
// deleteArgs builds the delete argv for a given resource name.
func sweepRealHomeResources(kind, listPrefix string, deleteArgs func(name string) []string) {
	listArgs := append(strings.Split(listPrefix, " "), "--json")

	out, err := sweepCommand(listArgs...)
	if err != nil {
		printSweepLogf("TestMain sweep: %s list failed: %v", kind, err)

		return
	}

	names, err := parseSweepNames(out)
	if err != nil {
		printSweepLogf("TestMain sweep: %s list parse failed: %v", kind, err)

		return
	}

	for _, name := range names {
		if !strings.HasPrefix(name, "tf-lima-") {
			continue
		}

		args := deleteArgs(name)

		err = sweepDelete(args...)
		if err != nil {
			printSweepLogf("TestMain sweep: %s delete %s failed: %v", kind, name, err)
		} else {
			printSweepLogf("TestMain sweep: %s deleted %s", kind, name)
		}
	}
}

// parseSweepNames extracts resource names from JSONL list output.
func parseSweepNames(output []byte) ([]string, error) {
	var names []string

	for line := range strings.SplitSeq(strings.TrimSpace(string(output)), "\n") {
		line = strings.TrimSpace(line)

		if line == "" {
			continue
		}

		var entry sweepEntry

		err := json.Unmarshal([]byte(line), &entry)
		if err != nil {
			return nil, fmt.Errorf("parsing %q: %w", line, err)
		}

		if entry.Name != "" {
			names = append(names, entry.Name)
		}
	}

	return names, nil
}

// sweepEnv returns the current environment with LIMA_HOME removed, so the
// sweep always targets Lima's real home regardless of what the test process
// was run with.
func sweepEnv() []string {
	env := make([]string, 0, len(os.Environ()))

	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "LIMA_HOME=") {
			env = append(env, entry)
		}
	}

	return env
}

// sweepCommand runs limactl and returns stdout. It never inherits the test
// process' LIMA_HOME, so the sweep always targets the real home.
func sweepCommand(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), sweepListTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, testLimactlBinary)
	cmd.Args = append([]string{testLimactlBinary}, args...)
	cmd.Env = sweepEnv()

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%w: %s", errSweepCommandFailed, strings.TrimSpace(stderr.String()))
	}

	return out, nil
}

// sweepDelete runs a delete command and returns nil only on success.
func sweepDelete(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), sweepDeleteTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, testLimactlBinary)
	cmd.Args = append([]string{testLimactlBinary}, args...)
	cmd.Env = sweepEnv()

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return fmt.Errorf("%w: %s", errSweepCommandFailed, strings.TrimSpace(stderr.String()))
	}

	return nil
}
