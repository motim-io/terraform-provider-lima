package helpers_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// TestFileExists pins the shared file-existence contract (audit A2-N2):
// a regular file or a directory exists; anything os.Stat cannot stat —
// missing paths, a path component that is a regular file (ENOTDIR), a
// dangling symlink — does not. The lima config router and the provider
// template validation share this one implementation.
func TestFileExists(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	dir := t.TempDir()

	regularFile := filepath.Join(dir, "template.yaml")

	err := os.WriteFile(regularFile, []byte("images: []"), 0o600)
	if err != nil {
		t.Fatalf("write regular file: %v", err)
	}

	danglingLink := filepath.Join(dir, "dangling.yaml")

	err = os.Symlink(filepath.Join(dir, "missing.yaml"), danglingLink)
	if err != nil {
		t.Fatalf("create dangling symlink: %v", err)
	}

	fileLink := filepath.Join(dir, "file-link.yaml")

	err = os.Symlink(regularFile, fileLink)
	if err != nil {
		t.Fatalf("create file symlink: %v", err)
	}

	// ENOTDIR: "template.yaml" is a regular file, so anything below it
	// cannot be stat'ed.
	notDir := filepath.Join(regularFile, "child.yaml")

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"regular file", regularFile, true},
		{"directory", dir, true},
		{"symlink to regular file", fileLink, true},
		{"missing path", filepath.Join(dir, "missing.yaml"), false},
		{"dangling symlink", danglingLink, false},
		{"path component is a file", notDir, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := helpers.FileExists(test.path); got != test.want {
				t.Errorf("FileExists(%q) = %v, want %v", test.path, got, test.want)
			}
		})
	}
}
