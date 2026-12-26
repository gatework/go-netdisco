package netdisco_test

import (
	"errors"
	"net/http"
	"net/netip"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestObservePort(t *testing.T) {
	t.Parallel()
	const device = "/api/v1/object/device/192.0.2.5"
	const port = device + "/port/Eth1/1"
	const node = `{"switch":"192.0.2.5","port":"Eth1/1","mac":"02:00:00:00:00:01","active":true,"vlan":"0100","ips":[{"mac":"02:00:00:00:00:01","ip":"2001:db8::5","vrf":"","active":false},{"mac":"02:00:00:00:00:01","ip":"192.0.2.4","vrf":null}]}`
	for name, nodes := range map[string]string{
		"valid":       `[` + node + `,{"switch":"192.0.2.5","port":"Eth1/2","mac":"02:00:00:00:00:02","vlan":"100","ips":[]}]`,
		"wrong MAC":   `[` + node + `,{"switch":"192.0.2.5","port":"Eth1/1","mac":"02:00:00:00:00:01","vlan":"100","ips":[{"ip":"192.0.2.4","mac":"02:00:00:00:00:03"}]}]`,
		"missing ips": `[{"switch":"192.0.2.5","port":"Eth1/1","mac":"02:00:00:00:00:01","vlan":"100"}]`,
		"bad VLAN":    `[{"switch":"192.0.2.5","port":"Eth1/1","mac":"02:00:00:00:00:01","vlan":"4096","ips":[]}]`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet {
					t.Fatal("unexpected mutation")
				}
				switch r.URL.Path {
				case device:
					return fixtureResponse(200, `{"ip":"192.0.2.5","serial":"leaf"}`), nil
				case port:
					return fixtureResponse(200, `{"ip":"192.0.2.5","port":"Eth1/1","pvid":100}`), nil
				case port + "/properties":
					return fixtureResponse(200, `{"ip":"192.0.2.5","port":"Eth1/1","ifindex":8}`), nil
				case port + "/neighbor", port + "/agg_master":
					return fixtureResponse(404, `{}`), nil
				case port + "/port_vlans":
					return fixtureResponse(200, `[{"ip":"192.0.2.5","port":"Eth1/1","vlan":100,"native":1,"egress_tag":0}]`), nil
				case device + "/nodes":
					if q := r.URL.Query(); q.Get("active_only") != "true" || q.Get("include") != "ips" || q.Get("port_context") != "true" {
						t.Errorf("query=%v", q)
					}
					return fixtureResponse(200, nodes), nil
				default:
					t.Fatal(r.URL)
					return nil, nil
				}
			})
			o, err := c.Ports.Observe(t.Context(), mustPort(t, "192.0.2.5", "Eth1/1"))
			if name != "valid" {
				if !errors.Is(err, netdisco.ErrIdentityMismatch) || o.Device.IP != "" || o.Port.Port != "" {
					t.Fatalf("partially published observation: %+v %v", o, err)
				}
				return
			}
			if err != nil || o.Properties == nil || o.Properties.IfIndex == nil || *o.Properties.IfIndex != 8 || o.Neighbor != nil || o.AggregateMaster != nil || len(o.VLANs) != 1 || !o.VLANs[0].Native || len(o.Nodes) != 1 {
				t.Fatalf("observation=%+v, %v", o, err)
			}
			n := o.Nodes[0]
			if n.VLAN != "0100" || n.Activity() != netdisco.ActivityCurrent || len(n.IPs) != 2 || n.IPs[0].Activity() != netdisco.ActivityHistorical || n.IPs[0].VRF == nil || *n.IPs[0].VRF != "" || n.IPs[1].Activity() != netdisco.ActivityUnknown || n.IPs[1].VRF != nil {
				t.Fatalf("sighting: %+v", n)
			}
		})
	}
}

func TestPortIdentityAndVLAN(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/v1/object/device/192.0.2.1/port/Gi1/port_vlans" {
			t.Fatal("unexpected request")
		}
		return fixtureResponse(200, `[{"ip":"192.0.2.1","port":"Gi1","vlan":4,"native":false}]`), nil
	})
	if _, err := c.Devices.Neighbors(t.Context(), netip.MustParseAddr("192.0.2.1"), netdisco.NeighborOptions{VLAN: new(0)}); !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Fatal(err)
	}
	ref := mustPort(t, "::ffff:192.0.2.1", "Gi1")
	if ref != mustPort(t, "192.0.2.1", "Gi1") {
		t.Fatal("mapped address did not canonicalize")
	}
	if rows, err := c.Ports.PortVLANs(t.Context(), ref); !errors.Is(err, netdisco.ErrIdentityMismatch) || rows != nil {
		t.Fatalf("incomplete VLAN: %+v %v", rows, err)
	}
}

func TestDeviceIteratorRejectsRepeatedIdentity(t *testing.T) {
	t.Parallel()
	calls := 0
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return fixtureResponse(200, `[{"ip":"192.0.2.1","serial":"a"},{"ip":"192.0.2.2"}]`), nil
		}
		if calls != 2 {
			t.Fatal("repeated page not stopped")
		}
		return fixtureResponse(200, `[{"ip":"192.0.2.3"},{"ip":"::ffff:192.0.2.1","serial":"b"}]`), nil
	})
	count, failures := 0, 0
	for row, err := range c.Devices.All(t.Context(), netdisco.DeviceSearchOptions{Page: &netdisco.PageOptions{Limit: 2}}) {
		if err == nil {
			count++
			continue
		}
		if !errors.Is(err, netdisco.ErrIdentityMismatch) || row.IP != "" {
			t.Fatalf("unexpected error %v, row %+v", err, row)
		}
		failures++
	}
	if count != 2 || failures != 1 || calls != 2 {
		t.Fatalf("count=%d errors=%d calls=%d", count, failures, calls)
	}
}

func TestQueueChecksEvidence(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{}`, `{"since":"1h","queued":0,"running":0,"done":0,"failed":null}`, `{"since":"1h","queued":0,"running":0,"done":0,"failed":-1}`, `{"since":"all time","queued":0,"running":0,"done":0,"failed":0}`} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })
		if _, err := c.Queue.Status(t.Context(), "1h"); !errors.Is(err, netdisco.ErrInvalidResponse) {
			t.Errorf("accepted count %s %v", body, err)
		}
	}
	for _, body := range []string{`[{"job":1,"device":null}]`, `[{"job":1,"device":"192.0.2.3","action":"discover"}]`, `[{"job":1,"device":"192.0.2.1","action":"macsuck"}]`, `[{"job":1,"device":"192.0.2.1","action":"discover"},{"job":2,"device":"192.0.2.1","action":"discover"}]`, `[{"device":"192.0.2.1","action":"discover"}]`} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })
		if rows, err := c.Queue.Jobs(t.Context(), netdisco.JobFilter{Limit: new(1), Device: "192.0.2.1", Action: "discover"}); !errors.Is(err, netdisco.ErrInvalidResponse) || rows != nil {
			t.Errorf("accepted jobs %s %v", body, err)
		}
	}
}
