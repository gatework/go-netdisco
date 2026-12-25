//go:build integration

package netdisco_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"os"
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
	newClient := func(opts ...netdisco.Option) *netdisco.Client {
		opts = append(opts, netdisco.WithHTTPClient(&http.Client{Transport: coverage}), netdisco.WithTimeout(10*time.Second))
		client, err := netdisco.New(base, opts...)
		integrationOK(t, err)
		t.Cleanup(client.CloseIdleConnections)
		return client
	}
	admin := newClient(netdisco.WithAPIKey("integration-admin-token"))
	reader := newClient(netdisco.WithAPIKey("integration-reader-token"))
	ctx := t.Context()
	const ip = "192.0.2.10"
	const port = "Gi1/0/1"
	addr := netip.MustParseAddr(ip)
	ref := mustPort(t, ip, port)
	radio := mustPort(t, ip, "Radio0")
	uplink := mustPort(t, ip, "Gi1/0/2")

	t.Run("authentication_and_authorization", func(t *testing.T) {
		invalid := newClient(netdisco.WithAPIKey("invalid-fixture-token"))
		_, err := invalid.Devices.Get(ctx, addr)
		integrationStatus(t, err, http.StatusUnauthorized)
		_, err = reader.Users.List(ctx)
		integrationStatus(t, err, http.StatusForbidden)
		err = reader.Queue.Submit(ctx, []netdisco.JobSpec{{Action: "discover", Device: ip}})
		integrationStatus(t, err, http.StatusForbidden)
		login := newClient(netdisco.WithCredentials("integration-login", "integration-password"))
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
		oldToken := newClient(netdisco.WithAPIKey(token.APIKey))
		_, err = oldToken.Devices.Get(ctx, addr)
		integrationStatus(t, err, http.StatusUnauthorized)

		// Netdisco's token-only logout does not revoke a token without a cookie.
		tokenOnly := newClient(netdisco.WithAPIKey("integration-reader-token"))
		integrationOK(t, tokenOnly.Auth.Logout(ctx))
		_, err = reader.Devices.Get(ctx, addr)
		integrationOK(t, err)
	})

	t.Run("tenant_isolation", func(t *testing.T) {
		for _, auth := range []netdisco.Option{
			netdisco.WithAPIKey("integration-reader-token"),
			netdisco.WithCredentials("integration-login", "integration-password"),
		} {
			tenant := newClient(auth, netdisco.WithTenant("lab"))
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
		calls := []struct {
			name string
			run  func() error
		}{
			{"device IPs", func() error { return integrationRows(reader.Devices.IPs(ctx, addr)) }},
			{"device VLANs", func() error { return integrationRows(reader.Devices.VLANs(ctx, addr)) }},
			{"device ports", func() error { return integrationRows(reader.Devices.Ports(ctx, addr)) }},
			{"device modules", func() error { return integrationRows(reader.Devices.Modules(ctx, addr)) }},
			{"device port VLANs", func() error { return integrationRows(reader.Devices.PortVLANs(ctx, addr)) }},
			{"device wireless ports", func() error { return integrationRows(reader.Devices.WirelessPorts(ctx, addr)) }},
			{"device SSIDs", func() error { return integrationRows(reader.Devices.SSIDs(ctx, addr)) }},
			{"device powered ports", func() error { return integrationRows(reader.Devices.PoweredPorts(ctx, addr)) }},
			{"device power modules", func() error { return integrationRows(reader.Devices.PowerModules(ctx, addr)) }},
			{"device neighbors", func() error {
				return integrationResponse(reader.Devices.Neighbors(ctx, addr, netdisco.NeighborOptions{}))
			}},
			{"port", func() error { return integrationResponse(reader.Ports.Get(ctx, ref)) }},
			{"port nodes", func() error { return integrationRows(reader.Ports.Nodes(ctx, ref)) }},
			{"port active nodes", func() error { return integrationRows(reader.Ports.ActiveNodes(ctx, ref)) }},
			{"port nodes with age", func() error { return integrationRows(reader.Ports.NodesWithAge(ctx, ref)) }},
			{"port active nodes with age", func() error { return integrationRows(reader.Ports.ActiveNodesWithAge(ctx, ref)) }},
			{"port VLANs", func() error { return integrationRows(reader.Ports.VLANs(ctx, ref)) }},
			{"port VLAN associations", func() error { return integrationRows(reader.Ports.PortVLANs(ctx, ref)) }},
			{"port logs", func() error { return integrationRows(reader.Ports.Logs(ctx, ref)) }},
			{"port SSIDs", func() error { return integrationRows(reader.Ports.SSIDs(ctx, radio)) }},
			{"port power", func() error { return integrationResponse(reader.Ports.Power(ctx, ref)) }},
			{"port properties", func() error {
				props, err := reader.Ports.Properties(ctx, ref)
				if err == nil && (props.RawSpeed == nil || *props.RawSpeed != 1_000_000_000) {
					return fmt.Errorf("unexpected raw speed: %+v", props.RawSpeed)
				}
				return err
			}},
			{"port wireless", func() error { return integrationResponse(reader.Ports.Wireless(ctx, radio)) }},
			{"port aggregate master", func() error { return integrationResponse(reader.Ports.AggregateMaster(ctx, ref)) }},
			{"port neighbor", func() error { return integrationResponse(reader.Ports.Neighbor(ctx, uplink)) }},
			{"port last node", func() error { return integrationResponse(reader.Ports.LastNode(ctx, ref)) }},
		}
		for _, call := range calls {
			t.Run(call.name, func(t *testing.T) { integrationOK(t, call.run()) })
		}
		active := false
		include := []netdisco.NodeInclude{netdisco.NodeIncludeIPs, netdisco.NodeIncludeWireless, netdisco.NodeIncludeNetBIOS, netdisco.NodeIncludeManufacturer}
		nodes, err := reader.Nodes.OnDevice(ctx, addr, netdisco.DeviceNodesOptions{ActiveOnly: &active, Include: include})
		integrationOK(t, err)
		if len(nodes) != 3 {
			t.Fatalf("all sightings = %d, want 3 including inactive", len(nodes))
		}
		foundRelations := false
		for _, node := range nodes {
			if node.MAC == "02:00:00:00:00:01" {
				foundRelations = len(node.IPs) == 1 && len(node.Wireless) == 1 && node.NetBIOS != nil
			}
		}
		if !foundRelations {
			t.Fatal("included node relations were lost")
		}
		vlanNodes, err := reader.Nodes.InVLAN(ctx, 100, netdisco.NodeListOptions{})
		integrationOK(t, err)
		if len(vlanNodes) != 2 {
			t.Fatalf("active VLAN sightings = %d, want 2", len(vlanNodes))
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
		count := 0
		for _, err := range reader.Devices.All(ctx, netdisco.DeviceSearchOptions{Q: "switch", Page: &netdisco.PageOptions{Limit: 1}}) {
			integrationOK(t, err)
			count++
			if count > 2 {
				t.Fatal("device iterator did not advance")
			}
		}
		if count != 2 {
			t.Fatalf("iterator visited %d devices, want 2", count)
		}
		integrationOK(t, integrationRows(reader.Ports.Search(ctx, netdisco.PortSearchOptions{Q: "100"})))
		integrationOK(t, integrationRows(reader.VLANs.Search(ctx, netdisco.VLANSearchOptions{Q: "100"})))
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
		calls := []struct {
			name string
			run  func() error
		}{
			{"DeviceAddressesWithoutDNS", func() error { return integrationResponse(r.DeviceAddressesWithoutDNS(ctx)) }},
			{"DevicesByLocation", func() error { return integrationRows(r.DevicesByLocation(ctx)) }},
			{"DeviceDNSMismatches", func() error { return integrationResponse(r.DeviceDNSMismatches(ctx)) }},
			{"DevicePoEStatus", func() error {
				rows, err := r.DevicePoEStatus(ctx)
				if err == nil && (len(rows) != 1 || rows[0].IP != ip || rows[0].Power == nil || *rows[0].Power != 60000) {
					return fmt.Errorf("unexpected PoE rows: %+v", rows)
				}
				return err
			}},
			{"PortUtilization", func() error { return integrationRows(r.PortUtilization(ctx, nil)) }},
			{"IPInventory", func() error {
				rows, err := r.IPInventory(ctx, &netdisco.IPInventoryOptions{Subnet: "198.51.100.0/24"})
				if err == nil && !slices.ContainsFunc(rows, func(row netdisco.IPInventoryRow) bool {
					return row.IP == "198.51.100.1" && row.MAC != nil && *row.MAC == "02:00:00:00:00:01" && row.Active != nil && *row.Active
				}) {
					return fmt.Errorf("missing active IP binding: %+v", rows)
				}
				return err
			}},
			{"SubnetUtilization", func() error { return integrationResponse(r.SubnetUtilization(ctx, nil)) }},
			{"NodesWithMultipleIPs", func() error { return integrationResponse(r.NodesWithMultipleIPs(ctx)) }},
			{"DiscoveredNodes", func() error { return integrationResponse(r.DiscoveredNodes(ctx, nil)) }},
			{"DuplexMismatches", func() error { return integrationResponse(r.DuplexMismatches(ctx)) }},
			{"HalfDuplexPorts", func() error { return integrationRows(r.HalfDuplexPorts(ctx)) }},
			{"AdministrativelyDownPorts", func() error { return integrationResponse(r.AdministrativelyDownPorts(ctx)) }},
			{"BlockingPorts", func() error { return integrationResponse(r.BlockingPorts(ctx)) }},
			{"PortsWithMultipleNodes", func() error { return integrationResponse(r.PortsWithMultipleNodes(ctx, nil)) }},
			{"SSIDSummary", func() error { return integrationRows(r.SSIDSummary(ctx)) }},
			{"SSIDPorts", func() error {
				rows, err := r.SSIDPorts(ctx, "fixture-wifi")
				if err == nil && (len(rows) != 1 || rows[0].Port == nil || rows[0].Port.Port != "Radio0" || rows[0].Device == nil || rows[0].Device.Name == nil || *rows[0].Device.Name != "switch-a") {
					return fmt.Errorf("unexpected SSID join: %+v", rows)
				}
				return err
			}},
			{"VLANMismatches", func() error { return integrationResponse(r.VLANMismatches(ctx)) }},
			{"VLANInventory", func() error {
				// Only switch-a has port memberships for VLAN 100.
				rows, err := r.VLANInventory(ctx)
				if err == nil && (len(rows) != 1 || rows[0].VLAN != 100 || rows[0].DeviceCount != 1 || rows[0].PortCount != 4) {
					return fmt.Errorf("unexpected VLAN counts: %+v", rows)
				}
				return err
			}},
			{"VLANMultipleNames", func() error { return integrationResponse(r.VLANMultipleNames(ctx)) }},
			{"APChannelDistribution", func() error { return integrationRows(r.APChannelDistribution(ctx)) }},
			{"APClients", func() error { return integrationRows(r.APClients(ctx)) }},
			{"APRadioChannelPower", func() error { return integrationRows(r.APRadioChannelPower(ctx)) }},
			{"SSIDInventory", func() error { return integrationRows(r.SSIDInventory(ctx)) }},
			{"DevicesMissingModelOrOS", func() error { return integrationRows(r.DevicesMissingModelOrOS(ctx)) }},
			{"DeviceInventory", func() error { return integrationRows(r.DeviceInventory(ctx)) }},
			{"DevicesWithMultipleAddresses", func() error { return integrationResponse(r.DevicesWithMultipleAddresses(ctx)) }},
			{"SharedDeviceAddresses", func() error { return integrationResponse(r.SharedDeviceAddresses(ctx)) }},
			{"RecentlyAddedDevices", func() error { return integrationRows(r.RecentlyAddedDevices(ctx, "1 day")) }},
			{"ErrorDisabledPorts", func() error { return integrationResponse(r.ErrorDisabledPorts(ctx)) }},
			{"PortsWithMostVLANs", func() error { return integrationResponse(r.PortsWithMostVLANs(ctx, nil)) }},
			{"DuplicatePrivateNetworks", func() error { return integrationResponse(r.DuplicatePrivateNetworks(ctx)) }},
			{"VLANsOnlyOnUplinks", func() error { return integrationResponse(r.VLANsOnlyOnUplinks(ctx, nil)) }},
			{"VLANsNeverConfigured", func() error { return integrationResponse(r.VLANsNeverConfigured(ctx, nil)) }},
			{"UnusedVLANs", func() error { return integrationResponse(r.UnusedVLANs(ctx, nil)) }},
			{"DeviceVLANCount", func() error { return integrationRows(r.DeviceVLANCount(ctx)) }},
		}
		for _, call := range calls {
			t.Run(call.name, func(t *testing.T) { integrationOK(t, call.run()) })
		}
		reports, err := r.List(ctx)
		integrationOK(t, err)
		if len(reports) != 35 {
			t.Fatalf("reports = %d, want 34 built-ins plus custom", len(reports))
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
		integrationOK(t, admin.Devices.ImportNodes(ctx, addr, []netdisco.NodeImport{{Port: port, VLAN: 100, MAC: "02:00:00:00:00:99"}}))
		integrationOK(t, admin.Devices.ImportARPs(ctx, addr, []netdisco.ARPImport{{MAC: "02:00:00:00:00:99", IP: "198.51.100.99"}}))
		jobs, err = admin.Queue.Jobs(ctx, netdisco.JobFilter{Device: ip})
		integrationOK(t, err)
		if len(jobs) != 2 {
			t.Fatalf("import queue rows = %d, want 2", len(jobs))
		}
		imports := make(map[string]int)
		for _, job := range jobs {
			if job.Status == nil || *job.Status != "queued" || job.Action == nil || (*job.Action != "macsuck" && *job.Action != "arpnip") {
				t.Fatalf("unexpected import job: %+v", job)
			}
			imports[*job.Action]++
		}
		if imports["macsuck"] != 1 || imports["arpnip"] != 1 {
			t.Fatalf("expected one job per import, got %v", imports)
		}
		nodes, err := reader.Nodes.OnDevice(ctx, addr, netdisco.DeviceNodesOptions{})
		integrationOK(t, err)
		for _, node := range nodes {
			if node.MAC == "02:00:00:00:00:99" {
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
		lab := newClient(netdisco.WithAPIKey("integration-admin-token"), netdisco.WithTenant("lab"))
		batch := []netdisco.JobSpec{{Action: "discover", Device: ip}}
		integrationOK(t, admin.Queue.Submit(ctx, batch))
		if err := lab.Queue.Submit(ctx, batch); !errors.Is(err, netdisco.ErrTenantBodyWriteDisabled) {
			t.Fatalf("tenant body write: %v", err)
		}
		for _, client := range []*netdisco.Client{admin, lab} {
			jobs, err := client.Queue.Jobs(ctx, netdisco.JobFilter{})
			integrationOK(t, err)
			if len(jobs) != 1 || jobs[0].Action == nil || *jobs[0].Action != "discover" {
				t.Fatalf("expected one discover job, got %+v", jobs)
			}
		}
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
		checkBackends(t, admin, "netdisco-other")
		n, err = admin.Queue.Clear(ctx)
		integrationOK(t, err)
		if n != 1 {
			t.Fatalf("default removed %d jobs, want 1", n)
		}
		checkBackends(t, admin)
	})

	t.Run("user_token_lifecycle_and_statistics", func(t *testing.T) {
		token, err := admin.Users.IssueToken(ctx, netdisco.TokenRequest{Username: "integration-service", Permanent: true})
		integrationOK(t, err)
		if !token.Permanent {
			t.Fatal("permanent token grant was lost")
		}
		service := newClient(netdisco.WithAPIKey(token.APIKey))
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
		lab := newClient(netdisco.WithTenant("lab"), netdisco.WithAPIKey("integration-admin-token"))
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

	t.Run("all_79_upstream_operations", func(t *testing.T) {
		for _, operation := range coverage.operations {
			if !coverage.seen[operation.key] {
				t.Errorf("no successful public invocation for %s", operation.key)
			}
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

func integrationRows[T any](rows []T, err error) error {
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return errors.New("synthetic fixture unexpectedly returned no rows")
	}
	return nil
}

func integrationResponse[T any](_ T, err error) error { return err }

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
