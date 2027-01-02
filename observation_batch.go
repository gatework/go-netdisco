package netdisco

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
)

// MaxObserveBatchSize limits the input count, including repeated ports.
const MaxObserveBatchSize = 64

// PortObservationResult describes one input position. On failure Err is
// non-nil and Observation is zero. Check Err before projecting any data.
type PortObservationResult struct {
	Observation PortObservation
	Err         error `json:"-"`
}

// ObserveBatch reads up to MaxObserveBatchSize references under one deadline.
// Results follow input order, and repeated references have independent data.
// Invalid input or cancellation returns no results. A device, authentication,
// identity or shared node failure invalidates all results on that device.
// Other failures affect only the requested port. No data survives across calls.
func (s *Ports) ObserveBatch(ctx context.Context, refs []PortRef) ([]PortObservationResult, error) {
	c := s.owner()
	if c == nil || c.base == nil {
		return nil, errNoClient
	}
	if ctx == nil || len(refs) == 0 || len(refs) > MaxObserveBatchSize {
		return nil, invalidArgument("a context and 1..64 port references are required")
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var devices []netip.Addr
	groups := make(map[netip.Addr][]int)
	for i, ref := range refs {
		if !ref.device.IsValid() {
			return nil, invalidArgument("invalid port reference")
		}
		if groups[ref.device] == nil {
			devices = append(devices, ref.device)
		}
		groups[ref.device] = append(groups[ref.device], i)
	}
	out := make([]PortObservationResult, len(refs))
	for _, ip := range devices {
		indices := groups[ip]
		if err := s.observeDevice(ctx, refs, indices, out); err != nil {
			invalidateObservations(refs, indices, out, err)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Ports) observeDevice(ctx context.Context, refs []PortRef, indices []int, out []PortObservationResult) error {
	ip := refs[indices[0]].device
	device, err := s.client.Devices.Get(ctx, ip)
	if err != nil {
		return &ObservationError{Step: ObservationStepDevice, Err: err}
	}
	first := make(map[string]int, len(indices))
	loaded := false
	for _, i := range indices {
		ref := refs[i]
		if slot, duplicate := first[ref.name]; duplicate {
			// All ports may fail before any node lookup or distribution.
			out[i].Err = out[slot].Err
			continue
		}
		first[ref.name] = i
		observation, err := s.observePort(ctx, ref)
		if err != nil {
			if abortDevice(err) || ctx.Err() != nil {
				return err
			}
			out[i].Err = err
			continue
		}
		loaded = true
		out[i].Observation = observation
	}
	if !loaded {
		return nil
	}
	nodes, err := s.client.observeNodes(ctx, ip)
	if err != nil {
		return &ObservationError{Step: ObservationStepNodes, Err: err}
	}
	// OnDevice validates all rows, including those for unrelated ports.
	for i := range nodes {
		if slot, ok := first[nodes[i].Port]; ok && out[slot].Err == nil {
			o := &out[slot].Observation
			o.Nodes = append(o.Nodes, nodes[i])
		}
	}
	return distributeObservations(ctx, device, refs, indices, first, out)
}

func abortDevice(err error) bool {
	request, ok := errors.AsType[*RequestError](err)
	if !ok || request.Phase == PhaseDecode {
		return errors.Is(err, ErrIdentityMismatch)
	}
	if request.Phase == PhaseAuthentication || request.Phase == PhaseTenantBootstrap {
		return true
	}
	// Only a direct HTTP rejection applies to this device. A delegated
	// transport can wrap a status from an unrelated exchange.
	status, ok := request.cause.(*HTTPError) //nolint:errorlint // Never search the nested error chain for authorization.
	return ok && (status.StatusCode == http.StatusUnauthorized || status.StatusCode == http.StatusForbidden)
}

func distributeObservations(ctx context.Context, device Device, refs []PortRef, indices []int, first map[string]int, out []PortObservationResult) error {
	assigned := false
	for _, i := range indices {
		if err := ctx.Err(); err != nil {
			return err
		}
		slot := first[refs[i].name]
		switch {
		case out[i].Err != nil:
			continue
		case i != slot:
			out[i].Observation = out[slot].Observation.clone()
		case assigned:
			out[i].Observation.Device = device.clone()
		default:
			out[i].Observation.Device = device
			assigned = true
		}
	}
	return nil
}
