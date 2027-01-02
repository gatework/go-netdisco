package netdisco

import (
	"context"
	"net/netip"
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
	if result.Kind() == NodeSearchEmpty {
		return []NodeIPSearchResult{}, nil
	}
	rows, ok := result.ByAddress()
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
	if result.Kind() == NodeSearchEmpty {
		return []NodeSighting{}, nil
	}
	rows, ok := result.ByMAC()
	if !ok {
		return nil, ErrIdentityMismatch
	}
	if rows.Sightings == nil {
		return nil, invalidResponse("node search omitted sightings")
	}
	for i := range rows.Sightings {
		if !validMACFor(rows.Sightings[i].MAC, canonical) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows.Sightings, nil
}

func exactNode(q string) NodeSearchOptions {
	return NodeSearchOptions{Q: q, Archived: new(true), Partial: new(false), ShowVendor: new(false), DevicePorts: new(false)}
}
