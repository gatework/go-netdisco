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
	return r.Run[DuplexMismatchRow](ctx, reportDuplexMismatches.ref(), nil)
}

// HalfDuplexPorts lists operational ports in half-duplex mode.
func (r *Reports) HalfDuplexPorts(ctx context.Context) ([]HalfDuplexPortRow, error) {
	return r.Run[HalfDuplexPortRow](ctx, reportHalfDuplexPorts.ref(), nil)
}

// AdministrativelyDownPorts lists ports disabled by configuration.
func (r *Reports) AdministrativelyDownPorts(ctx context.Context) ([]AdministrativelyDownPortRow, error) {
	return r.Run[AdministrativelyDownPortRow](ctx, reportAdministrativelyDownPorts.ref(), nil)
}

// BlockingPorts lists operational ports blocked or broken by spanning tree.
func (r *Reports) BlockingPorts(ctx context.Context) ([]BlockingPortRow, error) {
	return r.Run[BlockingPortRow](ctx, reportBlockingPorts.ref(), nil)
}

// ErrorDisabledPorts lists ports and their reported error-disable causes.
func (r *Reports) ErrorDisabledPorts(ctx context.Context) ([]ErrorDisabledPortRow, error) {
	return r.Run[ErrorDisabledPortRow](ctx, reportErrorDisabledPorts.ref(), nil)
}

// PortUtilizationOptions controls how long a port must be down to count as free.
// Unset values use the server defaults of 3 months.
type PortUtilizationOptions struct {
	AgeNum  *int
	AgeUnit string
}

// PortUtilization returns usage counts for each device's physical ports.
func (r *Reports) PortUtilization(ctx context.Context, opts *PortUtilizationOptions) ([]PortUtilizationRow, error) {
	q := url.Values{}
	if opts != nil {
		setInt(q, "age_num", opts.AgeNum)
		setString(q, "age_unit", opts.AgeUnit)
	}
	return r.Run[PortUtilizationRow](ctx, reportPortUtilization.ref(), q)
}

// PortsWithMultipleNodes lists non-wireless ports with multiple active nodes.
// A nil vlan leaves VLAN membership unrestricted.
func (r *Reports) PortsWithMultipleNodes(ctx context.Context, vlan *int) ([]PortMultipleNodesRow, error) {
	q := url.Values{}
	if vlan != nil && !validVLAN(*vlan) {
		return nil, invalidArgument("VLAN must be in 0..4095")
	}
	setInt(q, "vlan", vlan)
	return r.Run[PortMultipleNodesRow](ctx, reportPortsWithMultipleNodes.ref(), q)
}
