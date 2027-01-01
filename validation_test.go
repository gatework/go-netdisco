package netdisco_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestResponseIdentity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		read       func(context.Context, *netdisco.Client, netdisco.PortRef) error
	}{
		{"device", `{"ip":"192.0.2.2"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Devices.Get(ctx, ref.Device())
			return err
		}},
		{"device rows", `[{"ip":"192.0.2.1","port":"Gi1"},{"ip":"192.0.2.2","port":"Gi2"}]`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			rows, err := c.Devices.Ports(ctx, ref.Device())
			if rows != nil {
				t.Error("partial inventory returned")
			}
			return err
		}},
		{"topology", `{"centernode":"192.0.2.2"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Devices.Neighbors(ctx, ref.Device(), netdisco.NeighborOptions{})
			return err
		}},
		{"port rows", `[{"switch":"192.0.2.1","port":"Gi2"}]`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Nodes(ctx, ref)
			return err
		}},
		{"self master", `{"ip":"192.0.2.1","port":"Gi1"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.AggregateMaster(ctx, ref)
			return err
		}},
		{"neighbor MAC", `{"ip":"192.0.2.2","mac":"malformed"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Neighbor(ctx, ref)
			return err
		}},
		{"neighbor", `{"ip":"malformed"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Neighbor(ctx, ref)
			return err
		}},
		{"port", `{"ip":"192.0.2.1","port":"Gi2"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Get(ctx, ref)
			return err
		}},
		{"properties", `{"ip":"192.0.2.2","port":"Gi1"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Properties(ctx, ref)
			return err
		}},
		{"power", `{"ip":"192.0.2.1","port":"gi1"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Power(ctx, ref)
			return err
		}},
		{"radio", `{"ip":"192.0.2.2","port":"Gi1"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.Wireless(ctx, ref)
			return err
		}},
		{"master", `{"ip":"192.0.2.2","port":"bond1"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.AggregateMaster(ctx, ref)
			return err
		}},
		{"last_node", `{"switch":"192.0.2.1","port":"Gi2","mac":"02:00:00:00:00:01"}`, func(ctx context.Context, c *netdisco.Client, ref netdisco.PortRef) error {
			_, err := c.Ports.LastNode(ctx, ref)
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, tc.body), nil })
			err := tc.read(t.Context(), c, mustPort(t, "192.0.2.1", "Gi1"))
			if !errors.Is(err, netdisco.ErrIdentityMismatch) || !errors.Is(err, netdisco.ErrInvalidResponse) {
				t.Fatal("accepted a response belonging to a different resource")
			}
		})
	}
}

func TestInvalidParametersNeverReachTransport(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		run  func(context.Context, *netdisco.Client) error
	}{
		{"ambiguous search", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Devices.Search(ctx, netdisco.DeviceSearchOptions{Q: "edge", Vendors: []string{"x"}})
			return err
		}},
		{"IP or vendor", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Devices.Search(ctx, netdisco.DeviceSearchOptions{IP: "192.0.2.10", Vendors: []string{"x"}, MatchAll: new(false)})
			return err
		}},
		{"node invalid range", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Nodes.Search(ctx, netdisco.NodeSearchOptions{Q: "edge", DateRange: new(netdisco.DateRange)})
			return err
		}},
		{"report invalid range", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Reports.SubnetUtilization(ctx, &netdisco.SubnetUtilizationOptions{DateRange: new(netdisco.DateRange)})
			return err
		}},
		{"invalid subnet", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Reports.IPInventory(ctx, &netdisco.IPInventoryOptions{Subnet: new(netip.Prefix)})
			return err
		}},
		{"invalid report VLAN", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Reports.PortsWithMultipleNodes(ctx, new(-1))
			return err
		}},
		{"invalid MAC", func(ctx context.Context, c *netdisco.Client) error {
			return c.Devices.ImportNodes(ctx, netip.MustParseAddr("192.0.2.1"), []netdisco.NodeImport{{Port: "Gi1", MAC: "bad"}})
		}},
		{"invalid VLAN", func(ctx context.Context, c *netdisco.Client) error {
			return c.Devices.ImportNodes(ctx, netip.MustParseAddr("192.0.2.1"), []netdisco.NodeImport{{Port: "Gi1", MAC: "02:00:00:00:00:01", VLAN: 4096}})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(*http.Request) (*http.Response, error) {
				t.Error("invalid arguments reached transport")
				return fixtureResponse(200, "[]"), nil
			})
			if err := tc.run(t.Context(), c); !errors.Is(err, netdisco.ErrInvalidArgument) || errors.Is(err, netdisco.ErrWriteUnconfirmed) {
				t.Fatalf("invalid input returned %v", err)
			}
		})
	}
}

const userJSON = `{"username":"sensor","admin":false,"port_control":0,"ldap":false,"radius":"0","tacacs":false,"token_auth_only":1,"token_permanent":false,"token_hint":null,"token_acl":""}`

func TestUserEvidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, old, replacement string }{
		{"missing role", `"admin":false,`, ""}, {"null role", `"ldap":false`, `"ldap":null`},
		{"missing hint", `"token_hint":null,`, ""}, {"empty hint", `"token_hint":null`, `"token_hint":""`},
		{"bad hint", `"token_hint":null`, `"token_hint":"xxx"`}, {"missing ACL", `,"token_acl":""`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := "[" + userJSON + "," + strings.Replace(userJSON, tc.old, tc.replacement, 1) + "]"
			c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })
			if users, err := c.Users.List(t.Context()); !errors.Is(err, netdisco.ErrInvalidResponse) || users != nil {
				t.Fatal("returned partial or incomplete user data")
			}
		})
	}
}

func TestNodeSearchAtomicDecode(t *testing.T) {
	t.Parallel()
	var dst netdisco.NodeSearchResult
	if err := json.Unmarshal([]byte(`{"ips":[]}`), &dst); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`{"ips":[],"macs":[]}`, `{"macs":null}`, `{"macs":[{"vrf":"x","nbname":null}]}`, `[1]`, `{"macs":[]} true`} {
		if err := dst.UnmarshalJSON([]byte(bad)); err == nil || dst.Kind() != netdisco.NodeSearchByMAC {
			t.Fatalf("malformed %s replaced result", bad)
		}
	}
}

func TestNodeSearchLimitAtTokenBoundary(t *testing.T) {
	t.Parallel()
	for _, prefix := range []string{"", "[", `{"ips":`} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) {
			return fixtureResponse(200, prefix+strings.Repeat(" ", 33)), nil
		}, netdisco.WithResponseLimit(32))
		if _, err := c.Nodes.Search(t.Context(), netdisco.NodeSearchOptions{Q: "host"}); !errors.Is(err, netdisco.ErrResponseTooLarge) {
			t.Errorf("prefix %q lost response size error: %v", prefix, err)
		}
	}
}

func TestARPImportRejectsInvalidAddressBeforeIO(t *testing.T) {
	t.Parallel()
	device := netip.MustParseAddr("192.0.2.1")
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		t.Error("unexpected import")
		return fixtureResponse(200, "{}"), nil
	})
	for _, value := range []string{"", "0.0.0.0", "ff02::1", "::ffff:0.0.0.0", "fe80::1%en0"} {
		var addr netip.Addr
		if value != "" {
			addr = netip.MustParseAddr(value)
		}
		err := c.Devices.ImportARPs(t.Context(), device, []netdisco.ARPImport{{MAC: "02:00:00:00:00:01", IP: addr}})
		if !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("address %q returned %v", value, err)
		}
	}
}

func TestNodeVRF(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, `{"ips":[{"mac":"02:00:00:00:00:02","ip":"192.0.2.1"},{"mac":"02:00:00:00:00:02","ip":"192.0.2.2","vrf":null},{"mac":"02:00:00:00:00:02","ip":"192.0.2.3","vrf":""},{"mac":"02:00:00:00:00:02","ip":"192.0.2.4","vrf":"blue"}]}`), nil
	})
	result, err := c.Nodes.Search(t.Context(), netdisco.NodeSearchOptions{Q: "02:00:00:00:00:02"})
	row, ok := result.ByMAC()
	if err != nil || !ok || len(row.IPs) != 4 {
		t.Fatalf("search: %v, %v", result, err)
	}
	ips := row.IPs
	if ips[0].VRF != nil || ips[1].VRF != nil || ips[2].VRF == nil || *ips[2].VRF != "" || ips[3].VRF == nil || *ips[3].VRF != "blue" {
		t.Error("missing, default and named VRFs were not preserved")
	}

	const matches = `{"macs":[{"mac":"02:00:00:00:00:02","ip":"192.0.2.1"},{"mac":"02:00:00:00:00:02","ip":"192.0.2.2","vrf":null},{"mac":"02:00:00:00:00:02","ip":"192.0.2.3","vrf":""},{"mac":"02:00:00:00:00:02","ip":"192.0.2.4","vrf":"blue"}]}`
	if err := result.UnmarshalJSON([]byte(matches)); err != nil {
		t.Fatal(err)
	}
	byAddress, ok := result.ByAddress()
	if !ok || len(byAddress.MACs) != len(ips) {
		t.Fatal("missing address matches")
	}
	for i, match := range byAddress.MACs {
		ip, ok := match.IP()
		if !ok || (ip.VRF == nil) != (ips[i].VRF == nil) || ip.VRF != nil && *ip.VRF != *ips[i].VRF {
			t.Fatalf("VRF mismatch between result variants at row %d", i)
		}
	}
}

func TestIncompleteGrantIsUnconfirmed(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, `{"api_key":"fixture","username":"sensor"}`), nil
	})
	grant, err := c.Users.IssueToken(t.Context(), netdisco.TokenRequest{Username: "sensor"})
	if grant.APIKey != "" || !errors.Is(err, netdisco.ErrWriteUnconfirmed) || !errors.Is(err, netdisco.ErrInvalidResponse) {
		t.Fatal("missing permanence accepted or incorrectly classified")
	}
}

func mustDates(t *testing.T, text string) netdisco.DateRange {
	t.Helper()
	dates, err := netdisco.ParseDateRange(text)
	if err != nil {
		t.Fatal(err)
	}
	return dates
}
