package netdisco

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
)

// Get returns a device by its canonical IP, including its optional PoE summary.
func (s *Devices) Get(ctx context.Context, ip netip.Addr) (Device, error) {
	row, err := deviceObject[Device](ctx, s.owner(), ip, "")
	if err == nil && (!sameDevice(ip, row.IP) || row.MAC != nil && !validMAC(*row.MAC)) {
		return Device{}, ErrIdentityMismatch
	}
	return row, err
}

// IPs returns the device's interface addresses.
func (s *Devices) IPs(ctx context.Context, ip netip.Addr) ([]DeviceIP, error) {
	return deviceRows(ctx, s.owner(), ip, "device_ips", func(r *DeviceIP) bool { return sameDevice(ip, r.IP) && validDeviceIP(r.Alias) })
}

// VLANs returns the VLANs known by a device.
func (s *Devices) VLANs(ctx context.Context, ip netip.Addr) ([]DeviceVLAN, error) {
	return deviceRows(ctx, s.owner(), ip, "vlans", func(r *DeviceVLAN) bool { return sameDevice(ip, r.IP) && validVLANID(r.VLAN) })
}

// Ports returns the device's ports.
func (s *Devices) Ports(ctx context.Context, ip netip.Addr) ([]DevicePort, error) {
	return deviceRows(ctx, s.owner(), ip, "ports", func(r *DevicePort) bool { return sameDevice(ip, r.IP) && validPortRow(r) })
}

// Modules returns the device's inventory modules.
func (s *Devices) Modules(ctx context.Context, ip netip.Addr) ([]DeviceModule, error) {
	return deviceRows(ctx, s.owner(), ip, "modules", func(r *DeviceModule) bool { return sameDevice(ip, r.IP) })
}

// PortVLANs returns tagged and untagged port VLAN associations.
func (s *Devices) PortVLANs(ctx context.Context, ip netip.Addr) ([]DevicePortVLAN, error) {
	return deviceRows(ctx, s.owner(), ip, "port_vlans", func(r *DevicePortVLAN) bool {
		return sameDevice(ip, r.IP) && validVLANID(r.VLAN) && strings.TrimSpace(r.Port) != ""
	})
}

// WirelessPorts returns radio settings for a device's wireless ports.
func (s *Devices) WirelessPorts(ctx context.Context, ip netip.Addr) ([]DevicePortWireless, error) {
	return deviceRows(ctx, s.owner(), ip, "wireless_ports", func(r *DevicePortWireless) bool { return sameDevice(ip, r.IP) && strings.TrimSpace(r.Port) != "" })
}

// SSIDs returns all SSID/BSSID records on a device.
func (s *Devices) SSIDs(ctx context.Context, ip netip.Addr) ([]DevicePortSSID, error) {
	return deviceRows(ctx, s.owner(), ip, "ssids", func(r *DevicePortSSID) bool {
		return sameDevice(ip, r.IP) && strings.TrimSpace(r.Port) != "" && validMAC(r.BSSID)
	})
}

// PoweredPorts returns ports with recorded PoE capability.
func (s *Devices) PoweredPorts(ctx context.Context, ip netip.Addr) ([]DevicePortPower, error) {
	return deviceRows(ctx, s.owner(), ip, "powered_ports", func(r *DevicePortPower) bool { return sameDevice(ip, r.IP) && strings.TrimSpace(r.Port) != "" })
}

// PowerModules returns power modules with their calculated port statistics.
// The server can return an empty list for both missing data and query failure.
func (s *Devices) PowerModules(ctx context.Context, ip netip.Addr) ([]DevicePowerModule, error) {
	return deviceRows(ctx, s.owner(), ip, "power_modules", func(r *DevicePowerModule) bool { return sameDevice(ip, r.IP) })
}

// NeighborScope selects the server's topology traversal.
type NeighborScope string

// Neighbor traversal modes accepted by the pinned server.
const (
	NeighborDefault NeighborScope = ""
	NeighborDepth   NeighborScope = "depth"
	NeighborCloud   NeighborScope = "cloud"
	NeighborAll     NeighborScope = "all"
)

// String returns the server spelling of the value.
func (s NeighborScope) String() string { return string(s) }

// Valid reports whether the scope names a supported traversal mode.
func (s NeighborScope) Valid() bool {
	return s == NeighborDepth || s == NeighborCloud || s == NeighborAll
}

// NeighborOptions controls the topology query. Omitted scope and hops default
// to depth and one hop. A supplied VLAN must be positive and limits devices, not necessarily links.
type NeighborOptions struct {
	Scope NeighborScope
	Hops  *int
	VLAN  *int
}

// Neighbors returns the server's map without pruning links or inferring edges.
func (s *Devices) Neighbors(ctx context.Context, ip netip.Addr, opts NeighborOptions) (NeighborMap, error) {
	if err := validateDevice(ip); err != nil {
		return NeighborMap{}, err
	}
	if opts.Scope != NeighborDefault && !opts.Scope.Valid() {
		return NeighborMap{}, fmt.Errorf("%w: invalid neighbor scope %q", ErrInvalidArgument, opts.Scope)
	}
	if opts.Hops != nil && *opts.Hops < 1 {
		return NeighborMap{}, invalidArgument("neighbor hops must be positive")
	}
	if opts.VLAN != nil && (*opts.VLAN == 0 || !validVLAN(*opts.VLAN)) {
		return NeighborMap{}, invalidArgument("VLAN must be in 1..4095")
	}
	query := make(url.Values)
	setString(query, "scope", string(opts.Scope))
	setInt(query, "hops", opts.Hops)
	setInt(query, "vlan", opts.VLAN)
	result, err := get[NeighborMap](ctx, s.owner(), apiPath("object", "device", ip.String(), "neighbors"), query)
	if err == nil && result.CenterNode != nil && !sameDevice(ip, *result.CenterNode) {
		return NeighborMap{}, ErrIdentityMismatch
	}
	return result, err
}
