package netdisco

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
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
			for _, i := range indices {
				out[i] = PortObservationResult{Err: err}
			}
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
		return err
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
		return err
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
	if errors.Is(err, ErrIdentityMismatch) {
		return true
	}
	request, ok := errors.AsType[*RequestError](err)
	if ok && (request.Phase == PhaseAuthentication || request.Phase == PhaseTenantBootstrap) {
		return true
	}
	status, ok := errors.AsType[*HTTPError](err)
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
			if err := copyObservation(&out[i].Observation, &out[slot].Observation); err != nil {
				return err
			}
		case assigned:
			if err := copyObservation(&out[i].Observation.Device, &device); err != nil {
				return err
			}
		default:
			out[i].Observation.Device = device
			assigned = true
		}
	}
	return nil
}

// Only repeated values need a deep copy. Use the model's JSON representation
// to preserve nullable pointers and nil versus empty collections as it evolves.
func copyObservation[T Device | PortObservation](dst, src *T) error {
	body, err := jsonv2.Marshal(src, json.DefaultOptionsV1(), marshalCopyFields)
	if err != nil {
		return &diagnosticError{operation: "encode observation copy", cause: err}
	}
	if err := jsonv2.Unmarshal(body, dst, json.DefaultOptionsV1(), unmarshalCopyFields); err != nil {
		return &diagnosticError{operation: "decode observation copy", cause: err}
	}
	return nil
}

// Treat custom values as bytes for the private round trip. Marshaling a
// RawMessage as JSON directly can change whitespace and HTML escaping.
var marshalCopyFields = jsonv2.WithMarshalers(jsonv2.MarshalFunc(func(fields JSONFields) ([]byte, error) {
	var raw map[string][]byte
	if fields != nil {
		raw = make(map[string][]byte, len(fields))
		for k, value := range fields {
			raw[k] = value
		}
	}
	return json.Marshal(raw)
}))

var unmarshalCopyFields = jsonv2.WithUnmarshalers(jsonv2.UnmarshalFunc(func(data []byte, fields *JSONFields) error {
	var raw map[string][]byte
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw != nil {
		*fields = make(JSONFields, len(raw))
		for k, value := range raw {
			(*fields)[k] = value
		}
	}
	return nil
}))
