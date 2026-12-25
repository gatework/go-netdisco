package netdisco

import "context"

// Get returns a port by canonical device IP and the unescaped port name.
func (s *Ports) Get(ctx context.Context, ref PortRef) (DevicePort, error) {
	return portObject[DevicePort](ctx, s.owner(), ref, "")
}

// Nodes returns all node sightings associated with a port.
func (s *Ports) Nodes(ctx context.Context, ref PortRef) ([]Node, error) {
	return portObject[[]Node](ctx, s.owner(), ref, "nodes")
}

// ActiveNodes returns only active sightings on a port.
func (s *Ports) ActiveNodes(ctx context.Context, ref PortRef) ([]Node, error) {
	return portObject[[]Node](ctx, s.owner(), ref, "active_nodes")
}

// NodesWithAge returns all sightings with a server-formatted age.
func (s *Ports) NodesWithAge(ctx context.Context, ref PortRef) ([]NodeWithAge, error) {
	return portObject[[]NodeWithAge](ctx, s.owner(), ref, "nodes_with_age")
}

// ActiveNodesWithAge returns active sightings with a server-formatted age.
func (s *Ports) ActiveNodesWithAge(ctx context.Context, ref PortRef) ([]NodeWithAge, error) {
	return portObject[[]NodeWithAge](ctx, s.owner(), ref, "active_nodes_with_age")
}

// PortVLANs returns tagged and untagged VLAN associations for a port.
func (s *Ports) PortVLANs(ctx context.Context, ref PortRef) ([]DevicePortVLAN, error) {
	return portObject[[]DevicePortVLAN](ctx, s.owner(), ref, "port_vlans")
}

// VLANs returns the device VLAN records associated with a port.
func (s *Ports) VLANs(ctx context.Context, ref PortRef) ([]DeviceVLAN, error) {
	return portObject[[]DeviceVLAN](ctx, s.owner(), ref, "vlans")
}

// Logs returns port audit entries.
func (s *Ports) Logs(ctx context.Context, ref PortRef) ([]DevicePortLog, error) {
	return portObject[[]DevicePortLog](ctx, s.owner(), ref, "logs")
}

// SSIDs returns every BSSID on the port. The upstream path is singular "ssid".
func (s *Ports) SSIDs(ctx context.Context, ref PortRef) ([]DevicePortSSID, error) {
	return portObject[[]DevicePortSSID](ctx, s.owner(), ref, "ssid")
}

// Power returns one PoE record. An absent relation is an HTTP 404 error.
func (s *Ports) Power(ctx context.Context, ref PortRef) (DevicePortPower, error) {
	return portObject[DevicePortPower](ctx, s.owner(), ref, "power")
}

// Properties returns one properties record. An absent relation is an HTTP 404.
func (s *Ports) Properties(ctx context.Context, ref PortRef) (DevicePortProperties, error) {
	return portObject[DevicePortProperties](ctx, s.owner(), ref, "properties")
}

// Wireless returns one radio record. An absent relation is an HTTP 404.
func (s *Ports) Wireless(ctx context.Context, ref PortRef) (DevicePortWireless, error) {
	return portObject[DevicePortWireless](ctx, s.owner(), ref, "wireless")
}

// AggregateMaster returns this member's LAG master. No master yields HTTP 404.
func (s *Ports) AggregateMaster(ctx context.Context, ref PortRef) (DevicePort, error) {
	return portObject[DevicePort](ctx, s.owner(), ref, "agg_master")
}

// Neighbor returns the discovered neighbor device. No relation yields HTTP 404.
// Unlike Devices.Get, this route does not add a PoE summary.
func (s *Ports) Neighbor(ctx context.Context, ref PortRef) (Device, error) {
	return portObject[Device](ctx, s.owner(), ref, "neighbor")
}

// LastNode returns the latest sighting. A port without a sighting yields 404.
func (s *Ports) LastNode(ctx context.Context, ref PortRef) (LastNode, error) {
	return portObject[LastNode](ctx, s.owner(), ref, "last_node")
}
