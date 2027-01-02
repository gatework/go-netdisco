package netdisco_test

import (
	"errors"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestGroupNodeEvidence(t *testing.T) {
	t.Parallel()
	const mac = "02:00:00:00:00:01"
	bindings := []netdisco.NodeIPSearchResult{
		{MAC: mac, IP: "192.0.2.1", Active: new(true), VRF: nil},
		{MAC: "02:00:00:00:00:02", IP: "192.0.2.1", VRF: new("blue")},
		{MAC: "0200.0000.0001", IP: "192.0.2.1", Active: new(false), VRF: new("")},
		{MAC: mac, IP: "192.0.2.2", VRF: new("red")},
	}
	sightings := []netdisco.NodeSighting{
		{MAC: "020000000001", Switch: "192.0.2.4", Port: "Gi1", VLAN: "001", Active: new(false)},
		{MAC: "02:00:00:00:00:03", Switch: "192.0.2.5", Port: "Gi2", VLAN: "200"},
		{MAC: "02-00-00-00-00-01", Switch: "192.0.2.4", Port: "Gi3", VLAN: "100"},
	}
	groups, err := netdisco.GroupNodeEvidence(bindings, sightings)
	if err != nil || len(groups) != 3 || groups[0].MAC != mac || groups[1].MAC != bindings[1].MAC || groups[2].MAC != sightings[1].MAC {
		t.Fatalf("groups not in first seen order: %v %v", groups, err)
	}
	group := groups[0]
	if len(group.Bindings) != 3 || group.Bindings[0].VRF != nil || group.Bindings[1].VRF == nil || *group.Bindings[1].VRF != "" || group.Bindings[1].Activity() != netdisco.ActivityHistorical || group.Bindings[2].IP != "192.0.2.2" {
		t.Fatal("combined VRFs or historical rows")
	}
	if len(group.Sightings) != 2 || group.Sightings[0].VLAN != "001" || group.Sightings[0].MAC != "020000000001" || group.Sightings[1].Port != "Gi3" || len(groups[2].Bindings) != 0 || len(groups[1].Sightings) != 0 {
		t.Fatal("altered, merged or lost evidence")
	}
	group.Bindings[0].IP = "new"
	group.Sightings[0].MAC = "new"
	if bindings[0].IP != "192.0.2.1" || sightings[0].MAC != "020000000001" {
		t.Fatal("result slices alias input")
	}
	if got, err := netdisco.GroupNodeEvidence(nil, nil); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty input: %v %v", got, err)
	}
	sightings[2].MAC = "000000000000"
	if got, err := netdisco.GroupNodeEvidence(bindings, sightings); got != nil || !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Fatal("accepted invalid sighting")
	}
	bindings[2].MAC = "bad"
	if got, err := netdisco.GroupNodeEvidence(bindings, nil); got != nil || !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Fatal("accepted invalid binding")
	}
}
