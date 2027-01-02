package netdisco

import "strings"

// LinkAssessment keeps each recorded link signal independent. The zero value
// means no signal is known. A reported cause does not establish a current fault.
type LinkAssessment struct {
	Admin        LinkStatus         `json:"admin"`
	Oper         LinkStatus         `json:"oper"`
	STP          STPState           `json:"stp"`
	ErrorDisable ErrorDisableStatus `json:"error_disable"`
}

// AssessLink interprets the recorded status words without changing the raw
// fields or inferring reachability, health or freshness. Comparisons ignore
// surrounding whitespace and case. Unrecognized status words remain unknown.
func (s PortState) AssessLink() LinkAssessment {
	admin := LinkStatus(linkWord(s.Admin))
	if admin != LinkStatusUp && admin != LinkStatusDown && admin != LinkStatusTesting {
		admin = LinkStatusUnknown
	}
	oper := LinkStatus(linkWord(s.Oper))
	if !oper.Valid() {
		oper = LinkStatusUnknown
	}
	stp := STPState(linkWord(s.STP))
	if !stp.Valid() {
		stp = STPStateUnknown
	}
	cause := ErrorDisableReported
	switch linkWord(s.ErrorDisableCause) {
	case "", "unknown":
		cause = ErrorDisableUnknown
	case "none", "notApplicable":
		cause = ErrorDisableNone
	}
	return LinkAssessment{Admin: admin, Oper: oper, STP: stp, ErrorDisable: cause}
}

// LinkStatus identifies an administrative or operational interface state.
type LinkStatus string

// Administrative status uses only up, down and testing when known.
const (
	LinkStatusUnknown        LinkStatus = ""
	LinkStatusUp             LinkStatus = "up"
	LinkStatusDown           LinkStatus = "down"
	LinkStatusTesting        LinkStatus = "testing"
	LinkStatusDormant        LinkStatus = "dormant"
	LinkStatusNotPresent     LinkStatus = "notPresent"
	LinkStatusLowerLayerDown LinkStatus = "lowerLayerDown"
)

// String returns the canonical status word, empty for unknown.
func (s LinkStatus) String() string { return string(s) }

// Valid reports whether s is a supported status, including unknown.
func (s LinkStatus) Valid() bool {
	switch s {
	case LinkStatusUnknown, LinkStatusUp, LinkStatusDown, LinkStatusTesting,
		LinkStatusDormant, LinkStatusNotPresent, LinkStatusLowerLayerDown:
		return true
	}
	return false
}

// STPState identifies the reported spanning tree port state.
type STPState string

// Explicit absence and inapplicability remain distinct from missing data.
const (
	STPStateUnknown       STPState = ""
	STPStateNone          STPState = "none"
	STPStateNotApplicable STPState = "notApplicable"
	STPStateDisabled      STPState = "disabled"
	STPStateBlocking      STPState = "blocking"
	STPStateDiscarding    STPState = "discarding"
	STPStateListening     STPState = "listening"
	STPStateLearning      STPState = "learning"
	STPStateForwarding    STPState = "forwarding"
	STPStateBroken        STPState = "broken"
)

// String returns the canonical spanning tree state, empty for unknown.
func (s STPState) String() string { return string(s) }

// Valid reports whether s is a supported state, including unknown.
func (s STPState) Valid() bool {
	switch s {
	case STPStateUnknown, STPStateNone, STPStateNotApplicable, STPStateDisabled,
		STPStateBlocking, STPStateDiscarding, STPStateListening, STPStateLearning,
		STPStateForwarding, STPStateBroken:
		return true
	}
	return false
}

// ErrorDisableStatus describes the evidence in the error-disable cause field.
type ErrorDisableStatus string

// A missing, blank or unknown value leaves the cause unknown. Explicit none
// and notApplicable indicate no reported cause. Other text stays on PortState.
const (
	ErrorDisableUnknown  ErrorDisableStatus = ""
	ErrorDisableNone     ErrorDisableStatus = "none"
	ErrorDisableReported ErrorDisableStatus = "reported"
)

// String returns the cause classification, empty for unknown.
func (s ErrorDisableStatus) String() string { return string(s) }

// Valid reports whether s is a supported classification, including unknown.
func (s ErrorDisableStatus) Valid() bool {
	return s == ErrorDisableUnknown || s == ErrorDisableNone || s == ErrorDisableReported
}

func linkWord(raw *string) string {
	if raw == nil {
		return ""
	}
	word := strings.ToLower(strings.TrimSpace(*raw))
	switch word {
	case "lowerlayerdown":
		return "lowerLayerDown"
	case "notpresent":
		return "notPresent"
	case "notapplicable":
		return "notApplicable"
	}
	return word
}
