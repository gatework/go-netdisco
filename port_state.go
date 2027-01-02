package netdisco

import (
	"context"
	"net/netip"
)

// PortState is the latest recorded link state and device discovery time.
// Nil fields are unknown. LastDiscover is the original device timestamp.
type PortState struct {
	Address      netip.Addr `json:"address"`
	Port         string     `json:"port"`
	IfIndex      *int64     `json:"if_index"`
	Admin        *string    `json:"admin"`
	Oper         *string    `json:"oper"`
	PVID         *int64     `json:"pvid"`
	Uplink       *bool      `json:"uplink"`
	LastDiscover *string    `json:"last_discover"`
}

// State reads the device, port and optional properties under one deadline.
// A missing properties record leaves IfIndex nil. The three business reads
// do not fetch neighbors, VLANs or endpoints and never schedule discovery.
func (s *Ports) State(ctx context.Context, ref PortRef) (PortState, error) {
	c := s.owner()
	if c == nil || c.base == nil {
		return PortState{}, errNoClient
	}
	if ctx == nil || !ref.device.IsValid() {
		return PortState{}, invalidArgument("a context and valid port reference are required")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	d, err := c.Devices.Get(ctx, ref.device)
	if err != nil {
		return PortState{}, &ObservationError{Step: ObservationStepDevice, Err: err}
	}
	p, props, err := s.portDetails(ctx, ref)
	if err != nil {
		return PortState{}, err
	}
	if err := ctx.Err(); err != nil {
		return PortState{}, err
	}
	state := PortState{
		Address: ref.device, Port: p.Port, Admin: p.UpAdmin, Oper: p.Up,
		PVID: p.PVID, Uplink: p.IsUplink, LastDiscover: d.LastDiscover,
	}
	if props != nil {
		state.IfIndex = props.IfIndex
	}
	return state, nil
}

func (s *Ports) portDetails(ctx context.Context, ref PortRef) (DevicePort, *DevicePortProperties, error) {
	p, err := s.Get(ctx, ref)
	if err != nil {
		return DevicePort{}, nil, &ObservationError{Step: ObservationStepPort, Err: err}
	}
	props, err := optionalRelation(s.Properties(ctx, ref))
	if err != nil {
		return DevicePort{}, nil, &ObservationError{Step: ObservationStepProperties, Err: err}
	}
	return p, props, nil
}
