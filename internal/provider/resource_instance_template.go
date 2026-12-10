package provider

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/motim/terraform-provider-lima/internal/domain"
	"github.com/motim/terraform-provider-lima/internal/helpers"
)

// ModifyPlan validates the planned template at plan time: a missing template
// is an error (fail fast before any apply), a moving target is a warning
// listing its pinned versioned siblings. Best-effort like the snapshot
// check: unreadable inputs skip validation — and when the host cannot be
// resolved or its info cannot be read, the skip is surfaced as a warning
// instead of passing silently.
func (r *instanceResource) ModifyPlan(
	ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse,
) {
	resp.Plan = req.Plan

	// A destroy plan removes the instance; there is no template to validate.
	if req.Plan.Raw.IsNull() {
		return
	}

	if r.client == nil {
		return
	}

	var plan InstanceModel

	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)

	if diags.HasError() {
		return
	}

	ref, ok := templateToValidate(ctx, req, &plan, &resp.Diagnostics)
	if !ok {
		return
	}

	host := hostFromModel(plan.Host)

	services, err := r.client.ForHost(host)
	if err != nil {
		resp.Diagnostics.AddWarning(
			"Template validation skipped",
			fmt.Sprintf("host %q could not be resolved, so the template could not "+
				"be validated: %v", host, err),
		)

		return
	}

	if services.Host == nil {
		return
	}

	info, err := services.Host.Info(ctx)
	if err != nil {
		resp.Diagnostics.AddWarning(
			"Template validation skipped",
			fmt.Sprintf("the host info could not be read, so the template could "+
				"not be validated: %v", err),
		)

		return
	}

	validateTemplateRef(ref, info.Templates, &resp.Diagnostics)
}

// templateToValidate extracts the template reference to validate from the
// plan, or reports whether validation must be skipped. Skips: a null or
// unknown template; an unknown host (hostFromModel would coerce it to the
// local host, and validating against the wrong catalogue would produce
// false errors); an unreadable state; an unchanged template — no re-warning
// on unrelated diffs. A create has a null state, so it always validates.
func templateToValidate(
	ctx context.Context, req resource.ModifyPlanRequest, plan *InstanceModel, diags *diag.Diagnostics,
) (string, bool) {
	if plan.Template.IsNull() || plan.Template.IsUnknown() {
		return "", false
	}

	if plan.Host.IsUnknown() {
		return "", false
	}

	if !req.State.Raw.IsNull() {
		var state InstanceModel

		stateDiags := req.State.Get(ctx, &state)
		diags.Append(stateDiags...)

		if stateDiags.HasError() || plan.Template.Equal(state.Template) {
			return "", false
		}
	}

	return plan.Template.ValueString(), true
}

// validateTemplateRef checks one template reference against the host's
// catalogue. References without the template: prefix are local file paths.
// Catalogue references mirror Lima's templatestore resolution: :// refs and
// non-YAML extensions (foo.sh) are skipped — the catalogue only lists .yaml
// files — and a .yaml suffix normalizes to the catalogue name. Missing
// references are errors; moving targets are warnings listing their pinned
// versioned siblings.
func validateTemplateRef(ref string, catalogue []domain.TemplateInfo, diags *diag.Diagnostics) {
	if !strings.HasPrefix(ref, domain.TemplateRefPrefix) {
		validateLocalTemplatePath(ref, diags)

		return
	}

	name := strings.TrimPrefix(ref, domain.TemplateRefPrefix)

	if strings.Contains(name, "://") || skipsCatalogue(name) {
		return
	}

	validateCatalogueTemplate(ref, name, catalogue, diags)
}

// skipsCatalogue reports whether a catalogue reference resolves to a file
// the catalogue never lists. Lima's templatestore appends .yaml when the
// name has no extension or a digit extension ("ubuntu-24.04" →
// "ubuntu-24.04.yaml"); any other extension ("foo.sh") resolves as-is, and
// the catalogue only lists .yaml files. A ".yaml" extension resolves to a
// catalogue entry — the suffix normalizes away in the membership check.
func skipsCatalogue(name string) bool {
	ext := filepath.Ext(name)

	return len(ext) >= 2 && !unicode.IsDigit(rune(ext[1])) && ext != ".yaml"
}

// validateCatalogueTemplate checks that a catalogue reference exists and
// warns when it is a moving target. The reference matches when the catalogue
// lists the name as-is or with a .yaml suffix stripped (template:docker.yaml
// resolves at apply, the catalogue lists docker).
func validateCatalogueTemplate(ref, name string, catalogue []domain.TemplateInfo, diags *diag.Diagnostics) {
	normalized := strings.TrimSuffix(name, ".yaml")

	exact := catalogueContains(catalogue, name)
	pinned := catalogueContains(catalogue, normalized)

	if !exact && !pinned {
		diags.AddError("Template Not Found", fmt.Sprintf(
			"template %q is not in the host's template catalogue; "+
				"list the available templates with the lima_templates data source", ref))

		return
	}

	checkedName := name
	if !exact {
		checkedName = normalized
	}

	if movingTargetNames(catalogue)[checkedName] {
		diags.AddWarning("Template Is a Moving Target", fmt.Sprintf(
			"template %q is a moving target: Lima updates it over time; "+
				"prefer a pinned versioned sibling (%s) for reproducible plans",
			ref, strings.Join(versionedSiblings(checkedName, catalogue), ", ")))
	}
}

// catalogueContains reports whether the catalogue lists the template name.
func catalogueContains(catalogue []domain.TemplateInfo, name string) bool {
	return slices.ContainsFunc(catalogue, func(tmpl domain.TemplateInfo) bool {
		return tmpl.Name == name
	})
}

// validateLocalTemplatePath checks that a local template file exists: a
// regular file OR a directory, the shared helpers.FileExists contract.
func validateLocalTemplatePath(templatePath string, diags *diag.Diagnostics) {
	if !helpers.FileExists(templatePath) {
		diags.AddError("Template File Not Found", fmt.Sprintf(
			"template file %q does not exist on the host", templatePath))
	}
}
