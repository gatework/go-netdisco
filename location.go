package netdisco

import (
	"net/netip"
	"slices"
)

// LocationReason explains why the visible evidence cannot establish one
// fresh direct candidate. More than one reason may apply.
type LocationReason string

// Reasons are reported once each in order of discovery.
const (
	ReasonIncomplete        LocationReason = "incomplete"
	ReasonUnknownVRF        LocationReason = "unknown_vrf"
	ReasonMultipleVRFs      LocationReason = "multiple_vrfs"
	ReasonMultipleRouters   LocationReason = "multiple_routers"
	ReasonMultipleMACs      LocationReason = "multiple_macs"
	ReasonMultipleLocations LocationReason = "multiple_locations"
	ReasonMissingSighting   LocationReason = "missing_sighting"
	ReasonIndirectOrUnknown LocationReason = "indirect_or_unknown"
	ReasonUnknownActivity   LocationReason = "unknown_activity"
	ReasonUnknownTime       LocationReason = "unknown_time"
	ReasonFuture            LocationReason = "future"
	ReasonStale             LocationReason = "stale"
	ReasonHistorical        LocationReason = "historical"
)

type locationFacts struct {
	vrf                            *string
	router                         netip.Addr
	first                          EndpointPosition
	reasons                        []LocationReason
	ambiguous, insufficient, stale bool
}

func (f *locationFacts) add(reason LocationReason) {
	if !slices.Contains(f.reasons, reason) {
		f.reasons = append(f.reasons, reason)
	}
	switch reason {
	case ReasonMultipleRouters, ReasonMultipleMACs, ReasonMultipleVRFs, ReasonMultipleLocations:
		f.ambiguous = true
	case ReasonStale:
		f.stale = true
	case ReasonHistorical:
	case ReasonIncomplete, ReasonUnknownVRF, ReasonMissingSighting, ReasonIndirectOrUnknown, ReasonUnknownActivity, ReasonUnknownTime, ReasonFuture:
		f.insufficient = true
	}
}

func (f *locationFacts) observe(o EndpointObservation) {
	if o.Activity == ActivityUnknown {
		f.add(ReasonUnknownActivity)
	}
	switch o.Recency {
	case RecencyUnknown:
		f.add(ReasonUnknownTime)
	case RecencyFuture:
		f.add(ReasonFuture)
	case RecencyStale:
		f.add(ReasonStale)
	case RecencyFresh:
	}
}

// For an IP search, only an unretired association can put a MAC in
// contention. A MAC query does not depend on any router learning its IP.
func (f *locationFacts) bindings(rows []EndpointBinding) bool {

	active := false
	for _, b := range rows {
		if b.Activity == ActivityHistorical {
			continue
		}
		active = true
		f.observe(b.EndpointObservation)
		if b.VRF != nil {
			if f.vrf != nil && *f.vrf != *b.VRF {
				f.add(ReasonMultipleVRFs)
			}
			f.vrf = b.VRF
		}
		if b.RouterIP != nil {
			router := netip.MustParseAddr(*b.RouterIP).Unmap()
			if f.router.IsValid() && f.router != router {
				f.add(ReasonMultipleRouters)
			}
			f.router = router
		}
	}
	return active
}

func (f *locationFacts) sightings(mac string, rows []EndpointSighting) {
	if len(rows) == 0 {
		f.add(ReasonMissingSighting)
	}
	for i := range rows {
		s := &rows[i]
		if s.Activity == ActivityHistorical {
			continue
		}
		f.observe(s.EndpointObservation)
		if !s.DirectCandidate() {
			f.add(ReasonIndirectOrUnknown)
		}
		vlan, _ := nodeVLAN(s.VLAN) // Already checked during projection.
		if !f.first.Switch.IsValid() {
			f.first = EndpointPosition{MAC: mac, Switch: s.Switch, Port: s.Port, VLAN: vlan}
		} else if f.first.Switch != s.Switch || f.first.Port != s.Port || f.first.VLAN != vlan {
			f.add(ReasonMultipleLocations)
		}
	}
}

func (l *EndpointLocation) evaluate(byIP bool) {
	var f locationFacts
	if !l.Complete {
		f.add(ReasonIncomplete)
	}
	if l.UnresolvedVRF {
		f.add(ReasonUnknownVRF)
	}
	contenders := 0

	for _, c := range l.Candidates {
		if byIP && !f.bindings(c.Bindings) {
			continue
		}
		contenders++
		if contenders > 1 {
			f.add(ReasonMultipleMACs)
		}
		f.sightings(c.MAC, c.Sightings)
	}
	switch {
	case f.ambiguous:
		l.Status = LocationAmbiguous
	case f.insufficient:
		l.Status = LocationInsufficient
	case len(l.Candidates) == 0:
		l.Status = LocationNoMatch
	case !f.first.Switch.IsValid():
		f.add(ReasonHistorical)
		l.Status = LocationHistorical
	case f.stale:
		l.Status = LocationStale
	default:
		l.Status = LocationUnique
		l.Unique = new(f.first)
	}
	l.Reasons = f.reasons
}
