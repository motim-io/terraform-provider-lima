package provider_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dataSourceSchema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/defaults"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// docsTreeDir is the committed docs tree the docs-accuracy tests read from
// (relative to this package's directory). The tests only read the tree; they
// never write to it.
const docsTreeDir = "../../docs"

const (
	// mutabilityHeading is the heading of the generated mutability section.
	mutabilityHeading = "## Mutability"
	// schemaHeading is the heading of the tfplugindocs-generated schema
	// section of a docs page.
	schemaHeading = "## Schema"
	// nestedSchemaHeading starts the nested-schema subsections of the schema
	// section; top-level attribute bullets live above it.
	nestedSchemaHeading = "### Nested Schema"
	// tableRowPrefix opens a pipe-delimited mutability table row.
	tableRowPrefix = "| "
	// mutabilityTableCells is the number of pipe-delimited cells of a table
	// row: empty, attribute, mutability, empty.
	mutabilityTableCells = 4
	// tableHeaderAttribute and tableHeaderLabel identify the table header
	// row.
	tableHeaderAttribute = "Attribute"
	tableHeaderLabel     = "Mutability"
	// tableSeparatorCell identifies the table separator row.
	tableSeparatorCell = "---"
	// bulletPrefix opens a Schema-section attribute bullet: "- `name` (Type)".
	bulletPrefix = "- `"
	// typeSuffix closes the attribute name in a Schema-section bullet.
	typeSuffix = "` ("
	// defaultsClaimPrefix opens a backticked default claim in a description.
	defaultsClaimPrefix = "Defaults to `"
	// limaPrefix is the provider type-name prefix stripped to locate pages.
	limaPrefix = "lima_"
	// resourcesDir is the docs subdirectory holding resource pages.
	resourcesDir = "resources"
	// dataSourcesDir is the docs subdirectory holding data source pages.
	dataSourcesDir = "data-sources"
)

// docsRow is one parsed row of a docs mutability table.
type docsRow struct {
	// attribute is the attribute name as rendered in the table.
	attribute string
	// label is the mutability label rendered in the table.
	label string
}

// docsEntry carries the docs-accuracy inputs for one provider type: the docs
// page and the schema facts the tests compare against it.
type docsEntry struct {
	// kind is "resource" or "data source".
	kind string
	// typeName is the provider type name, e.g. "lima_instance".
	typeName string
	// page is the docs page path, relative to the docs tree root.
	page string
	// names are the top-level schema attribute names, sorted.
	names []string
	// attributes are the resource schema attributes keyed by name; nil for
	// data sources, whose attributes are read-only by definition.
	attributes map[string]schema.Attribute
	// descriptions map attribute names to their schema descriptions.
	descriptions map[string]string
	// staticDefaults map attribute names to their evaluated static string
	// default value; only resource string attributes with a default appear.
	staticDefaults map[string]string
}

// TestDocsMutabilityTablesMatchSchema pins the generated mutability tables
// against the live provider schema: every top-level attribute of every
// resource and data source carries exactly one row in its docs page, the row
// label equals the classifier output, rows are sorted by attribute name, and
// no extra or duplicate rows exist.
func TestDocsMutabilityTablesMatchSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, entry := range docsEntries(t) {
		t.Run(entry.kind+"/"+entry.typeName, func(t *testing.T) {
			t.Parallel()

			rows := mutabilityRows(t, entry.page, readPage(t, entry.page))
			want := expectedRows(entry)

			assertRowsSorted(t, entry, rows)
			assertRowsMatchSchema(t, entry, rows, want)
		})
	}
}

// TestDocsCoverAllAttributes pins docs coverage: every top-level attribute of
// every resource and data source schema is documented in the Schema section
// of its docs page.
func TestDocsCoverAllAttributes(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, entry := range docsEntries(t) {
		t.Run(entry.kind+"/"+entry.typeName, func(t *testing.T) {
			t.Parallel()

			documented := documentedAttributes(t, entry.page, readPage(t, entry.page))

			for _, name := range entry.names {
				if !documented[name] {
					t.Errorf("%s (%s): attribute %q is in the %s schema but not documented in its Schema section",
						entry.page, entry.typeName, name, entry.kind)
				}
			}
		})
	}
}

// TestDocsDefaultsMatchSchema pins schema-default claims: whenever an
// attribute description claims a backticked default ("Defaults to `X`") and
// the schema carries a static string default, the claimed value must equal
// the schema default.
func TestDocsDefaultsMatchSchema(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, entry := range docsEntries(t) {
		t.Run(entry.kind+"/"+entry.typeName, func(t *testing.T) {
			t.Parallel()

			for _, name := range entry.names {
				claimed, hasClaim := defaultsClaim(entry.descriptions[name])
				if !hasClaim {
					continue
				}

				static, hasDefault := entry.staticDefaults[name]
				if !hasDefault {
					continue
				}

				if claimed != static {
					t.Errorf("%s (%s): attribute %q description claims default %q, but the schema default is %q",
						entry.page, entry.typeName, name, claimed, static)
				}
			}
		})
	}
}

// docsEntries walks the provider schema and returns one entry per resource
// and data source, with the docs page path and the schema facts each test
// needs.
func docsEntries(t *testing.T) []docsEntry {
	t.Helper()

	prov := limaProvider.New(nil, "docgen")
	ctx := context.Background()

	constructors := prov.Resources(ctx)
	dataSourceConstructors := prov.DataSources(ctx)

	entries := make([]docsEntry, 0, len(constructors)+len(dataSourceConstructors))

	for _, constructor := range constructors {
		res := constructor()

		var metaResp resource.MetadataResponse
		res.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: providerTypeName}, &metaResp)

		var schemaResp resource.SchemaResponse
		res.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

		entries = append(entries, resourceDocsEntry(ctx, metaResp.TypeName, schemaResp.Schema))
	}

	for _, constructor := range dataSourceConstructors {
		src := constructor()

		var metaResp datasource.MetadataResponse
		src.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: providerTypeName}, &metaResp)

		var schemaResp datasource.SchemaResponse
		src.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)

		entries = append(entries, dataSourceDocsEntry(metaResp.TypeName, schemaResp.Schema))
	}

	return entries
}

// resourceDocsEntry builds the docs entry for a resource schema: the page
// path, the sorted attribute names, the descriptions, and the evaluated
// static string defaults.
func resourceDocsEntry(ctx context.Context, typeName string, sch schema.Schema) docsEntry {
	descriptions := make(map[string]string, len(sch.Attributes))
	staticDefaults := make(map[string]string)

	for name, attr := range sch.Attributes {
		descriptions[name] = attr.GetDescription()

		strAttr, isString := attr.(schema.StringAttribute)
		if isString && strAttr.Default != nil {
			staticDefaults[name] = evaluatedStringDefault(ctx, strAttr.Default)
		}
	}

	return docsEntry{
		kind:           "resource",
		typeName:       typeName,
		page:           docsPagePath(resourcesDir, typeName),
		names:          sortedAttributeNames(sch.Attributes),
		attributes:     sch.Attributes,
		descriptions:   descriptions,
		staticDefaults: staticDefaults,
	}
}

// dataSourceDocsEntry builds the docs entry for a data source schema. Data
// source attributes are read-only by definition and carry no schema
// defaults, so the entry has no attributes map and no static defaults.
func dataSourceDocsEntry(typeName string, sch dataSourceSchema.Schema) docsEntry {
	descriptions := make(map[string]string, len(sch.Attributes))

	for name, attr := range sch.Attributes {
		descriptions[name] = attr.GetDescription()
	}

	return docsEntry{
		kind:           "data source",
		typeName:       typeName,
		page:           docsPagePath(dataSourcesDir, typeName),
		names:          sortedAttributeNames(sch.Attributes),
		attributes:     nil,
		descriptions:   descriptions,
		staticDefaults: map[string]string{},
	}
}

// evaluatedStringDefault evaluates a string attribute default and returns its
// value. The provider schemas only use stringdefault.StaticString, so the
// evaluated value is the static default the docs claim must match.
func evaluatedStringDefault(ctx context.Context, def defaults.String) string {
	var resp defaults.StringResponse
	def.DefaultString(ctx, defaults.StringRequest{}, &resp)

	return resp.PlanValue.ValueString()
}

// sortedAttributeNames returns the attribute names of a schema sorted.
func sortedAttributeNames[T any](attributes map[string]T) []string {
	names := make([]string, 0, len(attributes))

	for name := range attributes {
		names = append(names, name)
	}

	slices.Sort(names)

	return names
}

// docsPagePath returns the docs page path for a type name under the docs
// tree: <dir>/<type name without the provider prefix>.md, mirroring the
// generator's page naming.
func docsPagePath(dir, typeName string) string {
	name := strings.TrimPrefix(typeName, limaPrefix)

	return filepath.Join(docsTreeDir, dir, name+".md")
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

// mutabilityRows parses the ## Mutability table of a docs page into ordered
// rows, failing the test when the page has no section or a malformed row.
func mutabilityRows(t *testing.T, page, content string) []docsRow {
	t.Helper()

	index := strings.Index(content, mutabilityHeading)
	if index < 0 {
		t.Fatalf("%s: page has no %s section", page, mutabilityHeading)
	}

	rows := make([]docsRow, 0)

	for line := range strings.SplitSeq(content[index:], "\n") {
		if !strings.HasPrefix(line, tableRowPrefix) {
			continue
		}

		cells := strings.Split(line, "|")
		if len(cells) != mutabilityTableCells {
			t.Fatalf("%s: malformed mutability table row %q", page, line)
		}

		attribute := strings.TrimSpace(cells[1])
		label := strings.TrimSpace(cells[2])

		if isTableHeader(attribute, label) || attribute == tableSeparatorCell {
			continue
		}

		rows = append(rows, docsRow{attribute: attribute, label: label})
	}

	return rows
}

// isTableHeader reports whether a parsed cell pair is the table header row.
func isTableHeader(attribute, label string) bool {
	return attribute == tableHeaderAttribute && label == tableHeaderLabel
}

// expectedRows returns the mutability label each schema attribute of the
// entry must carry in its docs table: the classifier output for resources,
// the read-only label for data sources.
func expectedRows(entry docsEntry) map[string]string {
	want := make(map[string]string, len(entry.names))

	for _, name := range entry.names {
		if entry.kind == "resource" {
			want[name] = string(limaProvider.ClassifyResourceAttribute(entry.attributes[name]))

			continue
		}

		want[name] = string(limaProvider.ClassifyDataSourceAttribute())
	}

	return want
}

// assertRowsSorted checks the docs table rows are sorted by attribute name.
func assertRowsSorted(t *testing.T, entry docsEntry, rows []docsRow) {
	t.Helper()

	names := make([]string, 0, len(rows))

	for _, row := range rows {
		names = append(names, row.attribute)
	}

	sorted := slices.Clone(names)
	slices.Sort(sorted)

	if !slices.Equal(names, sorted) {
		t.Errorf("%s (%s): mutability rows are not sorted by attribute name: %v",
			entry.page, entry.typeName, names)
	}
}

// assertRowsMatchSchema checks every schema attribute has a row with the
// expected label, and that no extra or duplicate rows exist.
func assertRowsMatchSchema(t *testing.T, entry docsEntry, rows []docsRow, want map[string]string) {
	t.Helper()

	seen := make(map[string]bool, len(rows))

	for _, row := range rows {
		label, found := want[row.attribute]
		if !found {
			t.Errorf("%s (%s): unexpected mutability row: attribute %q is not in the %s schema",
				entry.page, entry.typeName, row.attribute, entry.kind)

			continue
		}

		if seen[row.attribute] {
			t.Errorf("%s (%s): duplicate mutability row for attribute %q",
				entry.page, entry.typeName, row.attribute)

			continue
		}

		seen[row.attribute] = true

		if row.label != label {
			t.Errorf("%s (%s): attribute %q has mutability label %q, want %q",
				entry.page, entry.typeName, row.attribute, row.label, label)
		}
	}

	for _, name := range entry.names {
		if !seen[name] {
			t.Errorf("%s (%s): missing mutability row for attribute %q (want label %q)",
				entry.page, entry.typeName, name, want[name])
		}
	}
}

// documentedAttributes returns the top-level attribute names documented in
// the Schema section of a docs page: the bullet entries between the Schema
// heading and the first nested-schema subsection.
func documentedAttributes(t *testing.T, page, content string) map[string]bool {
	t.Helper()

	index := strings.Index(content, schemaHeading)
	if index < 0 {
		t.Fatalf("%s: page has no %s section", page, schemaHeading)
	}

	section := content[index:]
	if end := strings.Index(section, nestedSchemaHeading); end >= 0 {
		section = section[:end]
	}

	documented := make(map[string]bool)

	for line := range strings.SplitSeq(section, "\n") {
		name, ok := documentedAttributeLine(line)
		if ok {
			documented[name] = true
		}
	}

	return documented
}

// documentedAttributeLine extracts the attribute name from a Schema-section
// bullet of the form "- `name` (Type) description".
func documentedAttributeLine(line string) (string, bool) {
	if !strings.HasPrefix(line, bulletPrefix) {
		return "", false
	}

	rest, _, hasType := strings.Cut(strings.TrimPrefix(line, bulletPrefix), typeSuffix)
	if !hasType {
		return "", false
	}

	return rest, true
}

// defaultsClaim extracts the backticked value X of a "Defaults to `X`" claim
// from an attribute description.
func defaultsClaim(description string) (string, bool) {
	_, rest, hasPrefix := strings.Cut(description, defaultsClaimPrefix)
	if !hasPrefix {
		return "", false
	}

	value, _, hasValue := strings.Cut(rest, "`")
	if !hasValue {
		return "", false
	}

	return value, true
}
