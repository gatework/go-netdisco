package netdisco_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatework/go-netdisco"
)

func batchResponse(r *http.Request) *http.Response {
	ip, tail, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/api/v1/object/device/"), "/")
	prefix := `{"ip":"` + ip + `"`
	if tail == "" {
		return fixtureResponse(200, prefix+`,"name":"switch","custom_fields":{"count":9007199254740993,"raw":{"label": "a & b", "values":[1, 2]}},"tags":["lab"],"poe":{"poe_capable_ports":0}}`)
	}
	if tail == "nodes" {
		return fixtureResponse(200, `[{"switch":"`+ip+`","port":"Gi1","mac":"02:00:00:00:00:01","active":true,"vlan":"0100","ips":[{"ip":"192.0.2.4","mac":"02:00:00:00:00:01","vrf":"","seen_on_router_last":{"owner":"lab"}}]}]`)
	}
	name, relation, _ := strings.Cut(strings.TrimPrefix(tail, "port/"), "/")
	row := prefix + `,"port":"` + name + `"`
	switch relation {
	case "":
		return fixtureResponse(200, row+`,"descr":"uplink","tags":["a"],"custom_fields":{}}`)
	case "port_vlans":
		return fixtureResponse(200, "["+row+`,"vlan":100,"native":true,"egress_tag":false}]`)
	case "properties":
		return fixtureResponse(200, row+`,"ifindex":7}`)
	case "neighbor", "agg_master":
		return fixtureResponse(404, "{}")
	}
	return fixtureResponse(500, "{}")
}

func TestPorts_ObserveBatch(t *testing.T) {
	t.Parallel()
	a := mustPort(t, "192.0.2.1", "Gi1")
	b := mustPort(t, "192.0.2.2", "Gi1")
	d := mustPort(t, "::ffff:192.0.2.1", "Gi2")
	refs := []netdisco.PortRef{a, b, d, a}
	calls := map[string]int{}
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method %s", r.Method)
		}
		calls[r.URL.Path]++
		return batchResponse(r), nil
	})
	for round := 1; round <= 2; round++ {
		got, err := c.Ports.ObserveBatch(t.Context(), refs)
		if err != nil || len(got) != len(refs) || len(calls) != 2*2+5*3 {
			t.Fatalf("results=%d calls=%v err=%v", len(got), calls, err)
		}
		for path, n := range calls {
			if n != round {
				t.Fatalf("%s: got %d calls by round %d", path, n, round)
			}
		}
		single := transportClient(t, func(r *http.Request) (*http.Response, error) { return batchResponse(r), nil })
		for i, ref := range refs {
			want, err := single.Ports.Observe(t.Context(), ref)
			if err != nil || got[i].Err != nil || !reflect.DeepEqual(got[i].Observation, want) {
				t.Fatalf("observation %d differs from single: %v %v", i, got[i].Err, err)
			}
		}
		o := &got[0].Observation
		*o.Device.Name = "new"
		*o.Device.PoE.CapablePorts = 1
		o.Device.Tags[0] = "new"
		o.Device.CustomFields["count"][0] = '1'
		*o.Port.Description = "new"
		o.Port.Tags[0] = "new"
		o.VLANs[0].VLAN = 400
		*o.Properties.IfIndex = 9
		*o.Nodes[0].Active = false
		*o.Nodes[0].IPs[0].VRF = "new"
		o.Nodes[0].IPs[0].SeenOnRouterLast["owner"][1] = 'x'
		for _, i := range []int{2, 3} {
			want, err := single.Ports.Observe(t.Context(), refs[i])
			if err != nil || !reflect.DeepEqual(got[i].Observation, want) {
				t.Fatalf("result %d aliases result 0", i)
			}
		}
	}
}

func TestPorts_ObserveBatchFailureScope(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, path string
		status     int
		body       string
		group      bool
	}{
		{"missing port", "/port/Gi2", 404, "{}", false},
		{"relation unavailable", "/port/Gi2/properties", 503, "{}", false},
		{"denied", "/port/Gi2", 403, "{}", true},
		{"authentication", "/port/Gi2", 401, "{}", true},
		{"wrong device", "", 200, `{"ip":"192.0.2.9"}`, true},
		{"invalid shared nodes", "/nodes", 200, `[{"switch":"192.0.2.9"}]`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const device = "/api/v1/object/device/192.0.2.1"
			calls := map[string]int{}
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				calls[r.URL.Path]++
				if r.URL.Path == device+tc.path {
					return fixtureResponse(tc.status, tc.body), nil
				}
				return batchResponse(r), nil
			})
			a := mustPort(t, "192.0.2.1", "Gi1")
			b := mustPort(t, "192.0.2.1", "Gi2")
			d := mustPort(t, "192.0.2.2", "Gi1")
			got, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{a, b, d, b})
			if err != nil || len(got) != 4 || calls[device+tc.path] != 1 {
				t.Fatalf("calls=%v, err=%v", calls, err)
			}
			for i, failed := range []bool{tc.group, true, false, true} {
				if (got[i].Err != nil) != failed || reflect.DeepEqual(got[i].Observation, netdisco.PortObservation{}) != failed {
					t.Errorf("item %d: error %v, want failure %v", i, got[i].Err, failed)
				}
			}
			if tc.group && tc.path != "/nodes" && calls[device+"/nodes"] != 0 {
				t.Fatal("did not stop device reads")
			}
		})
	}
}

func TestPorts_ObserveBatchAllPortsMissing(t *testing.T) {
	t.Parallel()
	ref := mustPort(t, "192.0.2.1", "Gi1")
	calls := 0
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if strings.HasSuffix(r.URL.Path, "/port/Gi1") {
			return fixtureResponse(404, "{}"), nil
		}
		return batchResponse(r), nil
	})
	got, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{ref, ref})
	if err != nil || len(got) != 2 || calls != 2 {
		t.Fatalf("calls=%d results=%d err=%v", calls, len(got), err)
	}
	for i := range got {
		if !netdisco.IsNotFound(got[i].Err) || !reflect.DeepEqual(got[i].Observation, netdisco.PortObservation{}) {
			t.Errorf("item %d: expected missing port", i)
		}
	}
}

func TestPorts_ObserveBatchPreflight(t *testing.T) {
	t.Parallel()
	ref := mustPort(t, "192.0.2.1", "Gi1")
	c := transportClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected I/O"); return nil, nil })
	for _, refs := range [][]netdisco.PortRef{nil, {ref, {}}, make([]netdisco.PortRef, netdisco.MaxObserveBatchSize+1)} {
		if got, err := c.Ports.ObserveBatch(t.Context(), refs); got != nil || !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Fatalf("preflight = %v, %v", got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := c.Ports.ObserveBatch(ctx, []netdisco.PortRef{ref}); got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v, %v", got, err)
	}
}

func TestPorts_ObserveBatchDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			select {
			case <-time.After(100 * time.Millisecond):
				return batchResponse(r), nil
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}, netdisco.WithTimeout(850*time.Millisecond))
		refs := []netdisco.PortRef{mustPort(t, "192.0.2.1", "Gi1"), mustPort(t, "192.0.2.2", "Gi1")}
		got, err := c.Ports.ObserveBatch(t.Context(), refs)
		if got != nil || !errors.Is(err, context.DeadlineExceeded) || calls != 9 {
			t.Fatalf("deadline calls=%d err=%v", calls, err)
		}
	})
}

func BenchmarkObserveBatch(b *testing.B) {
	refs := make([]netdisco.PortRef, 16)
	for i := range refs {
		ref, err := netdisco.NewPortRef(netip.MustParseAddr("192.0.2.1"), fmt.Sprintf("Gi%d", i+1))
		if err != nil {
			b.Fatal(err)
		}
		refs[i] = ref
	}
	for _, batch := range []bool{false, true} {
		b.Run(map[bool]string{true: "batch", false: "single"}[batch], func(b *testing.B) {
			calls := 0
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) { calls++; return batchResponse(r), nil })
			c, err := netdisco.New("https://example.test", netdisco.WithHTTPClient(&http.Client{Transport: rt}))
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if batch {
					got, err := c.Ports.ObserveBatch(b.Context(), refs)
					if err != nil {
						b.Fatal(err)
					}
					for _, row := range got {
						if row.Err != nil {
							b.Fatal(row.Err)
						}
					}
					continue
				}
				for _, ref := range refs {
					if _, err := c.Ports.Observe(b.Context(), ref); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.ReportMetric(float64(calls)/float64(b.N), "requests/op")
		})
	}
}

func BenchmarkObserveRepeatedPort(b *testing.B) {
	ref, err := netdisco.NewPortRef(netip.MustParseAddr("192.0.2.1"), "Gi1")
	if err != nil {
		b.Fatal(err)
	}
	refs := make([]netdisco.PortRef, 16)
	for i := range refs {
		refs[i] = ref
	}
	calls := 0
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		return batchResponse(r), nil
	})
	c, err := netdisco.New("https://example.test", netdisco.WithHTTPClient(&http.Client{Transport: rt}))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		results, err := c.Ports.ObserveBatch(b.Context(), refs)
		if err != nil || len(results) != len(refs) || results[len(results)-1].Err != nil {
			b.Fatalf("batch failed: %v", err)
		}
	}
	b.ReportMetric(float64(calls)/float64(b.N), "requests/op")
}
