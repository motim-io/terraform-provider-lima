package provider

import (
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

// Mutability is the docs label describing how a resource attribute reacts to
// configuration changes. The values are the exact labels rendered into the
// generated docs pages.
type Mutability string

const (
	// MutabilityInPlace labels attributes that can change without replacing
	// the resource.
	MutabilityInPlace Mutability = "Editable in place"
	// MutabilityReplace labels attributes whose change destroys and recreates
	// the resource.
	MutabilityReplace Mutability = "Requires replacement"
	// MutabilityReplaceOnChange labels attributes that replace the resource
	// only when they change between two known values.
	MutabilityReplaceOnChange Mutability = "Replaces on real change"
	// MutabilityGrowOnly labels attributes that may grow but never shrink.
	MutabilityGrowOnly Mutability = "Grow-only (shrinking blocked)"
	// MutabilityComputed labels computed-only attributes.
	MutabilityComputed Mutability = "Computed"
	// MutabilityReadOnly labels data source attributes.
	MutabilityReadOnly Mutability = "Read-only (data source)"
)

// ClassifyResourceAttribute classifies how a resource attribute reacts to
// configuration changes, from the plan modifiers attached to it. The rules
// apply in order:
//
//  1. a growOnlySize modifier makes the attribute MutabilityGrowOnly;
//  2. a replaceOnRealChange* modifier makes it MutabilityReplaceOnChange;
//  3. any other plan modifier makes it MutabilityReplace;
//  4. with no modifiers, a Computed-only attribute (not Required, not
//     Optional) is MutabilityComputed, everything else MutabilityInPlace.
//
// Attribute types outside the set the provider schemas use (see
// attributePlanModifiers) fall back to MutabilityReplace: an unrecognized
// modifier set cannot be proven safe for in-place updates, so replacement is
// the conservative label. The classifier never panics on an unknown type.
func ClassifyResourceAttribute(attr schema.Attribute) Mutability {
	modifiers, known := attributePlanModifiers(attr)
	if !known {
		return MutabilityReplace
	}

	return classifyPlanModifiers(modifiers, attr)
}

// ClassifyDataSourceAttribute classifies a data source attribute. Data sources
// are read-only by definition: every attribute carries MutabilityReadOnly.
func ClassifyDataSourceAttribute() Mutability {
	return MutabilityReadOnly
}

// classifyPlanModifiers applies the classification rules to an attribute's
// plan modifiers, erased to any so the per-type modifier slices can be checked
// uniformly.
func classifyPlanModifiers(modifiers []any, attr schema.Attribute) Mutability {
	if slices.ContainsFunc(modifiers, isGrowOnlySize) {
		return MutabilityGrowOnly
	}

	if slices.ContainsFunc(modifiers, isReplaceOnRealChange) {
		return MutabilityReplaceOnChange
	}

	if len(modifiers) > 0 {
		return MutabilityReplace
	}

	if attr.IsComputed() && !attr.IsOptional() && !attr.IsRequired() {
		return MutabilityComputed
	}

	return MutabilityInPlace
}

// isGrowOnlySize reports whether the modifier is the grow-only size modifier.
func isGrowOnlySize(modifier any) bool {
	_, growOnly := modifier.(growOnlySize)

	return growOnly
}

// isReplaceOnRealChange reports whether the modifier is one of the
// replace-on-real-change variants (one per attribute type).
func isReplaceOnRealChange(modifier any) bool {
	switch modifier.(type) {
	case replaceOnRealChangeString, replaceOnRealChangeBool, replaceOnRealChangeList,
		replaceOnRealChangeMap, replaceOnRealChangeObject:
		return true
	default:
		return false
	}
}

// attributePlanModifiers extracts the plan modifiers of a concrete schema
// attribute, erasing the element type so the rules can check them uniformly.
// known is false for attribute types outside the set the provider schemas use;
// ClassifyResourceAttribute then applies its documented fallback.
func attributePlanModifiers(attr schema.Attribute) ([]any, bool) {
	switch typed := attr.(type) {
	case schema.StringAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.BoolAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.Int64Attribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.ListAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.MapAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.SetAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.ObjectAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.SingleNestedAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	case schema.ListNestedAttribute:
		return anyPlanModifiers(typed.PlanModifiers), true
	}

	return nil, false
}

// anyPlanModifiers erases the element type of a typed plan-modifier slice.
func anyPlanModifiers[T any](modifiers []T) []any {
	erased := make([]any, 0, len(modifiers))

	for _, modifier := range modifiers {
		erased = append(erased, modifier)
	}

	return erased
}
