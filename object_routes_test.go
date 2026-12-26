package netdisco_test

import (
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

// Each method must reach its own relation, even where two methods have
// the same return type. The three object mutations have separate body tests.
func TestObjectReadRoutes(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	addr := netip.MustParseAddr("2001:db8::1")
	ref := mustPort(t, addr.String(), "Gi1/0/1")
	for _, tc := range []struct {
		name, path, body string
		call             func(*netdisco.Client) error
	}{
		{"Devices.Get", "/api/v1/object/device/{ip}", `{"ip":"2001:0db8::1"}`, func(c *netdisco.Client) error { _, err := c.Devices.Get(ctx, addr); return err }},
		{"Devices.IPs", "/api/v1/object/device/{ip}/device_ips", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.IPs(ctx, addr); return err }},
		{"Devices.Modules", "/api/v1/object/device/{ip}/modules", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.Modules(ctx, addr); return err }},
		{"Devices.Neighbors", "/api/v1/object/device/{ip}/neighbors", `{"data":{"nodes":[],"links":[]}}`, func(c *netdisco.Client) error {
			_, err := c.Devices.Neighbors(ctx, addr, netdisco.NeighborOptions{})
			return err
		}},
		{"Nodes.OnDevice", "/api/v1/object/device/{ip}/nodes", `[]`, func(c *netdisco.Client) error {
			_, err := c.Nodes.OnDevice(ctx, addr, netdisco.DeviceNodesOptions{})
			return err
		}},
		{"Ports.Get", "/api/v1/object/device/{ip}/port/{port}", `{"ip":"2001:db8::1","port":"Gi1/0/1"}`, func(c *netdisco.Client) error { _, err := c.Ports.Get(ctx, ref); return err }},
		{"Ports.ActiveNodes", "/api/v1/object/device/{ip}/port/{port}/active_nodes", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.ActiveNodes(ctx, ref); return err }},
		{"Ports.ActiveNodesWithAge", "/api/v1/object/device/{ip}/port/{port}/active_nodes_with_age", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.ActiveNodesWithAge(ctx, ref); return err }},
		{"Ports.AggregateMaster", "/api/v1/object/device/{ip}/port/{port}/agg_master", `{"ip":"2001:db8::1","port":"Gi1/0/2"}`, func(c *netdisco.Client) error { _, err := c.Ports.AggregateMaster(ctx, ref); return err }},
		{"Ports.LastNode", "/api/v1/object/device/{ip}/port/{port}/last_node", `{"switch":"2001:db8::1","port":"Gi1/0/1","vlan":"100","mac":"02:00:00:00:00:01"}`, func(c *netdisco.Client) error { _, err := c.Ports.LastNode(ctx, ref); return err }},
		{"Ports.Logs", "/api/v1/object/device/{ip}/port/{port}/logs", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.Logs(ctx, ref); return err }},
		{"Ports.Neighbor", "/api/v1/object/device/{ip}/port/{port}/neighbor", `{"ip":"192.0.2.2"}`, func(c *netdisco.Client) error { _, err := c.Ports.Neighbor(ctx, ref); return err }},
		{"Ports.Nodes", "/api/v1/object/device/{ip}/port/{port}/nodes", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.Nodes(ctx, ref); return err }},
		{"Ports.NodesWithAge", "/api/v1/object/device/{ip}/port/{port}/nodes_with_age", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.NodesWithAge(ctx, ref); return err }},
		{"Ports.PortVLANs", "/api/v1/object/device/{ip}/port/{port}/port_vlans", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.PortVLANs(ctx, ref); return err }},
		{"Ports.Power", "/api/v1/object/device/{ip}/port/{port}/power", `{"ip":"2001:db8::1","port":"Gi1/0/1"}`, func(c *netdisco.Client) error { _, err := c.Ports.Power(ctx, ref); return err }},
		{"Ports.Properties", "/api/v1/object/device/{ip}/port/{port}/properties", `{"ip":"2001:db8::1","port":"Gi1/0/1"}`, func(c *netdisco.Client) error { _, err := c.Ports.Properties(ctx, ref); return err }},
		{"Ports.SSIDs", "/api/v1/object/device/{ip}/port/{port}/ssid", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.SSIDs(ctx, ref); return err }},
		{"Ports.VLANs", "/api/v1/object/device/{ip}/port/{port}/vlans", `[]`, func(c *netdisco.Client) error { _, err := c.Ports.VLANs(ctx, ref); return err }},
		{"Ports.Wireless", "/api/v1/object/device/{ip}/port/{port}/wireless", `{"ip":"2001:db8::1","port":"Gi1/0/1"}`, func(c *netdisco.Client) error { _, err := c.Ports.Wireless(ctx, ref); return err }},
		{"Devices.PortVLANs", "/api/v1/object/device/{ip}/port_vlans", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.PortVLANs(ctx, addr); return err }},
		{"Devices.Ports", "/api/v1/object/device/{ip}/ports", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.Ports(ctx, addr); return err }},
		{"Devices.PowerModules", "/api/v1/object/device/{ip}/power_modules", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.PowerModules(ctx, addr); return err }},
		{"Devices.PoweredPorts", "/api/v1/object/device/{ip}/powered_ports", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.PoweredPorts(ctx, addr); return err }},
		{"Devices.SSIDs", "/api/v1/object/device/{ip}/ssids", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.SSIDs(ctx, addr); return err }},
		{"Devices.VLANs", "/api/v1/object/device/{ip}/vlans", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.VLANs(ctx, addr); return err }},
		{"Devices.WirelessPorts", "/api/v1/object/device/{ip}/wireless_ports", `[]`, func(c *netdisco.Client) error { _, err := c.Devices.WirelessPorts(ctx, addr); return err }},
		{"Nodes.InVLAN", "/api/v1/object/vlan/{vlan}/nodes", `[]`, func(c *netdisco.Client) error {
			_, err := c.Nodes.InVLAN(ctx, 100, netdisco.NodeListOptions{})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := strings.NewReplacer("{ip}", addr.String(), "{port}", "Gi1%2F0%2F1", "{vlan}", "100").Replace(tc.path)
			calls := 0
			body := tc.body
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodGet || r.URL.RequestURI() != path {
					t.Errorf("got %s %s, want GET %s", r.Method, r.URL, path)
				}
				return fixtureResponse(200, body), nil
			})
			if err := tc.call(c); err != nil || calls != 1 {
				t.Fatalf("calls=%d error=%v", calls, err)
			}
			body = "null"
			if err := tc.call(c); err == nil {
				t.Error("accepted null")
			}
			if tc.body != "[]" && tc.name != "Devices.Neighbors" {
				body = "{}"
				if err := tc.call(c); err == nil {
					t.Error("accepted missing identity")
				}
			}
		})
	}
}

func TestZeroClientRejectsUse(t *testing.T) {
	t.Parallel()
	var c netdisco.Client
	ctx := t.Context()
	ip := netip.MustParseAddr("192.0.2.1")
	ref, err := netdisco.NewPortRef(ip, "Gi1")
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err == nil {
			t.Error("accepted uninitialized client")
		}
	}
	_, err = c.Statistics(ctx)
	check(err)
	_, err = c.Auth.Login(ctx)
	check(err)
	check(c.Auth.Logout(ctx))
	_, err = c.Devices.Get(ctx, ip)
	check(err)
	_, err = c.Ports.Get(ctx, ref)
	check(err)
	_, err = c.Nodes.Search(ctx, netdisco.NodeSearchOptions{Q: "host"})
	check(err)
	_, err = c.VLANs.Search(ctx, netdisco.VLANSearchOptions{Q: "100"})
	check(err)
	_, err = c.Reports.DeviceInventory(ctx)
	check(err)
	_, err = c.Users.List(ctx)
	check(err)
	_, err = c.Queue.Jobs(ctx, netdisco.JobFilter{})
	check(err)
	c.CloseIdleConnections()
}
