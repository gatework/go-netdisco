package netdisco_test

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"net/http"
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
