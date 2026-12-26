package netdisco_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

func FuzzNodeSearchResult(f *testing.F) {
	for _, seed := range []string{`[]`, `{"ips":[],"ports":[]}`, `{"macs":[{"ip":"192.0.2.1","active":"0"},{"nbname":null,"ip":null}]}`, `{"macs":null}`, `{"ips":[],"macs":[]}`, `{"macs":[{}]}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data string) {
		var r netdisco.NodeSearchResult
		if err := json.Unmarshal([]byte(data), &r); err != nil {
			if r.Kind() != netdisco.NodeSearchEmpty {
				t.Error("partial publication")
			}
			return
		}
		_, mac := r.ByMAC()
		rows, addr := r.ByAddress()
		if mac && addr || (mac || addr) == (r.Kind() == netdisco.NodeSearchEmpty) {
			t.Fatal("conflicting results")
		}
		if addr {
			for _, row := range rows.MACs {
				_, ip := row.IP()
				_, nb := row.NetBIOS()
				if ip == nb {
					t.Fatal("ambiguous address row")
				}
			}
		}
		canonicalRoundTrip(t, r)
	})
}

func FuzzJSONFields(f *testing.F) {
	for _, seed := range []string{`null`, `"null"`, `{}`, `{"id":9007199254740993,"a":null}`, `"{\"k\":false}"`, `[]`, `{"a":1,"a":2}`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data string) {
		fields := netdisco.JSONFields{"old": json.RawMessage("42")}
		if err := json.Unmarshal([]byte(data), &fields); err != nil {
			if string(fields["old"]) != "42" || len(fields) != 1 {
				t.Fatal("failed decode overwrote fields")
			}
			return
		}
		canonicalRoundTrip(t, fields)
	})
}

func canonicalRoundTrip[T any](t *testing.T, v T) {
	t.Helper()
	first, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var next T
	if err := json.Unmarshal(first, &next); err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(next)
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("non-idempotent JSON %s -> %s (%v)", first, again, err)
	}
}

func FuzzWireScalars(f *testing.F) {
	for _, seed := range []string{"0", "1", "-1", "true", "false", "null", "9223372036854775807", "9223372036854775808", "1.5", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if len(value) > 256 {
			t.Skip()
		}
		quoted, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		body := `[{"ip":"192.0.2.1","uptime":` + string(quoted) + `}]`
		c := transportClient(t, func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })
		opts := netdisco.DeviceSearchOptions{Q: "fixture"}
		want, parseErr := strconv.ParseInt(value, 10, 64)
		rows, err := c.Devices.Search(t.Context(), opts)
		if (err == nil) != (parseErr == nil) || (err == nil && (len(rows) != 1 || rows[0].Uptime == nil || *rows[0].Uptime != want)) {
			t.Fatalf("integer %q: %v", value, err)
		}
		body = `[{"ip":"192.0.2.1","is_pseudo":` + string(quoted) + `}]`
		rows, err = c.Devices.Search(t.Context(), opts)
		yes := value == "true" || value == "1"
		valid := yes || value == "false" || value == "0"
		if valid != (err == nil) || (valid && (len(rows) != 1 || rows[0].IsPseudo == nil || *rows[0].IsPseudo != yes)) {
			t.Fatalf("boolean %q: %v", value, err)
		}
	})
}

func FuzzPortPath(f *testing.F) {
	for _, seed := range []string{"Gi1/0/1", " ./?#%", ".", "..", "%2F", "无线/1", "", " \n"} {
		f.Add(seed)
	}
	ip := netip.MustParseAddr("2001:db8::1")
	f.Fuzz(func(t *testing.T, name string) {
		if len(name) > 1024 {
			t.Skip()
		}
		ref, err := netdisco.NewPortRef(ip, name)
		if err != nil {
			if strings.TrimSpace(name) != "" {
				t.Fatal(err)
			}
			return
		}
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			part, ok := strings.CutPrefix(r.URL.EscapedPath(), "/api/v1/object/device/2001:db8::1/port/")
			part, relation := strings.CutSuffix(part, "/nodes")
			decoded, err := url.PathUnescape(part)
			if !ok || !relation || err != nil || decoded != name || part == "." || part == ".." || strings.Contains(part, "/") || r.URL.RawQuery != "" || r.URL.Fragment != "" {
				t.Fatalf("name %q escaped as %q", name, r.URL)
			}
			return fixtureResponse(200, "[]"), nil
		})
		if _, err := c.Ports.Nodes(t.Context(), ref); err != nil {
			t.Fatal(err)
		}
	})
}

func FuzzReportRef(f *testing.F) {
	for _, seed := range []string{"a", "#2026", "%2F", "%252e%252e", "a/b", "a?b", "%zz", ""} {
		f.Add("site", seed)
	}
	f.Fuzz(func(t *testing.T, category, tag string) {
		if len(category)+len(tag) > 1024 {
			t.Skip()
		}
		ref := netdisco.ReportRef{Category: category, Tag: tag}
		calls := 0
		c := transportClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			want := "/api/v1/report/" + url.PathEscape(category) + "/" + url.PathEscape(tag)
			if r.URL.EscapedPath() != want || r.URL.RawQuery != "" || r.URL.Fragment != "" {
				t.Fatalf("report path %q, want %q", r.URL, want)
			}
			for _, v := range []string{category, tag} {
				for strings.Contains(v, "%") {
					decoded, err := url.PathUnescape(v)
					if err != nil {
						t.Fatal(err)
					}
					v = decoded
				}
				if v == "" || v == "." || v == ".." || strings.ContainsAny(v, "/\\") {
					t.Fatal("invalid segment sent")
				}
			}
			return fixtureResponse(200, "[]"), nil
		})
		_, err := c.Reports.Run[struct{}](t.Context(), ref, nil)
		if ref.Valid() != (err == nil) || (err == nil && calls != 1) || (err != nil && calls != 0) {
			t.Fatalf("calls=%d error=%v", calls, err)
		}
	})
}
