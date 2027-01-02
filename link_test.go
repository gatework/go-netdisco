package netdisco_test

import (
	"fmt"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestPortState_AssessLink(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, admin, oper, stp, cause string
		want                          netdisco.LinkAssessment
	}{
		{"missing", "", "", "", "", netdisco.LinkAssessment{}},
		{"unknown", "unknown", "vendor", "vendor", "unknown", netdisco.LinkAssessment{}},
		{"up but blocked", "up", "UP", " Blocking ", "none", netdisco.LinkAssessment{
			Admin: netdisco.LinkStatusUp, Oper: netdisco.LinkStatusUp, STP: netdisco.STPStateBlocking, ErrorDisable: netdisco.ErrorDisableNone}},
		{"contradictory reports", "DOWN", "up", "forwarding", "loopback", netdisco.LinkAssessment{
			Admin: netdisco.LinkStatusDown, Oper: netdisco.LinkStatusUp, STP: netdisco.STPStateForwarding, ErrorDisable: netdisco.ErrorDisableReported}},
		{"lower layer down", "up", "lowerLayerDown", "broken", "notApplicable", netdisco.LinkAssessment{
			Admin: netdisco.LinkStatusUp, Oper: netdisco.LinkStatusLowerLayerDown, STP: netdisco.STPStateBroken, ErrorDisable: netdisco.ErrorDisableNone}},
		{"admin rejects oper values", "dormant", "dormant", "learning", "  ", netdisco.LinkAssessment{
			Oper: netdisco.LinkStatusDormant, STP: netdisco.STPStateLearning}},
		{"oper not present", "", "notPresent", "disabled", "", netdisco.LinkAssessment{
			Oper: netdisco.LinkStatusNotPresent, STP: netdisco.STPStateDisabled}},
		{"testing", "testing", "testing", "listening", " UNKNOWN ", netdisco.LinkAssessment{
			Admin: netdisco.LinkStatusTesting, Oper: netdisco.LinkStatusTesting, STP: netdisco.STPStateListening}},
		{"not applicable", " down ", "down", "notApplicable", "NotApplicable", netdisco.LinkAssessment{
			Admin: netdisco.LinkStatusDown, Oper: netdisco.LinkStatusDown, STP: netdisco.STPStateNotApplicable, ErrorDisable: netdisco.ErrorDisableNone}},
		{"no stp", "", "", "none", " NoNe ", netdisco.LinkAssessment{STP: netdisco.STPStateNone, ErrorDisable: netdisco.ErrorDisableNone}},
		{"discarding", "", "", "discarding", "noneReported", netdisco.LinkAssessment{STP: netdisco.STPStateDiscarding, ErrorDisable: netdisco.ErrorDisableReported}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			state := netdisco.PortState{Admin: new(tc.admin), Oper: new(tc.oper), STP: new(tc.stp), ErrorDisableCause: new(tc.cause)}
			got := state.AssessLink()
			if got != tc.want || !got.Admin.Valid() || !got.Oper.Valid() || !got.STP.Valid() || !got.ErrorDisable.Valid() {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if *state.Admin != tc.admin || *state.Oper != tc.oper || *state.STP != tc.stp || *state.ErrorDisableCause != tc.cause {
				t.Fatal("mutated raw evidence")
			}
		})
	}
	if (netdisco.PortState{}).AssessLink() != (netdisco.LinkAssessment{}) {
		t.Fatal("zero state provided evidence")
	}
	if netdisco.LinkStatus("other").Valid() || netdisco.STPState("other").Valid() || netdisco.ErrorDisableStatus("other").Valid() {
		t.Fatal("accepted unrecognized status")
	}
}

func ExamplePortObservation_State() {
	observation := netdisco.PortObservation{
		Device: netdisco.Device{IP: "192.0.2.1"},
		Port:   netdisco.DevicePort{IP: "192.0.2.1", Port: "Gi1", STP: new("blocking")},
	}
	state, err := observation.State()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(state.Address, state.Port, state.AssessLink().STP)
	// Output: 192.0.2.1 Gi1 blocking
}

func ExamplePortState_AssessLink() {
	state := netdisco.PortState{
		Admin: new("up"), Oper: new("down"), STP: new("disabled"),
		ErrorDisableCause: new("loopback"),
	}
	link := state.AssessLink()
	fmt.Println(link.Admin, link.Oper, link.STP, link.ErrorDisable)
	// Output: up down disabled reported
}

func FuzzAssessLink(f *testing.F) {
	f.Add("UP", "lowerLayerDown", "blocking", "loopback")
	f.Add("dormant", "down", " notApplicable ", "unknown")
	f.Add("", "", "", "")
	f.Fuzz(func(t *testing.T, admin, oper, stp, cause string) {
		state := netdisco.PortState{Admin: &admin, Oper: &oper, STP: &stp, ErrorDisableCause: &cause}
		got := state.AssessLink()
		if !got.Admin.Valid() || !got.Oper.Valid() || !got.STP.Valid() || !got.ErrorDisable.Valid() {
			t.Fatal("invalid link assessment")
		}
		normalized := netdisco.PortState{
			Admin: new(got.Admin.String()), Oper: new(got.Oper.String()),
			STP: new(got.STP.String()), ErrorDisableCause: new(got.ErrorDisable.String()),
		}
		if normalized.AssessLink() != got {
			t.Fatal("canonical words changed the classification")
		}
	})
}
