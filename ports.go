package netdisco

import (
	"context"
)

// Get returns a port by canonical device IP and the unescaped port name.
func (s *Ports) Get(ctx context.Context, ref PortRef) (DevicePort, error) {
	row, err := portObject[DevicePort](ctx, s.owner(), ref, "")
	if err == nil && (!ref.matches(row.IP, row.Port) || !validPortRow(&row)) {
		return DevicePort{}, ErrIdentityMismatch
	}
	return row, err
}

// Nodes returns all node sightings associated with a port.
func (s *Ports) Nodes(ctx context.Context, ref PortRef) ([]Node, error) {
	return portRows(ctx, s.owner(), ref, "nodes", func(r *Node, ref PortRef) bool { return ref.matches(r.Switch, r.Port) && validSighting(r) })
}

// ActiveNodes returns only active sightings on a port.
func (s *Ports) ActiveNodes(ctx context.Context, ref PortRef) ([]Node, error) {
	return portRows(ctx, s.owner(), ref, "active_nodes", func(r *Node, ref PortRef) bool {
		return ref.matches(r.Switch, r.Port) && r.matchesActivity(nil) && validSighting(r)
	})
}

// NodesWithAge returns all sightings with a server-formatted age.
func (s *Ports) NodesWithAge(ctx context.Context, ref PortRef) ([]NodeWithAge, error) {
	return portRows(ctx, s.owner(), ref, "nodes_with_age", func(r *NodeWithAge, ref PortRef) bool { return ref.matches(r.Switch, r.Port) && validSighting(&r.Node) })
}

// ActiveNodesWithAge returns active sightings with a server-formatted age.
func (s *Ports) ActiveNodesWithAge(ctx context.Context, ref PortRef) ([]NodeWithAge, error) {
	return portRows(ctx, s.owner(), ref, "active_nodes_with_age", func(r *NodeWithAge, ref PortRef) bool {
		return ref.matches(r.Switch, r.Port) && r.matchesActivity(nil) && validSighting(&r.Node)
	})
}

// PortVLANs returns tagged and untagged VLAN associations for a port.
func (s *Ports) PortVLANs(ctx context.Context, ref PortRef) ([]DevicePortVLAN, error) {
	return portRows(ctx, s.owner(), ref, "port_vlans", func(r *DevicePortVLAN, ref PortRef) bool { return ref.matches(r.IP, r.Port) && validVLANID(r.VLAN) })
}

// VLANs returns the device VLAN records associated with a port.
func (s *Ports) VLANs(ctx context.Context, ref PortRef) ([]DeviceVLAN, error) {
	return portRows(ctx, s.owner(), ref, "vlans", func(r *DeviceVLAN, ref PortRef) bool { return sameDevice(ref.device, r.IP) })
}

// Logs returns port audit entries.
func (s *Ports) Logs(ctx context.Context, ref PortRef) ([]DevicePortLog, error) {
	return portRows(ctx, s.owner(), ref, "logs", func(r *DevicePortLog, ref PortRef) bool {
		return r.IP != nil && r.Port != nil && ref.matches(*r.IP, *r.Port)
	})
}

// SSIDs returns every BSSID on the port. The upstream path is singular "ssid".
func (s *Ports) SSIDs(ctx context.Context, ref PortRef) ([]DevicePortSSID, error) {
	return portRows(ctx, s.owner(), ref, "ssid", func(r *DevicePortSSID, ref PortRef) bool { return ref.matches(r.IP, r.Port) && validMAC(r.BSSID) })
}

// Power returns one PoE record. An absent relation is an HTTP 404 error.
func (s *Ports) Power(ctx context.Context, ref PortRef) (DevicePortPower, error) {
	row, err := portObject[DevicePortPower](ctx, s.owner(), ref, "power")
	if err == nil && !ref.matches(row.IP, row.Port) {
		return DevicePortPower{}, ErrIdentityMismatch
	}
	return row, err
}

// Properties returns one properties record. An absent relation is an HTTP 404.
func (s *Ports) Properties(ctx context.Context, ref PortRef) (DevicePortProperties, error) {
	row, err := portObject[DevicePortProperties](ctx, s.owner(), ref, "properties")
	if err == nil && !ref.matches(row.IP, row.Port) {
		return DevicePortProperties{}, ErrIdentityMismatch
	}
	return row, err
}

// Wireless returns one radio record. An absent relation is an HTTP 404.
func (s *Ports) Wireless(ctx context.Context, ref PortRef) (DevicePortWireless, error) {
	row, err := portObject[DevicePortWireless](ctx, s.owner(), ref, "wireless")
	if err == nil && !ref.matches(row.IP, row.Port) {
		return DevicePortWireless{}, ErrIdentityMismatch
	}
	return row, err
}

// AggregateMaster returns this member's LAG master. No master yields HTTP 404.
func (s *Ports) AggregateMaster(ctx context.Context, ref PortRef) (DevicePort, error) {
	row, err := portObject[DevicePort](ctx, s.owner(), ref, "agg_master")
	if err == nil && (!sameDevice(ref.device, row.IP) || row.Port == ref.name || !validPortRow(&row)) {
		return DevicePort{}, ErrIdentityMismatch
	}
	return row, err
}

// Neighbor returns the discovered neighbor device. No relation yields HTTP 404.
// Unlike Devices.Get, this route does not add a PoE summary.
func (s *Ports) Neighbor(ctx context.Context, ref PortRef) (Device, error) {
	row, err := portObject[Device](ctx, s.owner(), ref, "neighbor")
	if err == nil && (!validDeviceIP(row.IP) || row.MAC != nil && !validMAC(*row.MAC)) {
		return Device{}, ErrIdentityMismatch
	}
	return row, err
}

// LastNode returns the latest sighting. A port without a sighting yields 404.
func (s *Ports) LastNode(ctx context.Context, ref PortRef) (LastNode, error) {
	row, err := portObject[LastNode](ctx, s.owner(), ref, "last_node")
	if err == nil && (!ref.matches(row.Switch, row.Port) || !validSighting(&row.Node)) {
		return LastNode{}, ErrIdentityMismatch
	}
	return row, err
}
