package netdisco

import (
	"context"
	"net/netip"
	"slices"
)

// BindingsByIP reads current and historical IP bindings with one node search.
// A NetBIOS-only result returns ErrIdentityMismatch because the server
// skipped its IP lookup. Mixed results expose only exact IP bindings.
// Records retain their individual VRFs, activity, learning routers and times.
func (s *Nodes) BindingsByIP(ctx context.Context, ip netip.Addr) ([]NodeIPSearchResult, error) {
	if err := validateDevice(ip); err != nil {
		return nil, err
	}
	result, err := s.Search(ctx, exactNode(ip.Unmap().String()))
	if err != nil {
		return nil, err
	}
	return result.BindingsForIP(ip)
}

// BindingsForIP checks an already returned address search without I/O.
// Use it with Search to choose whether to include archived bindings. A
// NetBIOS-only result cannot establish the requested IP's bindings.
// The returned slice is new. Its nested data is borrowed read-only.
func (r NodeSearchResult) BindingsForIP(ip netip.Addr) ([]NodeIPSearchResult, error) {
	if err := validateDevice(ip); err != nil {
		return nil, err
	}
	if r.Kind() == NodeSearchEmpty {
		return []NodeIPSearchResult{}, nil
	}
	rows, ok := r.ByAddress()
	if !ok {
		return nil, ErrIdentityMismatch
	}
	bindings := make([]NodeIPSearchResult, 0, len(rows.MACs))
	for _, match := range rows.MACs {
		binding, ok := match.IP()
		if !ok {
			continue
		}
		if !sameDevice(ip, binding.IP) || searchMAC(binding.MAC) == "" {
			return nil, ErrIdentityMismatch
		}
		if binding.RouterIP != nil && !validDeviceIP(*binding.RouterIP) {
			return nil, invalidResponse("invalid learning router address")
		}
		bindings = append(bindings, *binding)
	}
	if len(rows.MACs) > 0 && len(bindings) == 0 {
		return nil, ErrIdentityMismatch
	}
	return bindings, nil
}

// SightingsByMAC reads all sightings for a nonzero 48-bit MAC in one
// search, including historical rows and port context. No unique attachment
// or live reachability can be inferred from the results alone.
func (s *Nodes) SightingsByMAC(ctx context.Context, mac string) ([]NodeSighting, error) {
	canonical := searchMAC(mac)
	if canonical == "" {
		return nil, invalidArgument("expected a nonzero 48-bit MAC")
	}
	opts := exactNode(canonical)
	opts.PortContext = new(true)
	result, err := s.Search(ctx, opts)
	if err != nil {
		return nil, err
	}
	return result.sightingsForMAC(canonical)
}

// SightingsForMAC checks a previously returned MAC search without I/O.
// A missing sightings list is an incomplete response. No row is promoted to
// active solely because the caller requested non-archived data.
// The returned slice is new. Its nested data is borrowed read-only.
func (r NodeSearchResult) SightingsForMAC(mac string) ([]NodeSighting, error) {
	canonical := searchMAC(mac)
	if canonical == "" {
		return nil, invalidArgument("expected a nonzero 48-bit MAC")
	}
	rows, err := r.sightingsForMAC(canonical)
	return slices.Clone(rows), err
}

func (r NodeSearchResult) sightingsForMAC(canonical string) ([]NodeSighting, error) {
	if r.Kind() == NodeSearchEmpty {
		return []NodeSighting{}, nil
	}
	rows, ok := r.ByMAC()
	if !ok {
		return nil, ErrIdentityMismatch
	}
	if rows.Sightings == nil {
		return nil, invalidResponse("node search omitted sightings")
	}
	for i := range rows.Sightings {
		if count := rows.Sightings[i].PortMACCount; count != nil && *count < 0 {
			return nil, invalidResponse("invalid port MAC count")
		}
		if !validMACFor(rows.Sightings[i].MAC, canonical) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows.Sightings, nil
}

func exactNode(q string) NodeSearchOptions {
	return NodeSearchOptions{Q: q, Archived: new(true), Partial: new(false), ShowVendor: new(false), DevicePorts: new(false)}
}
