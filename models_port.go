package netdisco

// DevicePort is a physical or logical port. VLAN and speed remain text as
// returned by Netdisco; PVID is the separate numeric VLAN identifier.
type DevicePort struct {
	IP               string     `json:"ip"`
	Port             string     `json:"port"`
	Creation         *string    `json:"creation"`
	FirstSeen        *string    `json:"first_seen"`
	Description      *string    `json:"descr"`
	Up               *string    `json:"up"`
	UpAdmin          *string    `json:"up_admin"`
	Type             *string    `json:"type"`
	Duplex           *string    `json:"duplex"`
	DuplexAdmin      *string    `json:"duplex_admin"`
	Speed            *string    `json:"speed"`
	SpeedAdmin       *string    `json:"speed_admin"`
	Name             *string    `json:"name"`
	MAC              *string    `json:"mac"`
	MTU              *int64     `json:"mtu"`
	STP              *string    `json:"stp"`
	RemoteIP         *string    `json:"remote_ip"`
	RemotePort       *string    `json:"remote_port"`
	RemoteType       *string    `json:"remote_type"`
	RemoteID         *string    `json:"remote_id"`
	HasSubinterfaces bool       `json:"has_subinterfaces"`
	IsMaster         bool       `json:"is_master"`
	SlaveOf          *string    `json:"slave_of"`
	ManualTopology   bool       `json:"manual_topo"`
	IsUplink         *bool      `json:"is_uplink"`
	VLAN             *string    `json:"vlan"`
	PVID             *int64     `json:"pvid"`
	LastChange       *int64     `json:"lastchange"`
	CustomFields     JSONFields `json:"custom_fields"`
	Tags             []string   `json:"tags"`
}

// DevicePortVLAN associates a port with a tagged or untagged VLAN.
type DevicePortVLAN struct {
	IP           string  `json:"ip"`
	Port         string  `json:"port"`
	VLAN         int64   `json:"vlan"`
	Native       bool    `json:"native"`
	EgressTag    bool    `json:"egress_tag"`
	Creation     *string `json:"creation"`
	LastDiscover *string `json:"last_discover"`
	VLANType     *string `json:"vlantype"`
}

// DevicePortWireless describes radio channel and power settings.
type DevicePortWireless struct {
	IP      string `json:"ip"`
	Port    string `json:"port"`
	Channel *int64 `json:"channel"`
	Power   *int64 `json:"power"`
}

// DevicePortSSID is one BSSID on a wireless port; a port can have many.
type DevicePortSSID struct {
	IP        string  `json:"ip"`
	Port      string  `json:"port"`
	SSID      *string `json:"ssid"`
	Broadcast *bool   `json:"broadcast"`
	BSSID     string  `json:"bssid"`
}

// DevicePortPower is an individual port's PoE state. Admin is text.
type DevicePortPower struct {
	IP     string  `json:"ip"`
	Port   string  `json:"port"`
	Module *int64  `json:"module"`
	Admin  *string `json:"admin"`
	Status *string `json:"status"`
	Class  *string `json:"class"`
	Power  *int64  `json:"power"`
}

// DevicePortProperties contains discovery and port access authentication data.
type DevicePortProperties struct {
	IP                   string  `json:"ip"`
	Port                 string  `json:"port"`
	ErrorDisableCause    *string `json:"error_disable_cause"`
	RemoteIsDiscoverable *bool   `json:"remote_is_discoverable"`
	RemoteIsWAP          *bool   `json:"remote_is_wap"`
	RemoteIsPhone        *bool   `json:"remote_is_phone"`
	RemoteVendor         *string `json:"remote_vendor"`
	RemoteModel          *string `json:"remote_model"`
	RemoteOSVersion      *string `json:"remote_os_ver"`
	RemoteSerial         *string `json:"remote_serial"`
	RemoteDNS            *string `json:"remote_dns"`
	RawSpeed             *int64  `json:"raw_speed"`
	FastStart            *bool   `json:"faststart"`
	IfIndex              *int64  `json:"ifindex"`
	PAEAuthConfigState   *string `json:"pae_authconfig_state"`
	PAEPortControl       *string `json:"pae_authconfig_port_control"`
	PAEPortStatus        *string `json:"pae_authconfig_port_status"`
	PAESessionUser       *string `json:"pae_authsess_user"`
	PAESessionMAB        *string `json:"pae_authsess_mab"`
	PAELastEAPOLSource   *string `json:"pae_last_eapol_frame_source"`
	PAEIsAuthenticator   *bool   `json:"pae_is_authenticator"`
	PAEIsSupplicant      *bool   `json:"pae_is_supplicant"`
}

// DevicePortLog is an audit entry for a port.
type DevicePortLog struct {
	ID       int64   `json:"id"`
	IP       *string `json:"ip"`
	Port     *string `json:"port"`
	Reason   *string `json:"reason"`
	Log      *string `json:"log"`
	Username *string `json:"username"`
	UserIP   *string `json:"userip"`
	Action   *string `json:"action"`
	Creation *string `json:"creation"`
}
