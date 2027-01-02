package netdisco_test

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatework/go-netdisco"
)

func TestPorts_State(t *testing.T) {
	t.Parallel()
	const base = "/api/v1/object/device/192.0.2.1"
	const port = base + "/port/Eth1/1"
	for _, tc := range []struct {
		name   string
		status int
		body   string
		ok     bool
	}{
		{"properties", 200, `{"ip":"192.0.2.1","port":"Eth1/1","ifindex":"12","remote_model":"private"}`, true},
		{"no properties", 404, "{}", true},
		{"incomplete rejection", 404, strings.Repeat("x", 4097), false},
		{"wrong port", 200, `{"ip":"192.0.2.1","port":"Eth1/2","ifindex":"12"}`, false},
		{"unavailable", 503, "{}", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodGet || r.URL.RawQuery != "" {
					t.Fatal("unexpected operation")
				}
				switch r.URL.Path {
				case base:
					return fixtureResponse(200, `{"ip":"192.0.2.1","last_discover":"stamp","name":"private"}`), nil
				case port:
					return fixtureResponse(200, `{"ip":"192.0.2.1","port":"Eth1/1","up":"up","up_admin":"down","pvid":0,"is_uplink":false,"descr":"private"}`), nil
				case port + "/properties":
					return fixtureResponse(tc.status, tc.body), nil
				default:
					t.Fatal("unexpected read")
					return nil, nil
				}
			})
			ref := mustPort(t, "::ffff:192.0.2.1", "Eth1/1")
			got, err := c.Ports.State(t.Context(), ref)
			if calls != 3 || (err == nil) != tc.ok {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
			if !tc.ok {
				failure, ok := errors.AsType[*netdisco.ObservationError](err)
				if !ok || failure.Step != netdisco.ObservationStepProperties || failure.Shared || got != (netdisco.PortState{}) || netdisco.IsNotFound(err) {
					t.Fatal("published partial state or misclassified failure")
				}
				return
			}
			if got.Address != ref.Device() || got.Port != ref.Name() || got.Admin == nil || *got.Admin != "down" || got.Oper == nil || *got.Oper != "up" || got.Uplink == nil || *got.Uplink || got.PVID == nil || *got.PVID != 0 || got.LastDiscover == nil || *got.LastDiscover != "stamp" || (got.IfIndex != nil) != (tc.status == 200) || got.IfIndex != nil && *got.IfIndex != 12 {
				t.Fatalf("bad projection %+v", got)
			}
			if body, err := json.Marshal(got); err != nil || strings.Contains(string(body), "private") {
				t.Fatal("unrelated evidence published")
			}
		})
	}
}

func TestPortStateDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			select {
			case <-time.After(time.Second):
				return batchResponse(r), nil
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}, netdisco.WithTimeout(2500*time.Millisecond))
		if _, err := c.Ports.State(t.Context(), netdisco.PortRef{}); !errors.Is(err, netdisco.ErrInvalidArgument) || calls != 0 {
			t.Fatal("invalid reference dispatched")
		}
		ref := mustPort(t, "192.0.2.1", "Gi1")
		if got, err := c.Ports.State(t.Context(), ref); !errors.Is(err, context.DeadlineExceeded) || calls != 3 || got != (netdisco.PortState{}) {
			t.Fatalf("deadline reset: %d %v", calls, err)
		}
	})
}

func TestPorts_StateIfIndex(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, raw string
		want      *int64
		invalid   bool
	}{
		{"null", "null", nil, false},
		{"zero", "0", nil, false},
		{"lowest", "1", new(int64(1)), false},
		{"highest", `"2147483647"`, new(int64(2147483647)), false},
		{"negative", "-1", nil, true},
		{"too large", "2147483648", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if strings.HasSuffix(r.URL.Path, "/properties") {
					return fixtureResponse(200, `{"ip":"192.0.2.1","port":"Gi1","ifindex":`+tc.raw+`}`), nil
				}
				return batchResponse(r), nil
			})
			ref := mustPort(t, "192.0.2.1", "Gi1")
			got, err := c.Ports.State(t.Context(), ref)
			raw, readErr := c.Ports.Observe(t.Context(), ref)
			if readErr != nil || raw.Properties == nil {
				t.Fatalf("raw observation lost: %v", readErr)
			}
			also, projectionErr := raw.State()
			if !reflect.DeepEqual(got, also) {
				t.Fatalf("direct and local projections disagree: %+v, %+v", got, also)
			}
			index, marshalErr := json.Marshal(raw.Properties.IfIndex)
			if marshalErr != nil || string(index) != strings.Trim(tc.raw, `"`) {
				t.Fatalf("raw ifIndex changed: %s", index)
			}
			if tc.invalid {
				for _, cause := range []error{err, projectionErr} {
					failure, ok := errors.AsType[*netdisco.ObservationError](cause)
					if !ok || failure.Step != netdisco.ObservationStepProperties || failure.Shared ||
						!errors.Is(cause, netdisco.ErrInvalidResponse) || errors.Is(cause, netdisco.ErrIdentityMismatch) ||
						netdisco.IsNotFound(cause) || got != (netdisco.PortState{}) {
						t.Fatalf("invalid ifIndex was not attributed to properties: %+v %v", got, cause)
					}
				}
				return
			}
			if err != nil || projectionErr != nil || (got.IfIndex == nil) != (tc.want == nil) || tc.want != nil && *got.IfIndex != *tc.want {
				t.Fatalf("incorrect ifIndex for %s: %+v %v %v", tc.raw, got, err, projectionErr)
			}
		})
	}
}

func TestPortObservation_State(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/api/v1/object/device/192.0.2.1":
			return fixtureResponse(200, `{"ip":"::ffff:192.0.2.1","last_discover":"stamp"}`), nil
		case "/api/v1/object/device/192.0.2.1/port/Gi1":
			return fixtureResponse(200, `{"ip":"192.0.2.1","port":"Gi1","up_admin":"up","up":"down","stp":" Blocking ","is_uplink":false,"pvid":0}`), nil
		case "/api/v1/object/device/192.0.2.1/port/Gi1/properties":
			return fixtureResponse(200, `{"ip":"::ffff:192.0.2.1","port":"Gi1","ifindex":42,"error_disable_cause":" Loopback "}`), nil
		default:
			return batchResponse(r), nil
		}
	})
	ref := mustPort(t, "192.0.2.1", "Gi1")
	state, err := c.Ports.State(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := c.Ports.Observe(t.Context(), ref)
	if err != nil {
		t.Fatal(err)
	}
	got, err := observation.State()
	if err != nil || got.Address != ref.Device() || got.Port != ref.Name() || !reflect.DeepEqual(got, state) ||
		got.STP == nil || *got.STP != " Blocking " || got.ErrorDisableCause == nil || *got.ErrorDisableCause != " Loopback " {
		t.Fatalf("inconsistent state projection: %+v %v", got, err)
	}
	*got.STP, *got.ErrorDisableCause, *got.Admin, *got.Oper, *got.LastDiscover = "", "", "", "", ""
	*got.PVID, *got.IfIndex, *got.Uplink = 7, 11, true
	if again, err := observation.State(); err != nil || !reflect.DeepEqual(again, state) {
		t.Fatal("changing the projected state modified the observation")
	}
	observation.Properties = nil
	got, err = observation.State()
	if err != nil || got.IfIndex != nil || got.ErrorDisableCause != nil || got.STP == nil {
		t.Fatal("missing properties erased unrelated evidence")
	}
}

func TestPortObservation_StateValidatesSources(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*netdisco.PortObservation)
		step   netdisco.ObservationStep
	}{
		{"zero observation", func(o *netdisco.PortObservation) { *o = netdisco.PortObservation{} }, netdisco.ObservationStepDevice},
		{"device", func(o *netdisco.PortObservation) { o.Device.IP = "fe80::1%en0" }, netdisco.ObservationStepDevice},
		{"device MAC", func(o *netdisco.PortObservation) { o.Device.MAC = new("bad") }, netdisco.ObservationStepDevice},
		{"port device", func(o *netdisco.PortObservation) { o.Port.IP = "192.0.2.2" }, netdisco.ObservationStepPort},
		{"empty port", func(o *netdisco.PortObservation) { o.Port.Port = "" }, netdisco.ObservationStepPort},
		{"port PVID", func(o *netdisco.PortObservation) { o.Port.PVID = new(int64(4096)) }, netdisco.ObservationStepPort},
		{"properties device", func(o *netdisco.PortObservation) { o.Properties.IP = "192.0.2.2" }, netdisco.ObservationStepProperties},
		{"properties port", func(o *netdisco.PortObservation) { o.Properties.Port = "gi1" }, netdisco.ObservationStepProperties},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := netdisco.PortObservation{
				Device:     netdisco.Device{IP: "192.0.2.1"},
				Port:       netdisco.DevicePort{IP: "192.0.2.1", Port: "Gi1"},
				Properties: &netdisco.DevicePortProperties{IP: "192.0.2.1", Port: "Gi1"},
			}
			tc.change(&o)
			state, err := o.State()
			step, ok := errors.AsType[*netdisco.ObservationError](err)
			if !ok || step.Step != tc.step || !errors.Is(err, netdisco.ErrIdentityMismatch) || state != (netdisco.PortState{}) {
				t.Fatalf("bad source attribution: %+v %v", state, err)
			}
		})
	}
}
