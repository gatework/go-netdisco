package netdisco

import (
	"context"
	"net/url"
	"strings"
)

// VLANMismatchRow preserves the source report's distinct representations:
// VLAN memberships are arrays, but the only-on-one-side fields are strings.
type VLANMismatchRow struct {
	LeftIP               *string  `json:"left_ip"`
	LeftDNS              *string  `json:"left_dns"`
	LeftPort             *string  `json:"left_port"`
	LeftPortDescription  *string  `json:"left_port_descr"`
	LeftVLANs            []string `json:"left_vlans"`
	OnlyLeftVLANs        string   `json:"only_left_vlans"`
	RightIP              *string  `json:"right_ip"`
	RightDNS             *string  `json:"right_dns"`
	RightPort            *string  `json:"right_port"`
	RightPortDescription *string  `json:"right_port_descr"`
	RightVLANs           []string `json:"right_vlans"`
	OnlyRightVLANs       string   `json:"only_right_vlans"`
}

// VLANInventoryRow counts devices and ports joined by VLAN membership.
// Devices with no member port are excluded.
type VLANInventoryRow struct {
	VLAN        int64   `json:"vlan"`
	Description *string `json:"description"`
	DeviceCount int64   `json:"dcount"`
	PortCount   int64   `json:"pcount"`
}

// VLANMultipleNamesRow retains all names associated with a VLAN ID.
type VLANMultipleNamesRow struct {
	VLAN         int64    `json:"vlan"`
	Descriptions []string `json:"description"`
	DeviceCount  int64    `json:"dcount"`
	PortCount    int64    `json:"pcount"`
}

// PortVLANCountRow counts VLAN memberships on a port.
type PortVLANCountRow struct {
	IP    string `json:"ip"`
	Port  string `json:"port"`
	VLANs int64  `json:"vlans"`
}

// DeviceVLANListRow groups VLANs into comma-separated strings. These strings
// are output formatting chunks, not pages of server results.
type DeviceVLANListRow struct {
	IP    string   `json:"ip"`
	VLANs []string `json:"vlans"`
}

// DeviceVLANCountRow counts known VLANs for one device.
type DeviceVLANCountRow struct {
	IP    string `json:"ip"`
	VLANs int64  `json:"vlans"`
}

// VLANMismatches compares VLAN memberships at the ends of device links.
func (r *Reports) VLANMismatches(ctx context.Context) ([]VLANMismatchRow, error) {
	return r.checked(ctx, reportVLANMismatches, nil, func(row *VLANMismatchRow) bool {
		return vlanEndpoint(row.LeftIP, row.LeftPort, row.LeftVLANs) &&
			vlanEndpoint(row.RightIP, row.RightPort, row.RightVLANs)
	})
}

func vlanEndpoint(ip, port *string, vlans []string) bool {
	if ip == nil || port == nil || !reportPort(*ip, *port) {
		return false
	}
	for _, label := range vlans {
		text, _ := strings.CutPrefix(label, "n:")
		if _, ok := nodeVLAN(text); !ok {
			return false
		}
	}
	return true
}

// The two summaries group the same counts by one name or a list of names.
type vlanTotals[D *string | []string] struct {
	VLAN        *int64 `json:"vlan"`
	Description D      `json:"description"`
	Devices     *int64 `json:"dcount"`
	Ports       *int64 `json:"pcount"`
}

func (v vlanTotals[D]) validate() error {
	if v.VLAN == nil || !validVLANID(*v.VLAN) {
		return ErrIdentityMismatch
	}
	if !reportCounts(v.Devices, v.Ports) {
		return invalidResponse("missing or negative VLAN count")
	}
	return nil
}

// VLANInventory counts devices and ports carrying each VLAN name.
func (r *Reports) VLANInventory(ctx context.Context) ([]VLANInventoryRow, error) {
	return r.project(ctx, reportVLANInventory, nil, func(v vlanTotals[*string]) (VLANInventoryRow, error) {
		if err := v.validate(); err != nil {
			return VLANInventoryRow{}, err
		}
		return VLANInventoryRow{VLAN: *v.VLAN, Description: v.Description, DeviceCount: *v.Devices, PortCount: *v.Ports}, nil
	})
}

// VLANMultipleNames lists VLAN IDs having multiple descriptions.
func (r *Reports) VLANMultipleNames(ctx context.Context) ([]VLANMultipleNamesRow, error) {
	return r.project(ctx, reportVLANMultipleNames, nil, func(v vlanTotals[[]string]) (VLANMultipleNamesRow, error) {
		if err := v.validate(); err != nil {
			return VLANMultipleNamesRow{}, err
		}
		return VLANMultipleNamesRow{VLAN: *v.VLAN, Descriptions: v.Description, DeviceCount: *v.Devices, PortCount: *v.Ports}, nil
	})
}

// DeviceVLANCount counts known VLANs per device.
func (r *Reports) DeviceVLANCount(ctx context.Context) ([]DeviceVLANCountRow, error) {
	type wire struct {
		IP    string    `json:"ip"`
		VLANs vlanCount `json:"vlans"`
	}
	return r.project(ctx, reportDeviceVLANCount, nil, func(v wire) (DeviceVLANCountRow, error) {
		if !validDeviceIP(v.IP) {
			return DeviceVLANCountRow{}, ErrIdentityMismatch
		}
		if v.VLANs == 0 {
			return DeviceVLANCountRow{}, invalidResponse("missing or negative VLAN count")
		}
		return DeviceVLANCountRow{IP: v.IP, VLANs: v.VLANs.value()}, nil
	})
}

// PortsWithMostVLANs lists ports carrying more than threshold VLANs. A nil
// threshold uses the server's default of one.
func (r *Reports) PortsWithMostVLANs(ctx context.Context, threshold *int) ([]PortVLANCountRow, error) {
	q := url.Values{}
	if threshold != nil && *threshold < 0 {
		return nil, invalidArgument("VLAN threshold must not be negative")
	}
	setInt(q, "threshold", threshold)
	type wire struct {
		PortVLANCountRow
		VLANs vlanCount `json:"vlans"`
	}
	return r.project(ctx, reportPortsWithMostVLANs, q, func(v wire) (PortVLANCountRow, error) {
		if !reportPort(v.IP, v.Port) {
			return PortVLANCountRow{}, ErrIdentityMismatch
		}
		if v.VLANs == 0 {
			return PortVLANCountRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.PortVLANCountRow
		out.VLANs = v.VLANs.value()
		return out, nil
	})
}

// VLANsOnlyOnUplinks lists VLANs with no native access port. chunkSize controls
// strings within each row, not pagination; nil uses twenty VLANs per string.
func (r *Reports) VLANsOnlyOnUplinks(ctx context.Context, chunkSize *int) ([]DeviceVLANListRow, error) {
	return r.vlanList(ctx, reportVLANsOnlyOnUplinks, chunkSize, "")
}

// VLANsNeverConfigured lists known VLANs absent from device port membership.
// chunkSize groups each row's strings; it does not limit the number of rows.
func (r *Reports) VLANsNeverConfigured(ctx context.Context, chunkSize *int) ([]DeviceVLANListRow, error) {
	return r.vlanList(ctx, reportVLANsNeverConfigured, chunkSize, "")
}

// UnusedVLANsOptions controls the inactivity interval and output string grouping.
type UnusedVLANsOptions struct {
	ChunkSize *int
	Since     string
}

// UnusedVLANs lists VLANs without recently enabled native ports. Defaults are
// twenty VLANs per string and an inactivity interval of three months.
func (r *Reports) UnusedVLANs(ctx context.Context, opts *UnusedVLANsOptions) ([]DeviceVLANListRow, error) {
	if opts == nil {
		return r.vlanList(ctx, reportUnusedVLANs, nil, "")
	}
	return r.vlanList(ctx, reportUnusedVLANs, opts.ChunkSize, opts.Since)
}

func (r *Reports) vlanList(ctx context.Context, id reportID, chunkSize *int, since string) ([]DeviceVLANListRow, error) {
	if chunkSize != nil && *chunkSize < 1 {
		return nil, invalidArgument("VLAN report chunk size must be positive")
	}
	q := url.Values{}
	setInt(q, "chunk_size", chunkSize)
	if since != "" && !reportTerm(since) {
		return nil, invalidArgument("invalid report interval")
	}
	setString(q, "since", since)
	return r.checked(ctx, id, q, func(row *DeviceVLANListRow) bool {
		if !validDeviceIP(row.IP) || row.VLANs == nil {
			return false
		}
		for _, chunk := range row.VLANs {
			for text := range strings.SplitSeq(chunk, ",") {
				if _, ok := nodeVLAN(strings.TrimSpace(text)); !ok {
					return false
				}
			}
		}
		return true
	})
}
