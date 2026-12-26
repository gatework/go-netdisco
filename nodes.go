package netdisco

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// NodeInclude selects a relation embedded in each node list result.
type NodeInclude string

// Relations the server can include in each node row.
const (
	NodeIncludeWireless     NodeInclude = "wireless"
	NodeIncludeIPs          NodeInclude = "ips"
	NodeIncludeNetBIOS      NodeInclude = "netbios"
	NodeIncludeManufacturer NodeInclude = "manufacturer"
)

// String returns the server spelling of the value.
func (i NodeInclude) String() string { return string(i) }

// Valid reports whether the server can include this relation.
func (i NodeInclude) Valid() bool {
	switch i {
	case NodeIncludeWireless, NodeIncludeIPs, NodeIncludeNetBIOS, NodeIncludeManufacturer:
		return true
	}
	return false
}

// NodeListOptions controls VLAN node lists. ActiveOnly defaults to true.
type NodeListOptions struct {
	ActiveOnly *bool
	Include    []NodeInclude
}

// DeviceNodesOptions controls device node lists. PortContext defaults to false;
// enabling it asks the server for potentially expensive topology calculations.
type DeviceNodesOptions struct {
	ActiveOnly  *bool
	Include     []NodeInclude
	PortContext *bool
}

func nodeListQuery(active *bool, includes []NodeInclude) (url.Values, error) {
	query := make(url.Values)
	setBool(query, "active_only", active)
	values := make([]string, 0, len(includes))
	for _, include := range includes {
		if !include.Valid() {
			return nil, fmt.Errorf("%w: unsupported node include %q", ErrInvalidArgument, include)
		}
		values = append(values, string(include))
	}
	setString(query, "include", strings.Join(values, ","))
	return query, nil
}

// OnDevice returns node sightings for a canonical device IP. Unknown devices
// normally produce an empty list because this route searches node rows directly.
func (s *Nodes) OnDevice(ctx context.Context, ip netip.Addr, opts DeviceNodesOptions) ([]Node, error) {
	if err := validateDevice(ip); err != nil {
		return nil, err
	}
	query, err := nodeListQuery(opts.ActiveOnly, opts.Include)
	if err != nil {
		return nil, err
	}
	setBool(query, "port_context", opts.PortContext)
	rows, err := get[[]Node](ctx, s.owner(), apiPath("object", "device", ip.String(), "nodes"), query)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if !sameDevice(ip, rows[i].Switch) || !rows[i].matchesList(opts.ActiveOnly, opts.Include) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows, nil
}

// InVLAN returns node sightings in a numeric VLAN. This route has no port
// context option and normally returns an empty list for an unknown VLAN.
func (s *Nodes) InVLAN(ctx context.Context, vlan int, opts NodeListOptions) ([]Node, error) {
	if !validVLAN(vlan) {
		return nil, invalidArgument("VLAN must be in 0..4095")
	}
	query, err := nodeListQuery(opts.ActiveOnly, opts.Include)
	if err != nil {
		return nil, err
	}
	path := apiPath("object", "vlan", strconv.Itoa(vlan), "nodes")
	rows, err := get[[]Node](ctx, s.owner(), path, query)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		// The database stores VLANs as text. Compare the numeric value
		// without changing the spelling callers see.
		id, ok := nodeVLAN(rows[i].VLAN)
		if !ok || id != vlan {
			return nil, ErrIdentityMismatch
		}
		if !rows[i].matchesList(opts.ActiveOnly, opts.Include) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows, nil
}

// Active-only is the default on device and VLAN lists. Keep missing activity
// unknown, but do not accept an explicitly inactive row as a current sighting.
func (n Node) matchesActivity(only *bool) bool {
	if only != nil && !*only {
		return true
	}
	return n.Active == nil || *n.Active
}

func (n Node) matchesList(active *bool, includes []NodeInclude) bool {
	return n.matchesActivity(active) && validSighting(&n) &&
		(n.IPs != nil || !slices.Contains(includes, NodeIncludeIPs)) &&
		(n.Wireless != nil || !slices.Contains(includes, NodeIncludeWireless))
}
