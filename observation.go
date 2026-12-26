package netdisco

import (
	"context"
	"errors"
	"net/http"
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
	var o PortObservation
	var err error
	if o.Device, err = c.Devices.Get(ctx, ref.device); err != nil {
		return PortObservation{}, err
	}
	if o.Port, err = s.Get(ctx, ref); err != nil {
		return PortObservation{}, err
	}
	if o.Properties, err = optionalRelation(s.Properties(ctx, ref)); err != nil {
		return PortObservation{}, err
	}
	if o.AggregateMaster, err = optionalRelation(s.AggregateMaster(ctx, ref)); err != nil {
		return PortObservation{}, err
	}
	if o.AggregateMaster != nil && (o.AggregateMaster.Port == ref.name || o.Port.SlaveOf != nil && o.AggregateMaster.Port != *o.Port.SlaveOf) {
		return PortObservation{}, ErrIdentityMismatch
	}
	if o.Neighbor, err = optionalRelation(s.Neighbor(ctx, ref)); err != nil {
		return PortObservation{}, err
	}
	if o.VLANs, err = s.PortVLANs(ctx, ref); err != nil {
		return PortObservation{}, err
	}
	rows, err := c.Nodes.OnDevice(ctx, ref.device, DeviceNodesOptions{
		ActiveOnly: new(true), Include: []NodeInclude{NodeIncludeIPs}, PortContext: new(true),
	})
	if err != nil {
		return PortObservation{}, err
	}
	o.Nodes = []Node{}
	for i := range rows {
		if rows[i].Port == ref.name {
			o.Nodes = append(o.Nodes, rows[i])
		}
	}
	return o, nil
}

func optionalRelation[T any](v T, err error) (*T, error) {
	if err == nil {
		return &v, nil
	}
	// A nested status can come from a transport or session exchange.
	if status, ok := err.(*HTTPError); ok && status.StatusCode == http.StatusNotFound && errors.Unwrap(status) == nil { //nolint:errorlint // Only an actual, complete HTTP response proves absence.
		return nil, nil //nolint:nilnil // HTTP 404 is the documented absence of a singular relation.
	}
	return nil, err
}
