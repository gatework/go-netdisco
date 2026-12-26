package netdisco

import (
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/url"
)

// NodeSearchOptions searches for MAC, IP/prefix, NetBIOS name or DNS. ShowVendor
// also enables a manufacturer-name fallback; it is not only a display option.
// DateRange retains the API format "YYYY-MM-DD to YYYY-MM-DD" without timezone.
type NodeSearchOptions struct {
	Q           string
	Partial     *bool
	DevicePorts *bool
	PortContext *bool
	ShowVendor  *bool
	Archived    *bool
	DateRange   string
	AgeInvert   *bool
}

// NodeSearchKind distinguishes the upstream search response variants.
type NodeSearchKind string

// Upstream node search response variants.
const (
	NodeSearchEmpty     NodeSearchKind = "empty"
	NodeSearchByMAC     NodeSearchKind = "mac"
	NodeSearchByAddress NodeSearchKind = "address"
)

// String returns the name of the result shape.
func (k NodeSearchKind) String() string { return string(k) }

// Valid reports whether the kind describes a node search result.
func (k NodeSearchKind) Valid() bool {
	return k == NodeSearchEmpty || k == NodeSearchByAddress || k == NodeSearchByMAC
}

// NodeSearchResult is the result of a node search. Its zero value is an
// empty result. ByMAC and ByAddress return shared, read-only views of the
// selected result. Copies refer to the same underlying collections.
//
//nolint:recvcheck // Decoding must mutate a pointer. Read access and marshaling retain their value receivers.
type NodeSearchResult struct {
	byMAC     *NodeMACResult
	byAddress *NodeAddressResult
}

// Kind reports the upstream result shape, including an empty top-level array.
func (r NodeSearchResult) Kind() NodeSearchKind {
	switch {
	case r.byMAC != nil:
		return NodeSearchByMAC
	case r.byAddress != nil:
		return NodeSearchByAddress
	default:
		return NodeSearchEmpty
	}
}

// ByMAC returns the MAC-mode collections and whether that mode was selected.
func (r NodeSearchResult) ByMAC() (*NodeMACResult, bool) { return r.byMAC, r.byMAC != nil }

// ByAddress returns IP or name matches and whether that mode was selected.
func (r NodeSearchResult) ByAddress() (*NodeAddressResult, bool) {
	return r.byAddress, r.byAddress != nil
}

// NodeMACResult contains the MAC search's independently queried collections.
// Ports remains nil when device-port search was not requested.
type NodeMACResult struct {
	IPs       []NodeIPSearchResult       `json:"ips,omitzero"`
	Sightings []NodeSighting             `json:"sightings,omitzero"`
	NetBIOS   []NodeNetBIOSSearchResult  `json:"netbios,omitzero"`
	Wireless  []NodeWirelessSearchResult `json:"wireless,omitzero"`
	Ports     []DevicePort               `json:"ports,omitzero"`
}

// NodeSighting adds device identity and formatted timestamps to a Node row.
type NodeSighting struct {
	Node
	OUI            *string     `json:"oui"`
	Device         *DeviceName `json:"device"`
	TimeFirstStamp *string     `json:"time_first_stamp"`
	TimeLastStamp  *string     `json:"time_last_stamp"`
}

// NodeIPSearchResult adds manufacturer and router information to a NodeIP.
type NodeIPSearchResult struct {
	NodeIP
	Manufacturer   *Manufacturer `json:"manufacturer"`
	TimeFirstStamp *string       `json:"time_first_stamp"`
	TimeLastStamp  *string       `json:"time_last_stamp"`
	RouterIP       *string       `json:"router_ip"`
	RouterName     *string       `json:"router_name"`
}

// NodeNetBIOSSearchResult adds manufacturer and timestamp columns to NetBIOS.
type NodeNetBIOSSearchResult struct {
	NodeNetBIOS
	Manufacturer   *Manufacturer `json:"manufacturer"`
	TimeFirstStamp *string       `json:"time_first_stamp"`
	TimeLastStamp  *string       `json:"time_last_stamp"`
}

// NodeWirelessSearchResult adds the manufacturer and a formatted timestamp.
type NodeWirelessSearchResult struct {
	NodeWireless
	Manufacturer  *Manufacturer `json:"manufacturer"`
	TimeLastStamp *string       `json:"time_last_stamp"`
}

// NodeAddressResult is the IP/name-mode result. Matches may originate from
// either the node_ip or node_nbt table; the response has no explicit discriminator.
type NodeAddressResult struct {
	MACs []NodeAddressMatch `json:"macs"`
}

// NodeAddressMatch is one node_ip or node_nbt row. Its zero value has no
// selected row and cannot be marshaled. IP and NetBIOS return shared,
// read-only views of the selected row.
type NodeAddressMatch struct {
	ip      *NodeIPSearchResult
	netBIOS *NodeNetBIOSSearchResult
}

// IP returns the node_ip row, when present.
func (r NodeAddressMatch) IP() (*NodeIPSearchResult, bool) { return r.ip, r.ip != nil }

// NetBIOS returns the node_nbt row, even when its IP or name is null.
func (r NodeAddressMatch) NetBIOS() (*NodeNetBIOSSearchResult, bool) {
	return r.netBIOS, r.netBIOS != nil
}

// A row discriminator needs only presence, including explicit null. Do not
// allocate copies of names, VRFs or other values just to select a row type.
type columnPresent bool

func (p *columnPresent) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	*p = true
	return dec.SkipValue()
}

// UnmarshalJSON distinguishes rows by column presence. Both tables have an
// ip column, but only node_nbt has nbname and only node_ip has vrf.
func (r *NodeAddressMatch) UnmarshalJSON(data []byte) error {
	var columns struct {
		Name columnPresent `json:"nbname"`
		VRF  columnPresent `json:"vrf"`
	}
	if err := decodeJSON(data, &columns); err != nil {
		return err
	}
	if columns.Name {
		if columns.VRF {
			return errors.New("netdisco: ambiguous node address match")
		}
		var row NodeNetBIOSSearchResult
		if err := decodeJSON(data, &row); err != nil {
			return err
		}
		if !validNetBIOS(&row.NodeNetBIOS, "") {
			return ErrIdentityMismatch
		}
		*r = NodeAddressMatch{netBIOS: &row}
		return nil
	}
	// Keep a present VRF string with its row. The decoder clears the
	// pointer on JSON null and leaves it nil when the key is absent.
	var row struct {
		NodeIPSearchResult
		vrf string
	}
	if columns.VRF {
		row.VRF = &row.vrf
	}
	if err := decodeJSON(data, &row.NodeIPSearchResult); err != nil {
		return err
	}
	if !validBinding(&row.NodeIP, "") {
		return ErrIdentityMismatch
	}
	*r = NodeAddressMatch{ip: &row.NodeIPSearchResult}
	return nil
}

// MarshalJSON restores the selected upstream row shape.
func (r NodeAddressMatch) MarshalJSON() ([]byte, error) {
	if r.ip != nil {
		return json.Marshal(r.ip)
	}
	if r.netBIOS != nil {
		return json.Marshal(r.netBIOS)
	}
	return nil, errors.New("netdisco: missing node address match")
}

// A present collection must be an array. Reject null without retaining a
// second copy of every row just to distinguish an absent collection.
type nodeRows[T any] []T

func (rows *nodeRows[T]) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() != '[' {
		return errors.New("netdisco: expected an array of node search rows")
	}
	return jsonv2.UnmarshalDecode(dec, (*[]T)(rows), wireOptions)
}

// UnmarshalJSON handles both object variants and Netdisco's empty [] result.
func (r *NodeSearchResult) UnmarshalJSON(data []byte) error {
	var next NodeSearchResult
	if err := decodeJSON(data, &next); err != nil {
		return err
	}
	*r = next
	return nil
}

// UnmarshalJSONFrom consumes the response directly from the wire decoder.
// Commit the selected variant only after all of its rows have decoded.
func (r *NodeSearchResult) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	if dec.PeekKind() == '[' {
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		if dec.PeekKind() != ']' {
			return errors.New("netdisco: node search returned a nonempty top-level array")
		}
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		*r = NodeSearchResult{}
		return nil
	}
	var rows struct {
		MACs      nodeRows[NodeAddressMatch]         `json:"macs"`
		IPs       nodeRows[NodeIPSearchResult]       `json:"ips"`
		Sightings nodeRows[NodeSighting]             `json:"sightings"`
		NetBIOS   nodeRows[NodeNetBIOSSearchResult]  `json:"netbios"`
		Wireless  nodeRows[NodeWirelessSearchResult] `json:"wireless"`
		Ports     nodeRows[DevicePort]               `json:"ports"`
	}
	if err := jsonv2.UnmarshalDecode(dec, &rows, wireOptions, jsontext.AllowDuplicateNames(false)); err != nil {
		return err
	}
	hasMACData := rows.IPs != nil || rows.Sightings != nil || rows.NetBIOS != nil || rows.Wireless != nil || rows.Ports != nil
	if (rows.MACs != nil) == hasMACData {
		return errors.New("netdisco: node search has an ambiguous or unknown response shape")
	}
	if rows.MACs != nil {
		*r = NodeSearchResult{byAddress: &NodeAddressResult{MACs: rows.MACs}}
	} else {
		mac := &NodeMACResult{
			IPs: rows.IPs, Sightings: rows.Sightings, NetBIOS: rows.NetBIOS, Wireless: rows.Wireless, Ports: rows.Ports,
		}
		if !validMACResult(mac) {
			return ErrIdentityMismatch
		}
		*r = NodeSearchResult{byMAC: mac}
	}
	return nil
}

// MarshalJSON restores the selected upstream response shape.
func (r NodeSearchResult) MarshalJSON() ([]byte, error) {
	if r.byMAC != nil {
		return json.Marshal(r.byMAC)
	}
	if r.byAddress != nil {
		return json.Marshal(r.byAddress)
	}
	return []byte("[]"), nil
}

// Search returns one of the typed node search variants. This endpoint is not paged.
func (s *Nodes) Search(ctx context.Context, opts NodeSearchOptions) (NodeSearchResult, error) {
	if opts.Q == "" {
		return NodeSearchResult{}, invalidArgument("node search query is required")
	}
	if err := validateDateRange(opts.DateRange); err != nil {
		return NodeSearchResult{}, err
	}
	query := url.Values{"q": {opts.Q}}
	setBool(query, "partial", opts.Partial)
	setBool(query, "deviceports", opts.DevicePorts)
	setBool(query, "port_context", opts.PortContext)
	setBool(query, "show_vendor", opts.ShowVendor)
	setBool(query, "archived", opts.Archived)
	setString(query, "daterange", opts.DateRange)
	setBool(query, "age_invert", opts.AgeInvert)
	return get[NodeSearchResult](ctx, s.owner(), apiPath("search", "node"), query)
}
