package netdisco

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
)

// Get returns a device by its canonical IP, including its optional PoE summary.
func (s *Devices) Get(ctx context.Context, ip netip.Addr) (Device, error) {
	return deviceObject[Device](ctx, s.owner(), ip, "")
}

// IPs returns the device's interface addresses.
func (s *Devices) IPs(ctx context.Context, ip netip.Addr) ([]DeviceIP, error) {
	return deviceObject[[]DeviceIP](ctx, s.owner(), ip, "device_ips")
}

// VLANs returns the VLANs known by a device.
func (s *Devices) VLANs(ctx context.Context, ip netip.Addr) ([]DeviceVLAN, error) {
	return deviceObject[[]DeviceVLAN](ctx, s.owner(), ip, "vlans")
}

// Ports returns the device's ports.
func (s *Devices) Ports(ctx context.Context, ip netip.Addr) ([]DevicePort, error) {
	return deviceObject[[]DevicePort](ctx, s.owner(), ip, "ports")
}

// Modules returns the device's inventory modules.
func (s *Devices) Modules(ctx context.Context, ip netip.Addr) ([]DeviceModule, error) {
	return deviceObject[[]DeviceModule](ctx, s.owner(), ip, "modules")
}

// PortVLANs returns tagged and untagged port VLAN associations.
func (s *Devices) PortVLANs(ctx context.Context, ip netip.Addr) ([]DevicePortVLAN, error) {
	return deviceObject[[]DevicePortVLAN](ctx, s.owner(), ip, "port_vlans")
}

// WirelessPorts returns radio settings for a device's wireless ports.
func (s *Devices) WirelessPorts(ctx context.Context, ip netip.Addr) ([]DevicePortWireless, error) {
	return deviceObject[[]DevicePortWireless](ctx, s.owner(), ip, "wireless_ports")
}

// SSIDs returns all SSID/BSSID records on a device.
func (s *Devices) SSIDs(ctx context.Context, ip netip.Addr) ([]DevicePortSSID, error) {
	return deviceObject[[]DevicePortSSID](ctx, s.owner(), ip, "ssids")
}

// PoweredPorts returns ports with recorded PoE capability.
func (s *Devices) PoweredPorts(ctx context.Context, ip netip.Addr) ([]DevicePortPower, error) {
	return deviceObject[[]DevicePortPower](ctx, s.owner(), ip, "powered_ports")
}

// PowerModules returns power modules with their calculated port statistics.
// The server can return an empty list for both missing data and query failure.
func (s *Devices) PowerModules(ctx context.Context, ip netip.Addr) ([]DevicePowerModule, error) {
	return deviceObject[[]DevicePowerModule](ctx, s.owner(), ip, "power_modules")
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
// to depth and one hop. VLAN limits the returned devices, not necessarily links.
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
		return NeighborMap{}, fmt.Errorf("netdisco: invalid neighbor scope %q", opts.Scope)
	}
	if opts.Hops != nil && *opts.Hops < 1 {
		return NeighborMap{}, errors.New("netdisco: neighbor hops must be positive")
	}
	if opts.VLAN != nil && *opts.VLAN < 0 {
		return NeighborMap{}, errors.New("netdisco: VLAN must not be negative")
	}
	query := make(url.Values)
	setString(query, "scope", string(opts.Scope))
	setInt(query, "hops", opts.Hops)
	setInt(query, "vlan", opts.VLAN)
	return get[NeighborMap](ctx, s.owner(), apiPath("object", "device", ip.String(), "neighbors"), query)
}
