// Package helpers provides utility functions for unit conversions and CIDR calculations.
package helpers

import (
	"fmt"
	"net"
)

// CidrFromParts recombines a gateway IP and netmask into the CIDR form accepted by Limactl create.
func CidrFromParts(gateway, netmask string) string {
	if gateway == "" {
		return ""
	}

	mask := net.ParseIP(netmask)
	if mask == nil {
		return gateway
	}

	mask4 := mask.To4()
	if mask4 == nil {
		return gateway
	}

	ones, _ := net.IPMask(mask4).Size()

	return fmt.Sprintf("%s/%d", gateway, ones)
}
