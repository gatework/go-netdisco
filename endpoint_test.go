package netdisco_test

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/gatework/go-netdisco"
)

const endpointMAC = "02:00:00:00:00:01"

func endpointFixture() (netdisco.EndpointQuery, netdisco.NodeEvidence) {
	q := netdisco.EndpointQuery{IP: netip.MustParseAddr("::ffff:192.0.2.1"), AsOf: time.Date(2027, 1, 1, 0, 1, 0, 0, time.UTC), MaxAge: time.Minute, Complete: true}
	group := netdisco.NodeEvidence{
		MAC: endpointMAC,
		Bindings: []netdisco.NodeIPSearchResult{{
			IP: "192.0.2.1", MAC: "0200.0000.0001", VRF: new(""), RouterIP: new("192.0.2.5"), Active: new(true), TimeLast: new("2027-01-01 08:00:00+08"),
		}},
		Sightings: []netdisco.NodeSighting{{
			Switch: "192.0.2.2", MAC: "020000000001", Port: "Gi1/0/1", VLAN: "001", Active: new(true), PortIsUplink: new(false), TimeLast: new("2027-01-01T00:00:00Z"),
		}},
	}
	return q, group
}

func ExampleLocateEndpoint() {
	q, group := endpointFixture()
	// Use rows already filtered by the application's visibility policy.
	groups, err := netdisco.GroupNodeEvidence(group.Bindings, group.Sightings)
	if err != nil {
		panic(err)
	}
	result, err := netdisco.LocateEndpoint(q, groups)
	if err != nil {
		panic(err)
	}
	if pos := result.Unique; pos != nil {
		fmt.Println(result.Status, pos.MAC, pos.Switch, pos.Port, pos.VLAN)
	}
	// Output: unique 02:00:00:00:00:01 192.0.2.2 Gi1/0/1 1
}

func checkLocation(t *testing.T, q netdisco.EndpointQuery, want netdisco.LocationStatus, why netdisco.LocationReason, groups ...netdisco.NodeEvidence) netdisco.EndpointLocation {
	t.Helper()
	got, err := netdisco.LocateEndpoint(q, groups)
	if err != nil || got.Status != want || (got.Unique != nil) != (want == netdisco.LocationUnique) || (why == "" && len(got.Reasons) > 0) || (why != "" && !slices.Contains(got.Reasons, why)) {
		t.Fatalf("location=%+v err=%v want=%q reason=%q", got, err, want, why)
	}
	return got
}

func TestLocationScope(t *testing.T) {
	t.Parallel()
	q, g := endpointFixture()
	checkLocation(t, q, netdisco.LocationNoMatch, "")
	q.Complete = false
	checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonIncomplete)
	checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonIncomplete, g)
	q.Complete = true
	_, other := endpointFixture()
	other.MAC = "02:00:00:00:00:02"
	other.Bindings[0].MAC = other.MAC
	other.Sightings[0].MAC = other.MAC
	other.Bindings[0].VRF = new("blue")
	checkLocation(t, q, netdisco.LocationAmbiguous, netdisco.ReasonMultipleMACs, g, other)
	checkLocation(t, q, netdisco.LocationAmbiguous, netdisco.ReasonMultipleVRFs, g, other)
	q.VRF = new("")
	result := checkLocation(t, q, netdisco.LocationUnique, "", g, other)
	if len(result.Candidates) != 1 || result.Candidates[0].MAC != endpointMAC {
		t.Fatal("exposed another VRF")
	}
	other.Bindings[0].VRF = nil
	result = checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonUnknownVRF, g, other)
	if !result.UnresolvedVRF || len(result.Candidates) != 1 {
		t.Fatal("assigned unknown VRF")
	}
	other.Bindings[0].IP = "192.0.2.9"
	checkLocation(t, q, netdisco.LocationUnique, "", g, other)
	q.VRF = nil
	other.Bindings[0].IP = g.Bindings[0].IP
	other.Bindings[0].Active = new(false)
	if got := checkLocation(t, q, netdisco.LocationUnique, "", other, g); got.Unique.MAC != endpointMAC {
		t.Fatal("selected a retired binding")
	}
	g.Bindings[0].Active = new(false)
	checkLocation(t, q, netdisco.LocationHistorical, netdisco.ReasonHistorical, g, other)
	g.Bindings = nil
	checkLocation(t, q, netdisco.LocationNoMatch, "", g)
	q.MAC, q.IP = "0200.0000.0001", netip.Addr{}
	checkLocation(t, q, netdisco.LocationUnique, "", g, other)
}

func TestLocationEvidence(t *testing.T) {
	t.Parallel()
	q, g := endpointFixture()
	g.Bindings = append(g.Bindings, g.Bindings[0])
	g.Sightings = append(g.Sightings, g.Sightings[0])
	g.Sightings[1].VLAN = "1"
	g.Sightings[1].Switch = "::ffff:192.0.2.2"
	c := checkLocation(t, q, netdisco.LocationUnique, "", g).Candidates[0]
	if len(c.Bindings) != 2 || len(c.Sightings) != 2 || c.Sightings[0].VLAN != "001" || c.Bindings[0].IP != q.IP.Unmap() || c.Bindings[0].LastSeen != q.AsOf.Add(-q.MaxAge) {
		t.Fatalf("lossy projection %+v", c)
	}
	*c.Sightings[0].PortIsUplink = true
	*c.Bindings[0].VRF = "green"
	*c.Bindings[0].RouterIP = "192.0.2.9"
	if !c.Sightings[1].DirectCandidate() || *g.Sightings[0].PortIsUplink || *g.Bindings[0].VRF != "" || *g.Bindings[0].RouterIP != "192.0.2.5" {
		t.Fatal("mutable data shared between records")
	}
	g.Bindings[1].RouterIP = new("192.0.2.7")
	checkLocation(t, q, netdisco.LocationAmbiguous, netdisco.ReasonMultipleRouters, g)
	g.Bindings[1].RouterIP = new("::ffff:192.0.2.5")
	g.Bindings[1].VRF = new("blue")
	checkLocation(t, q, netdisco.LocationAmbiguous, netdisco.ReasonMultipleVRFs, g)
	g.Bindings[1].Active = new(false)
	g.Sightings[1].Port = "Gi1/0/2"
	checkLocation(t, q, netdisco.LocationAmbiguous, netdisco.ReasonMultipleLocations, g)
	g.Sightings[1].Active = new(false)
	checkLocation(t, q, netdisco.LocationUnique, "", g)
	g.Sightings[0].Active = new(false)
	checkLocation(t, q, netdisco.LocationHistorical, netdisco.ReasonHistorical, g)
	g.Sightings = nil
	checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonMissingSighting, g)
}

func TestLocationConfidence(t *testing.T) {
	t.Parallel()
	q, g := endpointFixture()
	q.AsOf = q.AsOf.Add(time.Nanosecond)
	checkLocation(t, q, netdisco.LocationStale, netdisco.ReasonStale, g)
	g.Bindings[0].TimeLast = new("2027-01-01T00:01:00Z")
	checkLocation(t, q, netdisco.LocationStale, netdisco.ReasonStale, g)
	g.Sightings[0].TimeLast = new("2027-01-01T00:01:00.000000002Z")
	checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonFuture, g)
	g.Sightings[0].TimeLast = new("2027-01-01 00:01:00")
	checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonUnknownTime, g)
	q.Zone = time.UTC
	checkLocation(t, q, netdisco.LocationUnique, "", g)
	g.Bindings[0].Active = nil
	checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonUnknownActivity, g)
	g.Bindings[0].Active = new(true)
	for _, ctx := range []netdisco.NodePortContext{
		{}, {PortIsUplink: new(true)}, {PortIsMaster: new(true)}, {PortRemoteIsWAP: new(true)},
		{PortRemoteIsPhone: new(true)}, {NeighborIsDevice: new(true)}, {PortSlaveOf: new("Po1")},
		{PortRemoteIP: new("192.0.2.2")}, {LAGRemoteIP: new("192.0.2.2")}, {PortMACCount: new(int64(2))},
	} {
		if ctx != (netdisco.NodePortContext{}) && ctx.PortIsUplink == nil {
			ctx.PortIsUplink = new(false)
		}
		g.Sightings[0].NodePortContext = ctx
		checkLocation(t, q, netdisco.LocationInsufficient, netdisco.ReasonIndirectOrUnknown, g)
	}
}

func TestInvalidLocation(t *testing.T) {
	t.Parallel()
	q, g := endpointFixture()
	for _, bad := range []netdisco.EndpointQuery{
		{}, {IP: q.IP, AsOf: q.AsOf}, {IP: q.IP, MaxAge: q.MaxAge},
		{MAC: endpointMAC, IP: q.IP, AsOf: q.AsOf, MaxAge: q.MaxAge},
		{MAC: endpointMAC, VRF: new(""), AsOf: q.AsOf, MaxAge: q.MaxAge},
		{MAC: "000000000000", AsOf: q.AsOf, MaxAge: q.MaxAge},
		{IP: netip.MustParseAddr("fe80::1%eth1"), AsOf: q.AsOf, MaxAge: q.MaxAge},
		{IP: q.IP, VRF: new(" "), AsOf: q.AsOf, MaxAge: q.MaxAge},
	} {
		if _, err := netdisco.LocateEndpoint(bad, nil); !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	for _, mutate := range []func(*netdisco.NodeEvidence){
		func(b *netdisco.NodeEvidence) { b.MAC = "020000000001" },
		func(b *netdisco.NodeEvidence) { b.Bindings[0].MAC = endpointMAC },
		func(b *netdisco.NodeEvidence) { b.Sightings[0].MAC = endpointMAC },
		func(b *netdisco.NodeEvidence) { b.Bindings[0].RouterIP = new("bad") },
		func(b *netdisco.NodeEvidence) { b.Sightings[0].PortMACCount = new(int64(-1)) },
		func(b *netdisco.NodeEvidence) { b.Sightings[0].TimeLast = new("bad") },
	} {
		_, bad := endpointFixture()
		bad.MAC = "02:00:00:00:00:02"
		bad.Bindings[0].MAC = bad.MAC
		bad.Sightings[0].MAC = bad.MAC
		mutate(&bad)
		got, err := netdisco.LocateEndpoint(q, []netdisco.NodeEvidence{g, bad})
		if !errors.Is(err, netdisco.ErrInvalidArgument) || got.Candidates != nil {
			t.Fatalf("%+v: %v", got, err)
		}
	}
}

func TestMisplacedEvidence(t *testing.T) {
	t.Parallel()
	q, g := endpointFixture()
	q.IP, q.MAC = netip.Addr{}, endpointMAC
	g.MAC = "02:00:00:00:00:02"
	if _, err := netdisco.LocateEndpoint(q, []netdisco.NodeEvidence{g}); !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Fatal(err)
	}
}

func BenchmarkLocateEndpoint(b *testing.B) {
	q, g := endpointFixture()
	g.Bindings = slices.Repeat(g.Bindings, 32)
	g.Sightings = slices.Repeat(g.Sightings, 64)
	b.ReportAllocs()
	for b.Loop() {
		result, err := netdisco.LocateEndpoint(q, []netdisco.NodeEvidence{g})
		if err != nil || result.Status != netdisco.LocationUnique {
			b.Fatal(err)
		}
	}
}
