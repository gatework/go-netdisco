package netdisco

import (
	"context"
	"net/netip"
)

// Activity reports only the server's active flag. Recency is independent.
type Activity string

// A missing flag does not establish either current or historical activity.
const (
	ActivityUnknown    Activity = ""
	ActivityCurrent    Activity = "current"
	ActivityHistorical Activity = "historical"
)

// Activity reports whether Netdisco marks this sighting as active.
func (n Node) Activity() Activity { return activity(n.Active) }

// Activity reports whether Netdisco marks this address binding as active.
func (n NodeIP) Activity() Activity { return activity(n.Active) }

func activity(active *bool) Activity {
	if active == nil {
		return ActivityUnknown
	}
	if *active {
		return ActivityCurrent
	}
	return ActivityHistorical
}

// PortObservation combines the inventory and relationships of one port.
// Optional singular relations absent upstream are nil. Nodes are returned
// by the active-only endpoint. Check Activity and TimeLast on each sighting
// and each IP separately. The API provides no transactional snapshot.
type PortObservation struct {
	Device          Device                `json:"device"`
	Port            DevicePort            `json:"port"`
	Properties      *DevicePortProperties `json:"properties"`
	AggregateMaster *DevicePort           `json:"aggregate_master"`
	Neighbor        *Device               `json:"neighbor"`
	VLANs           []DevicePortVLAN      `json:"vlans"`
	Nodes           []Node                `json:"nodes"`
}

// Observe reads a port and its relations under one deadline. It never
// dispatches discovery, follows another device or infers active reachability.
func (s *Ports) Observe(ctx context.Context, ref PortRef) (PortObservation, error) {
	c := s.owner()
	if c == nil || c.base == nil {
		return PortObservation{}, errNoClient
	}
	if ctx == nil {
		return PortObservation{}, invalidArgument("nil context")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	device, err := c.Devices.Get(ctx, ref.device)
	if err != nil {
		return PortObservation{}, &ObservationError{Step: ObservationStepDevice, Err: err}
	}
	o, err := s.observePort(ctx, ref)
	if err != nil {
		return PortObservation{}, err
	}
	o.Device = device
	rows, err := c.observeNodes(ctx, ref.device)
	if err != nil {
		return PortObservation{}, &ObservationError{Step: ObservationStepNodes, Err: err}
	}
	for i := range rows {
		if rows[i].Port == ref.name {
			o.Nodes = append(o.Nodes, rows[i])
		}
	}
	if err := ctx.Err(); err != nil {
		return PortObservation{}, err
	}
	return o, nil
}

func (s *Ports) observePort(ctx context.Context, ref PortRef) (PortObservation, error) {
	var o PortObservation
	var err error
	if o.Port, o.Properties, err = s.portDetails(ctx, ref); err != nil {
		return PortObservation{}, err
	}
	if o.AggregateMaster, err = optionalRelation(s.AggregateMaster(ctx, ref)); err != nil {
		return PortObservation{}, &ObservationError{Step: ObservationStepAggregateMaster, Err: err}
	}
	if o.AggregateMaster != nil && o.Port.SlaveOf != nil && o.AggregateMaster.Port != *o.Port.SlaveOf {
		return PortObservation{}, &ObservationError{Step: ObservationStepAggregateMaster, Err: ErrIdentityMismatch}
	}
	if o.Neighbor, err = optionalRelation(s.Neighbor(ctx, ref)); err != nil {
		return PortObservation{}, &ObservationError{Step: ObservationStepNeighbor, Err: err}
	}
	if o.VLANs, err = s.PortVLANs(ctx, ref); err != nil {
		return PortObservation{}, &ObservationError{Step: ObservationStepVLANs, Err: err}
	}
	o.Nodes = []Node{}
	return o, nil
}

func (c *Client) observeNodes(ctx context.Context, ip netip.Addr) ([]Node, error) {
	return c.Nodes.OnDevice(ctx, ip, DeviceNodesOptions{
		ActiveOnly: new(true), Include: []NodeInclude{NodeIncludeIPs}, PortContext: new(true),
	})
}

func optionalRelation[T any](v T, err error) (*T, error) {
	if err == nil {
		return &v, nil
	}
	// A nested status can come from a transport or session exchange.
	if IsNotFound(err) {
		return nil, nil //nolint:nilnil // HTTP 404 is the documented absence of a singular relation.
	}
	return nil, err
}
