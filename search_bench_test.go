package netdisco_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/gatework/go-netdisco"
)

const addressRow = `{"mac":"02:00:00:00:00:01","ip":"192.0.2.1","vrf":"default"}`

func BenchmarkNodeSearchDecode(b *testing.B) {
	for _, size := range []int{100, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			data := []byte(`{"macs":[` + strings.TrimSuffix(strings.Repeat(addressRow+",", size), ",") + `]}`)
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				var result netdisco.NodeSearchResult
				if err := json.Unmarshal(data, &result); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Measure public calls including URL construction, the bounded reader, and
// wire conversion. The transport serves a fresh body without a network hop.
func BenchmarkClient(b *testing.B) {
	const netbios = `{"mac":"02:00:00:00:00:02","ip":null,"nbname":"PC","active":"1"}`
	devices := make([]string, 100)
	for i := range devices {
		devices[i] = `{"ip":"192.0.2.` + strconv.Itoa(i+1) + `","name":"leaf","is_pseudo":"0","tags":["access"]}`
	}
	const report = `{"ip":"192.0.2.1","vlans":"42"}`
	array := func(row string, size int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(row+",", size), ",") + "]"
	}
	for _, tc := range []struct {
		name, body string
		call       func(*netdisco.Client) error
	}{
		{"MixedNodes10000", `{"macs":` + array(addressRow+","+netbios, 5000) + "}", func(c *netdisco.Client) error {
			_, err := c.Nodes.Search(b.Context(), netdisco.NodeSearchOptions{Q: "fixture"})
			return err
		}},
		{"DevicePage100", "[" + strings.Join(devices, ",") + "]", func(c *netdisco.Client) error {
			_, err := c.Devices.Search(b.Context(), netdisco.DeviceSearchOptions{
				Fields: []netdisco.DeviceField{netdisco.DeviceFieldName, netdisco.DeviceFieldTags, netdisco.DeviceFieldIsPseudo},
				Page:   &netdisco.PageOptions{Limit: 100},
			})
			return err
		}},
		{"DeviceProjection", "[]", func(c *netdisco.Client) error {
			_, err := c.Devices.Search(b.Context(), netdisco.DeviceSearchOptions{
				Q: "leaf", Fields: []netdisco.DeviceField{netdisco.DeviceFieldName, netdisco.DeviceFieldTags, netdisco.DeviceFieldModel},
			})
			return err
		}},
		{"VLANReport10000", array(report, 10000), func(c *netdisco.Client) error {
			_, err := c.Reports.DeviceVLANCount(b.Context())
			return err
		}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			client, err := netdisco.New("https://example.test", netdisco.WithHTTPClient(&http.Client{Transport: transport}))
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(client.CloseIdleConnections)
			b.ReportAllocs()
			b.SetBytes(int64(len(tc.body)))
			for b.Loop() {
				if err := tc.call(client); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
