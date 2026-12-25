package netdisco

import (
	"context"
	"net/url"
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
	return r.Run[APChannelDistributionRow](ctx, reportAPChannelDistribution.ref(), nil)
}

// APClients counts learned clients for each wireless access-point port.
func (r *Reports) APClients(ctx context.Context) ([]APClientsRow, error) {
	return r.Run[APClientsRow](ctx, reportAPClients.ref(), nil)
}

// APRadioChannelPower returns all radio channel and power observations.
func (r *Reports) APRadioChannelPower(ctx context.Context) ([]APRadioChannelPowerRow, error) {
	return r.Run[APRadioChannelPowerRow](ctx, reportAPRadioChannelPower.ref(), nil)
}

// SSIDInventory returns the wireless SSID summary report.
func (r *Reports) SSIDInventory(ctx context.Context) ([]SSIDSummaryRow, error) {
	return r.Run[SSIDSummaryRow](ctx, reportSSIDInventory.ref(), nil)
}

// SSIDSummary counts port SSID instances by SSID and broadcast status.
func (r *Reports) SSIDSummary(ctx context.Context) ([]SSIDSummaryRow, error) {
	return r.Run[SSIDSummaryRow](ctx, reportPortSSID.ref(), nil)
}

// SSIDPorts lists the ports advertising ssid. An empty string selects the empty
// SSID; it is not the summary request, which omits the parameter entirely.
func (r *Reports) SSIDPorts(ctx context.Context, ssid string) ([]SSIDPortRow, error) {
	return r.Run[SSIDPortRow](ctx, reportPortSSID.ref(), url.Values{"ssid": {ssid}})
}
