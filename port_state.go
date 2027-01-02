package netdisco

import (
	"context"
	"math"
	"net/netip"
)

// PortState is the latest recorded link state and device discovery time.
// Nil fields are unknown. LastDiscover is the original device timestamp.
// IfIndex is an IF-MIB index in 1..2147483647 when known. Admin, Oper, STP
// and ErrorDisableCause retain the server's original text.
type PortState struct {
	Address           netip.Addr `json:"address"`
	Port              string     `json:"port"`
	IfIndex           *int64     `json:"if_index"`
	Admin             *string    `json:"admin"`
	Oper              *string    `json:"oper"`
	STP               *string    `json:"stp,omitempty"`
	ErrorDisableCause *string    `json:"error_disable_cause,omitempty"`
	PVID              *int64     `json:"pvid"`
	Uplink            *bool      `json:"uplink"`
	LastDiscover      *string    `json:"last_discover"`
}

// State reads the device, port and optional properties under one deadline.
// A missing or zero ifIndex leaves IfIndex nil. Out-of-range indices fail
// the properties step with ErrInvalidResponse. The three business reads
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
	return projectPortState(ref.device, &d, &p, props)
}

// State projects the device, port and optional properties without network I/O.
// It checks the identities of those records and returns independent fields.
// It ignores unrelated evidence such as neighbors and node sightings.
func (o PortObservation) State() (PortState, error) {
	ip, err := netip.ParseAddr(o.Device.IP)
	if err != nil || ip.Zone() != "" || o.Device.MAC != nil && !validMAC(*o.Device.MAC) {
		return PortState{}, &ObservationError{Step: ObservationStepDevice, Err: ErrIdentityMismatch}
	}
	if !sameDevice(ip, o.Port.IP) || !validPortRow(&o.Port) {
		return PortState{}, &ObservationError{Step: ObservationStepPort, Err: ErrIdentityMismatch}
	}
	if props := o.Properties; props != nil && (!sameDevice(ip, props.IP) || props.Port != o.Port.Port) {
		return PortState{}, &ObservationError{Step: ObservationStepProperties, Err: ErrIdentityMismatch}
	}
	state, err := projectPortState(ip.Unmap(), &o.Device, &o.Port, o.Properties)
	if err != nil {
		return PortState{}, err
	}
	detach(&state.Admin, &state.Oper, &state.STP, &state.ErrorDisableCause, &state.LastDiscover)
	detach(&state.IfIndex, &state.PVID)
	detach(&state.Uplink)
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

// Both callers validate the source identities before projection. The network
// read owns its decoded records. A caller reusing an observation detaches them.
func projectPortState(ip netip.Addr, d *Device, p *DevicePort, props *DevicePortProperties) (PortState, error) {
	state := PortState{
		Address: ip, Port: p.Port, Admin: p.UpAdmin, Oper: p.Up, STP: p.STP,
		PVID: p.PVID, Uplink: p.IsUplink, LastDiscover: d.LastDiscover,
	}
	if props == nil {
		return state, nil
	}
	state.ErrorDisableCause = props.ErrorDisableCause
	if index := props.IfIndex; index != nil && *index != 0 {
		if *index < 1 || *index > math.MaxInt32 {
			return PortState{}, &ObservationError{Step: ObservationStepProperties, Err: invalidResponse("invalid port ifIndex")}
		}
		state.IfIndex = index
	}
	return state, nil
}
