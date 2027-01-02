//go:build integration

package netdisco_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	netdisco "github.com/gatework/go-netdisco"
)

// TestIntegration uses only the disposable database created by script/integration.
// The recorded successful public calls must cover every independent Swagger
// operation, including the writes. No scheduler runs, so queue rows stay queued.
func TestIntegration(t *testing.T) {
	base := os.Getenv("NETDISCO_INTEGRATION_URL")
	if base == "" {
		t.Skip("run ./script/integration to create the isolated upstream fixture")
	}
	parsed, err := url.Parse(base)
	if err != nil || parsed.Hostname() != "127.0.0.1" {
		t.Fatal("integration URL must be the disposable localhost fixture")
	}
	coverage := newIntegrationCoverage(t)
	newClient := func(transport http.RoundTripper, opts ...netdisco.Option) *netdisco.Client {
		opts = append(opts, netdisco.WithHTTPClient(&http.Client{Transport: transport}), netdisco.WithTimeout(10*time.Second))
		client, err := netdisco.New(base, opts...)
		integrationOK(t, err)
		t.Cleanup(client.CloseIdleConnections)
		return client
	}
	// Only record explicit default API calls. Tenant bootstrap probes and
	// implicit logins must never satisfy a missing public operation.
	admin := newClient(coverage, netdisco.WithAPIKey("integration-admin-token"))
	reader := newClient(coverage, netdisco.WithAPIKey("integration-reader-token"))
	ctx := t.Context()
	const ip = "192.0.2.10"
	const port = "Gi1/0/1"
	addr := netip.MustParseAddr(ip)
	ref := mustPort(t, ip, port)
	radio := mustPort(t, ip, "Radio0")
	uplink := mustPort(t, ip, "Gi1/0/2")

	t.Run("authentication_and_authorization", func(t *testing.T) {
		invalid := newClient(coverage.transport, netdisco.WithAPIKey("invalid-fixture-token"))
		_, err := invalid.Devices.Get(ctx, addr)
		integrationStatus(t, err, http.StatusUnauthorized)
		_, err = reader.Users.List(ctx)
		integrationStatus(t, err, http.StatusForbidden)
		err = reader.Queue.Submit(ctx, []netdisco.JobSpec{{Action: "discover", Device: ip}})
		integrationStatus(t, err, http.StatusForbidden)
		login := newClient(coverage, netdisco.WithCredentials("integration-login", "integration-password"))
		token, err := login.Auth.Login(ctx)
		integrationOK(t, err)
		if token.APIKey == "" || token.Permanent {
			t.Fatal("expected a non-permanent login token")
		}
		_, err = login.Devices.Get(ctx, addr)
		integrationOK(t, err)
		integrationOK(t, login.Auth.Logout(ctx))
		// Upstream can return 200 without revoking, even with a cookie after
		// preceding denied requests. Administrative revocation is the guarantee.
		integrationOK(t, admin.Users.RevokeToken(ctx, "integration-login"))
		oldToken := newClient(coverage.transport, netdisco.WithAPIKey(token.APIKey))
		_, err = oldToken.Devices.Get(ctx, addr)
		integrationStatus(t, err, http.StatusUnauthorized)

		// Netdisco's token-only logout does not revoke a token without a cookie.
		tokenOnly := newClient(coverage.transport, netdisco.WithAPIKey("integration-reader-token"))
		integrationOK(t, tokenOnly.Auth.Logout(ctx))
		_, err = reader.Devices.Get(ctx, addr)
		integrationOK(t, err)
	})

	t.Run("tenant_isolation", func(t *testing.T) {
		for _, auth := range []netdisco.Option{
			netdisco.WithAPIKey("integration-reader-token"),
			netdisco.WithCredentials("integration-login", "integration-password"),
		} {
			tenant := newClient(coverage.transport, auth, netdisco.WithTenant("lab"))
			device, err := tenant.Devices.Get(ctx, addr)
			integrationOK(t, err)
			if device.Name == nil || *device.Name != "tenant-switch" {
				t.Fatalf("wrong tenant device: %+v", device.Name)
			}
			_, err = tenant.Devices.Get(ctx, netip.MustParseAddr("192.0.2.11"))
			integrationStatus(t, err, http.StatusNotFound)
			_, err = tenant.Statistics(ctx)
			integrationStatus(t, err, http.StatusNotFound)
		}
	})

	t.Run("inventory_and_relations", func(t *testing.T) {
		device, err := reader.Devices.Get(ctx, addr)
		integrationOK(t, err)
		if device.IP != ip || device.Name == nil || *device.Name != "switch-a" || string(device.CustomFields["owner"]) != `"integration"` {
			t.Fatalf("unexpected device identity/custom fields: %+v", device)
		}
		if device.PoE == nil || device.PoE.PowerCommitted == nil || *device.PoE.PowerCommitted != 15.4 {
			t.Fatalf("PoE decimal aggregate was lost: %+v", device.PoE)
		}
		d, p := reader.Devices, reader.Ports
		integrationRows(t, "device IPs", bindIntegration(d.IPs, addr), func(row netdisco.DeviceIP) bool {
			return row.IP == ip && row.Alias == "10.89.50.1" && row.DNS == nil
		})
		vlan := func(row netdisco.DeviceVLAN) bool {
			return row.IP == ip && row.VLAN == 100 && isValue(row.Description, "fixture-vlan")
		}
		membership := func(row netdisco.DevicePortVLAN) bool {
			return row.IP == ip && row.Port == port && row.VLAN == 100 && row.Native && !row.EgressTag
		}
		access := func(row netdisco.DevicePort) bool {
			return row.IP == ip && row.Port == port && isValue(row.PVID, 100) && isValue(row.VLAN, "100")
		}
		ssid := func(row netdisco.DevicePortSSID) bool {
			return row.IP == ip && row.Port == radio.Name() && isValue(row.SSID, "fixture-wifi") && isValue(row.Broadcast, true)
		}
		wireless := func(row netdisco.DevicePortWireless) bool {
			return row.IP == ip && row.Port == radio.Name() && isValue(row.Channel, 36) && isValue(row.Power, 12)
		}
		power := func(row netdisco.DevicePortPower) bool {
			return row.IP == ip && row.Port == port && isValue(row.Module, 1) && isValue(row.Power, 5000)
		}
		integrationRows(t, "device VLANs", bindIntegration(d.VLANs, addr), vlan)
		integrationRows(t, "device ports", bindIntegration(d.Ports, addr), access)
		integrationRows(t, "device modules", bindIntegration(d.Modules, addr), func(row netdisco.DeviceModule) bool {
			return row.IP == ip && row.Index == 1 && isValue(row.Name, "fixture-module") && isValue(row.FRU, true)
		})
		integrationRows(t, "device port VLANs", bindIntegration(d.PortVLANs, addr), membership)
		integrationRows(t, "device wireless ports", bindIntegration(d.WirelessPorts, addr), wireless)
		integrationRows(t, "device SSIDs", bindIntegration(d.SSIDs, addr), ssid)
		integrationRows(t, "device powered ports", bindIntegration(d.PoweredPorts, addr), power)
		integrationRows(t, "device power modules", bindIntegration(d.PowerModules, addr), func(row netdisco.DevicePowerModule) bool {
			return row.IP == ip && row.Module == 1 && isValue(row.Power, 60000)
		})
		neighbors, err := d.Neighbors(ctx, addr, netdisco.NeighborOptions{})
		integrationOK(t, err)
		fixtureLink := func(link netdisco.NeighborMapLink) bool {
			return (link.FromID == ip && link.ToID == "192.0.2.11") || (link.ToID == ip && link.FromID == "192.0.2.11")
		}
		if !isValue(neighbors.CenterNode, ip) || len(neighbors.Data.Nodes) != 2 || !slices.ContainsFunc(neighbors.Data.Links, fixtureLink) {
			t.Fatalf("missing fixture neighbor link: %+v", neighbors)
		}
		filtered, err := d.Neighbors(ctx, addr, netdisco.NeighborOptions{VLAN: new(300)})
		integrationOK(t, err)
		if len(filtered.Data.Nodes) != 1 || filtered.Data.Nodes[0].ID != ip || !slices.ContainsFunc(filtered.Data.Links, fixtureLink) {
			t.Fatal("VLAN filter must retain the link to the device outside VLAN 300")
		}
		integrationResult(t, "port", bindIntegration(p.Get, ref), access)
		mapped := netip.MustParseAddr("::ffff:" + ip)
		alias, err := d.Get(ctx, mapped)
		integrationOK(t, err)
		if alias.IP != ip {
			t.Fatal("mapped address resolved to a different device")
		}
		state, err := p.State(ctx, ref)
		integrationOK(t, err)
		if state.Address != addr || state.Port != port || !isValue(state.IfIndex, 101) || !isValue(state.STP, "forwarding") ||
			!isValue(state.Admin, "up") || !isValue(state.Oper, "up") || !isValue(state.PVID, 100) || !isValue(state.Uplink, false) {
			t.Fatal("incomplete state projection")
		}
		blocked, err := p.State(ctx, mustPort(t, "192.0.2.11", "Gi1/0/1"))
		integrationOK(t, err)
		if link := blocked.AssessLink(); link.Oper != netdisco.LinkStatusUp || link.STP != netdisco.STPStateBlocking || blocked.IfIndex != nil {
			t.Fatal("missing properties or blocking STP changed the operational status")
		}
		disabled, err := p.State(ctx, mustPort(t, "192.0.2.11", "Gi1/0/3"))
		integrationOK(t, err)
		if link := disabled.AssessLink(); link.Admin != netdisco.LinkStatusDown || link.Oper != netdisco.LinkStatusDown ||
			link.ErrorDisable != netdisco.ErrorDisableReported || !isValue(disabled.ErrorDisableCause, "loopback") {
			t.Fatal("error-disable cause or link state lost")
		}
		// The fixture seeds timestamps using gmtime.
		if _, ok, err := netdisco.ParseObservationTime(state.LastDiscover, time.UTC); err != nil || !ok {
			t.Fatalf("missing or invalid discovery timestamp: %v", err)
		}
		observed, err := p.Observe(ctx, ref)
		integrationOK(t, err)
		projected, err := observed.State()
		integrationOK(t, err)
		if !reflect.DeepEqual(projected, state) {
			t.Fatal("local observation differs from the scoped link state")
		}
		if !access(observed.Port) || observed.Device.IP != ip || observed.Properties == nil || observed.AggregateMaster == nil || observed.AggregateMaster.Port != "Port-channel1" || !slices.ContainsFunc(observed.VLANs, membership) || len(observed.Nodes) != 2 || !slices.ContainsFunc(observed.Nodes, func(n netdisco.Node) bool { return n.Activity() == netdisco.ActivityCurrent && len(n.IPs) > 0 }) {
			t.Fatal("incomplete port observation")
		}
		batch, err := p.ObserveBatch(ctx, []netdisco.PortRef{ref, ref})
		integrationOK(t, err)
		if len(batch) != 2 {
			t.Fatalf("batch returned %d ports", len(batch))
		}
		for _, result := range batch {
			integrationOK(t, result.Err)
			if !access(result.Observation.Port) || len(result.Observation.Nodes) != len(observed.Nodes) {
				t.Fatal("incomplete batch observation")
			}
		}
		integrationResult(t, "port nodes", bindIntegration(p.Nodes, ref), func(rows []netdisco.Node) bool {
			return len(rows) == 3 && slices.ContainsFunc(rows, func(row netdisco.Node) bool {
				return row.MAC == "02:00:00:00:00:02" && isValue(row.Active, false)
			})
		})
		integrationResult(t, "port active nodes", bindIntegration(p.ActiveNodes, ref), func(rows []netdisco.Node) bool {
			return len(rows) == 2 && !slices.ContainsFunc(rows, func(row netdisco.Node) bool {
				return !isValue(row.Active, true) || row.Port != port
			})
		})
		integrationRows(t, "port nodes with age", bindIntegration(p.NodesWithAge, ref), func(row netdisco.NodeWithAge) bool {
			return row.MAC == "02:00:00:00:00:02" && row.TimeLastAge != nil && isValue(row.Active, false)
		})
		integrationRows(t, "port active nodes with age", bindIntegration(p.ActiveNodesWithAge, ref), func(row netdisco.NodeWithAge) bool {
			return row.MAC == "02:00:00:00:00:01" && row.TimeLastAge != nil && isValue(row.Active, true)
		})
		integrationRows(t, "port VLANs", bindIntegration(p.VLANs, ref), vlan)
		integrationRows(t, "port VLAN associations", bindIntegration(p.PortVLANs, ref), membership)
		integrationRows(t, "port logs", bindIntegration(p.Logs, ref), func(row netdisco.DevicePortLog) bool {
			return row.ID == 1 && isValue(row.Port, port) && isValue(row.Action, "portcontrol")
		})
		integrationRows(t, "port SSIDs", bindIntegration(p.SSIDs, radio), ssid)
		integrationResult(t, "port power", bindIntegration(p.Power, ref), power)
		integrationResult(t, "port properties", bindIntegration(p.Properties, ref), func(row netdisco.DevicePortProperties) bool {
			return isValue(row.RawSpeed, 1_000_000_000) && isValue(row.RemoteDNS, "endpoint.invalid")
		})
		integrationResult(t, "port wireless", bindIntegration(p.Wireless, radio), wireless)
		integrationResult(t, "port aggregate master", bindIntegration(p.AggregateMaster, ref), func(row netdisco.DevicePort) bool {
			return row.IP == ip && row.Port == "Port-channel1" && row.IsMaster
		})
		integrationResult(t, "port neighbor", bindIntegration(p.Neighbor, uplink), func(row netdisco.Device) bool {
			return row.IP == "192.0.2.11" && isValue(row.Name, "switch-b")
		})
		integrationResult(t, "port last node", bindIntegration(p.LastNode, ref), func(row netdisco.LastNode) bool {
			return row.Switch == ip && row.Port == port && isValue(row.OUI, "02:00:00") && row.TimeLast != nil
		})
		active := false
		include := []netdisco.NodeInclude{netdisco.NodeIncludeIPs, netdisco.NodeIncludeWireless, netdisco.NodeIncludeNetBIOS, netdisco.NodeIncludeManufacturer}
		nodes, err := reader.Nodes.OnDevice(ctx, addr, netdisco.DeviceNodesOptions{ActiveOnly: &active, Include: include, PortContext: new(true)})
		integrationOK(t, err)
		if len(nodes) != 4 {
			t.Fatalf("all sightings = %d, want 4 including inactive", len(nodes))
		}
		foundRelations := false
		for _, node := range nodes {
			if node.MAC == "02:00:00:00:00:01" {
				foundRelations = len(node.IPs) == 1 && len(node.Wireless) == 1 && node.NetBIOS != nil &&
					node.Manufacturer != nil && isValue(node.Manufacturer.Company, "Synthetic Devices") &&
					isValue(node.PortSlaveOf, "Port-channel1") && isValue(node.PortMACCount, 2)
			}
		}
		if !foundRelations {
			t.Fatal("included node relations were lost")
		}
		vlanNodes, err := reader.Nodes.InVLAN(ctx, 100, netdisco.NodeListOptions{})
		integrationOK(t, err)
		if len(vlanNodes) != 3 {
			t.Fatalf("active VLAN sightings = %d, want 3", len(vlanNodes))
		}
		for _, row := range vlanNodes {
			if row.VLAN != "100" || !isValue(row.Active, true) {
				t.Fatal("active VLAN response lacks requested membership or activity")
			}
		}
		_, err = reader.Ports.Power(ctx, radio)
		integrationStatus(t, err, http.StatusNotFound)
	})

	t.Run("search_variants_and_paging", func(t *testing.T) {
		devices, err := reader.Devices.Search(ctx, netdisco.DeviceSearchOptions{Q: "switch", Fields: []netdisco.DeviceField{netdisco.DeviceFieldIP, netdisco.DeviceFieldName}})
		integrationOK(t, err)
		if len(devices) != 2 {
			t.Fatalf("devices = %d, want 2", len(devices))
		}
		var visited []string
		for device, err := range reader.Devices.All(ctx, netdisco.DeviceSearchOptions{
			Q: "switch", Page: &netdisco.PageOptions{Limit: 1},
		}) {
			integrationOK(t, err)
			visited = append(visited, device.IP)
			if len(visited) > 2 {
				t.Fatal("device iterator did not advance")
			}
		}
		slices.Sort(visited)
		if !slices.Equal(visited, []string{ip, "192.0.2.11"}) {
			t.Fatalf("iterator visited %v, want both switches once", visited)
		}
		for _, tc := range []struct {
			name    string
			options netdisco.PortSearchOptions
			vlan    bool
		}{
			{"vlan", netdisco.PortSearchOptions{Q: "100", Ethernet: new(true)}, true},
			{"name", netdisco.PortSearchOptions{Q: "fixture-port"}, false},
			{"partial_description", netdisco.PortSearchOptions{Q: "circuit", Description: new(true), Partial: new(true)}, false},
			{"mac", netdisco.PortSearchOptions{Q: "02:00:00:00:10:01"}, false},
		} {
			integrationRows(t, tc.name, bindIntegration(reader.Ports.Search, tc.options), func(row netdisco.PortSearchResult) bool {
				if row.IP != ip || row.Port != port || row.Device == nil || !isValue(row.Device.Name, "switch-a") {
					return false
				}
				if tc.vlan {
					return row.PortVLANs != nil && row.PortVLANs.VLAN == 100 && row.VLANAggregate == nil
				}
				return row.PortVLANs == nil && isValue(row.VLANAggregate, "100") &&
					row.Properties != nil && isValue(row.Properties.RemoteDNS, "endpoint.invalid")
			})
		}
		for _, q := range []string{"100", "fixture-vlan"} {
			integrationRows(t, "vlan_"+q, bindIntegration(reader.VLANs.Search, netdisco.VLANSearchOptions{Q: q}),
				func(row netdisco.VLANSearchResult) bool {
					return row.IP == ip && row.VLANs != nil && row.VLANs.VLAN == 100 &&
						isValue(row.VLANs.Description, "fixture-vlan") && isValue(row.PortCount, 4)
				})
		}
		bindings, err := reader.Nodes.BindingsByIP(ctx, netip.MustParseAddr("198.51.100.1"))
		integrationOK(t, err)
		if len(bindings) != 1 || bindings[0].MAC != "02:00:00:00:00:01" {
			t.Fatalf("exact IP lookup: %+v", bindings)
		}
		sightings, err := reader.Nodes.SightingsByMAC(ctx, bindings[0].MAC)
		integrationOK(t, err)
		if !slices.ContainsFunc(sightings, func(s netdisco.NodeSighting) bool {
			return s.Switch == ip && s.Port == port && s.PortSlaveOf != nil && s.Activity() == netdisco.ActivityCurrent
		}) {
			t.Fatalf("missing active location: %+v", sightings)
		}
		historical, err := reader.Nodes.SightingsByMAC(ctx, "02:00:00:00:00:02")
		integrationOK(t, err)
		if !slices.ContainsFunc(historical, func(s netdisco.NodeSighting) bool {
			return s.Switch == ip && s.Port == port && s.Activity() == netdisco.ActivityHistorical
		}) {
			t.Fatalf("missing archived location: %+v", historical)
		}
		groups, err := netdisco.GroupNodeEvidence(bindings, slices.Concat(sightings, historical))
		integrationOK(t, err)
		if len(groups) != 2 || groups[0].MAC != bindings[0].MAC || len(groups[0].Bindings) != 1 || len(groups[0].Sightings) != len(sightings) ||
			len(groups[1].Bindings) != 0 || len(groups[1].Sightings) != len(historical) {
			t.Fatal("lost or mixed MAC evidence")
		}
		location, err := netdisco.LocateEndpoint(netdisco.EndpointQuery{
			IP: netip.MustParseAddr("198.51.100.1"), AsOf: time.Now(), Zone: time.UTC, MaxAge: time.Hour, Complete: true,
		}, groups)
		integrationOK(t, err)
		if len(location.Candidates) != 1 || location.Status != netdisco.LocationInsufficient ||
			!slices.Contains(location.Reasons, netdisco.ReasonIndirectOrUnknown) ||
			location.Candidates[0].Bindings[0].Recency != netdisco.RecencyFresh ||
			location.Candidates[0].Sightings[0].Recency != netdisco.RecencyFresh {
			t.Fatalf("unexpected aggregate member location: %+v", location)
		}
		mac, err := reader.Nodes.Search(ctx, netdisco.NodeSearchOptions{Q: "02:00:00:00:00:01"})
		integrationOK(t, err)
		if rows, ok := mac.ByMAC(); !ok || len(rows.IPs) != 1 || len(rows.NetBIOS) != 1 {
			t.Fatalf("MAC variant lost relations: %+v", mac)
		}
		for _, query := range []string{"198.51.100.1", "fixture-node"} {
			result, err := reader.Nodes.Search(ctx, netdisco.NodeSearchOptions{Q: query})
			integrationOK(t, err)
			if rows, ok := result.ByAddress(); !ok || len(rows.MACs) != 1 {
				t.Fatalf("address/name variant: %+v", result)
			}
		}
		empty, err := reader.Nodes.Search(ctx, netdisco.NodeSearchOptions{Q: "203.0.113.250"})
		integrationOK(t, err)
		if empty.Kind() != netdisco.NodeSearchEmpty {
			t.Fatalf("no match kind = %q", empty.Kind())
		}
	})

	t.Run("all_default_reports_and_custom_query", func(t *testing.T) {
		r := reader.Reports
		const peer = "192.0.2.11"
		integrationRows(t, "DeviceAddressesWithoutDNS", r.DeviceAddressesWithoutDNS, func(row netdisco.DeviceAddressWithoutDNSRow) bool {
			return row.IP == ip && row.Alias == "10.89.50.1" && isValue(row.Name, "switch-a")
		})
		integrationRows(t, "DevicesByLocation", r.DevicesByLocation, func(row netdisco.DeviceLocationRow) bool {
			return row.IP == ip && isValue(row.Location, "integration-lab") && isValue(row.Vendor, "fixture-vendor")
		})
		integrationRows(t, "DeviceDNSMismatches", r.DeviceDNSMismatches, func(row netdisco.DeviceDNSMismatchRow) bool {
			return row.IP == peer && isValue(row.Name, "switch-b") && isValue(row.DNS, "old-switch-b.invalid")
		})
		integrationRows(t, "DevicePoEStatus", r.DevicePoEStatus, func(row netdisco.DevicePoEStatusRow) bool {
			return row.IP == ip && row.Module == 1 && isValue(row.Power, 60000)
		})
		integrationRows(t, "PortUtilization", bindIntegration(r.PortUtilization, &netdisco.PortUtilizationOptions{
			AgeNum: new(2), AgeUnit: "weeks",
		}), func(row netdisco.PortUtilizationRow) bool {
			return row.IP == peer && row.PortCount == 2 && row.PortsInUse == 1 && row.PortsShutdown == 1
		})
		integrationRows(t, "IPInventory", bindIntegration(r.IPInventory, &netdisco.IPInventoryOptions{
			Subnet: new(netip.MustParsePrefix("198.51.100.0/24")),
		}), func(row netdisco.IPInventoryRow) bool {
			return row.IP == "198.51.100.1" && isValue(row.MAC, "02:00:00:00:00:01") && isValue(row.Active, true)
		})
		// The IP inventory uses strict subnet containment. The /32
		// yields no row even though the exact binding above is present.
		single, err := r.IPInventory(ctx, &netdisco.IPInventoryOptions{Subnet: new(netip.MustParsePrefix("198.51.100.1/32"))})
		integrationOK(t, err)
		if len(single) != 0 {
			t.Fatalf("unexpected /32 IP inventory result: %+v", single)
		}
		integrationRows(t, "SubnetUtilization", bindIntegration(r.SubnetUtilization, &netdisco.SubnetUtilizationOptions{
			Subnet: new(netip.MustParsePrefix("198.51.100.1/24")),
		}), func(row netdisco.SubnetUtilizationRow) bool {
			return row.Subnet == "198.51.100.0/24" && row.SubnetSize == 256 && row.Active == 4 && row.Percent == 2
		})
		integrationRows(t, "NodesWithMultipleIPs", r.NodesWithMultipleIPs, func(row netdisco.NodeMultipleIPsRow) bool {
			return row.MAC == "02:00:00:00:00:04" && row.IPCount == 2 && row.Switch == ip && row.Port == port
		})
		integrationRows(t, "DiscoveredNodes", bindIntegration(r.DiscoveredNodes, &netdisco.DiscoveredNodesOptions{
			RemoteTypes: []string{"fixture-sensor"}, RemoteID: "fixture-endpoint", MatchAll: new(true),
		}), func(row netdisco.DiscoveredNodeRow) bool {
			return row.IP == ip && row.Port == port && isValue(row.RemoteID, "fixture-endpoint") &&
				isValue(row.RemoteType, "fixture-sensor") && row.RemoteIP == nil
		})
		integrationRows(t, "DuplexMismatches", r.DuplexMismatches, func(row netdisco.DuplexMismatchRow) bool {
			return row.LeftIP == ip && row.RightIP == peer && row.LeftPort == uplink.Name() && row.RightPort == port &&
				isValue(row.LeftDuplex, "full") && isValue(row.RightDuplex, "half")
		})
		integrationRows(t, "HalfDuplexPorts", r.HalfDuplexPorts, func(row netdisco.HalfDuplexPortRow) bool {
			return row.IP == peer && row.Port == port && isValue(row.Duplex, "half") &&
				row.Device != nil && isValue(row.Device.Name, "switch-b")
		})
		integrationRows(t, "AdministrativelyDownPorts", r.AdministrativelyDownPorts, func(row netdisco.AdministrativelyDownPortRow) bool {
			return row.IP == peer && row.Port == "Gi1/0/3" && isValue(row.UpAdmin, "down") && isValue(row.Description, "disabled")
		})
		integrationRows(t, "BlockingPorts", r.BlockingPorts, func(row netdisco.BlockingPortRow) bool {
			return row.IP == peer && row.Port == port && isValue(row.STP, "blocking")
		})
		integrationRows(t, "PortsWithMultipleNodes", bindIntegration(r.PortsWithMultipleNodes, new(100)), func(row netdisco.PortMultipleNodesRow) bool {
			return row.IP == ip && row.Port == port && row.MACCount == 2
		})
		ssid := func(row netdisco.SSIDSummaryRow) bool {
			return isValue(row.SSID, "fixture-wifi") && isValue(row.Broadcast, true) && row.Count == 1
		}
		integrationRows(t, "SSIDSummary", r.SSIDSummary, ssid)
		integrationRows(t, "SSIDPorts", bindIntegration(r.SSIDPorts, "fixture-wifi"), func(row netdisco.SSIDPortRow) bool {
			return row.IP == ip && row.Port != nil && row.Port.Port == radio.Name() &&
				row.Device != nil && isValue(row.Device.Name, "switch-a")
		})
		integrationRows(t, "VLANMismatches", r.VLANMismatches, func(row netdisco.VLANMismatchRow) bool {
			// The upstream query aggregates endpoint identities and VLAN lists
			// independently. Assert the contents without assuming their order.
			if row.LeftIP == nil || row.RightIP == nil {
				return false
			}
			ips := []string{*row.LeftIP, *row.RightIP}
			lists := [][]string{row.LeftVLANs, row.RightVLANs}
			return slices.Contains(ips, ip) && slices.Contains(ips, peer) &&
				slices.ContainsFunc(lists, func(v []string) bool { return slices.Equal(v, []string{"n:100", "300"}) }) &&
				slices.ContainsFunc(lists, func(v []string) bool { return slices.Equal(v, []string{"100", "n:200"}) }) &&
				strings.Join(row.LeftVLANs, ", ") == row.OnlyLeftVLANs && strings.Join(row.RightVLANs, ", ") == row.OnlyRightVLANs
		})
		integrationRows(t, "VLANInventory", r.VLANInventory, func(row netdisco.VLANInventoryRow) bool {
			return row.VLAN == 100 && isValue(row.Description, "fixture-vlan") && row.DeviceCount == 1 && row.PortCount == 4
		})
		integrationRows(t, "VLANMultipleNames", r.VLANMultipleNames, func(row netdisco.VLANMultipleNamesRow) bool {
			return row.VLAN == 100 && row.DeviceCount == 2 && row.PortCount == 5 &&
				slices.Equal(row.Descriptions, []string{"fixture-vlan", "other-name"})
		})
		integrationRows(t, "APChannelDistribution", r.APChannelDistribution, func(row netdisco.APChannelDistributionRow) bool {
			return row.Channel == 36 && row.Count == 1
		})
		integrationRows(t, "APClients", r.APClients, func(row netdisco.APClientsRow) bool {
			return row.IP == ip && row.MACCount == 1 && row.Ports != nil && row.Ports.Port == radio.Name()
		})
		integrationRows(t, "APRadioChannelPower", r.APRadioChannelPower, func(row netdisco.APRadioChannelPowerRow) bool {
			return row.IP == ip && row.Port == radio.Name() && row.Channel == 36 && isValue(row.Power, 12) && row.PowerDBm != nil
		})
		integrationRows(t, "SSIDInventory", r.SSIDInventory, ssid)
		integrationRows(t, "DevicesMissingModelOrOS", r.DevicesMissingModelOrOS, func(row netdisco.DeviceInventoryRow) bool {
			return row.IP == peer && isValue(row.DeviceName, "switch-b") && row.Version == nil
		})
		integrationRows(t, "DeviceInventory", r.DeviceInventory, func(row netdisco.DeviceInventoryRow) bool {
			return row.IP == ip && isValue(row.Serial, "fixture-a") && isValue(row.Version, "1.0")
		})
		integrationRows(t, "DevicesWithMultipleAddresses", r.DevicesWithMultipleAddresses, func(row netdisco.DeviceMultipleAddressesRow) bool {
			return row.IP == ip && row.DeviceName == "switch-a.invalid" && row.Count == 2
		})
		integrationRows(t, "SharedDeviceAddresses", r.SharedDeviceAddresses, func(row netdisco.SharedDeviceAddressRow) bool {
			return row.Alias == "10.89.50.1" && row.Count == 2
		})
		integrationRows(t, "RecentlyAddedDevices", bindIntegration(r.RecentlyAddedDevices, "1 day"), func(row netdisco.RecentlyAddedDeviceRow) bool {
			return row.IP == ip && row.DeviceName == "switch-a.invalid" && row.Creation != nil && isValue(row.OSVersion, "1.0")
		})
		integrationRows(t, "ErrorDisabledPorts", r.ErrorDisabledPorts, func(row netdisco.ErrorDisabledPortRow) bool {
			return row.IP == peer && row.Port == "Gi1/0/3" && row.Reason == "loopback"
		})
		integrationRows(t, "PortsWithMostVLANs", bindIntegration(r.PortsWithMostVLANs, new(1)), func(row netdisco.PortVLANCountRow) bool {
			return row.IP == ip && row.Port == uplink.Name() && row.VLANs == 2
		})
		integrationRows(t, "DuplicatePrivateNetworks", r.DuplicatePrivateNetworks, func(row netdisco.DuplicatePrivateNetworkRow) bool {
			return row.Subnet == "10.89.50.0/24" && row.Count == 2 && len(row.Seen) == 2 &&
				slices.Contains(row.Seen, "10.89.50.1 on "+ip) && slices.Contains(row.Seen, "10.89.50.1 on "+peer)
		})
		uplinkVLAN := func(row netdisco.DeviceVLANListRow) bool {
			return row.IP == ip && slices.Equal(row.VLANs, []string{"300"})
		}
		integrationRows(t, "VLANsOnlyOnUplinks", bindIntegration(r.VLANsOnlyOnUplinks, new(1)), uplinkVLAN)
		integrationRows(t, "VLANsNeverConfigured", bindIntegration(r.VLANsNeverConfigured, new(1)), func(row netdisco.DeviceVLANListRow) bool {
			return row.IP == ip && slices.Equal(row.VLANs, []string{"500"})
		})
		integrationRows(t, "UnusedVLANs", bindIntegration(r.UnusedVLANs, &netdisco.UnusedVLANsOptions{
			ChunkSize: new(1), Since: "1 month",
		}), uplinkVLAN)
		integrationRows(t, "DeviceVLANCount", r.DeviceVLANCount, func(row netdisco.DeviceVLANCountRow) bool {
			return row.IP == ip && row.VLANs == 3
		})
		reports, err := r.List(ctx)
		integrationOK(t, err)
		_, expectedReports := pinnedReportOperations(t)
		expectedReports["/api/v1/report/my-reports/integration-custom"] = ""
		for _, report := range reports {
			path := "/api/v1/report/" + report.Ref.Category + "/" + report.Ref.Tag
			if _, ok := expectedReports[path]; !ok {
				t.Fatalf("unexpected or duplicate discovered report %q", path)
			}
			delete(expectedReports, path)
		}
		if len(expectedReports) != 0 {
			t.Fatalf("reports missing from discovery: %v", expectedReports)
		}
		type row struct {
			Answer int64  `json:"answer"`
			Label  string `json:"label"`
		}
		rows, err := r.Run[row](ctx, netdisco.ReportRef{Category: "my-reports", Tag: "integration-custom"}, url.Values{"label": {"selected value"}})
		integrationOK(t, err)
		if len(rows) != 1 || rows[0].Answer != 42 || rows[0].Label != "selected value" {
			t.Fatalf("custom query result = %+v", rows)
		}
	})

	t.Run("inline_custom_fields_and_role_scope", func(t *testing.T) {
		operator := newClient(coverage.transport, netdisco.WithAPIKey("integration-operator-token"))
		submit := func(c *netdisco.Client, device, iface, owner string) error {
			return c.Queue.Submit(ctx, []netdisco.JobSpec{{
				Action: "cf_owner", Device: device, Port: iface, Extra: owner,
			}})
		}
		// Each configured field update must be submitted alone to execute inline.
		integrationOK(t, submit(operator, ip, "", "switch-team"))
		integrationOK(t, submit(operator, ip, port, "port-team"))
		integrationStatus(t, submit(reader, ip, port, "forbidden"), http.StatusForbidden)
		integrationStatus(t, submit(operator, "192.0.2.11", "", "out-of-scope"), http.StatusForbidden)
		integrationStatus(t, operator.Queue.Submit(ctx, []netdisco.JobSpec{{Action: "discover", Device: ip}}),
			http.StatusForbidden)
		device, err := reader.Devices.Get(ctx, addr)
		integrationOK(t, err)
		access, err := reader.Ports.Get(ctx, ref)
		integrationOK(t, err)
		peer, err := reader.Devices.Get(ctx, netip.MustParseAddr("192.0.2.11"))
		integrationOK(t, err)
		if string(device.CustomFields["owner"]) != `"switch-team"` ||
			string(access.CustomFields["owner"]) != `"port-team"` ||
			string(peer.CustomFields["owner"]) != `"integration"` {
			t.Fatalf("unexpected device, port or peer field: %s, %s, %s",
				device.CustomFields["owner"], access.CustomFields["owner"], peer.CustomFields["owner"])
		}
		jobs, err := admin.Queue.Jobs(ctx, netdisco.JobFilter{})
		integrationOK(t, err)
		if len(jobs) != 0 {
			t.Fatalf("inline or denied actions unexpectedly queued: %+v", jobs)
		}
	})

	checkBackends := func(t *testing.T, client *netdisco.Client, want ...string) {
		t.Helper()
		names, err := client.Queue.Backends(ctx)
		integrationOK(t, err)
		slices.Sort(names)
		if !slices.Equal(names, want) {
			t.Fatalf("skiplist backends = %v, want %v", names, want)
		}
	}

	t.Run("queue_and_imports_are_queued_only", func(t *testing.T) {
		checkBackends(t, admin, "netdisco-arp", "netdisco-both", "netdisco-other")
		integrationOK(t, admin.Queue.Submit(ctx, []netdisco.JobSpec{{Action: "discover", Device: ip}}))
		jobs, err := admin.Queue.Jobs(ctx, netdisco.JobFilter{Device: ip, Action: "discover"})
		integrationOK(t, err)
		if len(jobs) != 1 || jobs[0].Status == nil || *jobs[0].Status != "queued" {
			t.Fatalf("submitted job not queued: %+v", jobs)
		}
		status, err := admin.Queue.Status(ctx, "1h")
		integrationOK(t, err)
		if status.Queued != 1 || status.Running != 0 || status.Done != 0 {
			t.Fatalf("unexpected queue status: %+v", status)
		}
		deleted, err := admin.Queue.Delete(ctx, netdisco.JobDeleteOptions{Device: ip, Action: "discover"})
		integrationOK(t, err)
		if deleted != 1 {
			t.Fatalf("deleted = %d, want 1", deleted)
		}
		// Action membership removes the entire multi-action row.
		checkBackends(t, admin, "netdisco-arp", "netdisco-other")
		const mac, secondMAC = "02:00:00:00:00:99", "02:00:00:00:00:98"
		integrationOK(t, admin.Devices.ImportNodes(ctx, addr, []netdisco.NodeImport{
			{Port: port, VLAN: 100, MAC: mac},
			{Port: radio.Name(), VLAN: 0, MAC: secondMAC},
		}))
		integrationOK(t, admin.Devices.ImportARPs(ctx, addr, []netdisco.ARPImport{
			{MAC: mac, IP: netip.MustParseAddr("198.51.100.99"), DNS: new("fixture-99.invalid")},
			{MAC: secondMAC, IP: netip.MustParseAddr("2001:db8::98")},
		}))
		// The API exposes the original raw body as the worker's subaction.
		// Check actual stored tuples, including explicit zero and omitted DNS.
		expected := map[string][]map[string]any{
			"macsuck": {
				{"port": port, "vlan": 100.0, "mac": mac},
				{"port": radio.Name(), "vlan": 0.0, "mac": secondMAC},
			},
			"arpnip": {
				{"mac": mac, "ip": "198.51.100.99", "dns": "fixture-99.invalid"},
				{"mac": secondMAC, "ip": "2001:db8::98"},
			},
		}
		jobs, err = admin.Queue.Jobs(ctx, netdisco.JobFilter{Device: ip})
		integrationOK(t, err)
		for _, job := range jobs {
			if !isValue(job.Status, "queued") || !isValue(job.Device, ip) || job.Action == nil || job.Subaction == nil {
				t.Fatalf("unexpected import job: %+v", job)
			}
			var tuples []map[string]any
			integrationOK(t, json.Unmarshal([]byte(*job.Subaction), &tuples))
			want, ok := expected[*job.Action]
			if !ok || !reflect.DeepEqual(tuples, want) {
				t.Fatalf("unexpected payload for %s: %v, want %v", *job.Action, tuples, want)
			}
			delete(expected, *job.Action)
		}
		if len(expected) != 0 {
			t.Fatalf("missing queued imports: %v", expected)
		}
		nodes, err := reader.Nodes.OnDevice(ctx, addr, netdisco.DeviceNodesOptions{})
		integrationOK(t, err)
		for _, node := range nodes {
			if node.MAC == mac || node.MAC == secondMAC {
				t.Fatal("import unexpectedly processed without a worker")
			}
		}
		deleted, err = admin.Devices.ClearJobs(ctx, addr)
		integrationOK(t, err)
		if deleted != 2 {
			t.Fatalf("device job deletion = %d, want 2", deleted)
		}
		checkBackends(t, admin, "netdisco-other")
	})

	t.Run("tenant_job_and_skiplist_scope", func(t *testing.T) {
		lab := newClient(coverage.transport, netdisco.WithAPIKey("integration-admin-token"), netdisco.WithTenant("lab"))
		// Compare with this test's own baseline so it also runs independently.
		baseline, err := admin.Queue.Backends(ctx)
		integrationOK(t, err)
		slices.Sort(baseline)
		if !slices.Contains(baseline, "netdisco-other") {
			t.Fatalf("missing default control record: %v", baseline)
		}
		// Use a different action than the lab's seeded discover job. It must
		// also be absent from both skiplists so cleanup preserves the baseline.
		batch := []netdisco.JobSpec{{Action: "nbtstat", Device: ip}}
		integrationOK(t, admin.Queue.Submit(ctx, batch))
		if err := lab.Queue.Submit(ctx, batch); !errors.Is(err, netdisco.ErrTenantBodyWriteDisabled) {
			t.Fatalf("tenant body write: %v", err)
		}
		checkJob := func(client *netdisco.Client, action string) {
			t.Helper()
			jobs, err := client.Queue.Jobs(ctx, netdisco.JobFilter{})
			integrationOK(t, err)
			if len(jobs) != 1 || !isValue(jobs[0].Action, action) || !isValue(jobs[0].Device, ip) {
				t.Fatalf("expected one %s job, got %+v", action, jobs)
			}
		}
		checkJob(admin, "nbtstat")
		checkJob(lab, "discover")
		checkBackends(t, lab, "lab-arp", "lab-both", "lab-other")
		// No job is done. The device skiplist is still cleared.
		n, err := lab.Devices.DeleteJobs(ctx, addr, netdisco.DeviceJobDeleteOptions{
			Status: "done", AllowBroaderSkiplist: true,
		})
		integrationOK(t, err)
		if n != 0 {
			t.Fatalf("removed %d jobs, want 0", n)
		}
		checkBackends(t, lab, "lab-other")
		n, err = lab.Queue.Delete(ctx, netdisco.JobDeleteOptions{Status: "done", AllowBroaderSkiplist: true})
		integrationOK(t, err)
		if n != 0 {
			t.Fatalf("removed %d jobs, want 0", n)
		}
		checkBackends(t, lab)
		n, err = lab.Queue.Clear(ctx)
		integrationOK(t, err)
		if n != 1 {
			t.Fatalf("lab removed %d jobs, want 1", n)
		}
		checkJob(admin, "nbtstat")
		checkBackends(t, admin, baseline...)
		n, err = admin.Queue.Delete(ctx, netdisco.JobDeleteOptions{Device: ip, Action: "nbtstat"})
		integrationOK(t, err)
		if n != 1 {
			t.Fatalf("default removed %d jobs, want 1", n)
		}
		checkBackends(t, admin, baseline...)
	})

	t.Run("user_token_lifecycle_and_statistics", func(t *testing.T) {
		token, err := admin.Users.IssueToken(ctx, netdisco.TokenRequest{Username: "integration-service", Permanent: true})
		integrationOK(t, err)
		if !token.Permanent {
			t.Fatal("permanent token grant was lost")
		}
		service := newClient(coverage.transport, netdisco.WithAPIKey(token.APIKey))
		_, err = service.Devices.Get(ctx, addr)
		integrationOK(t, err)
		users, err := admin.Users.List(ctx)
		integrationOK(t, err)
		found := false
		for _, user := range users {
			if user.Username == "integration-service" {
				found = user.IsTokenPermanent && !user.IsAdmin
			}
		}
		if !found {
			t.Fatal("provisioned user missing expected token status")
		}
		lab := newClient(coverage.transport, netdisco.WithTenant("lab"), netdisco.WithAPIKey("integration-admin-token"))
		labUsers, err := lab.Users.List(ctx)
		integrationOK(t, err)
		if len(labUsers) == 0 || slices.ContainsFunc(labUsers, func(u netdisco.User) bool { return u.Username == "integration-service" }) {
			t.Fatal("tenant users not isolated")
		}
		integrationOK(t, admin.Users.RevokeToken(ctx, "integration-service"))
		_, err = service.Devices.Get(ctx, addr)
		integrationStatus(t, err, http.StatusUnauthorized)
		statistics, err := reader.Statistics(ctx)
		integrationOK(t, err)
		if statistics.DeviceCount != 2 || statistics.NetdiscoVersion == nil || *statistics.NetdiscoVersion != "2.117002" {
			t.Fatalf("unexpected statistics: %+v", statistics)
		}
	})

	// A 200 alone is insufficient. Require the decoding and effect checks
	// above to pass before crediting the recorded method/path pairs.
	if t.Failed() {
		return
	}
	t.Run("all_79_upstream_operations", func(t *testing.T) {
		coverage.mu.Lock()
		defer coverage.mu.Unlock()
		for _, operation := range coverage.operations {
			if !coverage.seen[operation.key] {
				t.Errorf("no successful public invocation for %s", operation.key)
			}
		}
		if len(coverage.seen) != 79 {
			t.Errorf("observed %d distinct default operations, want 79", len(coverage.seen))
		}
	})
}

func integrationOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func integrationStatus(t *testing.T, err error, want int) {
	t.Helper()
	var httpErr *netdisco.HTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != want {
		t.Fatalf("error = %v, want HTTP %d", err, want)
	}
}

func isValue[T comparable](got *T, want T) bool {
	return got != nil && *got == want
}

// bindIntegration gives parameterized methods the same signature as parameterless reports.
func bindIntegration[A, T any](call func(context.Context, A) (T, error), arg A) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) { return call(ctx, arg) }
}

// integrationRows requires a matching seeded row. Empty arrays and JSON null
// must not count as evidence for a report's wire format.
func integrationRows[T any](t *testing.T, name string, read func(context.Context) ([]T, error), match func(T) bool) {
	t.Helper()
	integrationResult(t, name, read, func(rows []T) bool { return slices.ContainsFunc(rows, match) })
}

func integrationResult[T any](t *testing.T, name string, read func(context.Context) (T, error), match func(T) bool) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		got, err := read(t.Context())
		integrationOK(t, err)
		if !match(got) {
			t.Fatalf("expected seeded values in %+v", got)
		}
	})
}

type integrationOperation struct {
	key     string
	method  string
	pattern *regexp.Regexp
}

type integrationCoverage struct {
	transport  *http.Transport
	operations []integrationOperation
	mu         sync.Mutex
	seen       map[string]bool
}

func newIntegrationCoverage(t *testing.T) *integrationCoverage {
	t.Helper()
	data, err := os.ReadFile("testdata/upstream/operations-2.117002.json")
	integrationOK(t, err)
	var operations []struct{ Method, Path string }
	integrationOK(t, json.Unmarshal(data, &operations))
	if len(operations) != 79 {
		t.Fatalf("pinned upstream operation count = %d", len(operations))
	}
	coverage := &integrationCoverage{transport: http.DefaultTransport.(*http.Transport).Clone(), seen: make(map[string]bool)}
	t.Cleanup(coverage.transport.CloseIdleConnections)
	for _, operation := range operations {
		pattern := regexp.QuoteMeta(operation.Path)
		for _, parameter := range []string{"ip", "port", "vlan"} {
			pattern = strings.ReplaceAll(pattern, `\{`+parameter+`\}`, `[^/]+`)
		}
		coverage.operations = append(coverage.operations, integrationOperation{
			key: fmt.Sprintf("%s %s", operation.Method, operation.Path), method: operation.Method,
			pattern: regexp.MustCompile("^" + pattern + "$"),
		})
	}
	return coverage
}

func (c *integrationCoverage) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := c.transport.RoundTrip(request)
	if err == nil && response.StatusCode == http.StatusOK {
		c.mu.Lock()
		for _, operation := range c.operations {
			if operation.method == request.Method && operation.pattern.MatchString(request.URL.EscapedPath()) {
				c.seen[operation.key] = true
			}
		}
		c.mu.Unlock()
	}
	return response, err
}
