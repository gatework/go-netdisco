package netdisco_test

import (
	"errors"
	"net/http"
	"net/netip"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestExactNodeLookup(t *testing.T) {
	t.Parallel()
	const mac = "02:00:00:00:00:01"
	calls := 0
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/search/node" || q.Get("partial") != "false" || q.Get("show_vendor") != "false" || q.Get("deviceports") != "false" || q.Get("archived") != "true" {
			t.Fatalf("unexpected lookup %s %v", r.Method, r.URL)
		}
		switch q.Get("q") {
		case "192.0.2.1":
			return fixtureResponse(200, `{"macs":[
    {"mac":"02:00:00:00:00:01","ip":"192.0.2.1","vrf":"","active":true,"time_last":"stamp","router_ip":"192.0.2.2"},
    {"mac":"02:00:00:00:00:02","ip":"::ffff:192.0.2.1","vrf":"blue","active":false},
    {"mac":"02:00:00:00:00:03","ip":"192.0.2.1","nbname":"fixture"}]}`), nil
		case mac:
			if q.Get("port_context") != "true" {
				t.Error("missing port context")
			}
			return fixtureResponse(200, `{"sightings":[
    {"mac":"02-00-00-00-00-01","switch":"192.0.2.2","port":"Gi1","vlan":"001","active":false},
    {"mac":"02:00:00:00:00:01","switch":"192.0.2.3","port":"Gi2","vlan":"4","port_is_uplink":true}]}`), nil
		default:
			return fixtureResponse(200, "[]"), nil
		}
	})
	bindings, err := c.Nodes.BindingsByIP(t.Context(), netip.MustParseAddr("::ffff:192.0.2.1"))
	if err != nil || len(bindings) != 2 || bindings[0].MAC != mac || *bindings[0].VRF != "" || *bindings[0].RouterIP != "192.0.2.2" || *bindings[0].TimeLast != "stamp" || *bindings[1].VRF != "blue" || bindings[1].Activity() != netdisco.ActivityHistorical {
		t.Fatalf("bindings=%+v err=%v", bindings, err)
	}
	rows, err := c.Nodes.SightingsByMAC(t.Context(), "020000000001")
	if err != nil || len(rows) != 2 || rows[0].VLAN != "001" || rows[0].Activity() != netdisco.ActivityHistorical || rows[1].Activity() != netdisco.ActivityUnknown || !*rows[1].PortIsUplink || calls != 2 {
		t.Fatalf("sightings=%+v calls=%d err=%v", rows, calls, err)
	}
	if empty, err := c.Nodes.BindingsByIP(t.Context(), netip.MustParseAddr("2001:db8::1")); err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("missing empty IP result")
	}
	if empty, err := c.Nodes.SightingsByMAC(t.Context(), "02:00:00:00:00:09"); err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("missing empty MAC result")
	}
}

func TestExactNodeLookupRejectsMismatches(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`{"macs":[{"mac":"02:00:00:00:00:01","ip":"192.0.2.1"},{"mac":"02:00:00:00:00:02","ip":"192.0.2.2"}]}`,
		`{"sightings":[{"mac":"02:00:00:00:00:01","switch":"192.0.2.1","port":"Gi1","vlan":"100"},{"mac":"02:00:00:00:00:02","switch":"192.0.2.1","port":"Gi2","vlan":"100"}]}`,
		`{"ips":[]}`,
		`{"macs":[{"mac":"02:00:00:00:00:01","ip":"192.0.2.1","nbname":"some-name"}]}`,
	} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })
		if got, err := c.Nodes.BindingsByIP(t.Context(), netip.MustParseAddr("192.0.2.1")); got != nil || !errors.Is(err, netdisco.ErrInvalidResponse) {
			t.Errorf("bindings=%+v err=%v", got, err)
		}
		if got, err := c.Nodes.SightingsByMAC(t.Context(), "0200.0000.0001"); got != nil || !errors.Is(err, netdisco.ErrInvalidResponse) {
			t.Errorf("sightings=%+v err=%v", got, err)
		}
	}
}

func TestRejectedSearchInputs(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		t.Error("invalid input triggered I/O")
		return fixtureResponse(200, "[]"), nil
	}, netdisco.WithCredentials("test", "test"))
	for _, q := range []string{"", " ", " 0 ", " false "} {
		_, a := c.Nodes.Search(t.Context(), netdisco.NodeSearchOptions{Q: q})
		_, b := c.Ports.Search(t.Context(), netdisco.PortSearchOptions{Q: q})
		_, d := c.VLANs.Search(t.Context(), netdisco.VLANSearchOptions{Q: q})
		for _, err := range []error{a, b, d} {
			if !errors.Is(err, netdisco.ErrInvalidArgument) {
				t.Errorf("accepted %q: %v", q, err)
			}
		}
	}
	for _, mac := range []string{"", "bad", "00:00:00:00:00:00", "02:00:00:00:00:01:00:01"} {
		if _, err := c.Nodes.SightingsByMAC(t.Context(), mac); !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Error(mac)
		}
	}
	for _, ip := range []netip.Addr{{}, netip.MustParseAddr("fe80::1%en0")} {
		if _, err := c.Nodes.BindingsByIP(t.Context(), ip); !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Error(ip)
		}
	}
	_, a := c.VLANs.Search(t.Context(), netdisco.VLANSearchOptions{Q: "4096"})
	_, b := c.VLANs.Search(t.Context(), netdisco.VLANSearchOptions{Q: "*"})
	_, d := c.Nodes.Search(t.Context(), netdisco.NodeSearchOptions{Q: "%"})
	for _, err := range []error{a, b, d} {
		if !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("accepted invalid query: %v", err)
		}
	}
}

func TestNumericVLANSearch(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		`[{"ip":"192.0.2.1","port":"Gi1"}]`,
		`[{"ip":"192.0.2.1","port":"Gi1","port_vlans":{"vlan":100},"vlans":{"vlan":100}},{"ip":"192.0.2.1","port":"Gi2","port_vlans":{"vlan":200},"vlans":{"vlan":200}}]`,
	} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })
		if rows, err := c.Ports.Search(t.Context(), netdisco.PortSearchOptions{Q: " 0100 "}); rows != nil || !errors.Is(err, netdisco.ErrIdentityMismatch) {
			t.Errorf("ports: %+v, %v", rows, err)
		}
		if rows, err := c.VLANs.Search(t.Context(), netdisco.VLANSearchOptions{Q: "100"}); rows != nil || !errors.Is(err, netdisco.ErrIdentityMismatch) {
			t.Errorf("vlans: %+v, %v", rows, err)
		}
		if _, err := c.Ports.Search(t.Context(), netdisco.PortSearchOptions{Q: "4096"}); err != nil {
			t.Errorf("4096 is text in port search: %v", err)
		}
	}
}

func TestExtractExactSearch(t *testing.T) {
	t.Parallel()
	ip := netip.MustParseAddr("192.0.2.1")
	for _, tc := range []struct {
		query, body string
		want        error
	}{
		{"192.0.2.1", `{"macs":[{"ip":"192.0.2.1","mac":"0200.0000.0001","active":false}]}`, nil},
		{"192.0.2.1", `{"macs":[{"ip":"192.0.2.1","mac":"0200.0000.0001","nbname":"test"}]}`, netdisco.ErrIdentityMismatch},
		{"192.0.2.1", `{"macs":[{"ip":"192.0.2.1","mac":"0200.0000.0001","router_ip":"invalid"}]}`, netdisco.ErrInvalidResponse},
		{endpointMAC, `{"sightings":[{"switch":"192.0.2.2","port":"Gi1","vlan":"01","mac":"020000000001","active":false}]}`, nil},
		{endpointMAC, `{"sightings":[{"switch":"192.0.2.2","port":"Gi1","vlan":"01","mac":"020000000001","port_mac_count":-1}]}`, netdisco.ErrInvalidResponse},
		{endpointMAC, `{"ips":[]}`, netdisco.ErrInvalidResponse},
	} {
		calls := 0
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.Query().Get("archived") != "false" {
				t.Fatal("unexpected archive policy")
			}
			return fixtureResponse(http.StatusOK, tc.body), nil
		})
		search, err := c.Nodes.Search(t.Context(), netdisco.NodeSearchOptions{Q: tc.query, Archived: new(false), Partial: new(false)})
		if err != nil {
			t.Fatal(err)
		}
		if tc.query == endpointMAC {
			rows, e := search.SightingsForMAC(tc.query)
			if !errors.Is(e, tc.want) || e == nil && (len(rows) != 1 || rows[0].Activity() != netdisco.ActivityHistorical) {
				t.Fatalf("%+v %v", rows, e)
			}
			if e == nil {
				rows[0].Port = "edited"
				original, _ := search.ByMAC()
				if original.Sightings[0].Port != "Gi1" {
					t.Fatal("shared slice")
				}
			}
		} else {
			rows, e := search.BindingsForIP(ip)
			if !errors.Is(e, tc.want) || e == nil && (len(rows) != 1 || rows[0].Activity() != netdisco.ActivityHistorical) {
				t.Fatalf("%+v %v", rows, e)
			}
		}
		if calls != 1 {
			t.Fatalf("%d calls", calls)
		}
	}
}
