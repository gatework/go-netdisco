package netdisco

import (
	"bytes"
	"net"
	"strconv"
	"strings"
)

// The DB uses text for node VLANs. Validate the number without changing the
// spelling. The default VRF is the empty string, while nil means unknown.
func nodeVLAN(value string) (int, bool) {
	id, err := strconv.ParseUint(value, 10, 12)
	return int(id), err == nil
}

func validMACFor(value, expected string) bool {
	addr, err := net.ParseMAC(value)
	if err != nil || len(addr) != 6 {
		return false
	}
	if expected == "" || expected == value {
		return true
	}
	want, err := net.ParseMAC(expected)
	return err == nil && bytes.Equal(addr, want)
}

func validBinding(ip *NodeIP, mac string) bool {
	return validDeviceIP(ip.IP) && validMACFor(ip.MAC, mac) &&
		(ip.VRF == nil || *ip.VRF == "" || strings.TrimSpace(*ip.VRF) != "")
}

func validNetBIOS(row *NodeNetBIOS, mac string) bool {
	return validMACFor(row.MAC, mac) && (row.IP == nil || validDeviceIP(*row.IP))
}

func validSighting(n *Node) bool {
	if _, ok := nodeVLAN(n.VLAN); !ok || !validDeviceIP(n.Switch) || !validMAC(n.MAC) || strings.TrimSpace(n.Port) == "" {
		return false
	}
	for i := range n.IPs {
		if !validBinding(&n.IPs[i], n.MAC) {
			return false
		}
	}
	for _, row := range n.Wireless {
		if !validMACFor(row.MAC, n.MAC) {
			return false
		}
	}
	return n.NetBIOS == nil || validNetBIOS(n.NetBIOS, n.MAC)
}

func validPortRow(p *DevicePort) bool {
	return validDeviceIP(p.IP) && strings.TrimSpace(p.Port) != "" &&
		(p.MAC == nil || validMAC(*p.MAC)) && (p.PVID == nil || validVLANID(*p.PVID))
}

func validVLANID(id int64) bool { return id >= 0 && id <= 4095 }

// UnmarshalJSON distinguishes an explicit VLAN zero from absent membership.
func (v *DeviceVLAN) UnmarshalJSON(data []byte) error {
	var row struct {
		IP           string  `json:"ip"`
		VLAN         *int64  `json:"vlan"`
		Description  *string `json:"description"`
		Creation     *string `json:"creation"`
		LastDiscover *string `json:"last_discover"`
	}
	if err := decodeJSON(data, &row); err != nil {
		return err
	}
	if row.VLAN == nil || !validVLANID(*row.VLAN) || !validDeviceIP(row.IP) {
		return ErrIdentityMismatch
	}
	*v = DeviceVLAN{IP: row.IP, VLAN: *row.VLAN, Description: row.Description, Creation: row.Creation, LastDiscover: row.LastDiscover}
	return nil
}

// UnmarshalJSON requires a VLAN number in each present port-search join.
func (v *PortSearchVLAN) UnmarshalJSON(data []byte) error {
	var row struct {
		VLAN *int64 `json:"vlan"`
	}
	if err := decodeJSON(data, &row); err != nil {
		return err
	}
	if row.VLAN == nil || !validVLANID(*row.VLAN) {
		return ErrIdentityMismatch
	}
	v.VLAN = *row.VLAN
	return nil
}

// UnmarshalJSON requires a VLAN number in the carrying-device join.
func (v *VLANSearchVLAN) UnmarshalJSON(data []byte) error {
	var row struct {
		VLAN        *int64  `json:"vlan"`
		Description *string `json:"description"`
	}
	if err := decodeJSON(data, &row); err != nil {
		return err
	}
	if row.VLAN == nil || !validVLANID(*row.VLAN) {
		return ErrIdentityMismatch
	}
	*v = VLANSearchVLAN{VLAN: *row.VLAN, Description: row.Description}
	return nil
}

func validMACResult(rows *NodeMACResult) bool {
	for i := range rows.Sightings {
		if !validSighting(&rows.Sightings[i].Node) {
			return false
		}
	}
	for i := range rows.IPs {
		if !validBinding(&rows.IPs[i].NodeIP, "") {
			return false
		}
	}
	for i := range rows.NetBIOS {
		if !validNetBIOS(&rows.NetBIOS[i].NodeNetBIOS, "") {
			return false
		}
	}
	for _, row := range rows.Wireless {
		if !validMAC(row.MAC) {
			return false
		}
	}
	for i := range rows.Ports {
		if !validPortRow(&rows.Ports[i]) {
			return false
		}
	}
	return true
}

// UnmarshalJSON requires an explicit membership and tagging flags. A missing
// VLAN must not be decoded as VLAN zero, nor an absent egress flag as untagged.
func (v *DevicePortVLAN) UnmarshalJSON(data []byte) error {
	var row struct {
		IP           string  `json:"ip"`
		Port         string  `json:"port"`
		VLAN         *int64  `json:"vlan"`
		Native       *bool   `json:"native"`
		EgressTag    *bool   `json:"egress_tag"`
		Creation     *string `json:"creation"`
		LastDiscover *string `json:"last_discover"`
		VLANType     *string `json:"vlantype"`
	}
	if err := decodeJSON(data, &row); err != nil {
		return err
	}
	if row.VLAN == nil || !validVLANID(*row.VLAN) || !validDeviceIP(row.IP) || strings.TrimSpace(row.Port) == "" || row.Native == nil || row.EgressTag == nil {
		return ErrIdentityMismatch
	}
	*v = DevicePortVLAN{IP: row.IP, Port: row.Port, VLAN: *row.VLAN, Native: *row.Native, EgressTag: *row.EgressTag, Creation: row.Creation, LastDiscover: row.LastDiscover, VLANType: row.VLANType}
	return nil
}

// checkedMemberships runs after every row has matched the same device.
// Native and non-native entries for one VLAN can coexist. Egress tagging
// is an attribute, so a repeated key cannot describe a second membership.
func checkedMemberships(rows []DevicePortVLAN, err error) ([]DevicePortVLAN, error) {
	if err != nil || len(rows) < 2 {
		return rows, err
	}
	type membership struct {
		port   string
		vlan   int64
		native bool
	}
	seen := make(map[membership]struct{}, len(rows))
	for _, row := range rows {
		key := membership{port: row.Port, vlan: row.VLAN, native: row.Native}
		if _, found := seen[key]; found {
			return nil, ErrIdentityMismatch
		}
		seen[key] = struct{}{}
	}
	return rows, nil
}
