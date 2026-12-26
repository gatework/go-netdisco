package netdisco

// Node is a MAC sighting, identified by MAC, switch, port and text VLAN.
// Included relations are nil when not requested; lists requested without
// matches decode to empty slices. Context fields are opt-in.
type Node struct {
	NodePortContext
	MAC          string         `json:"mac"`
	Switch       string         `json:"switch"`
	Port         string         `json:"port"`
	VLAN         string         `json:"vlan"`
	Active       *bool          `json:"active"`
	TimeFirst    *string        `json:"time_first"`
	TimeRecent   *string        `json:"time_recent"`
	TimeLast     *string        `json:"time_last"`
	Wireless     []NodeWireless `json:"wireless,omitzero"`
	IPs          []NodeIP       `json:"ips,omitzero"`
	NetBIOS      *NodeNetBIOS   `json:"netbios,omitempty"`
	Manufacturer *Manufacturer  `json:"manufacturer,omitempty"`
}

// NodePortContext is optional topology context supplied by the server.
type NodePortContext struct {
	PortIsUplink      *bool   `json:"port_is_uplink,omitempty"`
	PortRemoteIP      *string `json:"port_remote_ip,omitempty"`
	PortIsMaster      *bool   `json:"port_is_master,omitempty"`
	PortSlaveOf       *string `json:"port_slave_of,omitempty"`
	PortRemoteIsWAP   *bool   `json:"port_remote_is_wap,omitempty"`
	PortRemoteIsPhone *bool   `json:"port_remote_is_phone,omitempty"`
	LAGRemoteIP       *string `json:"lag_remote_ip,omitempty"`
	NeighborIsDevice  *bool   `json:"neighbor_is_device,omitempty"`
	PortMACCount      *int64  `json:"port_mac_count,omitempty"`
}

// NodeWithAge includes a server-formatted age, not a machine duration.
type NodeWithAge struct {
	Node
	TimeLastAge *string `json:"time_last_age"`
}

// LastNode is the latest sighting on a port, including the legacy OUI column.
type LastNode struct {
	Node
	OUI *string `json:"oui"`
}

// NodeIP associates a node's MAC with an IP and VRF. A nil VRF means
// unknown or absent. An empty string denotes the default routing table.
type NodeIP struct {
	MAC               string     `json:"mac"`
	IP                string     `json:"ip"`
	DNS               *string    `json:"dns"`
	Active            *bool      `json:"active"`
	TimeFirst         *string    `json:"time_first"`
	TimeLast          *string    `json:"time_last"`
	SeenOnRouterFirst JSONFields `json:"seen_on_router_first"`
	SeenOnRouterLast  JSONFields `json:"seen_on_router_last"`
	VRF               *string    `json:"vrf"`
}

// NodeNetBIOS is cached NetBIOS data for a MAC address.
type NodeNetBIOS struct {
	MAC       string  `json:"mac"`
	IP        *string `json:"ip"`
	Name      *string `json:"nbname"`
	Domain    *string `json:"domain"`
	Server    *bool   `json:"server"`
	User      *string `json:"nbuser"`
	Active    *bool   `json:"active"`
	TimeFirst *string `json:"time_first"`
	TimeLast  *string `json:"time_last"`
}

// NodeWireless contains measurements for one node MAC and SSID.
type NodeWireless struct {
	MAC            string  `json:"mac"`
	SSID           string  `json:"ssid"`
	Uptime         *int64  `json:"uptime"`
	MaxRate        *int64  `json:"maxrate"`
	TXRate         *int64  `json:"txrate"`
	SignalStrength *int64  `json:"sigstrength"`
	SignalQuality  *int64  `json:"sigqual"`
	RXPackets      *int64  `json:"rxpkt"`
	TXPackets      *int64  `json:"txpkt"`
	RXBytes        *int64  `json:"rxbyte"`
	TXBytes        *int64  `json:"txbyte"`
	TimeLast       *string `json:"time_last"`
}

// Manufacturer is an address-prefix registration. Range retains PostgreSQL's
// textual int8range representation.
type Manufacturer struct {
	Company *string `json:"company"`
	Abbrev  *string `json:"abbrev"`
	Base    string  `json:"base"`
	Bits    *int64  `json:"bits"`
	First   *string `json:"first"`
	Last    *string `json:"last"`
	Range   *string `json:"range"`
}
