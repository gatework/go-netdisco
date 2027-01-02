package netdisco_test

import (
	"errors"
	"net/http"
	"net/netip"
	"reflect"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestDevices_Neighbors(t *testing.T) {
	t.Parallel()
	ip := netip.MustParseAddr("192.0.2.1")
	for _, tc := range []struct {
		name, body string
		want       error
	}{
		{"missing data", `{}`, netdisco.ErrInvalidResponse},
		{"null data", `{"data":null}`, netdisco.ErrInvalidResponse},
		{"missing nodes", `{"data":{"links":[]}}`, netdisco.ErrInvalidResponse},
		{"null nodes", `{"data":{"nodes":null,"links":[]}}`, netdisco.ErrInvalidResponse},
		{"missing links", `{"data":{"nodes":[]}}`, netdisco.ErrInvalidResponse},
		{"null links", `{"data":{"nodes":[],"links":null}}`, netdisco.ErrInvalidResponse},
		{"null node", `{"data":{"nodes":[null],"links":[]}}`, netdisco.ErrIdentityMismatch},
		{"invalid node", `{"data":{"nodes":[{"ID":"192.0.2.1"},{"ID":"private"}],"links":[]}}`, netdisco.ErrIdentityMismatch},
		{"scoped node", `{"data":{"nodes":[{"ID":"fe80::1%en0"}],"links":[]}}`, netdisco.ErrIdentityMismatch},
		{"null link", `{"data":{"nodes":[],"links":[null]}}`, netdisco.ErrIdentityMismatch},
		{"missing target", `{"data":{"nodes":[],"links":[{"FROMID":"192.0.2.1"}]}}`, netdisco.ErrIdentityMismatch},
		{"invalid source", `{"data":{"nodes":[],"links":[{"FROMID":"private","TOID":"192.0.2.1"}]}}`, netdisco.ErrIdentityMismatch},
		{"scoped target", `{"data":{"nodes":[],"links":[{"FROMID":"192.0.2.1","TOID":"fe80::1%en0"}]}}`, netdisco.ErrIdentityMismatch},
		{"empty map", `{"data":{"nodes":[],"links":[]}}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(*http.Request) (*http.Response, error) {
				return fixtureResponse(200, tc.body), nil
			})
			got, err := c.Devices.Neighbors(t.Context(), ip, netdisco.NeighborOptions{})
			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if err != nil && !reflect.DeepEqual(got, netdisco.NeighborMap{}) {
				t.Fatal("partial topology returned")
			}
			if err == nil && (got.Data.Nodes == nil || got.Data.Links == nil) {
				t.Fatal("explicit empty collections lost")
			}
		})
	}
}

func TestDevices_NeighborsRetainsFilteredLinks(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, `{"centernode":"::ffff:192.0.2.1","data":{"nodes":[{"ID":"::ffff:192.0.2.1"}],"links":[{"FROMID":"192.0.2.2","TOID":"2001:db8::3","SPEED":"1.0 G"}]}}`), nil
	})
	got, err := c.Devices.Neighbors(t.Context(), netip.MustParseAddr("192.0.2.1"), netdisco.NeighborOptions{VLAN: new(100)})
	if err != nil || len(got.Data.Nodes) != 1 || got.Data.Nodes[0].ID != "::ffff:192.0.2.1" || len(got.Data.Links) != 1 ||
		got.Data.Links[0] != (netdisco.NeighborMapLink{FromID: "192.0.2.2", ToID: "2001:db8::3", Speed: "1.0 G"}) {
		t.Fatalf("filtered map changed: %+v err=%v", got, err)
	}
}
