package netdisco_test

import (
	"context"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatework/go-netdisco"
)

func TestNewRequiresHostname(t *testing.T) {
	t.Parallel()
	for _, root := range []string{"http://:8080", "https://:443/netdisco", "http://:"} {
		if _, err := netdisco.New(root); err == nil {
			t.Errorf("accepted root %q without a hostname", root)
		}
	}
	newClient(t, "https://[2001:db8::1]:8443/netdisco")
}

func TestLogoutDoesNotReplayOnEOF(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		tls    bool
		inject bool
	}{
		{name: "default"},
		{name: "nil transport", inject: true},
		{name: "injected TLS transport", tls: true, inject: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logouts, reads atomic.Int32
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Proto != "HTTP/1.1" || r.Method != http.MethodGet {
					t.Errorf("unexpected request %s %s", r.Proto, r.Method)
				}
				if r.Header.Get("Authorization") != "Bearer original" {
					t.Error("lost original token")
				}
				if r.URL.Path == "/api/v1/statistics" && reads.Add(1) == 1 {
					w.Header().Set("Set-Cookie", "session=active; Path=/")
				} else if r.Header.Get("Cookie") != "session=active" {
					t.Error("lost original cookie")
				}
				if r.URL.Path == "/logout" && logouts.Add(1) == 1 {
					// The mutation was received, but the reply was lost.
					conn, _, err := http.NewResponseController(w).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					_ = conn.Close()
					return
				}
				_, _ = io.WriteString(w, "{}")
			})
			server := httptest.NewUnstartedServer(handler)
			if tc.tls {
				server.StartTLS()
			} else {
				server.Start()
			}
			t.Cleanup(server.Close)
			opts := []netdisco.Option{netdisco.WithAPIKey("original")}
			if tc.inject {
				hc := &http.Client{}
				if tc.tls {
					hc = server.Client()
				}
				opts = append(opts, netdisco.WithHTTPClient(hc))
			}
			c := newClient(t, server.URL, opts...)
			// Warm a keep-alive connection so a normal GET would be retried on EOF.
			if _, err := c.Statistics(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := c.Auth.Logout(t.Context()); !errors.Is(err, netdisco.ErrWriteUnconfirmed) || logouts.Load() != 1 {
				t.Errorf("logout attempts = %d, error = %v", logouts.Load(), err)
			}
			var reused atomic.Bool
			ctx := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{
				GotConn: func(info httptrace.GotConnInfo) { reused.Store(info.Reused) },
			})
			if _, err := c.Statistics(ctx); err != nil {
				t.Fatal(err)
			}
			if tc.tls && !reused.Load() {
				t.Error("logout disturbed the injected transport's pool")
			}
		})
	}
}

type slowReportRow struct{}

func (*slowReportRow) UnmarshalJSON([]byte) error {
	time.Sleep(2 * time.Second)
	return nil
}

func TestReadDeadlineDuringDecoding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := transportClient(t, func(*http.Request) (*http.Response, error) {
			return fixtureResponse(200, "[{}]"), nil
		}, netdisco.WithTimeout(time.Second))
		rows, err := c.Reports.Run[slowReportRow](t.Context(), netdisco.ReportRef{Category: "custom", Tag: "slow"}, nil)
		if !errors.Is(err, context.DeadlineExceeded) || rows != nil {
			t.Fatalf("expired report returned %v, %v", rows, err)
		}
	})
}

type cancelOnRead struct {
	io.Reader
	cancel context.CancelFunc
}

func (r cancelOnRead) Read(p []byte) (int, error) {
	r.cancel()
	return r.Reader.Read(p)
}

func TestCancellationDuringResponse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		body string
		call func(context.Context, *netdisco.Client) error
		want error
	}{
		{"read", "{}", func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Statistics(ctx)
			return err
		}, context.Canceled},
		{"confirmed submission", `{"success":true}`, func(ctx context.Context, c *netdisco.Client) error {
			return c.Queue.Submit(ctx, []netdisco.JobSpec{{Action: "discover"}})
		}, nil},
		{"confirmed logout", "{}", func(ctx context.Context, c *netdisco.Client) error {
			return c.Auth.Logout(ctx)
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			c := transportClient(t, func(*http.Request) (*http.Response, error) {
				resp := fixtureResponse(200, tc.body)
				resp.Body = io.NopCloser(cancelOnRead{Reader: resp.Body, cancel: cancel})
				return resp, nil
			})
			if err := tc.call(ctx, c); !errors.Is(err, tc.want) || ctx.Err() == nil {
				t.Fatalf("operation error = %v, want %v after cancellation", err, tc.want)
			}
		})
	}
}

func TestRedactedFormattingAndLogging(t *testing.T) {
	t.Parallel()
	const marker = "sensitive-marker"
	c := newClient(t, "https://example.test", netdisco.WithCredentials(marker+"-user", marker+"-password"))
	token := netdisco.Token{APIKey: marker + "-key", Username: marker + "-user", TokenACL: marker + "-acl"}
	failure := netdisco.HTTPError{Method: http.MethodGet, Path: "/api/v1/statistics", StatusCode: 403, Message: marker + "-message"}
	for _, item := range []any{c, token, &token, failure, &failure} {
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
			if rendered := fmt.Sprintf(format, item); strings.Contains(rendered, marker) {
				t.Errorf("%T exposed sensitive fields with %s", item, format)
			}
		}
		var logs strings.Builder
		for _, h := range []slog.Handler{slog.NewTextHandler(&logs, nil), slog.NewJSONHandler(&logs, nil)} {
			slog.New(h).InfoContext(t.Context(), "testing redaction", slog.Any("item", item))
		}
		if strings.Contains(logs.String(), marker) {
			t.Errorf("%T exposed sensitive fields through slog", item)
		}
	}
	if failure.Error() != "netdisco: GET /api/v1/statistics: http 403" {
		t.Error("lost HTTP diagnostic")
	}
	// Explicit serialization remains available to callers that need the original fields.
	for _, tc := range []struct {
		item  any
		value string
	}{
		{token, token.APIKey},
		{&failure, failure.Message},
	} {
		data, err := json.Marshal(tc.item)
		if err != nil || !strings.Contains(string(data), tc.value) {
			t.Errorf("%T lost a field during explicit JSON serialization: %v", tc.item, err)
		}
	}
}
