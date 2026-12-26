package netdisco

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Reports runs reports enabled on a Netdisco installation. The named methods
// cover the default reports in Netdisco 2.117002.
type Reports struct{ client *Client }

// ReportRef identifies a report by its URL category and tag. Category uses the
// route spelling, such as "device", "vlan", or "my-reports".
type ReportRef struct {
	Category string `json:"category"`
	Tag      string `json:"tag"`
}

// ReportInfo describes a GET report advertised by the installation's Swagger.
// Listing a report does not guarantee the current account can run it.
type ReportInfo struct {
	Ref         ReportRef `json:"ref"`
	Description string    `json:"description"`
}

// Run runs a built-in or custom report and decodes each row into T. Custom
// reports define their own columns; T may be a caller's struct, json.RawMessage,
// or map[string]json.RawMessage. Parameters are copied and never modified.
// Reports have no universal pagination contract. Empty results are a non-nil
// empty slice; transport and decoding errors return a nil slice.
func (r *Reports) Run[T any](ctx context.Context, ref ReportRef, params url.Values) ([]T, error) {
	if r == nil || r.client == nil {
		return nil, errNoClient
	}
	if err := ref.validate(); err != nil {
		return nil, err
	}
	query := cloneQuery(params)
	spec := requestSpec{method: http.MethodGet, path: apiPath("report", ref.Category, ref.Tag), query: query, allowNull: true}
	rows, err := execute[[]T](ctx, r.client, spec, nil)
	if err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []T{}
	}
	return rows, nil
}

type reportSwagger struct {
	Paths map[string]struct {
		Get *struct {
			Description string `json:"description"`
		} `json:"get"`
	} `json:"paths"`
}

// List discovers report GET operations in the current installation's Swagger.
// It includes custom reports, sorted by category and tag. UI-only reports and
// paths outside the client's deployment prefix and tenant are omitted.
func (r *Reports) List(ctx context.Context) ([]ReportInfo, error) {
	if r == nil || r.client == nil {
		return nil, errNoClient
	}
	spec, err := get[reportSwagger](ctx, r.client, "/swagger.json", nil)
	if err != nil {
		return nil, err
	}
	if spec.Paths == nil {
		return nil, invalidResponse("Swagger response has no paths object")
	}
	endpoint, err := r.client.endpoint(apiPath("report")+"/", nil)
	if err != nil {
		return nil, err
	}
	prefix := endpoint.EscapedPath()
	reports := make([]ReportInfo, 0)
	seen := make(map[ReportRef]bool)
	for path, operation := range spec.Paths {
		if operation.Get == nil {
			continue
		}
		parsed, err := url.Parse(path)
		if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			continue
		}
		tail, ok := strings.CutPrefix(parsed.EscapedPath(), prefix)
		if !ok {
			continue
		}
		parts := strings.Split(tail, "/")
		if len(parts) != 2 {
			continue
		}
		category, categoryErr := url.PathUnescape(parts[0])
		tag, tagErr := url.PathUnescape(parts[1])
		ref := ReportRef{Category: category, Tag: tag}
		if categoryErr != nil || tagErr != nil || ref.validate() != nil || strings.ContainsAny(category+tag, "{}") || seen[ref] {
			continue
		}
		seen[ref] = true
		reports = append(reports, ReportInfo{Ref: ref, Description: operation.Get.Description})
	}
	slices.SortFunc(reports, func(a, b ReportInfo) int {
		return cmp.Or(cmp.Compare(a.Ref.Category, b.Ref.Category), cmp.Compare(a.Ref.Tag, b.Ref.Tag))
	})
	return reports, nil
}

// Valid reports whether both components are safe report path segments.
func (ref ReportRef) Valid() bool { return ref.validate() == nil }

func (ref ReportRef) validate() error {
	for _, field := range []struct{ name, value string }{{"category", ref.Category}, {"tag", ref.Tag}} {
		value := field.value
		for {
			if value == "" || value == "." || value == ".." || !utf8.ValidString(value) || strings.ContainsAny(value, "/\\") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
				return fmt.Errorf("%w: invalid report %s", ErrInvalidArgument, field.name)
			}
			if !strings.Contains(value, "%") {
				break
			}
			decoded, err := url.PathUnescape(value)
			if err != nil {
				return fmt.Errorf("%w: invalid report %s", ErrInvalidArgument, field.name)
			}
			value = decoded
		}
	}
	return nil
}

// The route catalogue is immutable. Each ID names a relative path from the
// pinned report plugins and share/config.yml, independent of UI labels.
type reportID string

const (
	reportDeviceAddressesWithoutDNS    reportID = "device/deviceaddrnodns"
	reportDevicesByLocation            reportID = "device/devicebylocation"
	reportDeviceDNSMismatches          reportID = "device/devicednsmismatch"
	reportDevicePoEStatus              reportID = "device/devicepoestatus"
	reportPortUtilization              reportID = "device/portutilization"
	reportIPInventory                  reportID = "ip/ipinventory"
	reportSubnetUtilization            reportID = "ip/subnets"
	reportNodesWithMultipleIPs         reportID = "node/nodemultiips"
	reportDiscoveredNodes              reportID = "node/nodesdiscovered"
	reportDuplexMismatches             reportID = "port/duplexmismatch"
	reportHalfDuplexPorts              reportID = "port/halfduplex"
	reportAdministrativelyDownPorts    reportID = "port/portadmindown"
	reportBlockingPorts                reportID = "port/portblocking"
	reportPortsWithMultipleNodes       reportID = "port/portmultinodes"
	reportPortSSID                     reportID = "port/portssid"
	reportVLANMismatches               reportID = "port/portvlanmismatch"
	reportVLANInventory                reportID = "vlan/vlaninventory"
	reportVLANMultipleNames            reportID = "vlan/vlanmultiplenames"
	reportAPChannelDistribution        reportID = "wireless/apchanneldist"
	reportAPClients                    reportID = "wireless/apclients"
	reportAPRadioChannelPower          reportID = "wireless/apradiochannelpower"
	reportSSIDInventory                reportID = "wireless/ssidinventory"
	reportDevicesMissingModelOrOS      reportID = "device/devicesmissingmodeloros"
	reportDeviceInventory              reportID = "device/deviceinventory"
	reportDevicesWithMultipleAddresses reportID = "device/devicemultipleaddresses"
	reportSharedDeviceAddresses        reportID = "device/devicesharedaddresses"
	reportRecentlyAddedDevices         reportID = "device/recentlyaddeddevices"
	reportErrorDisabledPorts           reportID = "port/portserrordisabled"
	reportPortsWithMostVLANs           reportID = "port/portswithmostvlans"
	reportDuplicatePrivateNetworks     reportID = "ip/duplicateprivatenetworks"
	reportVLANsOnlyOnUplinks           reportID = "vlan/vlansonlyuplinks"
	reportVLANsNeverConfigured         reportID = "vlan/vlansneverconfigured"
	reportUnusedVLANs                  reportID = "vlan/vlansunused"
	reportDeviceVLANCount              reportID = "vlan/devicevlancount"
)

func (id reportID) ref() ReportRef {
	category, tag, _ := strings.Cut(string(id), "/")
	return ReportRef{Category: category, Tag: tag}
}
