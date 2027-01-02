package netdisco_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/gatework/go-netdisco"
)

// A malformed row at the end must not publish a plausible prefix.
func rejectReport[T any](t *testing.T, body string, read func(*netdisco.Reports, context.Context) ([]T, error)) {
	t.Helper()
	c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, "["+body+"]"), nil })
	rows, err := read(c.Reports, t.Context())
	if rows != nil || !errors.Is(err, netdisco.ErrInvalidResponse) {
		t.Errorf("received %d rows, err=%v for %s", len(rows), err, body)
	}
}

func TestNamedReportIdentity(t *testing.T) {
	t.Parallel()
	const ip = `{"ip":"192.0.2.1"}`
	const port = `{"ip":"192.0.2.1","port":" "}`
	rejectReport(t, ip+`,{"ip":"bad"}`, (*netdisco.Reports).DeviceInventory)
	rejectReport(t, ip, (*netdisco.Reports).DeviceAddressesWithoutDNS)
	rejectReport(t, ip, (*netdisco.Reports).DevicePoEStatus)
	rejectReport(t, ip, (*netdisco.Reports).DevicesWithMultipleAddresses)
	rejectReport(t, `{"alias":"192.0.2.1","count":-1}`, (*netdisco.Reports).SharedDeviceAddresses)
	rejectReport(t, `{"ip":"192.0.2.1","port":"p","channel":null}`, (*netdisco.Reports).APRadioChannelPower)
	rejectReport(t, `{"ip":"192.0.2.1","mac_count":0}`, (*netdisco.Reports).APClients)
	rejectReport(t, `{"channel":0,"ch_count":2}`, (*netdisco.Reports).APChannelDistribution)
	rejectReport(t, `{"channel":36}`, (*netdisco.Reports).APChannelDistribution)
	rejectReport(t, `{"left_ip":"192.0.2.1","left_port":"p","right_ip":"bad","right_port":"q"}`, (*netdisco.Reports).DuplexMismatches)
	rejectReport(t, port, (*netdisco.Reports).HalfDuplexPorts)
	rejectReport(t, port, (*netdisco.Reports).AdministrativelyDownPorts)
	rejectReport(t, port, (*netdisco.Reports).BlockingPorts)
	rejectReport(t, port, (*netdisco.Reports).ErrorDisabledPorts)
	rejectReport(t, `{"switch":"192.0.2.1","port":"p","mac":"unknown","ip_count":2}`, (*netdisco.Reports).NodesWithMultipleIPs)
	rejectReport(t, `{"subnet":"not a network","count":2}`, (*netdisco.Reports).DuplicatePrivateNetworks)
	rejectReport(t, `{"ip":"192.0.2.1","vlans":["10,4096"]}`, func(r *netdisco.Reports, ctx context.Context) ([]netdisco.DeviceVLANListRow, error) {
		return r.UnusedVLANs(ctx, nil)
	})
}

func TestReportMeasurements(t *testing.T) {
	t.Parallel()
	for _, row := range []string{
		`{"dcount":1,"pcount":1}`, `{"vlan":null,"dcount":1,"pcount":1}`,
		`{"vlan":4096,"dcount":1,"pcount":1}`, `{"vlan":-1,"dcount":1,"pcount":1}`,
		`{"vlan":0,"pcount":1}`, `{"vlan":0,"dcount":1,"pcount":-1}`,
	} {
		rejectReport(t, row, (*netdisco.Reports).VLANInventory)
		rejectReport(t, row, (*netdisco.Reports).VLANMultipleNames)
	}
	rejectReport(t, `{"ip":"192.0.2.1","vlans":null}`, (*netdisco.Reports).DeviceVLANCount)
	for _, row := range []string{
		`{"ip":"192.0.2.1","port_count":1,"ports_in_use":1,"ports_shutdown":0}`,
		`{"ip":"192.0.2.1","port_count":1,"ports_in_use":2,"ports_shutdown":0,"ports_free":0}`,
		`{"ip":"192.0.2.1","port_count":1,"ports_in_use":1,"ports_shutdown":1,"ports_free":0}`,
		`{"ip":"192.0.2.1","port_count":9223372036854775807,"ports_in_use":9223372036854775807,"ports_shutdown":0,"ports_free":1}`,
	} {
		rejectReport(t, row, func(r *netdisco.Reports, ctx context.Context) ([]netdisco.PortUtilizationRow, error) {
			return r.PortUtilization(ctx, nil)
		})
	}
	for _, row := range []string{
		`{"subnet":"192.0.2.0/24","active":0,"percent":0}`,
		`{"subnet":"192.0.2.0/24","subnet_size":16,"active":0,"percent":0}`,
		`{"subnet":"192.0.2.0/24","subnet_size":256,"active":-1,"percent":0}`,
		`{"subnet":"192.0.2.0/24","subnet_size":256,"active":0,"percent":101}`,
	} {
		rejectReport(t, row, func(r *netdisco.Reports, ctx context.Context) ([]netdisco.SubnetUtilizationRow, error) {
			return r.SubnetUtilization(ctx, nil)
		})
	}
}

func TestReportExplicitZeroAndCustomSchema(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, `[{"vlan":"0","dcount":0,"pcount":"0"}]`), nil
	})
	rows, err := c.Reports.VLANInventory(t.Context())
	if err != nil || len(rows) != 1 || rows[0].VLAN != 0 || rows[0].DeviceCount != 0 || rows[0].PortCount != 0 {
		t.Fatalf("explicit zeros: %v %v", rows, err)
	}
	type custom struct {
		Name string `json:"name"`
	}
	customRows, err := c.Reports.Run[custom](t.Context(), netdisco.ReportRef{Category: "vlan", Tag: "vlaninventory"}, nil)
	if err != nil || len(customRows) != 1 {
		t.Fatalf("custom report: %v %v", customRows, err)
	}
}

func TestReportFiltersBeforeRequest(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		t.Error("invalid filter reached server")
		return fixtureResponse(200, "[]"), nil
	})
	r, ctx := c.Reports, t.Context()
	for _, opts := range []netdisco.PortUtilizationOptions{{AgeNum: new(0)}, {AgeNum: new(32)}, {AgeUnit: "hours"}} {
		if _, err := r.PortUtilization(ctx, &opts); !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("age filter: %v", err)
		}
	}
	if _, err := r.PortsWithMultipleNodes(ctx, new(0)); !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Errorf("zero VLAN filter: %v", err)
	}
	for _, filter := range []netdisco.DiscoveredNodesOptions{
		{RemoteID: "0"}, {RemoteTypes: []string{"0"}}, {RemoteTypes: []string{"AP:%", "0"}},
	} {
		if _, err := r.DiscoveredNodes(ctx, &filter); !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("zero neighbor filter: %v", err)
		}
	}
	for _, term := range []string{"false", " "} {
		_, a := r.RecentlyAddedDevices(ctx, term)
		_, b := r.UnusedVLANs(ctx, &netdisco.UnusedVLANsOptions{Since: term})
		_, d := r.DiscoveredNodes(ctx, &netdisco.DiscoveredNodesOptions{RemoteID: term})
		_, e := r.DiscoveredNodes(ctx, &netdisco.DiscoveredNodesOptions{RemoteTypes: []string{term}})
		for _, err := range []error{a, b, d, e} {
			if !errors.Is(err, netdisco.ErrInvalidArgument) {
				t.Errorf("filter %q: %v", term, err)
			}
		}
	}
}

func TestReportVLANMembersAndSubnetSize(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	const endpoints = `"left_ip":"192.0.2.1","left_port":"p","right_ip":"192.0.2.2","right_port":"q"`
	rejectReport(t, `{`+endpoints+`,"left_vlans":["n:"],"right_vlans":["10"]}`, (*netdisco.Reports).VLANMismatches)
	rejectReport(t, `{"ip":"192.0.2.1","ports":{"port":"radio0"},"mac_count":-1}`, (*netdisco.Reports).APClients)
	client := func(body string) *netdisco.Client {
		return transportClient(t, func(*http.Request) (*http.Response, error) {
			return fixtureResponse(200, "["+body+"]"), nil
		})
	}
	links, err := client(`{` + endpoints + `,"left_vlans":["n:0010","0"],"right_vlans":["10"]}`).Reports.VLANMismatches(ctx)
	if err != nil || len(links) != 1 || len(links[0].LeftVLANs) != 2 || links[0].LeftVLANs[0] != "n:0010" {
		t.Fatalf("memberships: %v %v", links, err)
	}
	names, err := client(`{"vlan":"10","dcount":2,"pcount":"4","description":["red","blue"]}`).Reports.VLANMultipleNames(ctx)
	if err != nil || len(names) != 1 || len(names[0].Descriptions) != 2 || names[0].Descriptions[1] != "blue" || names[0].PortCount != 4 {
		t.Fatalf("names: %v %v", names, err)
	}
	rows, err := client(`{"subnet":"2001:db8::/64","subnet_size":"1.84467440737096e+19","active":7,"percent":"0.00"}`).Reports.SubnetUtilization(ctx, nil)
	if err != nil || len(rows) != 1 || rows[0].SubnetSize != 1.84467440737096e19 || rows[0].Active != 7 {
		t.Fatalf("IPv6: %v %v", rows, err)
	}
}

func TestReportVLANCountBounds(t *testing.T) {
	t.Parallel()
	const start = `{"ip":"192.0.2.1","port":"p","vlans":`
	for _, value := range []string{"null", "-1", "1.5", "9223372036854775808"} {
		rejectReport(t, start+value+"}", (*netdisco.Reports).DeviceVLANCount)
		rejectReport(t, start+value+"}", func(r *netdisco.Reports, ctx context.Context) ([]netdisco.PortVLANCountRow, error) {
			return r.PortsWithMostVLANs(ctx, nil)
		})
	}
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, "["+start+`0},`+start+`"9223372036854775807"}]`), nil
	})
	rows, err := c.Reports.DeviceVLANCount(t.Context())
	if err != nil || len(rows) != 2 || rows[0].VLANs != 0 || rows[1].VLANs != 1<<63-1 {
		t.Fatalf("device counts: %v %v", rows, err)
	}
	ports, err := c.Reports.PortsWithMostVLANs(t.Context(), new(0))
	if err != nil || len(ports) != 2 || ports[0].VLANs != 0 || ports[1].VLANs != 1<<63-1 {
		t.Fatalf("port counts: %v %v", ports, err)
	}
}
