package provider_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// templateInfo builds a catalogue entry for classification/listing tests.
func templateInfo(name string) domain.TemplateInfo {
	return domain.TemplateInfo{Name: name, Location: "/templates/" + name + ".yaml"}
}

// ── Moving-target classification ─────────────────────────────────────────────

// movingTargetCase is one case of the moving-target classification table.
type movingTargetCase struct {
	name      string
	catalogue []domain.TemplateInfo
	want      []string
}

func TestMovingTargetNames(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	tests := []movingTargetCase{
		{
			name:      "bare with versioned sibling",
			catalogue: []domain.TemplateInfo{templateInfo(variantUbuntu), templateInfo("ubuntu-24.04")},
			want:      []string{variantUbuntu},
		},
		{
			name:      "bare without siblings",
			catalogue: []domain.TemplateInfo{templateInfo("docker")},
			want:      nil,
		},
		{
			name:      "internal sibling does not count",
			catalogue: []domain.TemplateInfo{templateInfo(variantUbuntu), templateInfo("_images/ubuntu-24.04")},
			want:      nil,
		},
		{
			name: "slash names match greedily across the path",
			catalogue: []domain.TemplateInfo{
				templateInfo("experimental/almalinux-kitten"),
				templateInfo("experimental/almalinux-kitten-10"),
			},
			want: []string{"experimental/almalinux-kitten"},
		},
		{
			name: "multi-digit sibling",
			catalogue: []domain.TemplateInfo{
				templateInfo("centos-stream"), templateInfo("centos-stream-9"), templateInfo("centos-stream-10"),
			},
			want: []string{"centos-stream"},
		},
		{
			name:      "internal names are never flagged",
			catalogue: []domain.TemplateInfo{templateInfo("_images/ubuntu"), templateInfo("_default/mounts")},
			want:      nil,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := limaProvider.MovingTargetNames(testCase.catalogue)

			gotNames := make([]string, 0, len(got))
			for name := range got {
				gotNames = append(gotNames, name)
			}

			slices.Sort(gotNames)

			if !slices.Equal(gotNames, testCase.want) {
				t.Errorf("MovingTargetNames() = %v, want %v", gotNames, testCase.want)
			}
		})
	}
}

func TestVersionedSiblings(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	catalogue := []domain.TemplateInfo{
		templateInfo(variantUbuntu),
		templateInfo("ubuntu-24.04"),
		templateInfo("ubuntu-22.04"),
		templateInfo("_images/ubuntu-20.04"),
		templateInfo("docker"),
	}

	got := limaProvider.VersionedSiblings(variantUbuntu, catalogue)
	want := []string{"ubuntu-24.04", "ubuntu-22.04"}

	if !slices.Equal(got, want) {
		t.Errorf("VersionedSiblings(ubuntu) = %v, want %v", got, want)
	}

	got = limaProvider.VersionedSiblings("docker", catalogue)
	if len(got) != 0 {
		t.Errorf("VersionedSiblings(docker) = %v, want empty", got)
	}
}

// ── lima_templates data source ───────────────────────────────────────────────

type templateCatalogEntry struct {
	Name         string `tfsdk:"name"`
	Location     string `tfsdk:"location"`
	MovingTarget bool   `tfsdk:"moving_target"`
}

type templatesOutputModelForTest struct {
	NamePrefix      types.String           `tfsdk:"name_prefix"`
	IncludeInternal types.Bool             `tfsdk:"include_internal"`
	Templates       []templateCatalogEntry `tfsdk:"templates"`
	Count           int                    `tfsdk:"total_count"`
	Host            types.String           `tfsdk:"host"`
}

func readTemplates(t *testing.T, dataSource datasource.DataSource, attrs map[string]any) templatesOutputModelForTest {
	t.Helper()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), dataSourceReadRequest(t, dataSource, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Read() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model templatesOutputModelForTest
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	return model
}

func TestTemplatesDataSourceRead(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	info := baseHostInfo()
	info.Templates = []domain.TemplateInfo{
		templateInfo(variantUbuntu),
		templateInfo("ubuntu-24.04"),
		templateInfo("_images/ubuntu-20.04"),
		templateInfo("docker"),
	}

	svc := newFakeHostService(info)
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, newHostClient(svc))

	model := readTemplates(t, dataSource, nil)

	if model.Count != 3 {
		t.Errorf("total_count = %d, want 3 (internal hidden)", model.Count)
	}

	byName := make(map[string]templateCatalogEntry, len(model.Templates))
	for _, entry := range model.Templates {
		byName[entry.Name] = entry
	}

	if !byName[variantUbuntu].MovingTarget {
		t.Error("ubuntu should be a moving target (public sibling ubuntu-24.04)")
	}

	if byName["ubuntu-24.04"].MovingTarget {
		t.Error("ubuntu-24.04 should not be a moving target (versioned names are pinned)")
	}

	if byName["docker"].MovingTarget {
		t.Error("docker should not be a moving target (no siblings)")
	}

	if _, ok := byName["_images/ubuntu-20.04"]; ok {
		t.Error("internal template should be hidden by default")
	}

	if byName[variantUbuntu].Location != "/templates/ubuntu.yaml" {
		t.Errorf("ubuntu location = %q, want %q", byName[variantUbuntu].Location, "/templates/ubuntu.yaml")
	}

	assertTemplatesNullInputEcho(t, model)
}

// assertTemplatesNullInputEcho asserts the data source echoed null inputs
// back as null — state mirrors configuration.
func assertTemplatesNullInputEcho(t *testing.T, model templatesOutputModelForTest) {
	t.Helper()

	if !model.NamePrefix.IsNull() || !model.IncludeInternal.IsNull() || !model.Host.IsNull() {
		t.Errorf("input echo = prefix %v, include_internal %v, host %v; want all null",
			model.NamePrefix, model.IncludeInternal, model.Host)
	}
}

func TestTemplatesDataSourceNamePrefix(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	info := baseHostInfo()
	info.Templates = []domain.TemplateInfo{
		templateInfo(variantUbuntu),
		templateInfo("ubuntu-24.04"),
		templateInfo("debian"),
		templateInfo("debian-12"),
	}

	svc := newFakeHostService(info)
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, newHostClient(svc))

	model := readTemplates(t, dataSource, map[string]any{attrNamePrefix: variantUbuntu})

	if model.Count != 2 {
		t.Errorf("total_count = %d, want 2 (ubuntu prefix)", model.Count)
	}

	for _, entry := range model.Templates {
		if !strings.HasPrefix(entry.Name, variantUbuntu) {
			t.Errorf("template %q does not match prefix ubuntu", entry.Name)
		}
	}

	if model.NamePrefix.ValueString() != variantUbuntu {
		t.Errorf("name_prefix echo = %q, want %q", model.NamePrefix.ValueString(), variantUbuntu)
	}
}

func TestTemplatesDataSourceIncludeInternal(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	info := baseHostInfo()
	info.Templates = []domain.TemplateInfo{
		templateInfo(variantUbuntu),
		templateInfo("_images/ubuntu-24.04"),
	}

	svc := newFakeHostService(info)
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, newHostClient(svc))

	// A null include_internal behaves as false: the internal template is
	// hidden, and since its only versioned sibling is internal, ubuntu is
	// NOT a moving target.
	model := readTemplates(t, dataSource, nil)

	if model.Count != 1 {
		t.Errorf("total_count = %d, want 1 (internal hidden by default)", model.Count)
	}

	if model.Templates[0].Name != variantUbuntu {
		t.Errorf("template = %q, want ubuntu", model.Templates[0].Name)
	}

	if model.Templates[0].MovingTarget {
		t.Error("ubuntu should not be a moving target when its only sibling is internal")
	}

	// include_internal=true surfaces the internal template.
	model = readTemplates(t, dataSource, map[string]any{attrIncludeInternal: true})
	if model.Count != 2 {
		t.Errorf("total_count = %d, want 2 (internal included)", model.Count)
	}
}

func TestTemplatesDataSourceReadError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeHostService(baseHostInfo())
	svc.infoErr = errFakeOp
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, newHostClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), dataSourceReadRequest(t, dataSource, nil), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic when Info fails, got none")
	}
}

func TestTemplatesDataSourceReadDecodeError(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, newHostClient(newFakeHostService(baseHostInfo())))

	assertDataSourceDecodeError(t, dataSource)
}

func TestTemplatesDataSourceReadNoService(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(), dataSourceReadRequest(t, dataSource, nil), resp)

	if !resp.Diagnostics.HasError() {
		t.Error("Read() expected error diagnostic without service, got none")
	}
}

func TestTemplatesDataSourceInvalidHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	svc := newFakeHostService(baseHostInfo())
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, newHostClient(svc))

	resp := emptyDataSourceResponse(t, dataSource)
	dataSource.Read(context.Background(),
		dataSourceReadRequest(t, dataSource, map[string]any{attrHost: unknownHost}), resp)

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("Read() diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}
}

func TestTemplatesDataSourceRemoteHost(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	remoteInfo := baseHostInfo()
	remoteInfo.Templates = []domain.TemplateInfo{
		templateInfo("fedora"),
		templateInfo("fedora-41"),
	}

	client := newHostClientWithRemote(
		newFakeHostService(baseHostInfo()),
		newFakeHostService(remoteInfo),
		hostNameCI,
	)
	prov := limaProvider.New(nil, "0.1.0")
	dataSource := prov.DataSources(context.Background())[5]()
	configureDataSource(t, dataSource, client)

	model := readTemplates(t, dataSource, map[string]any{attrHost: hostNameCI})

	if model.Count != 2 {
		t.Errorf("total_count = %d, want 2 (remote catalogue)", model.Count)
	}

	if model.Templates[0].Name != "fedora" || !model.Templates[0].MovingTarget {
		t.Errorf("first template = %+v, want fedora as a moving target", model.Templates[0])
	}

	if model.Host.ValueString() != hostNameCI {
		t.Errorf("host = %q, want %q", model.Host.ValueString(), hostNameCI)
	}
}
