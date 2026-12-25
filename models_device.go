package netdisco

// DeviceName is the device identity joined into port and node search rows.
type DeviceName struct {
	DNS  *string `json:"dns"`
	Name *string `json:"name"`
}

// Device is an inventory row. Timestamps retain the server's original text,
// because Netdisco's SQL timestamps do not include a timezone contract.
// SNMP credentials are deliberately absent from this model.
type Device struct {
	IP           string     `json:"ip"`
	Creation     *string    `json:"creation"`
	DNS          *string    `json:"dns"`
	Description  *string    `json:"description"`
	Uptime       *int64     `json:"uptime"`
	Contact      *string    `json:"contact"`
	Name         *string    `json:"name"`
	Location     *string    `json:"location"`
	Layers       *string    `json:"layers"`
	MAC          *string    `json:"mac"`
	Serial       *string    `json:"serial"`
	ChassisID    *string    `json:"chassis_id"`
	Model        *string    `json:"model"`
	PS1Type      *string    `json:"ps1_type"`
	PS2Type      *string    `json:"ps2_type"`
	PS1Status    *string    `json:"ps1_status"`
	PS2Status    *string    `json:"ps2_status"`
	Fan          *string    `json:"fan"`
	Slots        *int64     `json:"slots"`
	Vendor       *string    `json:"vendor"`
	OS           *string    `json:"os"`
	OSVersion    *string    `json:"os_ver"`
	Log          *string    `json:"log"`
	SNMPVersion  *int64     `json:"snmp_ver"`
	SNMPClass    *string    `json:"snmp_class"`
	SNMPEngineID *string    `json:"snmp_engineid"`
	VTPDomain    *string    `json:"vtp_domain"`
	VTPMode      *string    `json:"vtp_mode"`
	LastDiscover *string    `json:"last_discover"`
	LastMACSuck  *string    `json:"last_macsuck"`
	LastARPNip   *string    `json:"last_arpnip"`
	IsPseudo     *bool      `json:"is_pseudo"`
	PAEIsEnabled *bool      `json:"pae_is_enabled"`
	CustomFields JSONFields `json:"custom_fields"`
	Tags         []string   `json:"tags"`
	PoE          *DevicePoE `json:"poe,omitempty"`
}

// PoEStats contains counts and power totals calculated by the server.
type PoEStats struct {
	CapablePorts    *int64   `json:"poe_capable_ports"`
	PoweredPorts    *int64   `json:"poe_powered_ports"`
	DisabledPorts   *int64   `json:"poe_disabled_ports"`
	ErroredPorts    *int64   `json:"poe_errored_ports"`
	PowerCommitted  *float64 `json:"poe_power_committed"`
	PowerDelivering *float64 `json:"poe_power_delivering"`
}

// DevicePoE is present on Devices.Get when the server finds power modules.
type DevicePoE struct {
	PoEStats
	Modules    int64 `json:"modules"`
	PowerTotal int64 `json:"power_total"`
}

// DeviceIP is an interface address belonging to a device's canonical IP.
type DeviceIP struct {
	IP        string  `json:"ip"`
	Alias     string  `json:"alias"`
	Subnet    *string `json:"subnet"`
	Port      *string `json:"port"`
	DNS       *string `json:"dns"`
	Creation  *string `json:"creation"`
	FirstSeen *string `json:"first_seen"`
}

// DeviceVLAN is a VLAN known by a device.
type DeviceVLAN struct {
	IP           string  `json:"ip"`
	VLAN         int64   `json:"vlan"`
	Description  *string `json:"description"`
	Creation     *string `json:"creation"`
	LastDiscover *string `json:"last_discover"`
}

// DeviceModule describes an inventory module.
type DeviceModule struct {
	IP           string  `json:"ip"`
	Index        int64   `json:"index"`
	Description  *string `json:"description"`
	Type         *string `json:"type"`
	Parent       *int64  `json:"parent"`
	Name         *string `json:"name"`
	Class        *string `json:"class"`
	Position     *int64  `json:"pos"`
	HWVersion    *string `json:"hw_ver"`
	FWVersion    *string `json:"fw_ver"`
	SWVersion    *string `json:"sw_ver"`
	Serial       *string `json:"serial"`
	Model        *string `json:"model"`
	FRU          *bool   `json:"fru"`
	Creation     *string `json:"creation"`
	LastDiscover *string `json:"last_discover"`
}

// DevicePowerModule combines a power module with its aggregated port data.
type DevicePowerModule struct {
	PoEStats
	IP     string  `json:"ip"`
	Module int64   `json:"module"`
	Power  *int64  `json:"power"`
	Status *string `json:"status"`
}
