package netdisco

import (
	"context"
	"net/url"
)

// PortUtilizationRow contains physical-port usage counts for a device.
type PortUtilizationRow struct {
	IP            string  `json:"ip"`
	DNS           *string `json:"dns"`
	PortCount     int64   `json:"port_count"`
	PortsInUse    int64   `json:"ports_in_use"`
	PortsShutdown int64   `json:"ports_shutdown"`
	PortsFree     int64   `json:"ports_free"`
}

// DuplexMismatchRow describes the two ends of a duplex mismatch.
type DuplexMismatchRow struct {
	LeftIP      string  `json:"left_ip"`
	LeftDNS     *string `json:"left_dns"`
	LeftPort    string  `json:"left_port"`
	LeftDuplex  *string `json:"left_duplex"`
	RightIP     string  `json:"right_ip"`
	RightDNS    *string `json:"right_dns"`
	RightPort   string  `json:"right_port"`
	RightDuplex *string `json:"right_duplex"`
}

// HalfDuplexPortRow identifies an operational half-duplex port.
type HalfDuplexPortRow struct {
	IP     string      `json:"ip"`
	Port   string      `json:"port"`
	Name   *string     `json:"name"`
	Duplex *string     `json:"duplex"`
	Device *DeviceName `json:"device"`
}

// AdministrativelyDownPortRow identifies a disabled port.
type AdministrativelyDownPortRow struct {
	IP          string  `json:"ip"`
	DNS         *string `json:"dns"`
	Name        *string `json:"name"`
	Port        string  `json:"port"`
	Description *string `json:"description"`
	UpAdmin     *string `json:"up_admin"`
}

// BlockingPortRow identifies a port blocked or broken by spanning tree.
type BlockingPortRow struct {
	IP          string  `json:"ip"`
	DNS         *string `json:"dns"`
	Name        *string `json:"name"`
	Port        string  `json:"port"`
	Description *string `json:"description"`
	STP         *string `json:"stp"`
}

// PortMultipleNodesRow counts active MAC addresses on one port.
type PortMultipleNodesRow struct {
	IP          string  `json:"ip"`
	DNS         *string `json:"dns"`
	Name        *string `json:"name"`
	Port        string  `json:"port"`
	Description *string `json:"description"`
	MACCount    int64   `json:"mac_count"`
}

// ErrorDisabledPortRow records a port's error-disable reason.
type ErrorDisabledPortRow struct {
	IP     string  `json:"ip"`
	DNS    *string `json:"dns"`
	Port   string  `json:"port"`
	Name   *string `json:"name"`
	Reason string  `json:"reason"`
}

// DuplexMismatches lists connected ports whose duplex settings differ.
func (r *Reports) DuplexMismatches(ctx context.Context) ([]DuplexMismatchRow, error) {
	return r.checked(ctx, reportDuplexMismatches, nil, func(row *DuplexMismatchRow) bool {
		return reportPort(row.LeftIP, row.LeftPort) && reportPort(row.RightIP, row.RightPort)
	})
}

// HalfDuplexPorts lists operational ports in half-duplex mode.
func (r *Reports) HalfDuplexPorts(ctx context.Context) ([]HalfDuplexPortRow, error) {
	return r.checked(ctx, reportHalfDuplexPorts, nil, func(row *HalfDuplexPortRow) bool {
		return reportPort(row.IP, row.Port)
	})
}

// AdministrativelyDownPorts lists ports disabled by configuration.
func (r *Reports) AdministrativelyDownPorts(ctx context.Context) ([]AdministrativelyDownPortRow, error) {
	return r.checked(ctx, reportAdministrativelyDownPorts, nil, func(row *AdministrativelyDownPortRow) bool {
		return reportPort(row.IP, row.Port)
	})
}

// BlockingPorts lists operational ports blocked or broken by spanning tree.
func (r *Reports) BlockingPorts(ctx context.Context) ([]BlockingPortRow, error) {
	return r.checked(ctx, reportBlockingPorts, nil, func(row *BlockingPortRow) bool {
		return reportPort(row.IP, row.Port)
	})
}

// ErrorDisabledPorts lists ports and their reported error-disable causes.
func (r *Reports) ErrorDisabledPorts(ctx context.Context) ([]ErrorDisabledPortRow, error) {
	return r.checked(ctx, reportErrorDisabledPorts, nil, func(row *ErrorDisabledPortRow) bool {
		return reportPort(row.IP, row.Port)
	})
}

// PortUtilizationOptions controls how long a port must be down to count as free.
// Unset values use the server defaults of 3 months.
type PortUtilizationOptions struct {
	AgeNum  *int   // 1 through 31
	AgeUnit string // days, weeks, months or years
}

// PortUtilization returns usage counts for each device's physical ports.
func (r *Reports) PortUtilization(ctx context.Context, opts *PortUtilizationOptions) ([]PortUtilizationRow, error) {
	q := url.Values{}
	if opts != nil {
		if opts.AgeNum != nil && (*opts.AgeNum < 1 || *opts.AgeNum > 31) {
			return nil, invalidArgument("port age must be between 1 and 31")
		}
		switch opts.AgeUnit {
		case "", "days", "weeks", "months", "years":
		default:
			return nil, invalidArgument("invalid port age unit")
		}
		setInt(q, "age_num", opts.AgeNum)
		setString(q, "age_unit", opts.AgeUnit)
	}
	type wire struct {
		PortUtilizationRow
		PortCount     *int64 `json:"port_count"`
		PortsInUse    *int64 `json:"ports_in_use"`
		PortsShutdown *int64 `json:"ports_shutdown"`
		PortsFree     *int64 `json:"ports_free"`
	}
	return r.project(ctx, reportPortUtilization, q, func(v wire) (PortUtilizationRow, error) {
		if !validDeviceIP(v.IP) {
			return PortUtilizationRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.PortCount, v.PortsInUse, v.PortsShutdown, v.PortsFree) {
			return PortUtilizationRow{}, invalidResponse("missing or negative report measurement")
		}
		// The groups are disjoint. A recently down port may be in none
		// of them. Subtract each count to avoid overflowing an int64 sum.
		remaining := *v.PortCount
		for _, count := range [...]int64{*v.PortsInUse, *v.PortsShutdown, *v.PortsFree} {
			if count > remaining {
				return PortUtilizationRow{}, invalidResponse("port counts exceed device total")
			}
			remaining -= count
		}
		out := v.PortUtilizationRow
		out.PortCount = *v.PortCount
		out.PortsInUse = *v.PortsInUse
		out.PortsShutdown = *v.PortsShutdown
		out.PortsFree = *v.PortsFree
		return out, nil
	})
}

// PortsWithMultipleNodes lists non-wireless ports with multiple active nodes.
// A nil vlan leaves VLAN membership unrestricted. The server ignores VLAN zero.
func (r *Reports) PortsWithMultipleNodes(ctx context.Context, vlan *int) ([]PortMultipleNodesRow, error) {
	q := url.Values{}
	if vlan != nil && (*vlan == 0 || !validVLAN(*vlan)) {
		return nil, invalidArgument("VLAN filter must be in 1..4095")
	}
	setInt(q, "vlan", vlan)
	type wire struct {
		PortMultipleNodesRow
		MACCount *int64 `json:"mac_count"`
	}
	return r.project(ctx, reportPortsWithMultipleNodes, q, func(v wire) (PortMultipleNodesRow, error) {
		if !reportPort(v.IP, v.Port) {
			return PortMultipleNodesRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.MACCount) {
			return PortMultipleNodesRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.PortMultipleNodesRow
		out.MACCount = *v.MACCount
		return out, nil
	})
}
