package provider_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"

	"github.com/motim/terraform-provider-lima/internal/helpers"
	limaProvider "github.com/motim/terraform-provider-lima/internal/provider"
)

// namePrefixTest is a valid provider name_prefix used across these tests.
const namePrefixTest = "tf-"

// newPrefixProvider returns a provider whose factory accepts any configuration.
func newPrefixProvider() *limaProvider.Provider {
	return limaProvider.New(func(_ limaProvider.FactoryInput) (*limaProvider.Client, error) {
		return emptyClient(), nil
	}, "0.1.0")
}

// configureNamePrefix configures a fresh provider with the given name_prefix
// attribute and returns the response.
func configureNamePrefix(t *testing.T, prefix string) provider.ConfigureResponse {
	t.Helper()

	prov := newPrefixProvider()

	var resp provider.ConfigureResponse
	prov.Configure(context.Background(), configureRequestFor(t, prov, map[string]any{
		attrNamePrefix: prefix,
	}), &resp)

	return resp
}

// configureCapturingInput configures a provider whose factory records the
// FactoryInput, and returns that input plus the response.
func configureCapturingInput(
	t *testing.T, attrs map[string]any,
) (limaProvider.FactoryInput, provider.ConfigureResponse) {
	t.Helper()

	var gotInput limaProvider.FactoryInput

	prov := limaProvider.New(func(input limaProvider.FactoryInput) (*limaProvider.Client, error) {
		gotInput = input

		return emptyClient(), nil
	}, "0.1.0")

	var resp provider.ConfigureResponse
	prov.Configure(context.Background(), configureRequestFor(t, prov, attrs), &resp)

	return gotInput, resp
}

// TestNamePrefixValidation pins that Configure rejects a prefix that cannot
// become part of a real Lima instance name (characters that carry special
// meaning in <host>/<name> IDs and SSH targets) and accepts a valid one.
func TestNamePrefixValidation(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	for _, prefix := range []string{"tf/bad", "tf:bad", "tf bad"} {
		t.Run("rejects "+prefix, func(t *testing.T) {
			t.Parallel()

			resp := configureNamePrefix(t, prefix)
			if !resp.Diagnostics.HasError() {
				t.Errorf("expected an error diagnostic for prefix %q", prefix)
			}
		})
	}

	t.Run("valid prefix accepted", func(t *testing.T) {
		t.Parallel()

		resp := configureNamePrefix(t, namePrefixTest)
		for _, diag := range resp.Diagnostics {
			t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
		}
	})
}

// TestProviderConfigureNamePrefix pins that the resolved name_prefix (attribute
// winning over the TF_LIMA_NAME_PREFIX env fallback) reaches the service
// factory.
func TestProviderConfigureNamePrefix(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("attribute sets factory prefix", func(t *testing.T) {
		t.Parallel()

		gotInput, resp := configureCapturingInput(t, map[string]any{attrNamePrefix: namePrefixTest})

		for _, diag := range resp.Diagnostics {
			t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
		}

		if gotInput.NamePrefix != namePrefixTest {
			t.Errorf("factory NamePrefix = %q, want %q", gotInput.NamePrefix, namePrefixTest)
		}
	})

	t.Run("unset yields empty prefix", func(t *testing.T) {
		t.Parallel()

		gotInput, resp := configureCapturingInput(t, map[string]any{})

		for _, diag := range resp.Diagnostics {
			t.Fatalf("Configure() diagnostic: %s - %s", diag.Summary(), diag.Detail())
		}

		if gotInput.NamePrefix != "" {
			t.Errorf("factory NamePrefix = %q, want empty", gotInput.NamePrefix)
		}
	})
}

// createInstanceWithPrefix creates an instance through a provider configured
// with namePrefixTest and returns the fake service plus the recorded state
// model.
func createInstanceWithPrefix(t *testing.T) (*fakeInstanceService, limaProvider.InstanceModel) {
	t.Helper()

	svc := newFakeInstanceService()
	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	client := newInstanceClient(svc)
	client.NamePrefix = namePrefixTest

	configureResource(t, res, client)

	resp := createResponse(t, res)
	res.Create(context.Background(), createRequest(t, res, instanceAttrs(nil)), resp)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	return svc, model
}

// TestNamePrefixApplied pins F38: with a provider name_prefix, the instance is
// created under the prefixed (real) Lima name while the state records the
// logical name the user configured. Disk names are never prefixed.
func TestNamePrefixApplied(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	t.Run("instance name is prefixed", func(t *testing.T) {
		t.Parallel()

		svc, model := createInstanceWithPrefix(t)

		// The real Lima instance carries the prefix.
		if _, ok := svc.instances[namePrefixTest+instanceName]; !ok {
			t.Errorf("instance %q was not created; registered: %v", namePrefixTest+instanceName, instanceKeys(svc))
		}

		// The state records the logical name the user configured.
		if model.Name.ValueString() != instanceName {
			t.Errorf("state name = %q, want %q (logical)", model.Name.ValueString(), instanceName)
		}
	})

	t.Run("disk names are not prefixed", func(t *testing.T) {
		t.Parallel()

		svc := newFakeDiskService()
		res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[1]()

		client := newDiskClient(svc)
		client.NamePrefix = namePrefixTest

		configureResource(t, res, client)

		resp := createResponse(t, res)
		res.Create(context.Background(), createRequest(t, res, diskAttrs(nil)), resp)

		for _, diag := range resp.Diagnostics {
			t.Fatalf("Create() diagnostic: %s - %s", diag.Summary(), diag.Detail())
		}

		if svc.lastCreate == nil {
			t.Fatal("CreateDisk was not called")
		}

		if svc.lastCreate.name != diskName {
			t.Errorf("disk name = %q, want %q (disks are never prefixed)", svc.lastCreate.name, diskName)
		}
	})
}

// TestNamePrefixStrippedOnImport pins that an import ID is the real Lima name
// (prefix included) and the recorded `name` is the logical name with the prefix
// stripped, so it round-trips back to the same instance.
func TestNamePrefixStrippedOnImport(t *testing.T) {
	helpers.SkipTestUnit(t)
	t.Parallel()

	realName := namePrefixTest + instanceName

	inst := baseInstance()
	inst.Name = realName

	svc := newFakeInstanceService()
	svc.instances[realName] = inst

	res := limaProvider.New(nil, "0.1.0").Resources(context.Background())[0]()

	client := newInstanceClient(svc)
	client.NamePrefix = namePrefixTest

	configureResource(t, res, client)

	resp := runImport(t, res, hostNameLocal+"/"+realName)

	for _, diag := range resp.Diagnostics {
		t.Fatalf("ImportState() diagnostic: %s - %s", diag.Summary(), diag.Detail())
	}

	var model limaProvider.InstanceModel

	diags := resp.State.Get(context.Background(), &model)
	if diags.HasError() {
		t.Fatalf("state Get diagnostics: %v", diags)
	}

	if model.Name.ValueString() != instanceName {
		t.Errorf("imported name = %q, want %q (prefix stripped)", model.Name.ValueString(), instanceName)
	}
}

// instanceKeys lists the names a fake instance service has registered, for
// readable failure output.
func instanceKeys(svc *fakeInstanceService) []string {
	keys := make([]string, 0, len(svc.instances))

	for key := range svc.instances {
		keys = append(keys, key)
	}

	return keys
}
