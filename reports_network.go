package netdisco

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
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
	return r.Run[NodeMultipleIPsRow](ctx, reportNodesWithMultipleIPs.ref(), nil)
}

// DuplicatePrivateNetworks lists private subnets reported more than once.
func (r *Reports) DuplicatePrivateNetworks(ctx context.Context) ([]DuplicatePrivateNetworkRow, error) {
	return r.Run[DuplicatePrivateNetworkRow](ctx, reportDuplicatePrivateNetworks.ref(), nil)
}

// IPInventoryOptions selects a subnet's device and node address bindings.
// Limit defaults to 256 and the server caps it at 8192; there is no offset.
// Never includes unused addresses and is supported only for IPv4 by 2.117002.
type IPInventoryOptions struct {
	Subnet    string
	DateRange string
	AgeInvert *bool
	Never     *bool
	Limit     *int
}

// IPInventory returns at most Limit distinct IP bindings, not a pageable result.
func (r *Reports) IPInventory(ctx context.Context, opts *IPInventoryOptions) ([]IPInventoryRow, error) {
	q := url.Values{}
	if opts != nil {
		if opts.Limit != nil && *opts.Limit < 1 {
			return nil, fmt.Errorf("netdisco: IP inventory limit must be positive")
		}
		if opts.Never != nil && *opts.Never && isIPv6Subnet(opts.Subnet) {
			return nil, fmt.Errorf("netdisco: unused address inventory requires IPv4")
		}
		setString(q, "subnet", opts.Subnet)
		setString(q, "daterange", opts.DateRange)
		setBool(q, "age_invert", opts.AgeInvert)
		setBool(q, "never", opts.Never)
		setInt(q, "limit", opts.Limit)
	}
	return r.Run[IPInventoryRow](ctx, reportIPInventory.ref(), q)
}

// SubnetUtilizationOptions selects subnets and the observation date range.
type SubnetUtilizationOptions struct {
	Subnet    string
	DateRange string
	// AgeInvert is accepted by the API but ignored by Netdisco 2.117002.
	AgeInvert *bool
}

// SubnetUtilization returns address counts and utilization percentages.
func (r *Reports) SubnetUtilization(ctx context.Context, opts *SubnetUtilizationOptions) ([]SubnetUtilizationRow, error) {
	q := url.Values{}
	if opts != nil {
		setString(q, "subnet", opts.Subnet)
		setString(q, "daterange", opts.DateRange)
		setBool(q, "age_invert", opts.AgeInvert)
	}
	return r.Run[SubnetUtilizationRow](ctx, reportSubnetUtilization.ref(), q)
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
		setString(q, "remote_id", opts.RemoteID)
		for _, value := range opts.RemoteTypes {
			q.Add("remote_type", value)
		}
		setBool(q, "aps", opts.IncludeAPs)
		setBool(q, "phones", opts.IncludePhones)
		setBool(q, "matchall", opts.MatchAll)
	}
	return r.Run[DiscoveredNodeRow](ctx, reportDiscoveredNodes.ref(), q)
}

// Avoid the pinned server's silent fallback to 0.0.0.0/32 for IPv6 + Never.
// Leave other forms of subnet input to Netdisco.
func isIPv6Subnet(subnet string) bool {
	if prefix, err := netip.ParsePrefix(subnet); err == nil {
		return prefix.Addr().Is6()
	}
	addr, _ := netip.ParseAddr(subnet)
	return addr.Is6()
}
