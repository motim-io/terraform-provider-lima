// Package docgen generates the mutability tables in the provider's docs pages.
package docgen

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

const (
	// sectionHeading is the heading of the injected mutability section.
	sectionHeading = "## Mutability"
	// resourcesDir is the docs subdirectory holding resource pages.
	resourcesDir = "resources"
	// dataSourcesDir is the docs subdirectory holding data source pages.
	dataSourcesDir = "data-sources"
	// docPagePerm is the permission mode of docs pages written by Run.
	docPagePerm = 0o600
)

// MutabilityRow is one row of a docs mutability table: a top-level attribute
// and the mutability label rendered for it.
type MutabilityRow struct {
	// Attribute is the attribute name as it appears in the provider schema.
	Attribute string
	// Mutability is the docs label describing how the attribute reacts to
	// configuration changes.
	Mutability limaProvider.Mutability
}

// RenderSection renders the mutability section: the ## Mutability heading
// followed by a markdown table with one row per attribute, sorted by attribute
// name regardless of the input row order. The section always ends with a
// trailing newline.
func RenderSection(rows []MutabilityRow) string {
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b MutabilityRow) int {
		return strings.Compare(a.Attribute, b.Attribute)
	})

	var section strings.Builder
	section.WriteString(sectionHeading)
	section.WriteString("\n\n")
	section.WriteString("| Attribute | Mutability |\n")
	section.WriteString("| --- | --- |\n")

	for _, row := range sorted {
		section.WriteString("| ")
		section.WriteString(row.Attribute)
		section.WriteString(" | ")
		section.WriteString(string(row.Mutability))
		section.WriteString(" |\n")
	}

	return section.String()
}

// InjectPage injects the mutability section into a docs page. When the page
// already carries the section heading, everything from that heading to the end
// of the file is replaced with the section; otherwise the section is appended,
// separated by a blank line. InjectPage is idempotent: injecting the same
// section twice produces identical output.
func InjectPage(content, section string) string {
	before, _, found := strings.Cut(content, sectionHeading)
	if found {
		return before + section
	}

	trimmed := strings.TrimRight(content, "\n")
	if trimmed == "" {
		return section
	}

	return trimmed + "\n\n" + section
}

// Run walks the provider schema and injects the mutability section into every
// docs page. Resource type names map to <docsDir>/resources/<name>.md and data
// source type names map to <docsDir>/data-sources/<name>.md, where <name> is
// the type name without the "lima_" prefix. Only top-level attributes become
// rows; nested object attributes are not separate rows. A page that does not
// exist is an error: pages are never silently skipped.
func Run(docsDir string) error {
	limaProv := limaProvider.New(nil, "docgen")
	ctx := context.Background()

	providerMeta := &provider.MetadataResponse{}
	limaProv.Metadata(ctx, provider.MetadataRequest{}, providerMeta)

	err := injectResourcePages(ctx, docsDir, limaProv, providerMeta.TypeName)
	if err != nil {
		return err
	}

	return injectDataSourcePages(ctx, docsDir, limaProv, providerMeta.TypeName)
}

// injectResourcePages injects the mutability section into every resource docs
// page, classifying each top-level attribute with ClassifyResourceAttribute.
func injectResourcePages(
	ctx context.Context,
	docsDir string,
	limaProv *limaProvider.Provider,
	providerTypeName string,
) error {
	for _, constructor := range limaProv.Resources(ctx) {
		res := constructor()

		meta := &resource.MetadataResponse{}
		res.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: providerTypeName}, meta)

		schemaResp := &resource.SchemaResponse{}
		res.Schema(ctx, resource.SchemaRequest{}, schemaResp)

		rows := make([]MutabilityRow, 0, len(schemaResp.Schema.Attributes))
		for name, attr := range schemaResp.Schema.Attributes {
			rows = append(rows, MutabilityRow{
				Attribute:  name,
				Mutability: limaProvider.ClassifyResourceAttribute(attr),
			})
		}

		err := writePage(docsDir, resourcesDir, meta.TypeName, RenderSection(rows))
		if err != nil {
			return err
		}
	}

	return nil
}

// injectDataSourcePages injects the mutability section into every data source
// docs page. Data sources are read-only by definition: every attribute
// carries MutabilityReadOnly.
func injectDataSourcePages(
	ctx context.Context,
	docsDir string,
	limaProv *limaProvider.Provider,
	providerTypeName string,
) error {
	for _, constructor := range limaProv.DataSources(ctx) {
		src := constructor()

		meta := &datasource.MetadataResponse{}
		src.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: providerTypeName}, meta)

		schemaResp := &datasource.SchemaResponse{}
		src.Schema(ctx, datasource.SchemaRequest{}, schemaResp)

		rows := make([]MutabilityRow, 0, len(schemaResp.Schema.Attributes))
		for name := range schemaResp.Schema.Attributes {
			rows = append(rows, MutabilityRow{
				Attribute:  name,
				Mutability: limaProvider.ClassifyDataSourceAttribute(),
			})
		}

		err := writePage(docsDir, dataSourcesDir, meta.TypeName, RenderSection(rows))
		if err != nil {
			return err
		}
	}

	return nil
}

// writePage injects the section into the docs page for the given type name and
// writes the result back. The page lives at <docsDir>/<dir>/<name>.md, where
// <name> is the type name without the "lima_" prefix. A missing or unwritable
// page is an error.
func writePage(docsDir, dir, typeName, section string) error {
	name := strings.TrimPrefix(typeName, "lima_")
	page := filepath.Clean(filepath.Join(docsDir, dir, name+".md"))

	file, err := os.Open(page)
	if err != nil {
		return fmt.Errorf("read docs page %s: %w", page, err)
	}

	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("read docs page %s: %w", page, err)
	}

	err = os.WriteFile(page, []byte(InjectPage(string(content), section)), docPagePerm)
	if err != nil {
		return fmt.Errorf("write docs page %s: %w", page, err)
	}

	return nil
}
