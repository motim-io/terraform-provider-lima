package provider_test

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// diagsContainInvalidHost reports whether any diagnostic summary contains
// the Invalid Host fragment.
func diagsContainInvalidHost(diags diag.Diagnostics) bool {
	for _, di := range diags {
		if strings.Contains(di.Summary(), "Invalid Host") {
			return true
		}
	}

	return false
}

// assertDiagDetail asserts some diagnostic's detail contains the fragment.
func assertDiagDetail(t *testing.T, diags diag.Diagnostics, fragment string) {
	t.Helper()

	for _, di := range diags {
		if strings.Contains(di.Detail(), fragment) {
			return
		}
	}

	t.Errorf("diagnostics = %v, want a detail containing %q", diags, fragment)
}

// assertDiagSummary asserts that diags contain a diagnostic with the given
// severity and summary.
func assertDiagSummary(t *testing.T, diags diag.Diagnostics, severity diag.Severity, summary string) {
	t.Helper()

	for _, di := range diags {
		if di.Severity() == severity && di.Summary() == summary {
			return
		}
	}

	t.Errorf("diagnostics = %v, want a %s diagnostic with summary %q", diags, severity, summary)
}

// importRemoteState drives ImportState on res with the given import ID and
// fails the test on any diagnostic, returning the response for state
// decoding.
func importRemoteState(t *testing.T, res resource.Resource, importID string) *resource.ImportStateResponse {
	t.Helper()

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importID}, resp)

	for _, di := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", di.Summary(), di.Detail())
	}

	return resp
}

// importRemoteModel drives ImportState on res with the given import ID and
// hands the decoded response state model to check.
func importRemoteModel[T any](t *testing.T, res resource.Resource, importID string, check func(T)) {
	t.Helper()

	resp := importRemoteState(t, res, importID)

	var model T
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	check(model)
}

// createModel runs Create with attrs, fails on diagnostics, and hands the
// decoded state model to check.
func createModel[T any](t *testing.T, res resource.Resource, attrs map[string]any, check func(T)) {
	t.Helper()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, di := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", di.Summary(), di.Detail())
	}

	var model T
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	check(model)
}

// assertCreateUnknownHost runs Create with attrs and asserts the resource
// reports an Invalid Host error diagnostic.
func assertCreateUnknownHost(t *testing.T, res resource.Resource, attrs map[string]any) {
	t.Helper()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("Create() with unknown host expected error diagnostic, got none")
	}

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}

	assertDiagDetail(t, resp.Diagnostics, "terraform state rm")
}

// assertImportInvalid runs ImportState with importID and asserts an error
// diagnostic.
func assertImportInvalid(t *testing.T, res resource.Resource, importID string) {
	t.Helper()

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importID}, resp)

	if !resp.Diagnostics.HasError() {
		t.Error("ImportState() expected error diagnostic for invalid ID, got none")
	}
}

// assertReadUnknownHost reads with state attrs and asserts the resource
// reports an Invalid Host diagnostic.
func assertReadUnknownHost(t *testing.T, res resource.Resource, attrs map[string]any) {
	t.Helper()

	resp := readResponse(t, res, attrs)
	res.Read(context.Background(), readRequest(t, res, attrs), resp)

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("Read() diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}

	assertDiagDetail(t, resp.Diagnostics, "terraform state rm")
}

// assertUpdateUnknownHost updates with the given plan and state attrs and
// asserts the resource reports an Invalid Host diagnostic.
func assertUpdateUnknownHost(t *testing.T, res resource.Resource, planAttrs, stateAttrs map[string]any) {
	t.Helper()

	resp := updateResponse(t, res)
	res.Update(context.Background(), updateRequest(t, res, planAttrs, stateAttrs), resp)

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("Update() diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}

	assertDiagDetail(t, resp.Diagnostics, "terraform state rm")
}

// assertDeleteUnknownHost deletes with state attrs and asserts the resource
// reports an Invalid Host diagnostic.
func assertDeleteUnknownHost(t *testing.T, res resource.Resource, attrs map[string]any) {
	t.Helper()

	resp := deleteResponse(t, res)
	res.Delete(context.Background(), deleteRequest(t, res, attrs), resp)

	if !diagsContainInvalidHost(resp.Diagnostics) {
		t.Errorf("Delete() diagnostics = %v, want an Invalid Host diagnostic", resp.Diagnostics)
	}

	assertDiagDetail(t, resp.Diagnostics, "terraform state rm")
}

// schemaAttrNames returns the attribute names of a schema's Attributes map.
func schemaAttrNames[V any](attrs map[string]V) []string {
	names := make([]string, 0, len(attrs))
	for name := range attrs {
		names = append(names, name)
	}

	return names
}

// schemaValue builds a tftypes.Value for the given attribute map against
// tfType. Every attribute name not present in attrs is null.
func schemaValue(t *testing.T, tfType tftypes.Type, attrNames []string, attrs map[string]any) tftypes.Value {
	t.Helper()

	raw := make(map[string]any, len(attrs)+8)
	for _, name := range attrNames {
		raw[name] = nil
	}

	maps.Copy(raw, attrs)

	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal schema JSON: %v", err)
	}

	value, err := tftypes.ValueFromJSONWithOpts(data, tfType, tftypes.ValueFromJSONOpts{})
	if err != nil {
		t.Fatalf("parse schema value: %v", err)
	}

	return value
}

// planValue builds a tftypes.Value for the given attribute map against the
// resource schema. Every attribute not present in attrs is null.
func planValue(t *testing.T, res resource.Resource, attrs map[string]any) tftypes.Value {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	return schemaValue(t, schemaResp.Schema.Type().TerraformType(context.Background()),
		schemaAttrNames(schemaResp.Schema.Attributes), attrs)
}

// stateWith builds a tfsdk.State from the given attributes.
func stateWith(t *testing.T, res resource.Resource, attrs map[string]any) tfsdk.State {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	return tfsdk.State{Schema: schemaResp.Schema, Raw: planValue(t, res, attrs)}
}

// nullState builds an all-null tfsdk.State for the resource.
func nullState(t *testing.T, res resource.Resource) tfsdk.State {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	tfType := schemaResp.Schema.Type().TerraformType(context.Background())

	return tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)}
}

// nullPlan builds an all-null tfsdk.Plan for the resource (destroy plans).
func nullPlan(t *testing.T, res resource.Resource) tfsdk.Plan {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	tfType := schemaResp.Schema.Type().TerraformType(context.Background())

	return tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(tfType, nil)}
}

// tfsdkPlan builds a valid Plan value for the resource.
func tfsdkPlan(t *testing.T, res resource.Resource, attrs map[string]any) tfsdk.Plan {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	return tfsdk.Plan{Raw: planValue(t, res, attrs), Schema: schemaResp.Schema}
}

// malformedPlan builds a Plan value that cannot be decoded into the model.
func malformedPlan(t *testing.T, res resource.Resource) tfsdk.Plan {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	raw := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)

	return tfsdk.Plan{Schema: schemaResp.Schema, Raw: raw}
}

// malformedState builds a State value that cannot be decoded into the model.
func malformedState(t *testing.T, res resource.Resource) tfsdk.State {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	raw := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)

	return tfsdk.State{Schema: schemaResp.Schema, Raw: raw}
}

// malformedConfig builds a Config value that cannot be decoded into the model.
func malformedConfig(t *testing.T, res resource.Resource) tfsdk.Config {
	t.Helper()

	var schemaResp resource.SchemaResponse
	res.Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)

	raw := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)

	return tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}
}

// createRequest builds a CreateRequest with the given plan attributes.
func createRequest(t *testing.T, res resource.Resource, attrs map[string]any) resource.CreateRequest {
	t.Helper()

	return resource.CreateRequest{Plan: tfsdkPlan(t, res, attrs)}
}

// createResponse builds an empty CreateResponse the resource can Set state into.
func createResponse(t *testing.T, res resource.Resource) *resource.CreateResponse {
	t.Helper()

	return &resource.CreateResponse{State: nullState(t, res)}
}

// readRequest builds a ReadRequest with the given state attributes.
func readRequest(t *testing.T, res resource.Resource, attrs map[string]any) resource.ReadRequest {
	t.Helper()

	return resource.ReadRequest{State: stateWith(t, res, attrs)}
}

// readResponse builds a ReadResponse with the given state attributes.
func readResponse(t *testing.T, res resource.Resource, attrs map[string]any) *resource.ReadResponse {
	t.Helper()

	return &resource.ReadResponse{State: stateWith(t, res, attrs)}
}

// updateRequest builds an UpdateRequest with the given plan and state attributes.
func updateRequest(t *testing.T, res resource.Resource, planAttrs, stateAttrs map[string]any) resource.UpdateRequest {
	t.Helper()

	return resource.UpdateRequest{
		Plan:  tfsdkPlan(t, res, planAttrs),
		State: stateWith(t, res, stateAttrs),
	}
}

// updateResponse builds an empty UpdateResponse the resource can Set state into.
func updateResponse(t *testing.T, res resource.Resource) *resource.UpdateResponse {
	t.Helper()

	return &resource.UpdateResponse{State: nullState(t, res)}
}

// deleteRequest builds a DeleteRequest with the given state attributes.
func deleteRequest(t *testing.T, res resource.Resource, attrs map[string]any) resource.DeleteRequest {
	t.Helper()

	return resource.DeleteRequest{State: stateWith(t, res, attrs)}
}

// deleteResponse builds an empty DeleteResponse.
func deleteResponse(t *testing.T, res resource.Resource) *resource.DeleteResponse {
	t.Helper()

	return &resource.DeleteResponse{State: nullState(t, res)}
}

// importResponse builds an empty ImportStateResponse with the resource schema.
func importResponse(t *testing.T, res resource.Resource) *resource.ImportStateResponse {
	t.Helper()

	return &resource.ImportStateResponse{State: nullState(t, res)}
}

// configureResource drives res's Configure method with the given services.
func configureResource(t *testing.T, res resource.Resource, client *limaProvider.Client) {
	t.Helper()

	withConfigure, ok := res.(resource.ResourceWithConfigure)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithConfigure (%T)", res)
	}

	resp := &resource.ConfigureResponse{}
	withConfigure.Configure(context.Background(), resource.ConfigureRequest{ProviderData: client}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}
}

// ── data source helpers ─────────────────────────────────────────────────────

// emptyDataSourceResponse builds a ReadResponse with an all-null state.
func emptyDataSourceResponse(t *testing.T, dataSource datasource.DataSource) *datasource.ReadResponse {
	t.Helper()

	ctx := context.Background()

	var schemaResp datasource.SchemaResponse
	dataSource.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)

	sch := schemaResp.Schema
	tfType := sch.Type().TerraformType(ctx)

	state := tfsdk.State{Schema: sch, Raw: tftypes.NewValue(tfType, nil)}

	return &datasource.ReadResponse{State: state}
}

// configureDataSource drives ds's Configure method with the given client.
func configureDataSource(t *testing.T, dataSource datasource.DataSource, client *limaProvider.Client) {
	t.Helper()

	withConfigure, ok := dataSource.(datasource.DataSourceWithConfigure)
	if !ok {
		t.Fatalf("data source does not implement DataSourceWithConfigure (%T)", dataSource)
	}

	resp := &datasource.ConfigureResponse{}
	withConfigure.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: client}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}
}

// dataSourceConfig builds a tfsdk.Config for the data source from attrs;
// every attribute not present in attrs is null.
func dataSourceConfig(t *testing.T, dataSource datasource.DataSource, attrs map[string]any) tfsdk.Config {
	t.Helper()

	var schemaResp datasource.SchemaResponse
	dataSource.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

	tfType := schemaResp.Schema.Type().TerraformType(context.Background())

	return tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    schemaValue(t, tfType, schemaAttrNames(schemaResp.Schema.Attributes), attrs),
	}
}

// dataSourceReadRequest builds a ReadRequest whose config carries attrs.
func dataSourceReadRequest(
	t *testing.T, dataSource datasource.DataSource, attrs map[string]any,
) datasource.ReadRequest {
	t.Helper()

	return datasource.ReadRequest{Config: dataSourceConfig(t, dataSource, attrs)}
}

// malformedDataSourceConfig builds a Config value that cannot be decoded
// into a data-source model.
func malformedDataSourceConfig(t *testing.T, dataSource datasource.DataSource) tfsdk.Config {
	t.Helper()

	var schemaResp datasource.SchemaResponse
	dataSource.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)

	raw := tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)

	return tfsdk.Config{Schema: schemaResp.Schema, Raw: raw}
}

// assertImportedState drives ImportState on res and asserts the imported ID
// and name via the decode callback, which extracts them from the response
// state. wantName is the name the import ID's name part must produce.
func assertImportedState(
	t *testing.T,
	res resource.Resource,
	importedID string,
	wantName string,
	decode func(t *testing.T, resp *resource.ImportStateResponse) (string, string),
) {
	t.Helper()

	resp := importResponse(t, res)

	withImport, ok := res.(resource.ResourceWithImportState)
	if !ok {
		t.Fatalf("resource does not implement ResourceWithImportState (%T)", res)
	}

	withImport.ImportState(context.Background(), resource.ImportStateRequest{ID: importedID}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	id, name := decode(t, resp)

	if id != importedID {
		t.Errorf("state id = %q, want %q", id, importedID)
	}

	if name != wantName {
		t.Errorf("state name = %q, want %q", name, wantName)
	}
}

// assertCreateSurvivesRefreshFailure runs Create with a failing List service
// (so the post-create refresh no-ops silently) and asserts that the plan-derived
// name survives. Shared by the three resources' create-after-refresh-failure tests.
func assertCreateSurvivesRefreshFailure(
	t *testing.T,
	res resource.Resource,
	attrs map[string]any,
	wantName string,
	nameOf func(t *testing.T, resp *resource.CreateResponse) string,
) {
	t.Helper()

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, attrs), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	if got := nameOf(t, resp); got != wantName {
		t.Errorf("state name = %q, want %q (plan values should survive refresh failure)", got, wantName)
	}
}
