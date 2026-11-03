package instance

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/motim/terraform-provider-lima/internal/lima"
)

// toLimaModelData extracts plain Go values from Terraform types.
// This is the ONLY Lima-related logic in model_instance.go.
// All Lima-specific work is encapsulated in lima.BuildLimaFlags.
func (m *Model) toLimaModelData(ctx context.Context) lima.ModelData {
	return lima.ModelData{
		// Scalar fields
		Arch:                  m.Arch.ValueString(),
		InstanceType:          m.VMType.ValueString(),
		MountType:             m.MountType.ValueString(),
		Containerd:            m.Containerd.ValueString(),
		ImageVariant:          m.ImageVariant.ValueString(),
		Shell:                 m.Shell.ValueString(),
		AudioDevice:           m.AudioDevice.ValueString(),
		AudioInterface:        m.AudioInterface.ValueString(),
		TimeZone:              m.TimeZone.ValueString(),
		OS:                    m.OS.ValueString(),
		UserName:              m.UserName.ValueString(),
		UserComment:           m.UserComment.ValueString(),
		UserHome:              m.UserHome.ValueString(),
		UserShell:             m.UserShell.ValueString(),
		ConfigOverrides:       m.ConfigOverrides.ValueString(),
		CPUs:                  m.IntFlag(m.CPUs),
		SSHPort:               m.IntFlag(m.SSHPort),
		Memory:                m.FloatFlag(m.Memory),
		Disk:                  m.FloatFlag(m.Disk),
		NestedVirt:            m.NestedVirt.ValueBool(),
		Rosetta:               m.Rosetta.ValueBool(),
		Video:                 m.Video.ValueBool(),
		MountInotify:          m.MountInotify.ValueBool(),
		MountNone:             m.MountNone.ValueBool(),
		MountWritable:         m.MountWritable.ValueBool(),
		Plain:                 m.Plain.ValueBool(),
		PropagateProxyEnv:     m.PropagateProxyEnv.ValueBool(),
		HostResolverEnabled:   m.HostResolverEnabled.ValueBool(),
		HostResolverIPv6:      m.HostResolverIPv6.ValueBool(),
		CACertsRemoveDefaults: m.CACertsRemoveDefaults.ValueBool(),
		FirmwareLegacyBIOS:    m.FirmwareLegacyBIOS.ValueBool(),
		SSHForwardAgent:       m.SSHForwardAgent.ValueBool(),
		SSHForwardX11:         m.SSHForwardX11.ValueBool(),
		SSHForwardX11Trusted:  m.SSHForwardX11Trusted.ValueBool(),
		SSHLoadDotSSHPubKeys:  m.SSHLoadDotSSHPubKeys.ValueBool(),
		SSHOversock:           m.SSHOversock.ValueBool(),
		UserPasswordlessSudo:  m.UserPasswordlessSudo.ValueBool(),
		UserUID:               m.UserUID.ValueInt32(),
		// List fields
		DNS:                   m.toList(ctx, m.DNS),
		Mount:                 m.toList(ctx, m.Mount),
		MountOnly:             m.toList(ctx, m.MountOnly),
		Network:               m.toList(ctx, m.Network),
		Param:                 m.toList(ctx, m.Param),
		Set:                   m.toList(ctx, m.Set),
		PortForward:           m.toList(ctx, m.PortForward),
		AdditionalDisksMounts: m.toList(ctx, m.AdditionalDisksMounts),
		AdditionalDisks:       m.toList(ctx, m.AdditionalDisks),
		Env:                   m.toList(ctx, m.Env),
		HostResolverHosts:     m.toList(ctx, m.HostResolverHosts),
		CACertsFiles:          m.toList(ctx, m.CACertsFiles),
		CACertsCerts:          m.toList(ctx, m.CACertsCerts),
	}
}

// toList extracts a string list from a Terraform list attribute.
func (m *Model) toList(ctx context.Context, listVal types.List) []string {
	if listVal.IsUnknown() || listVal.IsNull() {
		return nil
	}

	var out []string
	if d := listVal.ElementsAs(ctx, &out, false); d.HasError() {
		return nil
	}

	return out
}

// Flags derives the full create flag set from the model.
// Delegates ALL Lima-specific work to lima.BuildLimaFlags.
func (m *Model) Flags(ctx context.Context) lima.InstanceFlags {
	data := m.toLimaModelData(ctx)

	return lima.BuildLimaFlags(ctx, &data)
}

// ---- Edit flow ----
// All Lima-specific edit logic is encapsulated in lima.

// EditFlags derives only the flags that changed between state and plan.
func (m *Model) EditFlags(ctx context.Context, state *Model) (lima.InstanceFlags, bool) {
	return lima.BuildLimaEditFlags(ctx, m.toLimaModelDataPtr(ctx), state.toLimaModelDataPtr(ctx))
}

func (m *Model) toLimaModelDataPtr(ctx context.Context) *lima.ModelData {
	d := m.toLimaModelData(ctx)

	return &d
}

//// ---- Helper methods (TF-only, no Lima logic) ----

// BoolFlag returns the Lima CLI flag for a Bool field.
func (m *Model) BoolFlag(v types.Bool) *bool {
	return lima.BoolValue(v)
}

// IntFlag returns the Lima CLI flag for an Int field.
func (m *Model) IntFlag(v types.Int32) *int32 {
	return lima.Int32Value(v)
}

// FloatFlag returns the Lima CLI flag for a Float field.
func (m *Model) FloatFlag(v types.Float64) *float64 {
	return lima.Float64Value(v)
}

// ListFlag returns the Lima CLI flag for a List field.
func (m *Model) ListFlag(ctx context.Context, val types.List) *[]string {
	return lima.ListStringValues(ctx, val)
}

// YQExpressions returns the YQ expressions for the instance.
func (m *Model) YQExpressions(ctx context.Context) []string {
	data := m.toLimaModelData(ctx)

	return lima.BuildLimaYQExpressions(&data)
}

// AdditionalDisksMountsFlag returns the Lima CLI flag for AdditionalDisksMounts.
func (m *Model) AdditionalDisksMountsFlag(ctx context.Context) *[]string {
	if m.AdditionalDisksMounts.IsUnknown() || m.AdditionalDisksMounts.IsNull() {
		return nil
	}

	return lima.ListStringValues(ctx, m.AdditionalDisksMounts)
}

// SetFlag returns the Lima CLI flag for the Set field.
func (m *Model) SetFlag(ctx context.Context, v types.List) *[]string {
	raw := m.ListFlag(ctx, v)
	if raw == nil {
		return nil
	}

	out := make([]string, len(*raw))
	for i, s := range *raw {
		out[i] = lima.NormalizeSet(s)
	}

	return &out
}

// NetworkFlag returns the Lima CLI flag for the Network field.
func (m *Model) NetworkFlag(ctx context.Context, v types.List) *[]string {
	raw := m.ListFlag(ctx, v)
	if raw == nil {
		return nil
	}

	out := make([]string, len(*raw))
	for i, n := range *raw {
		out[i] = lima.NetworkRef(n)
	}

	return &out
}

// SetLimaVMType sets the Lima VMType field when plan differs from state.
func (m *Model) SetLimaVMType(_ *lima.InstanceFlags,
	field **lima.InstanceType, planVal, stateVal types.String) bool {
	return lima.EditSetInstanceType(field, planVal, stateVal)
}

// SetStringFlag sets a String field when plan differs from state.
func (m *Model) SetStringFlag(_ *lima.InstanceFlags, field **string, planVal, stateVal types.String) bool {
	return lima.EditSetString(field, planVal, stateVal)
}

// SetLimaMountType sets the Lima MountType field when plan differs from state.
func (m *Model) SetLimaMountType(_ *lima.InstanceFlags,
	field **lima.MountType, planVal, stateVal types.String) bool {
	return lima.EditSetMountType(field, planVal, stateVal)
}

// SetIntFlag sets an Int field when plan differs from state.
func (m *Model) SetIntFlag(_ *lima.InstanceFlags, field **int32, planVal, stateVal types.Int32) bool {
	if v := m.IntFlag(planVal); v != nil && lima.AttrChanged(planVal, stateVal) {
		*field = v

		return true
	}

	return false
}

// SetFloatFlag sets a Float field when plan differs from state.
func (m *Model) SetFloatFlag(_ *lima.InstanceFlags, field **float64, planVal, stateVal types.Float64) bool {
	if v := m.FloatFlag(planVal); v != nil && lima.AttrChanged(planVal, stateVal) {
		*field = v

		return true
	}

	return false
}

// SetTrueBoolFlag sets a Bool field when plan is true.
func (m *Model) SetTrueBoolFlag(_ *lima.InstanceFlags, field **bool, planVal types.Bool) bool {
	if v := m.BoolFlag(planVal); v != nil && *v {
		*field = v

		return true
	}

	return false
}

// SetListFlag sets a List field when plan differs from state.
func (m *Model) SetListFlag(ctx context.Context, _ *lima.InstanceFlags,
	field **[]string, planVal, stateVal types.List,
	extract func(context.Context, types.List) *[]string) bool {
	if v := extract(ctx, planVal); v != nil && lima.AttrChanged(planVal, stateVal) {
		*field = v

		return true
	}

	return false
}

// EditStrings edits string fields.
func (m *Model) EditStrings(flg *lima.InstanceFlags, state *Model) bool {
	return m.SetLimaVMType(flg, &flg.VMType, m.VMType, state.VMType) ||
		m.SetStringFlag(flg, &flg.Shell, m.Shell, state.Shell) ||
		m.SetLimaMountType(flg, &flg.MountType, m.MountType, state.MountType)
}

// EditInts edits int fields.
func (m *Model) EditInts(flg *lima.InstanceFlags, state *Model) bool {
	return m.SetIntFlag(flg, &flg.CPUs, m.CPUs, state.CPUs) ||
		m.SetIntFlag(flg, &flg.SSHPort, m.SSHPort, state.SSHPort)
}

// EditFloats edits float fields.
func (m *Model) EditFloats(flg *lima.InstanceFlags, state *Model) bool {
	return m.SetFloatFlag(flg, &flg.Memory, m.Memory, state.Memory) ||
		m.SetFloatFlag(flg, &flg.Disk, m.Disk, state.Disk)
}

// EditBools edits bool fields.
func (m *Model) EditBools(flg *lima.InstanceFlags) bool {
	return m.SetTrueBoolFlag(flg, &flg.NestedVirt, m.NestedVirt) ||
		m.SetTrueBoolFlag(flg, &flg.Rosetta, m.Rosetta) ||
		m.SetTrueBoolFlag(flg, &flg.Video, m.Video) ||
		m.SetTrueBoolFlag(flg, &flg.MountInotify, m.MountInotify) ||
		m.SetTrueBoolFlag(flg, &flg.MountNone, m.MountNone) ||
		m.SetTrueBoolFlag(flg, &flg.MountWritable, m.MountWritable)
}

// EditLists edits list fields.
func (m *Model) EditLists(ctx context.Context, flg *lima.InstanceFlags, state *Model) bool {
	return m.SetListFlag(ctx, flg, &flg.DNS, m.DNS, state.DNS, m.ListFlag) ||
		m.SetListFlag(ctx, flg, &flg.Mount, m.Mount, state.Mount, m.ListFlag) ||
		m.SetListFlag(ctx, flg, &flg.MountOnly, m.MountOnly, state.MountOnly, m.ListFlag) ||
		m.SetListFlag(ctx, flg, &flg.Network, m.Network, state.Network, m.NetworkFlag) ||
		m.SetListFlag(ctx, flg, &flg.Param, m.Param, state.Param, m.ListFlag) ||
		m.SetListFlag(ctx, flg, &flg.Set, m.Set, state.Set, m.SetFlag) ||
		m.SetListFlag(ctx, flg, &flg.AdditionalDisksMounts, m.AdditionalDisksMounts, state.AdditionalDisksMounts, m.ListFlag)
}
