package netdisco_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gatework/go-netdisco"
)

func TestObserveRejectsLoginNotFound(t *testing.T) {
	t.Parallel()
	var logins atomic.Int32
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		switch {
		case r.URL.Path == "/login":
			if logins.Add(1) == 1 {
				return fixtureResponse(200, `{"api_key":"test"}`), nil
			}
			return fixtureResponse(404, "{}"), nil
		case strings.HasSuffix(r.URL.Path, "/properties"):
			return fixtureResponse(401, "{}"), nil
		default:
			return batchResponse(r), nil
		}
	}, netdisco.WithCredentials("test", "fixture"))
	o, err := c.Ports.Observe(t.Context(), mustPort(t, "192.0.2.1", "Gi1"))
	req, ok := errors.AsType[*netdisco.RequestError](err)
	if !ok || req.Phase != netdisco.PhaseAuthentication || netdisco.IsNotFound(err) || o.Device.IP != "" || logins.Load() != 2 {
		t.Fatalf("login 404 was treated as absent relation: %v", err)
	}
}

func TestIsNotFound(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		phase  netdisco.RequestPhase
		status int
		body   string
		absent bool
	}{
		{"complete", netdisco.PhaseBusiness, 404, "{}", true},
		{"incomplete", netdisco.PhaseBusiness, 404, strings.Repeat("x", 4097), false},
		{"bootstrap", netdisco.PhaseTenantBootstrap, 404, strings.Repeat("x", 4097), false},
		{"transport", netdisco.PhaseBusiness, 0, "", false},
		{"decode", netdisco.PhaseDecode, 200, "{", false},
		{"null", netdisco.PhaseDecode, 200, "null", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				if tc.name == "bootstrap" && strings.HasPrefix(r.URL.Path, "/t/") {
					return fixtureResponse(401, "{}"), nil
				}
				if tc.status == 0 {
					return nil, &netdisco.HTTPError{Method: http.MethodGet, StatusCode: 404}
				}
				return fixtureResponse(tc.status, tc.body), nil
			}, netdisco.WithTenant("lab"), netdisco.WithAPIKey("fixture"))
			_, err := c.Ports.Properties(t.Context(), mustPort(t, "192.0.2.1", "Gi1"))
			e, ok := errors.AsType[*netdisco.RequestError](err)
			if !ok || e.Phase != tc.phase || !e.Phase.Valid() || netdisco.IsNotFound(fmt.Errorf("wrap: %w", err)) != tc.absent {
				t.Fatalf("request phase mismatch: %v", err)
			}
		})
	}
	c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(404, "{}"), nil })
	_, err := c.Queue.Clear(t.Context())
	if netdisco.IsNotFound(err) || netdisco.IsNotFound(nil) || netdisco.IsNotFound(&netdisco.HTTPError{StatusCode: 404}) {
		t.Fatal("untrusted status marked as absence")
	}
}

func TestWithLogger(t *testing.T) {
	t.Parallel()
	const marker = "private-test-marker"
	var out bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login" {
			return fixtureResponse(200, `{"api_key":"`+marker+`"}`), nil
		}
		return fixtureResponse(503, `{"error":"`+marker+`"}`), nil
	}, netdisco.WithLogger(logger), netdisco.WithCredentials(marker, marker), netdisco.WithTenant(marker))
	if _, err := c.Ports.Get(t.Context(), mustPort(t, "192.0.2.1", marker)); err == nil {
		t.Fatal("unexpected success")
	}
	for _, secret := range []string{marker, "192.0.2.1", "/login", "example.test"} {
		if strings.Contains(out.String(), secret) {
			t.Fatal("sensitive request material in debug log")
		}
	}
	events := json.NewDecoder(&out)
	for _, want := range []string{"authentication", "business"} {
		var got struct {
			Stage, Component string
			Status           int    `json:"http_status"`
			ErrorKind        string `json:"error_kind"`
			Duration         *int64 `json:"duration_ms"`
		}
		if err := events.Decode(&got); err != nil || got.Stage != want || got.Component != "go-netdisco" || got.Status == 0 || got.Duration == nil || (got.ErrorKind != "") != (want == "business") {
			t.Fatalf("event=%+v err=%v", got, err)
		}
	}
}

func TestClient_CloseIdleConnections(t *testing.T) {
	t.Parallel()
	var typedNil *http.Transport
	for _, bad := range []*http.Client{{Transport: typedNil}, {Transport: roundTripFunc(nil)}, {Timeout: -time.Second}} {
		if _, err := netdisco.New("https://example.test", netdisco.WithHTTPClient(bad)); !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Fatal("accepted invalid transport or timeout")
		}
	}
	for _, borrowed := range []bool{true, false} {
		t.Run(fmt.Sprintf("borrowed=%t", borrowed), func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("{}")) }))
			defer server.Close()
			var options []netdisco.Option
			if borrowed {
				options = append(options, netdisco.WithHTTPClient(server.Client()))
			}
			c := newClient(t, server.URL, options...)
			if _, err := c.Statistics(t.Context()); err != nil {
				t.Fatal(err)
			}
			c.CloseIdleConnections()
			c.CloseIdleConnections()
			var reused atomic.Bool
			ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { reused.Store(info.Reused) }})
			if _, err := c.Statistics(ctx); err != nil || reused.Load() != borrowed {
				t.Fatalf("reuse=%t, err=%v", reused.Load(), err)
			}
		})
	}
}

func TestRequiredVLANIdentity(t *testing.T) {
	t.Parallel()
	ip := netip.MustParseAddr("192.0.2.1")
	ref := mustPort(t, ip.String(), "Gi1")
	for _, tc := range []struct {
		field, query string
		valid        bool
	}{
		{"", "100", false}, {`"vlan":null`, "100", false}, {`"vlan":0`, "00", true}, {`"vlan":"4095"`, "4095", true}, {`"vlan":4096`, "100", false},
	} {
		t.Run(tc.field, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				const row = `[{"ip":"192.0.2.1"`
				switch r.URL.Path {
				case "/api/v1/search/vlan":
					return fixtureResponse(200, row+`,"vlans":{`+tc.field+"}}]"), nil
				case "/api/v1/search/port":
					return fixtureResponse(200, row+`,"port":"Gi1","port_vlans":{`+tc.field+"}}]"), nil
				}
				if tc.field == "" {
					return fixtureResponse(200, row+"}]"), nil
				}
				return fixtureResponse(200, row+","+tc.field+"}]"), nil
			})
			_, a := c.Devices.VLANs(t.Context(), ip)
			_, b := c.Ports.VLANs(t.Context(), ref)
			_, d := c.VLANs.Search(t.Context(), netdisco.VLANSearchOptions{Q: "lab"})
			_, e := c.Ports.Search(t.Context(), netdisco.PortSearchOptions{Q: tc.query})
			for _, err := range []error{a, b, d, e} {
				if (err == nil) != tc.valid || err != nil && !errors.Is(err, netdisco.ErrIdentityMismatch) {
					t.Errorf("VLAN %s err=%v", tc.field, err)
				}
			}
		})
	}
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		return fixtureResponse(200, `[{"ip":"192.0.2.1","port":"Gi1","bssid":"02:00:00:00:00:01"},{"ip":"192.0.2.1","port":"Gi1","bssid":"bad"}]`), nil
	})
	if rows, err := c.Ports.SSIDs(t.Context(), ref); rows != nil || !errors.Is(err, netdisco.ErrIdentityMismatch) {
		t.Fatal("invalid BSSID")
	}
}
