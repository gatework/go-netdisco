package netdisco_test

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

func TestParseDateRange(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"2024-02-29 to 2024-02-29", "2026-12-31 to 2027-01-01"} {
		dates := mustDates(t, text)
		if !dates.Valid() || dates.String() != text {
			t.Fatalf("range lost: %v", dates)
		}
	}
	for _, text := range []string{"", "2026-02-01 to 2026-01-30", "2026-02-29 to 2026-03-01", "2026-01-01", " 2026-01-01 to 2026-01-31", "0000-01-01 to 0001-01-01"} {
		if dates, err := netdisco.ParseDateRange(text); dates.Valid() || dates.String() != "" || !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("parsed %q: %v %v", text, dates, err)
		}
	}
}

func TestDateRangeText(t *testing.T) {
	t.Parallel()
	const oneDay = "2024-02-29 to 2024-02-29"
	var d netdisco.DateRange
	if _, err := d.MarshalText(); !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Fatal("zero date range encoded")
	}
	if err := d.UnmarshalText([]byte(oneDay)); err != nil {
		t.Fatal(err)
	}
	if err := d.UnmarshalText([]byte("invalid")); !errors.Is(err, netdisco.ErrInvalidArgument) {
		t.Fatal("accepted broken date")
	}
	if b, err := d.MarshalText(); err != nil || string(b) != oneDay {
		t.Fatalf("range was replaced: %s %v", b, err)
	}
}

func TestParseSubnet(t *testing.T) {
	t.Parallel()
	for input, want := range map[string]string{"192.0.2.17": "192.0.2.17/32", "192.0.2.17/24": "192.0.2.17/24", "2001:db8::1": "2001:db8::1/128", "2001:db8::/63": "2001:db8::/63"} {
		prefix, err := netdisco.ParseSubnet(input)
		if err != nil || prefix.String() != want {
			t.Fatalf("subnet %q: %v, %v", input, prefix, err)
		}
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			if got := r.URL.Query().Get("subnet"); got != prefix.Masked().String() {
				t.Fatalf("got %q, want %q", got, prefix.Masked())
			}
			return fixtureResponse(200, "[]"), nil
		})
		if _, err := c.Reports.SubnetUtilization(t.Context(), &netdisco.SubnetUtilizationOptions{Subnet: &prefix}); err != nil {
			t.Fatal(err)
		}
	}
	for _, input := range []string{"", "invalid", "fe80::1%en0", "192.0.2.1/33", "2001:db8::/129", "fe80::1%en0/64"} {
		if prefix, err := netdisco.ParseSubnet(input); prefix.IsValid() || !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("parsed %q: %v %v", input, prefix, err)
		}
	}
}

func TestIPInventoryScope(t *testing.T) {
	t.Parallel()
	const first = `{"ip":"192.0.2.1"}`
	prefix := netip.MustParsePrefix("192.0.2.0/24")
	for _, tc := range []struct {
		name, body string
		limit      *int
		want       error
	}{
		{"inside", `[{"ip":"192.0.2.1","mac":null},{"ip":"192.0.2.254"}]`, new(2), nil},
		{"wrong subnet", `[` + first + `,{"ip":"192.0.3.2"}]`, nil, netdisco.ErrIdentityMismatch},
		{"wrong family", `[{"ip":"2001:db8::1"}]`, nil, netdisco.ErrIdentityMismatch},
		{"missing", `[{}]`, nil, netdisco.ErrIdentityMismatch},
		{"duplicate", `[` + first + `,{"ip":"::ffff:192.0.2.1"}]`, nil, netdisco.ErrIdentityMismatch},
		{"too many", `[` + first + `,{"ip":"192.0.2.2"}]`, new(1), netdisco.ErrInvalidResponse},
		{"default limit", "[" + strings.Repeat(first+",", 256) + first + "]", nil, netdisco.ErrInvalidResponse},
		{"upstream cap", "[" + strings.Repeat(first+",", 8192) + first + "]", new(8193), netdisco.ErrInvalidResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, tc.body), nil })
			rows, err := c.Reports.IPInventory(t.Context(), &netdisco.IPInventoryOptions{Subnet: &prefix, Limit: tc.limit})
			if !errors.Is(err, tc.want) || (tc.want != nil) != (rows == nil) || errors.Is(tc.want, netdisco.ErrIdentityMismatch) != errors.Is(err, netdisco.ErrIdentityMismatch) {
				t.Errorf("rows=%d err=%v want=%v", len(rows), err, tc.want)
			}
		})
	}
}

func TestUnrepresentableReports(t *testing.T) {
	t.Parallel()
	c := transportClient(t, func(*http.Request) (*http.Response, error) {
		t.Error("request dispatched")
		return fixtureResponse(200, "[]"), nil
	}, netdisco.WithCredentials("test", "test"))
	_, a := c.Reports.IPInventory(t.Context(), &netdisco.IPInventoryOptions{Subnet: new(netip.MustParsePrefix("0.0.0.0/0"))})
	_, b := c.Reports.SSIDPorts(t.Context(), "false")
	_, d := c.Reports.IPInventory(t.Context(), &netdisco.IPInventoryOptions{DateRange: new(netdisco.DateRange)})
	_, e := c.Reports.SubnetUtilization(t.Context(), &netdisco.SubnetUtilizationOptions{Subnet: new(netip.Prefix)})
	for _, err := range []error{a, b, d, e} {
		if !errors.Is(err, netdisco.ErrInvalidArgument) {
			t.Errorf("accepted invalid filter: %v", err)
		}
	}
}

func TestSSIDReportShapes(t *testing.T) {
	t.Parallel()
	const summary = `{"ssid":"","broadcast":0,"count":"0"}`
	const detail = `{"ssid":"","broadcast":0,"ip":"192.0.2.1","bssid":"02:00:00:00:00:01","port":{"port":"Radio0"}}`
	for _, row := range []string{summary, detail, `{"count":-1}`, `{"count":null}`, `{}`, strings.Replace(detail, `"ssid":""`, `"ssid":"guest"`, 1), strings.Replace(detail, "Radio0", " ", 1), strings.Replace(detail, "02:00:00:00:00:01", "bad", 1), strings.Replace(detail, "192.0.2.1", "bad", 1)} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, "["+row+"]"), nil })
		counts, err := c.Reports.SSIDSummary(t.Context())
		if row == summary {
			if err != nil || len(counts) != 1 || counts[0].Count != 0 {
				t.Fatalf("summary: %+v %v", counts, err)
			}
		} else if !errors.Is(err, netdisco.ErrInvalidResponse) || counts != nil {
			t.Errorf("invalid summary %s accepted", row)
		}
		ports, err := c.Reports.SSIDPorts(t.Context(), "")
		if row == detail {
			if err != nil || len(ports) != 1 || *ports[0].SSID != "" {
				t.Fatalf("ports: %+v %v", ports, err)
			}
		} else if !errors.Is(err, netdisco.ErrInvalidResponse) || ports != nil {
			t.Errorf("invalid detail %s accepted", row)
		}
	}
}

func TestSubnetUtilizationScope(t *testing.T) {
	t.Parallel()
	const valid = `{"subnet":"2001:db8::/64","subnet_size":"18446744073709551616","active":0,"percent":0}`
	for _, extra := range []string{"2001:db8::/65", "2001:db8::/63", "2001:db8:1::/64", "2001:db8::1/64", "192.0.2.0/24", "2001:db8::/064", "2001:0db8::/64", "bad"} {
		c := transportClient(t, func(*http.Request) (*http.Response, error) {
			return fixtureResponse(200, "["+valid+`,{"subnet":"`+extra+`","subnet_size":"9223372036854775808","active":0,"percent":0}]`), nil
		})
		got, err := c.Reports.SubnetUtilization(t.Context(), &netdisco.SubnetUtilizationOptions{Subnet: new(netip.MustParsePrefix("2001:db8::1/64"))})
		if extra == "2001:db8::/65" {
			if len(got) != 2 || err != nil {
				t.Errorf("valid child prefix: %v", err)
			}
		} else if got != nil || !errors.Is(err, netdisco.ErrIdentityMismatch) {
			t.Errorf("subnet %q: %v, %v", extra, got, err)
		}
	}
}
