package netdisco_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gatework/go-netdisco"
)

type writeCase struct {
	name       string
	tenantBody bool
	call       func(context.Context, *netdisco.Client) error
}

func writeOperations() []writeCase {
	ip := netip.MustParseAddr("192.0.2.1")
	return []writeCase{
		{"login", false, func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Auth.Login(ctx)
			return err
		}},
		{"logout", false, func(ctx context.Context, c *netdisco.Client) error { return c.Auth.Logout(ctx) }},
		{"submit", true, func(ctx context.Context, c *netdisco.Client) error {
			return c.Queue.Submit(ctx, []netdisco.JobSpec{{Action: "discover"}})
		}},
		{"delete", false, func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Queue.Delete(ctx, netdisco.JobDeleteOptions{Device: ip.String()})
			return err
		}},
		{"clear", false, func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Queue.Clear(ctx)
			return err
		}},
		{"device delete", false, func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Devices.DeleteJobs(ctx, ip, netdisco.DeviceJobDeleteOptions{Action: "discover"})
			return err
		}},
		{"device clear", false, func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Devices.ClearJobs(ctx, ip)
			return err
		}},
		{"nodes", true, func(ctx context.Context, c *netdisco.Client) error {
			return c.Devices.ImportNodes(ctx, ip, []netdisco.NodeImport{{Port: "Gi1", MAC: "02:00:00:00:00:01"}})
		}},
		{"arps", true, func(ctx context.Context, c *netdisco.Client) error {
			return c.Devices.ImportARPs(ctx, ip, []netdisco.ARPImport{{IP: netip.MustParseAddr("192.0.2.10"), MAC: "02:00:00:00:00:01"}})
		}},
		{"issue", true, func(ctx context.Context, c *netdisco.Client) error {
			_, err := c.Users.IssueToken(ctx, netdisco.TokenRequest{Username: "user"})
			return err
		}},
		{"revoke", true, func(ctx context.Context, c *netdisco.Client) error { return c.Users.RevokeToken(ctx, "user") }},
	}
}

func TestWriteOutcomes(t *testing.T) {
	t.Parallel()
	dropped := errors.New("private transport details")
	for _, op := range writeOperations() {
		t.Run(op.name, func(t *testing.T) {
			t.Parallel()
			for _, tc := range []struct {
				name    string
				status  int
				body    string
				unknown bool
				cause   error
			}{
				{"transport", 0, "", true, dropped},
				{"read", 200, "", true, io.ErrUnexpectedEOF},
				{"limit", 200, strings.Repeat(" ", 96) + "{}", true, netdisco.ErrResponseTooLarge},
				{"malformed", 200, "{", true, nil},
				{"null", 200, "null", true, nil},
				{"wrong shape", 200, `{"error":"private"}`, true, nil},
				{"contradiction", 200, `{"success":true,"deleted":1,"revoked":true,"api_key":"x","error":"private"}`, true, nil},
				{"unexpected success", 204, "", true, nil},
				{"redirect", 302, "", true, nil},
				{"timeout", 408, "", true, nil},
				{"server error", 500, `{"error":"private"}`, true, nil},
				{"unauthorized", 401, "", false, nil},
				{"forbidden", 403, "", false, nil},
				{"missing", 404, "", false, nil},
			} {
				t.Run(tc.name, func(t *testing.T) {
					var calls atomic.Int32
					opts := []netdisco.Option{netdisco.WithResponseLimit(96)}
					if op.name == "login" {
						opts = append(opts, netdisco.WithCredentials("user", "secret"))
					}
					c := transportClient(t, func(_ *http.Request) (*http.Response, error) {
						calls.Add(1)
						if tc.status == 0 {
							return nil, tc.cause
						}
						resp := fixtureResponse(tc.status, tc.body)
						if tc.name == "read" {
							resp.Body = io.NopCloser(failedReader{tc.cause})
						}
						return resp, nil
					}, opts...)
					err := op.call(t.Context(), c)
					if err == nil || calls.Load() != 1 || errors.Is(err, netdisco.ErrWriteUnconfirmed) != tc.unknown || strings.Contains(err.Error(), "private") {
						t.Fatalf("calls=%d error=%v", calls.Load(), err)
					}
					if tc.cause != nil && !errors.Is(err, tc.cause) {
						t.Fatalf("cause lost: %v", err)
					}
					if tc.status != 0 && tc.status != 200 {
						if failure, ok := errors.AsType[*netdisco.HTTPError](err); !ok || failure.StatusCode != tc.status {
							t.Fatalf("status lost: %v", err)
						}
					}
				})
			}
		})
	}
}

func TestWritePreflight(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(_ *http.Request) (*http.Response, error) {
		t.Error("preflight failure dispatched a request")
		return fixtureResponse(500, "{}"), nil
	}, netdisco.WithCredentials("user", "secret"), netdisco.WithTenant("lab"))
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, op := range writeOperations() {
		if err := op.call(canceled, c); !errors.Is(err, context.Canceled) || errors.Is(err, netdisco.ErrWriteUnconfirmed) {
			t.Errorf("%s pre-cancel: %v", op.name, err)
		}
		if op.tenantBody {
			if err := op.call(t.Context(), c); !errors.Is(err, netdisco.ErrTenantBodyWriteDisabled) || errors.Is(err, netdisco.ErrWriteUnconfirmed) {
				t.Errorf("%s tenant guard: %v", op.name, err)
			}
		}
	}
}

func TestImplicitLoginDoesNotMarkUnsentWrite(t *testing.T) {
	t.Parallel()
	for _, status := range []int{200, 500} {
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/login" {
				t.Errorf("unexpected operation %s", r.URL.Path)
			}
			return fixtureResponse(status, "{}"), nil
		}, netdisco.WithCredentials("user", "secret"))
		err := c.Queue.Submit(t.Context(), []netdisco.JobSpec{{Action: "discover"}})
		if err == nil || errors.Is(err, netdisco.ErrWriteUnconfirmed) {
			t.Errorf("unsent job: %v", err)
		}
	}
}

func TestWriteDeadlineIncludesTenantRecovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		deadline := time.Now().Add(time.Second)
		calls := 0
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			if got, ok := r.Context().Deadline(); !ok || !got.Equal(deadline) {
				t.Fatal("operation deadline reset")
			}
			switch calls {
			case 1:
				return fixtureResponse(401, "{}"), nil
			case 2:
				time.Sleep(750 * time.Millisecond)
				return fixtureResponse(200, "{}"), nil
			default:
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
		}, netdisco.WithTenant("lab"), netdisco.WithAPIKey("test"), netdisco.WithTimeout(time.Second))
		_, err := c.Queue.Clear(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, netdisco.ErrWriteUnconfirmed) || calls != 3 || !time.Now().Equal(deadline) {
			t.Fatalf("deadline calls=%d error=%v", calls, err)
		}
	})
}

func TestDelegatedLoginDoesNotMarkUnsentWrite(t *testing.T) {
	t.Parallel()
	credentials := netdisco.WithCredentials("reader", "fixture")
	inner := transportClient(t, func(*http.Request) (*http.Response, error) {
		return nil, io.ErrUnexpectedEOF
	}, credentials)
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/login" {
			t.Error("business request dispatched after login failure")
		}
		_, err := inner.Auth.Login(r.Context())
		return nil, err
	}, credentials)
	err := c.Queue.Submit(t.Context(), []netdisco.JobSpec{{Action: "discover"}})
	if errors.Is(err, netdisco.ErrWriteUnconfirmed) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("wrong operation outcome: %v", err)
	}
	if _, ok := errors.AsType[*url.Error](err); !ok {
		t.Error("lost underlying transport error")
	}
}
