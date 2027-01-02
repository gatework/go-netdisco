package netdisco

import (
	"context"
	"math"
	"net/netip"
	"net/url"
	"strings"
)

// IPInventoryRow is the server-selected binding for one IP. Time values retain
// the server's timestamp text, without assuming a timezone.
type IPInventoryRow struct {
	IP        string  `json:"ip"`
	MAC       *string `json:"mac"`
	DNS       *string `json:"dns"`
	TimeFirst *string `json:"time_first"`
	TimeLast  *string `json:"time_last"`
	Active    *bool   `json:"active"`
	Node      *bool   `json:"node"`
	Age       *string `json:"age"`
	NBName    *string `json:"nbname"`
	Vendor    *string `json:"vendor"`
}

// SubnetUtilizationRow contains subnet size and observed-address utilization.
// SubnetSize is the server's floating-point power-of-two result; IPv6 subnet
// sizes can exceed the range of an integer.
type SubnetUtilizationRow struct {
	Subnet     string  `json:"subnet"`
	SubnetSize float64 `json:"subnet_size"`
	Active     int64   `json:"active"`
	Percent    float64 `json:"percent"`
}

// NodeMultipleIPsRow identifies a node and its active-IP count.
type NodeMultipleIPsRow struct {
	MAC     string  `json:"mac"`
	Switch  string  `json:"switch"`
	Port    string  `json:"port"`
	DNS     *string `json:"dns"`
	Name    *string `json:"name"`
	IPCount int64   `json:"ip_count"`
	Vendor  *string `json:"vendor"`
}

// DiscoveredNodeRow is an LLDP/CDP neighbor not matched to a known device port.
type DiscoveredNodeRow struct {
	IP         string  `json:"ip"`
	DNS        *string `json:"dns"`
	Name       *string `json:"name"`
	Port       string  `json:"port"`
	RemoteIP   *string `json:"remote_ip"`
	RemotePort *string `json:"remote_port"`
	RemoteType *string `json:"remote_type"`
	RemoteID   *string `json:"remote_id"`
}

// DuplicatePrivateNetworkRow lists occurrences of a duplicated private subnet.
type DuplicatePrivateNetworkRow struct {
	Subnet string   `json:"subnet"`
	Count  int64    `json:"count"`
	Seen   []string `json:"seen"`
}

// NodesWithMultipleIPs lists nodes with multiple active IP bindings.
func (r *Reports) NodesWithMultipleIPs(ctx context.Context) ([]NodeMultipleIPsRow, error) {
	type wire struct {
		NodeMultipleIPsRow
		IPCount *int64 `json:"ip_count"`
	}
	return r.project(ctx, reportNodesWithMultipleIPs, nil, func(v wire) (NodeMultipleIPsRow, error) {
		if searchMAC(v.MAC) == "" || !reportPort(v.Switch, v.Port) {
			return NodeMultipleIPsRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.IPCount) {
			return NodeMultipleIPsRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.NodeMultipleIPsRow
		out.IPCount = *v.IPCount
		return out, nil
	})
}

// DuplicatePrivateNetworks lists private subnets reported more than once.
func (r *Reports) DuplicatePrivateNetworks(ctx context.Context) ([]DuplicatePrivateNetworkRow, error) {
	type wire struct {
		DuplicatePrivateNetworkRow
		Count *int64 `json:"count"`
	}
	return r.project(ctx, reportDuplicatePrivateNetworks, nil, func(v wire) (DuplicatePrivateNetworkRow, error) {
		if !reportCounts(v.Count) {
			return DuplicatePrivateNetworkRow{}, invalidResponse("missing or negative report measurement")
		}
		prefix, err := netip.ParsePrefix(v.Subnet)
		if err != nil || prefix != prefix.Masked() {
			return DuplicatePrivateNetworkRow{}, ErrIdentityMismatch
		}
		out := v.DuplicatePrivateNetworkRow
		out.Count = *v.Count
		return out, nil
	})
}

// IPInventoryOptions selects a subnet's device and node address bindings.
// Limit defaults to 256 and the server caps it at 8192; there is no offset.
// Never includes unused addresses and is supported only for IPv4 by 2.117002.
type IPInventoryOptions struct {
	Subnet    *netip.Prefix
	DateRange *DateRange
	AgeInvert *bool
	Never     *bool
	Limit     *int
}

func networkQuery(subnet *netip.Prefix, dates *DateRange, invert *bool) (url.Values, error) {
	q := url.Values{}
	if subnet != nil {
		if !subnet.IsValid() {
			return nil, invalidArgument("invalid subnet prefix")
		}
		q.Set("subnet", subnet.String())
	}
	if err := setDateRange(q, dates); err != nil {
		return nil, err
	}
	setBool(q, "age_invert", invert)
	return q, nil
}

// IPInventory returns at most Limit distinct IP bindings, not a pageable result.
// A nil subnet keeps the server default. Use Nodes.BindingsByIP for one host.
func (r *Reports) IPInventory(ctx context.Context, opts *IPInventoryOptions) ([]IPInventoryRow, error) {
	if opts == nil {
		opts = new(IPInventoryOptions)
	}
	q, err := networkQuery(opts.Subnet, opts.DateRange, opts.AgeInvert)
	if err != nil {
		return nil, err
	}
	if opts.Never != nil && *opts.Never && opts.Subnet != nil && !opts.Subnet.Addr().Is4() {
		return nil, invalidArgument("unused address inventory requires IPv4")
	}
	// Netdisco rewrites any subnet with an all-zero IPv4 address to
	// 0.0.0.0/32, which would make a wider inventory look empty.
	if opts.Subnet != nil && opts.Subnet.Addr() == netip.IPv4Unspecified() && opts.Subnet.Bits() < 32 {
		return nil, invalidArgument("server would replace an all-zero IPv4 subnet")
	}
	limit := 256
	if opts.Limit != nil {
		if *opts.Limit < 1 {
			return nil, invalidArgument("IP inventory limit must be positive")
		}
		limit = min(*opts.Limit, 8192)
	}
	setBool(q, "never", opts.Never)
	setInt(q, "limit", opts.Limit)
	rows, err := r.Run[IPInventoryRow](ctx, reportIPInventory.ref(), q)
	if err != nil {
		return nil, err
	}
	if len(rows) > limit {
		return nil, invalidResponse("IP inventory exceeded requested limit")
	}
	seen := make(map[netip.Addr]struct{}, len(rows))
	for i := range rows {
		ip, err := netip.ParseAddr(rows[i].IP)
		if err != nil || ip.Zone() != "" || opts.Subnet != nil && !opts.Subnet.Contains(ip) && !opts.Subnet.Contains(ip.Unmap()) {
			return nil, ErrIdentityMismatch
		}
		if mac := rows[i].MAC; mac != nil && !validMAC(*mac) {
			return nil, ErrIdentityMismatch
		}
		ip = ip.Unmap()
		if _, ok := seen[ip]; ok {
			return nil, ErrIdentityMismatch
		}
		seen[ip] = struct{}{}
	}
	return rows, nil
}

// SubnetUtilizationOptions selects subnets and the observation date range.
type SubnetUtilizationOptions struct {
	Subnet    *netip.Prefix
	DateRange *DateRange
	// AgeInvert is accepted by the API but ignored by Netdisco 2.117002.
	AgeInvert *bool
}

// SubnetUtilization returns address counts and utilization percentages.
// The server receives the masked network and may return its subnets.
func (r *Reports) SubnetUtilization(ctx context.Context, opts *SubnetUtilizationOptions) ([]SubnetUtilizationRow, error) {
	if opts == nil {
		opts = new(SubnetUtilizationOptions)
	}
	q, err := networkQuery(opts.Subnet, opts.DateRange, opts.AgeInvert)
	if err != nil {
		return nil, err
	}
	// PostgreSQL's cidr parameter requires a network address.
	if opts.Subnet != nil {
		q.Set("subnet", opts.Subnet.Masked().String())
	}
	type wire struct {
		Subnet     string   `json:"subnet"`
		SubnetSize *float64 `json:"subnet_size"`
		Active     *int64   `json:"active"`
		Percent    *float64 `json:"percent"`
	}
	rows, err := r.Run[wire](ctx, reportSubnetUtilization.ref(), q)
	if err != nil {
		return nil, err
	}
	out := make([]SubnetUtilizationRow, len(rows))
	seen := make(map[netip.Prefix]struct{}, len(rows))
	for i := range rows {
		prefix, err := netip.ParsePrefix(rows[i].Subnet)
		if err != nil || prefix != prefix.Masked() {
			return nil, ErrIdentityMismatch
		}
		if opts.Subnet != nil && (prefix.Bits() < opts.Subnet.Bits() || !opts.Subnet.Contains(prefix.Addr())) {
			return nil, ErrIdentityMismatch
		}
		if _, ok := seen[prefix]; ok {
			return nil, ErrIdentityMismatch
		}
		seen[prefix] = struct{}{}
		row := rows[i]
		// The server computes 2^(address width - prefix length), including for IPv6.
		size := math.Ldexp(1, prefix.Addr().BitLen()-prefix.Bits())
		// Decimal formatting can round a large IPv6 network size in transit.
		if row.SubnetSize == nil || math.Abs(*row.SubnetSize-size) > size*1e-12 ||
			!reportCounts(row.Active) || float64(*row.Active) > size ||
			row.Percent == nil || *row.Percent < 0 || *row.Percent > 100 {
			return nil, invalidResponse("invalid subnet utilization")
		}
		out[i] = SubnetUtilizationRow{Subnet: row.Subnet, SubnetSize: *row.SubnetSize, Active: *row.Active, Percent: *row.Percent}
	}
	return out, nil
}

// DiscoveredNodesOptions filters LLDP/CDP neighbors not known as device ports.
type DiscoveredNodesOptions struct {
	RemoteID      string
	RemoteTypes   []string
	IncludeAPs    *bool
	IncludePhones *bool
	MatchAll      *bool
}

// DiscoveredNodes lists neighbors learned through LLDP/CDP.
func (r *Reports) DiscoveredNodes(ctx context.Context, opts *DiscoveredNodesOptions) ([]DiscoveredNodeRow, error) {
	q := url.Values{}
	if opts != nil {
		// The neighbor plugin also discards "0", including in repeated types.
		if opts.RemoteID == "0" || opts.RemoteID != "" && !reportTerm(opts.RemoteID) {
			return nil, invalidArgument("invalid remote ID")
		}
		setString(q, "remote_id", opts.RemoteID)
		for _, value := range opts.RemoteTypes {
			if value == "0" || strings.TrimSpace(value) == "" || (len(opts.RemoteTypes) == 1 && value == "false") {
				return nil, invalidArgument("invalid remote type")
			}
			q.Add("remote_type", value)
		}
		setBool(q, "aps", opts.IncludeAPs)
		setBool(q, "phones", opts.IncludePhones)
		setBool(q, "matchall", opts.MatchAll)
	}
	return r.checked(ctx, reportDiscoveredNodes, q, func(row *DiscoveredNodeRow) bool {
		return reportPort(row.IP, row.Port) && (row.RemoteIP == nil || validDeviceIP(*row.RemoteIP))
	})
}
