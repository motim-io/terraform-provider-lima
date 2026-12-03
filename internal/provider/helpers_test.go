package provider_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// planValue builds a tftypes.Value for the given attribute map against the
// resource schema. Every attribute not present in attrs is null.
func planValue(t *testing.T, r resource.Resource, attrs map[string]any) (*schema.Schema, tftypes.Value) {
	t.Helper()

	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	sch := schemaResp.Schema
	tfType := sch.Type().TerraformType(ctx)

	raw := make(map[string]any, len(attrs)+8)
	for name := range sch.Attributes {
		raw[name] = nil
	}

	for k, v := range attrs {
		raw[k] = v
	}

	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("marshal plan JSON: %v", err)
	}

	value, err := tftypes.ValueFromJSON(data, tfType)
	if err != nil {
		t.Fatalf("parse plan value: %v", err)
	}

	return &sch, value
}

// schemaTypeOf builds the tfType for the resource schema.
func schemaTypeOf(t *testing.T, r resource.Resource) (tftypes.Type, *schema.Schema) {
	t.Helper()

	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	sch := schemaResp.Schema

	return sch.Type().TerraformType(ctx), &sch
}

// stateWith builds a tfsdk.State from the given attributes.
func stateWith(t *testing.T, r resource.Resource, attrs map[string]any) tfsdk.State {
	t.Helper()

	sch, value := planValue(t, r, attrs)

	return tfsdk.State{Schema: *sch, Raw: value}
}

// nullState builds an empty (all-null) tfsdk.State for the resource.
func nullState(t *testing.T, r resource.Resource) (tfsdk.State, tftypes.Type) {
	t.Helper()

	tfType, sch := schemaTypeOf(t, r)

	return tfsdk.State{Schema: *sch, Raw: tftypes.NewValue(tfType, nil)}, tfType
}

// createRequest builds a CreateRequest with the given plan attributes.
func createRequest(t *testing.T, r resource.Resource, attrs map[string]any) resource.CreateRequest {
	t.Helper()

	sch, value := planValue(t, r, attrs)

	return resource.CreateRequest{Plan: tfsdk.Plan{Raw: value, Schema: *sch}}
}

// createResponse builds an empty CreateResponse the resource can Set state into.
func createResponse(t *testing.T, r resource.Resource) *resource.CreateResponse {
	t.Helper()

	state, _ := nullState(t, r)

	return &resource.CreateResponse{State: state}
}

// readRequest builds a ReadRequest with the given state attributes.
func readRequest(t *testing.T, r resource.Resource, attrs map[string]any) resource.ReadRequest {
	t.Helper()

	return resource.ReadRequest{State: stateWith(t, r, attrs)}
}

// readResponse builds a ReadResponse with the given state attributes.
func readResponse(t *testing.T, r resource.Resource, attrs map[string]any) *resource.ReadResponse {
	t.Helper()

	return &resource.ReadResponse{State: stateWith(t, r, attrs)}
}

// updateRequest builds an UpdateRequest with the given plan and state attributes.
func updateRequest(t *testing.T, r resource.Resource, planAttrs, stateAttrs map[string]any) resource.UpdateRequest {
	t.Helper()

	planSch, planValue := planValue(t, r, planAttrs)
	state := stateWith(t, r, stateAttrs)

	return resource.UpdateRequest{
		Plan:  tfsdk.Plan{Raw: planValue, Schema: *planSch},
		State: state,
	}
}

// updateResponse builds an empty UpdateResponse the resource can Set state into.
func updateResponse(t *testing.T, r resource.Resource) *resource.UpdateResponse {
	t.Helper()

	state, _ := nullState(t, r)

	return &resource.UpdateResponse{State: state}
}

// deleteRequest builds a DeleteRequest with the given state attributes.
func deleteRequest(t *testing.T, r resource.Resource, attrs map[string]any) resource.DeleteRequest {
	t.Helper()

	return resource.DeleteRequest{State: stateWith(t, r, attrs)}
}

// deleteResponse builds an empty DeleteResponse.
func deleteResponse(t *testing.T, r resource.Resource) *resource.DeleteResponse {
	t.Helper()

	state, _ := nullState(t, r)

	return &resource.DeleteResponse{State: state}
}

// importResponse builds an empty ImportStateResponse with the resource schema.
func importResponse(t *testing.T, r resource.Resource) *resource.ImportStateResponse {
	t.Helper()

	state, _ := nullState(t, r)

	return &resource.ImportStateResponse{State: state}
}

// configureResource drives r's Configure method with a Client built from the given services.
func configureResource(t *testing.T, r resource.Resource, client *limaProvider.Client) {
	t.Helper()

	resp := &resource.ConfigureResponse{}
	r.(resource.ResourceWithConfigure).Configure(context.Background(), resource.ConfigureRequest{ProviderData: client}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}
}

// ── data source helpers ─────────────────────────────────────────────────────

// emptyDataSourceResponse builds a ReadResponse with an all-null state.
func emptyDataSourceResponse(t *testing.T, d datasource.DataSource) *datasource.ReadResponse {
	t.Helper()

	ctx := context.Background()

	var schemaResp datasource.SchemaResponse
	d.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)

	sch := schemaResp.Schema
	tfType := sch.Type().TerraformType(ctx)

	state := tfsdk.State{Schema: sch, Raw: tftypes.NewValue(tfType, nil)}

	return &datasource.ReadResponse{State: state}
}

// configureDataSource drives d's Configure method with the given client.
func configureDataSource(t *testing.T, d datasource.DataSource, client *limaProvider.Client) {
	t.Helper()

	resp := &datasource.ConfigureResponse{}
	d.(datasource.DataSourceWithConfigure).Configure(context.Background(), datasource.ConfigureRequest{ProviderData: client}, resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}
}
