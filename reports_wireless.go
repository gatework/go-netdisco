package netdisco

import (
	"context"
	"net/url"
	"strings"
)

// SSIDSummaryRow counts instances sharing an SSID and broadcast status.
type SSIDSummaryRow struct {
	SSID      *string `json:"ssid"`
	Broadcast *bool   `json:"broadcast"`
	Count     int64   `json:"count"`
}

// SSIDPortRow identifies an SSID advertisement and its device. The upstream
// joined relation named "port" replaces the scalar port field in this report.
type SSIDPortRow struct {
	IP        string       `json:"ip"`
	SSID      *string      `json:"ssid"`
	Broadcast *bool        `json:"broadcast"`
	BSSID     string       `json:"bssid"`
	Port      *SSIDPortRef `json:"port"`
	Device    *SSIDDevice  `json:"device"`
}

// SSIDPortRef is the port relation included in an SSID detail report.
type SSIDPortRef struct {
	Port string `json:"port"`
}

// SSIDDevice is the device relation included in an SSID detail report.
type SSIDDevice struct {
	DeviceName
	Model  *string `json:"model"`
	Vendor *string `json:"vendor"`
}

// APChannelDistributionRow counts radios operating on a wireless channel.
type APChannelDistributionRow struct {
	Channel int64 `json:"channel"`
	Count   int64 `json:"ch_count"`
}

// APClientsRow counts clients learned on an access-point radio port.
type APClientsRow struct {
	IP       string        `json:"ip"`
	Model    *string       `json:"model"`
	Ports    *APClientPort `json:"ports"`
	MACCount int64         `json:"mac_count"`
}

// APClientPort is the joined radio-port identity in an AP client report.
type APClientPort struct {
	Port string  `json:"port"`
	Name *string `json:"name"`
	Type *string `json:"type"`
}

// APRadioChannelPowerRow contains radio settings and device inventory.
type APRadioChannelPowerRow struct {
	Channel     int64    `json:"channel"`
	Power       *int64   `json:"power"`
	IP          string   `json:"ip"`
	Port        string   `json:"port"`
	PortName    *string  `json:"port_name"`
	Description *string  `json:"descr"`
	DeviceName  *string  `json:"device_name"`
	DNS         *string  `json:"dns"`
	Model       *string  `json:"model"`
	Location    *string  `json:"location"`
	PowerDBm    *float64 `json:"power2"`
}

// APChannelDistribution counts wireless radios on each nonzero channel.
func (r *Reports) APChannelDistribution(ctx context.Context) ([]APChannelDistributionRow, error) {
	type wire struct {
		APChannelDistributionRow
		Channel *int64 `json:"channel"`
		Count   *int64 `json:"ch_count"`
	}
	return r.project(ctx, reportAPChannelDistribution, nil, func(v wire) (APChannelDistributionRow, error) {
		if v.Channel == nil || *v.Channel <= 0 {
			return APChannelDistributionRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.Channel, v.Count) {
			return APChannelDistributionRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.APChannelDistributionRow
		out.Channel = *v.Channel
		out.Count = *v.Count
		return out, nil
	})
}

// APClients counts learned clients for each wireless access-point port.
func (r *Reports) APClients(ctx context.Context) ([]APClientsRow, error) {
	type wire struct {
		APClientsRow
		MACCount *int64 `json:"mac_count"`
	}
	return r.project(ctx, reportAPClients, nil, func(v wire) (APClientsRow, error) {
		if v.Ports == nil || !reportPort(v.IP, v.Ports.Port) {
			return APClientsRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.MACCount) {
			return APClientsRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.APClientsRow
		out.MACCount = *v.MACCount
		return out, nil
	})
}

// APRadioChannelPower returns all radio channel and power observations.
func (r *Reports) APRadioChannelPower(ctx context.Context) ([]APRadioChannelPowerRow, error) {
	type wire struct {
		APRadioChannelPowerRow
		Channel *int64 `json:"channel"`
	}
	return r.project(ctx, reportAPRadioChannelPower, nil, func(v wire) (APRadioChannelPowerRow, error) {
		if !reportPort(v.IP, v.Port) {
			return APRadioChannelPowerRow{}, ErrIdentityMismatch
		}
		if !reportCounts(v.Channel) {
			return APRadioChannelPowerRow{}, invalidResponse("missing or negative report measurement")
		}
		out := v.APRadioChannelPowerRow
		out.Channel = *v.Channel
		return out, nil
	})
}

// SSIDInventory returns the wireless SSID summary report.
func (r *Reports) SSIDInventory(ctx context.Context) ([]SSIDSummaryRow, error) {
	return r.ssidCounts(ctx, reportSSIDInventory)
}

// SSIDSummary counts port SSID instances by SSID and broadcast status.
func (r *Reports) SSIDSummary(ctx context.Context) ([]SSIDSummaryRow, error) {
	return r.ssidCounts(ctx, reportPortSSID)
}

// SSIDPorts lists the ports advertising ssid. An empty string selects the empty
// SSID; it is not the summary request, which omits the parameter entirely.
func (r *Reports) SSIDPorts(ctx context.Context, ssid string) ([]SSIDPortRow, error) {
	if ssid == "false" {
		return nil, invalidArgument("server would discard the SSID parameter")
	}
	rows, err := r.Run[SSIDPortRow](ctx, reportPortSSID.ref(), url.Values{"ssid": {ssid}})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.SSID == nil || *row.SSID != ssid || !validDeviceIP(row.IP) || !validMAC(row.BSSID) || row.Port == nil || strings.TrimSpace(row.Port.Port) == "" {
			return nil, ErrIdentityMismatch
		}
	}
	return rows, nil
}

func (r *Reports) ssidCounts(ctx context.Context, report reportID) ([]SSIDSummaryRow, error) {
	// A detail row and a summary share the same route and columns. Require
	// count explicitly so a detail response cannot look like a zero total.
	rows, err := r.Run[struct {
		SSID      *string `json:"ssid"`
		Broadcast *bool   `json:"broadcast"`
		Count     *int64  `json:"count"`
	}](ctx, report.ref(), nil)
	if err != nil {
		return nil, err
	}
	out := make([]SSIDSummaryRow, len(rows))
	for i, row := range rows {
		if row.Count == nil || *row.Count < 0 {
			return nil, invalidResponse("missing or negative SSID count")
		}
		out[i] = SSIDSummaryRow{SSID: row.SSID, Broadcast: row.Broadcast, Count: *row.Count}
	}
	return out, nil
}
