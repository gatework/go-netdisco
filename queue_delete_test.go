package netdisco_test

import (
	"errors"
	"net/http"
	"net/netip"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestDeletionScope(t *testing.T) {
	t.Parallel()
	ip := netip.MustParseAddr("192.0.2.1")
	ctx := t.Context()
	for _, tc := range []struct {
		name string
		call func(*netdisco.Client) (int64, error)
		want string
	}{
		{"empty", func(c *netdisco.Client) (int64, error) {
			return c.Queue.Delete(ctx, netdisco.JobDeleteOptions{AllowBroaderSkiplist: true})
		}, ""},
		{"device empty", func(c *netdisco.Client) (int64, error) {
			return c.Devices.DeleteJobs(ctx, ip, netdisco.DeviceJobDeleteOptions{})
		}, ""},
		{"port", func(c *netdisco.Client) (int64, error) {
			return c.Queue.Delete(ctx, netdisco.JobDeleteOptions{Port: "Ethernet1"})
		}, ""},
		{"user", func(c *netdisco.Client) (int64, error) {
			return c.Queue.Delete(ctx, netdisco.JobDeleteOptions{Device: ip.String(), Username: "u"})
		}, ""},
		{"user ip", func(c *netdisco.Client) (int64, error) {
			return c.Queue.Delete(ctx, netdisco.JobDeleteOptions{UserIP: ip.String()})
		}, ""},
		{"status with action", func(c *netdisco.Client) (int64, error) {
			return c.Devices.DeleteJobs(ctx, ip, netdisco.DeviceJobDeleteOptions{Action: "discover", Status: "done"})
		}, ""},
		{"ignored port", func(c *netdisco.Client) (int64, error) {
			return c.Queue.Delete(ctx, netdisco.JobDeleteOptions{Port: "0", AllowBroaderSkiplist: true})
		}, ""},
		{"acknowledged", func(c *netdisco.Client) (int64, error) {
			return c.Queue.Delete(ctx, netdisco.JobDeleteOptions{Status: "done", AllowBroaderSkiplist: true})
		}, "/api/v1/queue/jobs?status=done"},
		{"backend", func(c *netdisco.Client) (int64, error) {
			return c.Devices.DeleteJobs(ctx, ip, netdisco.DeviceJobDeleteOptions{Backend: "a"})
		}, "/api/v1/object/device/192.0.2.1/jobs?backend=a"},
		{"clear", func(c *netdisco.Client) (int64, error) { return c.Queue.Clear(ctx) }, "/api/v1/queue/jobs"},
		{"clear device", func(c *netdisco.Client) (int64, error) { return c.Devices.ClearJobs(ctx, ip) }, "/api/v1/object/device/192.0.2.1/jobs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls int
			c := transportClient(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != http.MethodDelete || r.URL.RequestURI() != tc.want {
					t.Errorf("unexpected delete %v", r.URL)
				}
				return fixtureResponse(200, `{"deleted":"3"}`), nil
			})
			n, err := tc.call(c)
			if tc.want == "" {
				if err == nil || errors.Is(err, netdisco.ErrWriteUnconfirmed) || calls != 0 || n != 0 {
					t.Errorf("unsafe call: %d %v %d", calls, err, n)
				}
			} else if err != nil || calls != 1 || n != 3 {
				t.Errorf("count=%d calls=%d err=%v", n, calls, err)
			}
		})
	}
}
