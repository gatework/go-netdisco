package netdisco

import (
	"net/netip"
	"strings"
	"time"
)

// EndpointQuery scopes a local analysis to one IP or one MAC. VRF applies
// only to IP searches. Nil selects all VRFs, and "" selects the default VRF.
// Supply a nonzero AsOf, a positive MaxAge and, for offset-free times,
// the installation Zone. Set Complete only after all authorized lookups
// for this scope have finished without truncation.
type EndpointQuery struct {
	IP       netip.Addr
	MAC      string
	VRF      *string
	AsOf     time.Time
	MaxAge   time.Duration
	Zone     *time.Location
	Complete bool
}

// LocationStatus describes the evidence in the caller's scope. Even a
// unique candidate cannot prove that a device is currently attached.
type LocationStatus string

// The zero value indicates that the lookup has not been evaluated.
const (
	LocationInsufficient LocationStatus = "insufficient"
	LocationNoMatch      LocationStatus = "no_match"
	LocationUnique       LocationStatus = "unique"
	LocationAmbiguous    LocationStatus = "ambiguous"
	LocationHistorical   LocationStatus = "historical"
	LocationStale        LocationStatus = "stale"
)

// Recency describes a timestamp relative to the query's explicit clock.
type Recency string

// An observation exactly MaxAge old is fresh. Missing timestamps and
// local timestamps without a known installation zone have unknown recency.
const (
	RecencyUnknown Recency = ""
	RecencyFresh   Recency = "fresh"
	RecencyStale   Recency = "stale"
	RecencyFuture  Recency = "future"
)

// EndpointObservation keeps the active flag separate from time quality.
type EndpointObservation struct {
	Activity Activity  `json:"activity"`
	LastSeen time.Time `json:"last_seen,omitzero"`
	Recency  Recency   `json:"recency"`
}

// EndpointBinding is an authorized association learned by a router.
type EndpointBinding struct {
	EndpointObservation

	IP       netip.Addr `json:"ip"`
	VRF      *string    `json:"vrf"`
	RouterIP *string    `json:"router_ip"`
}

// EndpointSighting retains the exact interface name, VLAN spelling and
// port context for one authorized MAC observation.
type EndpointSighting struct {
	EndpointObservation
	NodePortContext

	Switch netip.Addr `json:"switch"`
	Port   string     `json:"port"`
	VLAN   string     `json:"vlan"`
}

// DirectCandidate reports whether the port is explicitly non-uplink and
// carries no positive indication of an intermediary or a shared port.
// Activity and sample age are independent of this topology check.
func (s EndpointSighting) DirectCandidate() bool {
	if s.PortIsUplink == nil || *s.PortIsUplink {
		return false
	}
	for _, flag := range []*bool{s.PortIsMaster, s.PortRemoteIsWAP, s.PortRemoteIsPhone, s.NeighborIsDevice} {
		if flag != nil && *flag {
			return false
		}
	}
	for _, name := range []*string{s.PortSlaveOf, s.PortRemoteIP, s.LAGRemoteIP} {
		if name != nil && strings.TrimSpace(*name) != "" {
			return false
		}
	}
	return s.PortMACCount == nil || *s.PortMACCount == 1
}

// EndpointCandidate contains independent lists in input order. A sighting
// and a binding for the same MAC need not refer to the same point in time.
type EndpointCandidate struct {
	MAC       string             `json:"mac"`
	Bindings  []EndpointBinding  `json:"bindings"`
	Sightings []EndpointSighting `json:"sightings"`
}

// EndpointPosition identifies a single MAC, switch, port and numeric VLAN.
// The underlying sightings retain each source spelling.
type EndpointPosition struct {
	MAC    string     `json:"mac"`
	Switch netip.Addr `json:"switch"`
	Port   string     `json:"port"`
	VLAN   int        `json:"vlan"`
}

// EndpointLocation summarizes the visible candidates. UnresolvedVRF means
// an otherwise relevant binding lacks the VRF needed for the requested scope.
// Those rows cannot be assigned to a specific VRF. Unique is set only
// for LocationUnique. Candidates can also contain older, retired rows.
type EndpointLocation struct {
	Unique        *EndpointPosition   `json:"unique,omitempty"`
	Status        LocationStatus      `json:"status"`
	Complete      bool                `json:"complete"`
	UnresolvedVRF bool                `json:"unresolved_vrf"`
	Reasons       []LocationReason    `json:"reasons"`
	Candidates    []EndpointCandidate `json:"candidates"`
}

// LocateEndpoint evaluates groups returned by GroupNodeEvidence without
// issuing requests or reading the system clock. Authorize both lists before
// grouping. A malformed query or inconsistent group returns ErrInvalidArgument
// and no candidates. Results own their slices and optional values.
func LocateEndpoint(q EndpointQuery, groups []NodeEvidence) (EndpointLocation, error) {
	if err := q.normalize(); err != nil {
		return EndpointLocation{}, err
	}
	out := EndpointLocation{Complete: q.Complete, Candidates: []EndpointCandidate{}}
	seen := make(map[string]bool, len(groups))
	for i := range groups {
		group := &groups[i]
		mac := searchMAC(group.MAC)
		if mac == "" || seen[mac] {
			return EndpointLocation{}, invalidArgument("invalid or repeated evidence group")
		}
		seen[mac] = true
		if !group.validFor(mac) {
			return EndpointLocation{}, invalidArgument("invalid endpoint evidence")
		}
		if q.MAC != "" && q.MAC != mac {
			continue
		}
		candidate, unresolved, err := q.candidate(mac, group)
		if err != nil {
			return EndpointLocation{}, err
		}
		out.UnresolvedVRF = out.UnresolvedVRF || unresolved
		if len(candidate.Bindings)+len(candidate.Sightings) > 0 {
			out.Candidates = append(out.Candidates, candidate)
		}
	}
	out.evaluate(q.IP.IsValid())
	return out, nil
}

// Normalize the private copy used for this analysis.
func (q *EndpointQuery) normalize() error {
	if q.AsOf.IsZero() || q.MaxAge <= 0 || q.IP.IsValid() == (q.MAC != "") {
		return invalidArgument("one IP or MAC, a reference time and a positive maximum age are required")
	}
	if q.IP.IsValid() {
		if q.IP.Zone() != "" || q.VRF != nil && *q.VRF != "" && strings.TrimSpace(*q.VRF) == "" {
			return invalidArgument("invalid endpoint address or VRF")
		}
		q.IP = q.IP.Unmap()
	} else {
		q.MAC = searchMAC(q.MAC)
		if q.MAC == "" || q.VRF != nil {
			return invalidArgument("a MAC query requires a nonzero MAC and no VRF")
		}
	}
	return nil
}

func (q *EndpointQuery) observation(active *bool, last *string) (EndpointObservation, error) {
	at, known, err := ParseObservationTime(last, q.Zone)
	if err != nil {
		return EndpointObservation{}, err
	}
	o := EndpointObservation{Activity: activity(active), LastSeen: at}
	switch {
	case !known:
		o.Recency = RecencyUnknown
	case at.After(q.AsOf):
		o.Recency = RecencyFuture
	case at.Before(q.AsOf.Add(-q.MaxAge)):
		o.Recency = RecencyStale
	default:
		o.Recency = RecencyFresh
	}
	return o, nil
}

// Validate all identities before filtering so misplaced rows cannot
// disappear behind an unrelated group key.
func (g *NodeEvidence) validFor(mac string) bool {
	for i := range g.Bindings {
		row := &g.Bindings[i]
		if !validBinding(&row.NodeIP, mac) || row.RouterIP != nil && !validDeviceIP(*row.RouterIP) {
			return false
		}
	}
	for i := range g.Sightings {
		row := &g.Sightings[i]
		if !validSighting(&row.Node) || !validMACFor(row.MAC, mac) || row.PortMACCount != nil && *row.PortMACCount < 0 {
			return false
		}
	}
	return len(g.Bindings)+len(g.Sightings) > 0
}

func (q *EndpointQuery) candidate(mac string, g *NodeEvidence) (EndpointCandidate, bool, error) {
	c := EndpointCandidate{MAC: mac}
	if len(g.Bindings) > 0 {
		c.Bindings = make([]EndpointBinding, 0, len(g.Bindings))
	}
	unresolved := false
	for i := range g.Bindings {
		row := &g.Bindings[i]

		ip := netip.MustParseAddr(row.IP).Unmap()
		if q.IP.IsValid() && ip != q.IP {
			continue
		}
		if q.IP.IsValid() && row.VRF == nil && row.Activity() != ActivityHistorical {
			unresolved = true
		}
		if q.VRF != nil && (row.VRF == nil || *row.VRF != *q.VRF) {
			continue
		}
		o, err := q.observation(row.Active, row.TimeLast)
		if err != nil {
			return EndpointCandidate{}, false, err
		}
		b := EndpointBinding{EndpointObservation: o, IP: ip, VRF: row.VRF, RouterIP: row.RouterIP}
		detach(&b.VRF, &b.RouterIP)
		c.Bindings = append(c.Bindings, b)
	}
	// An unrelated binding must not bring this MAC's locations into an IP result.
	if q.IP.IsValid() && len(c.Bindings) == 0 {
		return c, unresolved, nil
	}
	c.Sightings = make([]EndpointSighting, 0, len(g.Sightings))
	for i := range g.Sightings {
		row := &g.Sightings[i]

		o, err := q.observation(row.Active, row.TimeLast)
		if err != nil {
			return EndpointCandidate{}, false, err
		}
		c.Sightings = append(c.Sightings, EndpointSighting{
			EndpointObservation: o, NodePortContext: row.NodePortContext.clone(),
			Switch: netip.MustParseAddr(row.Switch).Unmap(), Port: row.Port, VLAN: row.VLAN,
		})
	}
	return c, unresolved, nil
}
