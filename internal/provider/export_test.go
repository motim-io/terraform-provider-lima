package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/motim/terraform-provider-lima/internal/domain"
)

// export_test.go exports internal symbols for use by provider_test package.
// This file is in package provider (not provider_test) so it can access
// private symbols.

// ── Functions exported for testing ───────────────────────────────────────────

func QualifyResourceID(host, name string) string {
	return qualifyResourceID(host, name)
}

func SplitResourceID(id string) (string, string, error) {
	return splitResourceID(id)
}

func SplitSnapshotImportID(id string) (string, string, string, error) {
	return splitSnapshotImportID(id)
}

func HostFromModel(host types.String) string {
	return hostFromModel(host)
}

func StringOrEnv(attr types.String, envKey string) string {
	return stringOrEnv(attr, envKey)
}

func Int64OrEnv(attr types.Int64, envKey string) (int64, error) {
	return int64OrEnv(attr, envKey)
}

func ServiceError(err error, summary string) (string, string) {
	return serviceError(err, summary)
}

// ApplyTimeout exposes applyTimeout for testing.
func ApplyTimeout(
	ctx context.Context, diags *diag.Diagnostics,
	resolve func(context.Context, time.Duration) (time.Duration, diag.Diagnostics),
	fallback time.Duration,
) (context.Context, context.CancelFunc) {
	return applyTimeout(ctx, diags, resolve, fallback)
}

// ResolveDefaultTimeout exposes resolveDefaultTimeout for testing.
func ResolveDefaultTimeout(value types.String) (time.Duration, error) {
	return resolveDefaultTimeout(value)
}

// ValidateHost exposes validateHost for testing.
func ValidateHost(name string, cfg HostConfigModel) (HostConfig, error) {
	return validateHost(name, cfg)
}

// ── Template classification (templates.go) exported for testing ─────────────

func MovingTargetNames(catalogue []domain.TemplateInfo) map[string]bool {
	return movingTargetNames(catalogue)
}

func VersionedSiblings(name string, catalogue []domain.TemplateInfo) []string {
	return versionedSiblings(name, catalogue)
}

// ── List-edit helpers (listedit.go) exported for testing ───────────────────

func NormalizeMountLocation(loc string) string {
	return normalizeMountLocation(loc)
}

func PreservedMounts(live []domain.MountView, previous []domain.MountShape) []domain.MountView {
	return preservedEntries(newMountMatcher(), live, previous)
}

func PreservedPortForwards(live []domain.PortForwardView,
	previous []domain.PortForwardShape,
) []domain.PortForwardView {
	return preservedEntries(newPortForwardMatcher(), live, previous)
}

func PreservedDisks(live []domain.AdditionalDisk, previous []domain.AdditionalDisk) []domain.AdditionalDisk {
	return preservedEntries(newDiskMatcher(), live, previous)
}

func MergeMountsForEdit(declared []domain.MountShape, preserved []domain.MountView) []domain.MountShape {
	return mergeForEdit(newMountMatcher(), declared, preserved, toMountShape)
}

func MergePortForwardsForEdit(declared []domain.PortForwardShape,
	preserved []domain.PortForwardView,
) []domain.PortForwardShape {
	return mergeForEdit(newPortForwardMatcher(), declared, preserved, toPortForwardShape)
}

func MergeDisksForEdit(declared []domain.AdditionalDisk, preserved []domain.AdditionalDisk) []domain.AdditionalDisk {
	return mergeForEdit(newDiskMatcher(), declared, preserved, toAdditionalDisk)
}

func MountMatchesLive(live domain.MountView, declared domain.MountShape) bool {
	return matchesLive(newMountMatcher(), live, declared)
}

func PortForwardMatchesLive(live domain.PortForwardView, declared domain.PortForwardShape) bool {
	return matchesLive(newPortForwardMatcher(), live, declared)
}

func DiskMatchesLive(live domain.AdditionalDisk, declared domain.AdditionalDisk) bool {
	return matchesLive(newDiskMatcher(), live, declared)
}

func ReconcileMountFields(declared domain.MountShape, live domain.MountView) (domain.MountShape, bool) {
	return reconcileMountFields(declared, live)
}

func ReconcilePortForwardFields(declared domain.PortForwardShape,
	live domain.PortForwardView,
) (domain.PortForwardShape, bool) {
	return reconcilePortForwardFields(declared, live)
}

func ReconcileDiskFields(declared domain.AdditionalDisk, live domain.AdditionalDisk) (domain.AdditionalDisk, bool) {
	return reconcileDiskFields(declared, live)
}

func MountsEditIsNoOp(final []domain.MountShape, live []domain.MountView) bool {
	return editIsNoOp(newMountMatcher(), final, live)
}

func PortForwardsEditIsNoOp(final []domain.PortForwardShape, live []domain.PortForwardView) bool {
	return editIsNoOp(newPortForwardMatcher(), final, live)
}

func DisksEditIsNoOp(final []domain.AdditionalDisk, live []domain.AdditionalDisk) bool {
	return editIsNoOp(newDiskMatcher(), final, live)
}

// ── Update-path list-edit symbols (resource_instance.go) exported for testing

func InstanceEditChanged(plan, state *InstanceModel) bool {
	return instanceEditChanged(plan, state)
}

func ScalarEditChanged(plan, state *InstanceModel) bool {
	return scalarEditChanged(plan, state)
}

func ListAttrChanged[T any](plan, state types.List, unpack func(types.List) ([]T, error)) bool {
	return listAttrChanged(plan, state, unpack)
}

func ListsDiffer(a, b any) bool {
	return listsDiffer(a, b)
}

func EditConfigFromPlan(plan *InstanceModel) (*domain.InstanceConfig, error) {
	return editConfigFromPlan(plan)
}

func EditNeeded(plan, state *InstanceModel, cfg *domain.InstanceConfig) bool {
	return editNeeded(plan, state, cfg)
}

func EditListEntries(inst domain.Instance, state *InstanceModel, cfg *domain.InstanceConfig) {
	editListEntries(inst, state, cfg)
}

func ParseConfigView(inst domain.Instance) (domain.InstanceConfigView, bool) {
	return parseConfigView(inst)
}

func ReconcileInstanceLists(ctx context.Context, model *InstanceModel, inst domain.Instance) {
	reconcileInstanceLists(ctx, model, inst)
}

func ReconcilableStatus(status string) bool {
	return reconcilableStatus(status)
}

// NormalizeStatus exposes normalizeStatus for testing.
func NormalizeStatus(raw string) string {
	return normalizeStatus(raw)
}

// ── Encode-side attr types (model_encode.go) exported for testing ──────────

func AttrTypesFromSchemaAttributes(attrs map[string]schema.Attribute) (map[string]attr.Type, bool) {
	return attrTypesFromSchemaAttributes(attrs)
}

func MountAttrTypes() map[string]attr.Type {
	return mountAttrTypes()
}

func SSHFSAttrTypes() map[string]attr.Type {
	return sshfsAttrTypes()
}

func NinePAttrTypes() map[string]attr.Type {
	return ninePAttrTypes()
}

func VirtiofsAttrTypes() map[string]attr.Type {
	return virtiofsAttrTypes()
}

func PortForwardAttrTypes() map[string]attr.Type {
	return portForwardAttrTypes()
}

func AdditionalDiskAttrTypes() map[string]attr.Type {
	return additionalDiskAttrTypes()
}

// ── Sentinels exported for testing ──────────────────────────────────────────

var (
	ErrInvalidResourceID     = errInvalidResourceID
	ErrInvalidSnapshotImport = errInvalidSnapshotImport
)

// ── Types exported for testing ──────────────────────────────────────────────

// GrowOnlySize exposes the grow-only size plan modifier for testing.
type GrowOnlySize = growOnlySize

// DiskFormatValidator exposes the plan-time disk format validator for testing.
type DiskFormatValidator = diskFormatValidator

// NetworkModeValidator exposes the plan-time network mode validator for
// testing.
type NetworkModeValidator = networkModeValidator

// HostConfigModel exposes hostConfigModel for testing.
type HostConfigModel = hostConfigModel

// ReplaceOnRealChange* expose the replace-on-real-change plan modifiers (one
// per attribute type) for testing. See plan_modifiers.go (A5-CRIT).
type ReplaceOnRealChangeString = replaceOnRealChangeString
type ReplaceOnRealChangeBool = replaceOnRealChangeBool
type ReplaceOnRealChangeList = replaceOnRealChangeList
type ReplaceOnRealChangeMap = replaceOnRealChangeMap
type ReplaceOnRealChangeObject = replaceOnRealChangeObject
