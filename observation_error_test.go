package netdisco_test

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestObservationFailureScope(t *testing.T) {
	t.Parallel()
	const device = "/api/v1/object/device/192.0.2.1"
	for _, tc := range []struct {
		path   string
		status int
		step   netdisco.ObservationStep
	}{
		{"/nodes", 503, netdisco.ObservationStepNodes},
		{"/port/Gi2", 403, netdisco.ObservationStepPort},
	} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				switch r.URL.Path {
				case device + "/port/Gi1":
					return fixtureResponse(404, "{}"), nil
				case device + tc.path:
					return fixtureResponse(tc.status, `{"error":"private"}`), nil
				}
				return batchResponse(r), nil
			})
			a, b, d := mustPort(t, "192.0.2.1", "Gi1"), mustPort(t, "192.0.2.1", "Gi2"), mustPort(t, "192.0.2.2", "Gi1")
			got, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{a, b, d, a})
			if err != nil || len(got) != 4 || got[2].Err != nil {
				t.Fatalf("batch failed: %v", err)
			}
			for _, i := range []int{0, 1, 3} {
				err := got[i].Err
				if err == nil || strings.Contains(err.Error(), "private") || !reflect.DeepEqual(got[i].Observation, netdisco.PortObservation{}) || netdisco.IsNotFound(err) {
					t.Fatalf("result %d invalid: %v", i, err)
				}
				if status, ok := errors.AsType[*netdisco.HTTPError](err); !ok || status.StatusCode != tc.status {
					t.Fatalf("missing primary status %v", err)
				}
				failure, ok := errors.AsType[*netdisco.ObservationError](err)
				if !ok || !failure.Shared || failure.Step != tc.step || !failure.Step.Valid() || (failure.Prior != nil) != (i != 1) {
					t.Fatalf("result %d lost failure scope: %v", i, err)
				}
				if i != 1 && (!netdisco.IsNotFound(failure.Prior) || !errors.Is(err, failure.Prior)) {
					t.Errorf("result %d lost direct 404: %v", i, err)
				}
			}
		})
	}
}

func TestObservationMissingPort(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"", "/nodes", "/port/Gi1", "/port/Gi1/port_vlans"} {
		t.Run("device"+path, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/api/v1/object/device/192.0.2.1"+path {
					return fixtureResponse(404, "{}"), nil
				}
				return batchResponse(r), nil
			})
			ref := mustPort(t, "192.0.2.1", "Gi1")
			_, single := c.Ports.Observe(t.Context(), ref)
			batch, err := c.Ports.ObserveBatch(t.Context(), []netdisco.PortRef{ref})
			if err != nil || len(batch) != 1 {
				t.Fatal(err)
			}
			for _, e := range []error{single, batch[0].Err} {
				if e == nil || netdisco.IsNotFound(fmt.Errorf("observation: %w", e)) != (path == "/port/Gi1") {
					t.Errorf("absence attributed to wrong resource: %v", e)
				}
			}
		})
	}
}
