package provider

import (
	"context"
	"fmt"
	"math"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// portMin and portMax bound the TCP/UDP port range Lima accepts.
const (
	portMin = 1
	portMax = 65535
)

// int64RangeValidator rejects known int64 attribute values outside the
// inclusive range [min, max] at plan time. Null and unknown values pass
// through: the validated attributes are optional. Mirrors
// diskFormatValidator, the provider's other schema validator.
type int64RangeValidator struct {
	min     int64
	max     int64
	message string
}

// newCpusValidator returns the cpus range validator: Lima cannot start a VM
// without at least one vCPU.
func newCpusValidator() int64RangeValidator {
	return int64RangeValidator{
		min:     1,
		max:     math.MaxInt64,
		message: "cpus must be at least 1",
	}
}

// newPortRangeValidator returns the TCP/UDP port range validator.
func newPortRangeValidator() int64RangeValidator {
	return int64RangeValidator{
		min:     portMin,
		max:     portMax,
		message: fmt.Sprintf("port must be between %d and %d", portMin, portMax),
	}
}

// newMetricValidator returns the routing metric range validator.
func newMetricValidator() int64RangeValidator {
	return int64RangeValidator{
		min:     0,
		max:     math.MaxInt64,
		message: "metric " + errNegativeValue.Error(),
	}
}

// Description implements the validator describer.
func (v int64RangeValidator) Description(context.Context) string {
	return v.message
}

// MarkdownDescription implements the validator describer.
func (v int64RangeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

// ValidateInt64 rejects known values outside [min, max].
func (v int64RangeValidator) ValidateInt64(
	_ context.Context, req validator.Int64Request, resp *validator.Int64Response,
) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	value := req.ConfigValue.ValueInt64()
	if value < v.min || value > v.max {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Value", v.message)
	}
}
