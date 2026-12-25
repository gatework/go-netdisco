package netdisco_test

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync"
	"testing"

	netdisco "github.com/gatework/go-netdisco"
)

func TestDeletionRequiresCount(t *testing.T) {
	for _, body := range []string{`{}`, `{"deleted":null}`, `{"deleted":-1}`, `{"deleted":"-1"}`, `{"deleted":0}`, `{"deleted":"2"}`} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
			defer server.Close()
			c := newClient(t, server.URL)
			for _, call := range []func() (int64, error){func() (int64, error) { return c.Queue.Clear(t.Context()) }, func() (int64, error) {
				return c.Devices.ClearJobs(t.Context(), netip.MustParseAddr("192.0.2.1"))
			}} {
				n, err := call()
				invalid := body != `{"deleted":0}` && body != `{"deleted":"2"}`
				if (err != nil) != invalid || errors.Is(err, netdisco.ErrWriteUnconfirmed) != invalid {
					t.Fatalf("count %d error %v", n, err)
				}
				if body == `{"deleted":"2"}` && n != 2 {
					t.Fatalf("count %d", n)
				}
			}
		})
	}
}

func TestDeviceIteratorSnapshotsQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("vendor") != "original" || q.Get("matchall") != "false" {
			t.Errorf("query changed: %v", q)
		}
		if q.Get("offset") == "0" {
			fmt.Fprint(w, `[{"ip":"192.0.2.1"}]`)
		} else {
			fmt.Fprint(w, `[]`)
		}
	}))
	defer server.Close()
	c := newClient(t, server.URL)
	match := false
	opts := netdisco.DeviceSearchOptions{Vendors: []string{"original"}, MatchAll: &match, Page: &netdisco.PageOptions{Limit: 1}}
	seq := c.Devices.All(t.Context(), opts)
	opts.Vendors[0] = "changed"
	match = true
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			count := 0
			for _, err := range seq {
				if err != nil {
					t.Error(err)
					return
				}
				count++
			}
			if count != 1 {
				t.Errorf("rows %d", count)
			}
		})
	}
	group.Wait()
}

func TestDeviceIteratorOffsetOverflow(t *testing.T) {
	t.Parallel()
	calls := 0
	c := transportClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if calls != 1 || r.URL.Query().Get("offset") != strconv.Itoa(math.MaxInt) {
			t.Fatal("wrapped offset")
		}
		return fixtureResponse(200, `[{"ip":"192.0.2.5"}]`), nil
	})
	opts := netdisco.DeviceSearchOptions{Page: &netdisco.PageOptions{Offset: math.MaxInt, Limit: 1}}
	rows, failures := 0, 0
	for _, err := range c.Devices.All(t.Context(), opts) {
		if err != nil {
			failures++
		} else {
			rows++
		}
	}
	if calls != 1 || rows != 1 || failures != 1 {
		t.Fatalf("calls=%d rows=%d failures=%d", calls, rows, failures)
	}
}
