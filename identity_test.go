package netdisco_test

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestCanonicalDevicePaths(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	ip := netip.MustParseAddr("::ffff:192.0.2.1")
	ref := mustPort(t, ip.String(), "Gi1")
	calls := 0
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		const base = "/api/v1/object/device/192.0.2.1"
		switch r.Method + " " + r.URL.Path {
		case "GET " + base, "GET " + base + "/port/Gi1":
			return batchResponse(r), nil
		case "GET " + base + "/nodes", "GET " + base + "/ports":
			return fixtureResponse(200, "[]"), nil
		case "GET " + base + "/neighbors":
			return fixtureResponse(200, `{"data":{"nodes":[],"links":[]}}`), nil
		case "PUT " + base + "/nodes", "PUT " + base + "/arps":
			return fixtureResponse(200, "{}"), nil
		case "DELETE " + base + "/jobs":
			return fixtureResponse(200, `{"deleted":0}`), nil
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			return fixtureResponse(404, "{}"), nil
		}
	})
	_, a := c.Devices.Get(ctx, ip)
	_, b := c.Devices.Ports(ctx, ip)
	_, d := c.Nodes.OnDevice(ctx, ip, netdisco.DeviceNodesOptions{})
	_, e := c.Devices.Neighbors(ctx, ip, netdisco.NeighborOptions{})
	_, f := c.Ports.Get(ctx, ref)
	_, g := c.Devices.DeleteJobs(ctx, ip, netdisco.DeviceJobDeleteOptions{Action: "discover"})
	_, h := c.Devices.ClearJobs(ctx, ip)
	i := c.Devices.ImportNodes(ctx, ip, []netdisco.NodeImport{{Port: "Gi1", MAC: "02:00:00:00:00:01"}})
	j := c.Devices.ImportARPs(ctx, ip, []netdisco.ARPImport{{IP: ip.Unmap(), MAC: "02:00:00:00:00:01"}})
	if err := errors.Join(a, b, d, e, f, g, h, i, j); err != nil || calls != 9 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestBindingsByIPRejectsUnspecifiedMAC(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, `{"macs":[{"ip":"192.0.2.1","mac":"02:00:00:00:00:01"},{"ip":"192.0.2.1","mac":"0000.0000.0000"}]}`), nil
	})
	if got, err := c.Nodes.BindingsByIP(t.Context(), netip.MustParseAddr("192.0.2.1")); !errors.Is(err, netdisco.ErrIdentityMismatch) || got != nil {
		t.Fatalf("got %v err=%v", got, err)
	}
}

func TestPortVLANMembership(t *testing.T) {
	t.Parallel()
	const first = `{"ip":"192.0.2.1","port":"Gi1","vlan":100,"native":true,"egress_tag":false}`
	const other = `{"ip":"::ffff:192.0.2.1","port":"Gi1","vlan":100,"native":false,"egress_tag":true}`
	for _, tc := range []struct {
		name, second string
		valid        bool
	}{
		{"native distinguishes memberships", other, true},
		{"conflicting egress", strings.Replace(other, "false", "true", 1), false},
		{"duplicate key", first, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if strings.HasPrefix(r.URL.Path, "/api/v1/object/device/192.0.2.1/") && strings.HasSuffix(r.URL.Path, "/port_vlans") {
					return fixtureResponse(200, "["+first+","+tc.second+"]"), nil
				}
				return batchResponse(r), nil
			})
			ref := mustPort(t, "192.0.2.1", "Gi1")
			a, err1 := c.Devices.PortVLANs(t.Context(), ref.Device())
			b, err2 := c.Ports.PortVLANs(t.Context(), ref)
			batch, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{ref, mustPort(t, "192.0.2.2", "Gi1")})
			if err != nil || len(batch) != 2 || batch[1].Err != nil {
				t.Fatalf("batch scope: %v %v", batch, err)
			}
			if tc.valid {
				if len(a) != 2 || len(b) != 2 || !a[0].Native || b[1].Native || len(batch[0].Observation.VLANs) != 2 {
					t.Fatalf("lost membership: %v %v %v", err1, err2, batch[0].Err)
				}
			} else if a != nil || b != nil || !errors.Is(err1, netdisco.ErrIdentityMismatch) || !errors.Is(err2, netdisco.ErrIdentityMismatch) || !errors.Is(batch[0].Err, netdisco.ErrIdentityMismatch) {
				t.Fatalf("accepted duplicate membership: %v %v %v", err1, err2, batch[0].Err)
			}
		})
	}
}
