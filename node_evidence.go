package netdisco

// NodeEvidence retains independent address bindings and port sightings for a
// canonical MAC. A group may have only one kind of evidence. Its rows do not
// establish a unique IP, VRF, port, current attachment or time interval.
type NodeEvidence struct {
	MAC       string               `json:"mac"`
	Bindings  []NodeIPSearchResult `json:"bindings"`
	Sightings []NodeSighting       `json:"sightings"`
}

// GroupNodeEvidence groups already authorized rows without network access.
// Filter bindings and sightings independently before calling. Groups appear
// in order of first MAC occurrence in bindings, then sightings. Each slice
// preserves source order, duplicates and original spelling. Nested pointers,
// slices and maps are borrowed read-only views of the inputs.
// An invalid identity rejects the complete result with ErrInvalidArgument.
func GroupNodeEvidence(bindings []NodeIPSearchResult, sightings []NodeSighting) ([]NodeEvidence, error) {
	groups := []NodeEvidence{}
	byMAC := make(map[string]int)
	group := func(mac string) *NodeEvidence {
		i, found := byMAC[mac]
		if !found {
			i = len(groups)
			byMAC[mac] = i
			groups = append(groups, NodeEvidence{MAC: mac})
		}
		return &groups[i]
	}
	for i := range bindings {
		row := bindings[i].NodeIP
		row.MAC = searchMAC(row.MAC)
		if !validBinding(&row, "") {
			return nil, invalidArgument("invalid address binding identity")
		}
		g := group(row.MAC)
		g.Bindings = append(g.Bindings, bindings[i])
	}
	for i := range sightings {
		row := sightings[i].Node
		row.MAC = searchMAC(row.MAC)
		if !validSighting(&row) {
			return nil, invalidArgument("invalid port sighting identity")
		}
		g := group(row.MAC)
		g.Sightings = append(g.Sightings, sightings[i])
	}
	return groups, nil
}
