package docgen_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/motim/terraform-provider-lima/internal/docgen"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// docsTreeDir is the real docs tree the Run tests copy into t.TempDir().
const docsTreeDir = "../../docs"

// TestRenderSection pins the rendered mutability section: the ## Mutability
// heading, the table header, and one row per attribute sorted by attribute
// name — regardless of the input row order.
func TestRenderSection(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name string
		rows []docgen.MutabilityRow
		want string
	}{
		{
			name: "rows sorted by attribute name",
			rows: []docgen.MutabilityRow{
				{Attribute: "size", Mutability: limaProvider.MutabilityGrowOnly},
				{Attribute: "name", Mutability: limaProvider.MutabilityInPlace},
				{Attribute: "host", Mutability: limaProvider.MutabilityReplace},
			},
			want: "## Mutability\n\n" +
				"| Attribute | Mutability |\n" +
				"| --- | --- |\n" +
				"| host | Requires replacement |\n" +
				"| name | Editable in place |\n" +
				"| size | Grow-only (shrinking blocked) |\n",
		},
		{
			name: "no rows renders heading and table header only",
			rows: nil,
			want: "## Mutability\n\n" +
				"| Attribute | Mutability |\n" +
				"| --- | --- |\n",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := docgen.RenderSection(testCase.rows)
			if got != testCase.want {
				t.Errorf("RenderSection() = %q, want %q", got, testCase.want)
			}
		})
	}
}

// TestInjectPage pins the injection semantics: append when the page has no
// section, replace from the existing heading to end-of-file when it does, and
// idempotence — injecting the same section twice yields identical output.
func TestInjectPage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	section := "## Mutability\n\n" +
		"| Attribute | Mutability |\n" +
		"| --- | --- |\n" +
		"| name | Editable in place |\n"

	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "appends when no section exists",
			content: "# lima_instance\n\nSome docs.\n",
			want:    "# lima_instance\n\nSome docs.\n\n" + section,
		},
		{
			name:    "appends after trailing blank lines are collapsed",
			content: "# page\n\nbody\n\n\n",
			want:    "# page\n\nbody\n\n" + section,
		},
		{
			name:    "replaces existing section to end of file",
			content: "# page\n\nbody\n\n## Mutability\n\n| Attribute | Mutability |\nold stale rows\n",
			want:    "# page\n\nbody\n\n" + section,
		},
		{
			name:    "empty content yields the section alone",
			content: "",
			want:    section,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := docgen.InjectPage(testCase.content, section)
			if got != testCase.want {
				t.Errorf("InjectPage() = %q, want %q", got, testCase.want)
			}
		})
	}

	t.Run("idempotent", func(t *testing.T) {
		t.Parallel()

		content := "# page\n\nbody\n"
		once := docgen.InjectPage(content, section)
		twice := docgen.InjectPage(once, section)

		if twice != once {
			t.Errorf("InjectPage() not idempotent:\nonce  = %q\ntwice = %q", once, twice)
		}
	})
}

// TestRun walks the real docs tree copied into a temp dir, runs the generator
// over it, and pins the injected sections: every page gains a ## Mutability
// section, instance "name" is editable in place, disk "size" is grow-only,
// and every data-source row is read-only. Running Run twice must leave the
// pages unchanged (idempotence).
func TestRun(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	docsDir := t.TempDir()
	copyDocsTree(t, docsTreeDir, docsDir)

	err := docgen.Run(docsDir)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	instanceContent := readPage(t, filepath.Join(docsDir, "resources", "instance.md"))
	assertMutabilityRow(t, instanceContent, "name", string(limaProvider.MutabilityInPlace))

	diskContent := readPage(t, filepath.Join(docsDir, "resources", "disk.md"))
	assertMutabilityRow(t, diskContent, "size", string(limaProvider.MutabilityGrowOnly))

	dataSourceContent := readPage(t, filepath.Join(docsDir, "data-sources", "disk.md"))
	assertReadOnlyRows(t, dataSourceContent)

	for _, dir := range []string{"resources", "data-sources"} {
		entries, readErr := os.ReadDir(filepath.Join(docsDir, dir))
		if readErr != nil {
			t.Fatalf("ReadDir(%s) error = %v", dir, readErr)
		}

		for _, entry := range entries {
			pageContent := readPage(t, filepath.Join(docsDir, dir, entry.Name()))
			mutabilitySection(t, pageContent)
		}
	}

	err = docgen.Run(docsDir)
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	secondInstanceContent := readPage(t, filepath.Join(docsDir, "resources", "instance.md"))
	if secondInstanceContent != instanceContent {
		t.Error("Run() is not idempotent: instance.md changed on the second run")
	}
}

// TestRunMissingPage pins the never-skip-silently rule: a missing resource or
// data-source page file is an error mentioning the page path.
func TestRunMissingPage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []struct {
		name    string
		missing string
	}{
		{name: "resource page", missing: filepath.Join("resources", "instance.md")},
		{name: "data source page", missing: filepath.Join("data-sources", "disk.md")},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			docsDir := t.TempDir()
			copyDocsTree(t, docsTreeDir, docsDir)

			removeErr := os.Remove(filepath.Join(docsDir, testCase.missing))
			if removeErr != nil {
				t.Fatalf("removing %s: error = %v", testCase.missing, removeErr)
			}

			err := docgen.Run(docsDir)
			if err == nil {
				t.Fatalf("Run() error = nil, want error for missing %s", testCase.missing)
			}

			if !strings.Contains(err.Error(), testCase.missing) {
				t.Errorf("Run() error = %v, want it to mention %q", err, testCase.missing)
			}
		})
	}
}

// TestRunUnwritablePage pins the write-error branch: a page that cannot be
// written is an error, never a silent skip.
func TestRunUnwritablePage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	docsDir := t.TempDir()
	copyDocsTree(t, docsTreeDir, docsDir)

	page := filepath.Join(docsDir, "resources", "instance.md")

	chmodErr := os.Chmod(page, 0o400)
	if chmodErr != nil {
		t.Fatalf("chmod %s: error = %v", page, chmodErr)
	}

	err := docgen.Run(docsDir)
	if err == nil {
		t.Fatal("Run() error = nil, want error for unwritable page")
	}

	if !strings.Contains(err.Error(), "write") {
		t.Errorf("Run() error = %v, want a write error", err)
	}
}

// TestRunUnreadablePage pins the read-error branch for a page that exists but
// cannot be read: a directory standing in for the page file.
func TestRunUnreadablePage(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	docsDir := t.TempDir()
	copyDocsTree(t, docsTreeDir, docsDir)

	page := filepath.Join(docsDir, "resources", "instance.md")

	removeErr := os.Remove(page)
	if removeErr != nil {
		t.Fatalf("removing %s: error = %v", page, removeErr)
	}

	mkdirErr := os.Mkdir(page, 0o750)
	if mkdirErr != nil {
		t.Fatalf("creating directory %s: error = %v", page, mkdirErr)
	}

	err := docgen.Run(docsDir)
	if err == nil {
		t.Fatal("Run() error = nil, want error for unreadable page")
	}

	if !strings.Contains(err.Error(), "read") {
		t.Errorf("Run() error = %v, want a read error", err)
	}
}

// copyDocsTree copies the docs tree rooted at src into dst, preserving
// relative paths.
func copyDocsTree(t *testing.T, src, dst string) {
	t.Helper()

	entries, err := os.ReadDir(filepath.Clean(src))
	if err != nil {
		t.Fatalf("reading %s: error = %v", src, err)
	}

	for _, entry := range entries {
		source := filepath.Join(src, entry.Name())
		target := filepath.Join(dst, entry.Name())

		if entry.IsDir() {
			mkdirErr := os.MkdirAll(target, 0o750)
			if mkdirErr != nil {
				t.Fatalf("creating %s: error = %v", target, mkdirErr)
			}

			copyDocsTree(t, source, target)

			continue
		}

		copyPage(t, source, target)
	}
}

// copyPage copies one file from source to target.
func copyPage(t *testing.T, source, target string) {
	t.Helper()

	file, err := os.Open(filepath.Clean(source))
	if err != nil {
		t.Fatalf("opening %s: error = %v", source, err)
	}

	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("reading %s: error = %v", source, err)
	}

	err = os.WriteFile(filepath.Clean(target), data, 0o600)
	if err != nil {
		t.Fatalf("writing %s: error = %v", target, err)
	}
}

// readPage reads a docs page, failing the test on error.
func readPage(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("reading %s: error = %v", path, err)
	}

	return string(data)
}

// mutabilitySection returns the ## Mutability section of a docs page, failing
// the test when the page has none.
func mutabilitySection(t *testing.T, content string) string {
	t.Helper()

	index := strings.Index(content, "## Mutability")
	if index < 0 {
		t.Fatal("page has no ## Mutability section")
	}

	return content[index:]
}

// assertMutabilityRow checks that the page's mutability section carries a row
// for the attribute with the expected label.
func assertMutabilityRow(t *testing.T, content, attribute, label string) {
	t.Helper()

	section := mutabilitySection(t, content)
	row := "| " + attribute + " | " + label + " |"

	if !strings.Contains(section, row) {
		t.Errorf("mutability section missing row %q", row)
	}
}

// assertReadOnlyRows checks that every row of the page's mutability section
// carries the read-only data-source label.
func assertReadOnlyRows(t *testing.T, content string) {
	t.Helper()

	section := mutabilitySection(t, content)
	readOnly := "| " + string(limaProvider.MutabilityReadOnly) + " |"

	rows := 0

	for line := range strings.SplitSeq(section, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}

		if strings.HasPrefix(line, "| Attribute |") || strings.HasPrefix(line, "| --- |") {
			continue
		}

		rows++

		if !strings.HasSuffix(line, readOnly) {
			t.Errorf("data source row not read-only: %q", line)
		}
	}

	if rows == 0 {
		t.Error("mutability section has no rows")
	}
}
