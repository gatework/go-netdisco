package netdisco_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"time"

	netdisco "github.com/gatework/go-netdisco"
)

func ExampleNew() {
	client, err := netdisco.New("https://netdisco.example.net/netdisco",
		netdisco.WithAPIKey("your-api-key"),
		netdisco.WithTenant("lab"),
	)
	if err != nil {
		panic(err)
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	device, err := client.Devices.Get(ctx, netip.MustParseAddr("192.0.2.10"))
	if err != nil {
		panic(err)
	}
	fmt.Println(device.IP)
}

func ExampleDevices_All() {
	client, err := netdisco.New("https://netdisco.example.net", netdisco.WithAPIKey("your-api-key"))
	if err != nil {
		panic(err)
	}
	defer client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for device, err := range client.Devices.All(ctx, netdisco.DeviceSearchOptions{
		Vendors: []string{"cisco", "arista"},
		Fields:  []netdisco.DeviceField{netdisco.DeviceFieldName, netdisco.DeviceFieldModel},
		Page:    &netdisco.PageOptions{Limit: 100},
	}) {
		if err != nil {
			panic(err)
		}
		fmt.Println(device.IP)
	}
}

func ExampleReports_Run() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/report/my-reports/site-count" || r.URL.Query().Get("site") != "north" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `[{"site":"north","count":"17"}]`)
	}))
	defer server.Close()
	client, err := netdisco.New(server.URL)
	if err != nil {
		panic(err)
	}
	defer client.CloseIdleConnections()
	type SiteCount struct {
		Site  string `json:"site"`
		Count int64  `json:"count"`
	}
	rows, err := client.Reports.Run[SiteCount](context.Background(),
		netdisco.ReportRef{Category: "my-reports", Tag: "site-count"},
		url.Values{"site": {"north"}},
	)
	if err != nil {
		panic(err)
	}
	fmt.Println(rows[0].Site, rows[0].Count)
	// Output: north 17
}

func ExampleNewPortRef() {
	ip := netip.MustParseAddr("2001:db8::10")
	ref, err := netdisco.NewPortRef(ip, "Gi1/0/24")
	if err != nil {
		panic(err)
	}
	fmt.Println(ref.Device(), ref.Name())
	// Output: 2001:db8::10 Gi1/0/24
}

func ExamplePorts_ObserveBatch() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := batchResponse(r)
		defer response.Body.Close()
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	}))
	defer server.Close()
	client, err := netdisco.New(server.URL)
	if err != nil {
		panic(err)
	}
	defer client.CloseIdleConnections()
	ip := netip.MustParseAddr("192.0.2.1")
	var refs []netdisco.PortRef
	for _, name := range []string{"Gi1", "Gi2", "Gi1"} {
		ref, err := netdisco.NewPortRef(ip, name)
		if err != nil {
			panic(err)
		}
		refs = append(refs, ref)
	}
	results, err := client.Ports.ObserveBatch(context.Background(), refs)
	if err != nil {
		panic(err)
	}
	for i, row := range results {
		if row.Err != nil {
			fmt.Println(refs[i].Name(), "unavailable")
			continue
		}
		fmt.Println(row.Observation.Port.Port, len(row.Observation.Nodes))
	}
	// Output:
	// Gi1 1
	// Gi2 0
	// Gi1 1
}

func ExampleNodeSearchResult() {
	var result netdisco.NodeSearchResult
	data := []byte(`{"macs":[{"ip":"192.0.2.12","mac":"02:00:00:00:00:01"}]}`)
	if err := json.Unmarshal(data, &result); err != nil {
		panic(err)
	}
	if rows, ok := result.ByAddress(); ok {
		for _, match := range rows.MACs {
			if ip, ok := match.IP(); ok {
				fmt.Println(ip.IP, ip.MAC)
			}
		}
	}
	// Output: 192.0.2.12 02:00:00:00:00:01
}

func ExampleParseDateRange() {
	dates, err := netdisco.ParseDateRange("2026-11-01 to 2026-11-07")
	if err != nil {
		panic(err)
	}
	prefix, err := netdisco.ParseSubnet("192.0.2.0/24")
	if err != nil {
		panic(err)
	}
	opts := netdisco.IPInventoryOptions{Subnet: &prefix, DateRange: &dates}
	fmt.Println(opts.Subnet, opts.DateRange)
	// Output: 192.0.2.0/24 2026-11-01 to 2026-11-07
}

func ExampleNodes_BindingsByIP() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("q") {
		case "192.0.2.9":
			_, _ = io.WriteString(w, `{"macs":[{"ip":"192.0.2.9","mac":"02:00:00:00:00:01","active":true,"vrf":"lab"}]}`)
		case "02:00:00:00:00:01":
			_, _ = io.WriteString(w, `{"sightings":[{"mac":"02:00:00:00:00:01","switch":"192.0.2.1","port":"Gi1","vlan":"100","active":false}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	c, err := netdisco.New(server.URL)
	if err != nil {
		panic(err)
	}
	defer c.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	bindings, err := c.Nodes.BindingsByIP(ctx, netip.MustParseAddr("192.0.2.9"))
	if err != nil {
		panic(err)
	}
	for _, binding := range bindings {
		if binding.VRF == nil || *binding.VRF != "lab" {
			continue
		}
		sightings, err := c.Nodes.SightingsByMAC(ctx, binding.MAC)
		if err != nil {
			panic(err)
		}
		for _, sighting := range sightings {
			fmt.Println(binding.Activity(), sighting.Activity(), sighting.Switch, sighting.Port)
		}
	}
	// Output: current historical 192.0.2.1 Gi1
}

func ExampleParseObservationTime() {
	raw := "2026-12-31 20:15:00-08"
	at, known, err := netdisco.ParseObservationTime(&raw, nil)
	fmt.Println(at.Format(time.RFC3339), known, err)
	// Output: 2027-01-01T04:15:00Z true <nil>
}

func ExampleGroupNodeEvidence() {
	// Pass only rows the caller is allowed to see.
	bindings := []netdisco.NodeIPSearchResult{
		{MAC: "0200.0000.0001", IP: "192.0.2.5", VRF: new("blue")},
		{MAC: "02:00:00:00:00:01", IP: "192.0.2.6", Active: new(false)},
	}
	sightings := []netdisco.NodeSighting{
		{MAC: "020000000001", Switch: "192.0.2.10", Port: "Gi1", VLAN: "10"},
	}
	groups, err := netdisco.GroupNodeEvidence(bindings, sightings)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, group := range groups {
		fmt.Println(group.MAC, len(group.Bindings), len(group.Sightings))
	}
	// Output: 02:00:00:00:00:01 2 1
}
