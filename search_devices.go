package netdisco

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"iter"
	"math"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// PageOptions is device-search pagination. Limit must be positive; Offset can
// be zero. Other search and report endpoints do not share this contract.
type PageOptions struct {
	Limit  int
	Offset int
}

// DeviceField is a canonical selectable device column. IP is automatically
// included for explicit projections because upstream needs it to collapse rows.
type DeviceField string

// Selectable columns accepted by device search.
const (
	DeviceFieldAll          DeviceField = "all"
	DeviceFieldIP           DeviceField = "ip"
	DeviceFieldCreation     DeviceField = "creation"
	DeviceFieldDNS          DeviceField = "dns"
	DeviceFieldDescription  DeviceField = "description"
	DeviceFieldUptime       DeviceField = "uptime"
	DeviceFieldContact      DeviceField = "contact"
	DeviceFieldName         DeviceField = "name"
	DeviceFieldLocation     DeviceField = "location"
	DeviceFieldLayers       DeviceField = "layers"
	DeviceFieldNumPorts     DeviceField = "num_ports"
	DeviceFieldMAC          DeviceField = "mac"
	DeviceFieldSerial       DeviceField = "serial"
	DeviceFieldChassisID    DeviceField = "chassis_id"
	DeviceFieldModel        DeviceField = "model"
	DeviceFieldPS1Type      DeviceField = "ps1_type"
	DeviceFieldPS2Type      DeviceField = "ps2_type"
	DeviceFieldPS1Status    DeviceField = "ps1_status"
	DeviceFieldPS2Status    DeviceField = "ps2_status"
	DeviceFieldFan          DeviceField = "fan"
	DeviceFieldSlots        DeviceField = "slots"
	DeviceFieldVendor       DeviceField = "vendor"
	DeviceFieldOS           DeviceField = "os"
	DeviceFieldOSVersion    DeviceField = "os_ver"
	DeviceFieldLog          DeviceField = "log"
	DeviceFieldSNMPVersion  DeviceField = "snmp_ver"
	DeviceFieldSNMPClass    DeviceField = "snmp_class"
	DeviceFieldSNMPEngineID DeviceField = "snmp_engineid"
	DeviceFieldVTPDomain    DeviceField = "vtp_domain"
	DeviceFieldVTPMode      DeviceField = "vtp_mode"
	DeviceFieldLastDiscover DeviceField = "last_discover"
	DeviceFieldLastMACSuck  DeviceField = "last_macsuck"
	DeviceFieldLastARPNip   DeviceField = "last_arpnip"
	DeviceFieldIsPseudo     DeviceField = "is_pseudo"
	DeviceFieldPAEIsEnabled DeviceField = "pae_is_enabled"
	DeviceFieldCustomFields DeviceField = "custom_fields"
	DeviceFieldTags         DeviceField = "tags"
	DeviceFieldAuthTag      DeviceField = "device_auth_tag"
)

func deviceTableFields() []DeviceField {
	return []DeviceField{
		DeviceFieldIP, DeviceFieldCreation, DeviceFieldDNS, DeviceFieldDescription,
		DeviceFieldUptime, DeviceFieldContact, DeviceFieldName, DeviceFieldLocation,
		DeviceFieldLayers, DeviceFieldNumPorts, DeviceFieldMAC, DeviceFieldSerial,
		DeviceFieldChassisID, DeviceFieldModel, DeviceFieldPS1Type, DeviceFieldPS2Type,
		DeviceFieldPS1Status, DeviceFieldPS2Status, DeviceFieldFan, DeviceFieldSlots,
		DeviceFieldVendor, DeviceFieldOS, DeviceFieldOSVersion, DeviceFieldLog,
		DeviceFieldSNMPVersion, DeviceFieldSNMPClass, DeviceFieldSNMPEngineID,
		DeviceFieldVTPDomain, DeviceFieldVTPMode, DeviceFieldLastDiscover,
		DeviceFieldLastMACSuck, DeviceFieldLastARPNip, DeviceFieldIsPseudo,
		DeviceFieldPAEIsEnabled, DeviceFieldCustomFields, DeviceFieldTags,
	}
}

// DeviceSearchOptions chooses fuzzy search, field filters, projection and paging.
// Use either Q or field filters. Combining IP with other filters requires
// MatchAll set to true. Repeated exact filters are preserved. A single "0"
// is not a representable filter. IP accepts an unscoped address or prefix.
// MAC requires a nonzero 48-bit address. Layers are numbered 1 through 7.
// SeeAllColumns is the deprecated upstream flag; prefer Fields: {DeviceFieldAll}.
type DeviceSearchOptions struct {
	Q             string
	Name          string
	Location      string
	DNS           string
	IP            string
	Description   string
	MAC           string
	Models        []string
	OS            []string
	OSVersions    []string
	Vendors       []string
	Layers        []string
	MatchAll      *bool
	Fields        []DeviceField
	SeeAllColumns *bool
	Page          *PageOptions
}

// DeviceSearchResult is a projected Device with search-only computed columns.
// Columns outside the projection remain nil (or empty collections); timestamps
// and formatted ages retain the exact server text.
type DeviceSearchResult struct {
	Device
	NumPorts          *int64   `json:"num_ports"`
	DeviceAuthTag     *string  `json:"device_auth_tag"`
	ModuleSerials     []string `json:"module_serials"`
	UptimeAge         *string  `json:"uptime_age"`
	FirstSeenStamp    *string  `json:"first_seen_stamp"`
	LastDiscoverStamp *string  `json:"last_discover_stamp"`
	LastMACSuckStamp  *string  `json:"last_macsuck_stamp"`
	LastARPNipStamp   *string  `json:"last_arpnip_stamp"`
	SinceFirstSeen    *float64 `json:"since_first_seen"`
	SinceLastDiscover *float64 `json:"since_last_discover"`
	SinceLastMACSuck  *float64 `json:"since_last_macsuck"`
	SinceLastARPNip   *float64 `json:"since_last_arpnip"`
}

// String returns the server spelling of the value.
func (f DeviceField) String() string { return string(f) }

// Valid reports whether the field is selectable in device search.
func (f DeviceField) Valid() bool {
	return f == DeviceFieldAll || f == DeviceFieldAuthTag || slices.Contains(deviceTableFields(), f)
}

func deviceProjection(fields []DeviceField) (string, error) {
	if len(fields) == 0 {
		return "", nil
	}
	for _, field := range fields {
		if !field.Valid() {
			return "", fmt.Errorf("%w: unsupported device field %q", ErrInvalidArgument, field)
		}
	}
	if len(fields) == 1 && fields[0] == DeviceFieldAll {
		return "all", nil
	}
	selected := make([]string, 1, len(fields)+1)
	selected[0] = "ip"
	seen := map[DeviceField]bool{DeviceFieldIP: true}
	add := func(field DeviceField) {
		if !seen[field] {
			selected = append(selected, string(field))
			seen[field] = true
		}
	}
	for _, field := range fields {
		if field == DeviceFieldAll {
			for _, tableField := range deviceTableFields() {
				add(tableField)
			}
		} else {
			add(field)
		}
	}
	return strings.Join(selected, ","), nil
}

// The Perl handler drops a scalar "0" and discards unparseable MACs.
// With limit and offset it can then fall back to listing every device.
// Repeated exact selections are arrays, so "0" remains meaningful in them.
func validateDeviceFilters(query url.Values) error {
	for key, values := range query {
		if len(values) != 1 {
			continue
		}
		value := values[0]
		if key == "q" {
			value = strings.TrimSpace(value)
		}
		if strings.TrimSpace(value) == "" || value == "0" || value == "false" {
			return invalidArgument("device search filter would be dropped by the server")
		}
	}
	if mac := query.Get("mac"); mac != "" && searchMAC(mac) == "" {
		return invalidArgument("device search requires a nonzero 48-bit MAC")
	}
	for _, value := range query["layers"] {
		layer, err := strconv.ParseUint(value, 10, 8)
		if err != nil || layer < 1 || layer > 7 {
			return invalidArgument("device search layer must be in 1..7")
		}
	}
	if ip := query.Get("ip"); ip != "" {
		_, err := ParseSubnet(ip)
		return err
	}
	return nil
}

func searchMAC(value string) string {
	var mac net.HardwareAddr
	var err error
	if len(value) == 12 {
		mac, err = hex.DecodeString(value)
	} else {
		mac, err = net.ParseMAC(value)
	}
	if err != nil || len(mac) != 6 {
		return ""
	}
	canonical := mac.String()
	if canonical == "00:00:00:00:00:00" {
		return ""
	}
	return canonical
}

func (opts DeviceSearchOptions) query() (url.Values, error) {
	query := make(url.Values)
	setString(query, "name", opts.Name)
	setString(query, "location", opts.Location)
	setString(query, "dns", opts.DNS)
	setString(query, "ip", opts.IP)
	setString(query, "description", opts.Description)
	setString(query, "mac", opts.MAC)
	for key, values := range map[string][]string{
		"model": opts.Models, "os": opts.OS, "os_ver": opts.OSVersions,
		"vendor": opts.Vendors, "layers": opts.Layers,
	} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return nil, invalidArgument("blank device filter")
			}
			query.Add(key, value)
		}
	}
	if opts.Q != "" && len(query) != 0 {
		return nil, invalidArgument("q cannot be combined with device filters")
	}
	if opts.IP != "" && len(query) > 1 && (opts.MatchAll == nil || !*opts.MatchAll) {
		return nil, invalidArgument("IP with other device filters requires matchall=true")
	}
	setString(query, "q", opts.Q)
	if err := validateDeviceFilters(query); err != nil {
		return nil, err
	}
	if len(query) == 0 && opts.Page == nil {
		return nil, invalidArgument("device search requires a query, filter, or page")
	}
	setBool(query, "matchall", opts.MatchAll)
	setBool(query, "seeallcolumns", opts.SeeAllColumns)
	projection, err := deviceProjection(opts.Fields)
	if err != nil {
		return nil, err
	}
	setString(query, "fields", projection)
	if opts.Page != nil {
		if opts.Page.Limit <= 0 || opts.Page.Offset < 0 {
			return nil, invalidArgument("device page requires a positive limit and nonnegative offset")
		}
		query.Set("limit", strconv.Itoa(opts.Page.Limit))
		query.Set("offset", strconv.Itoa(opts.Page.Offset))
	}
	return query, nil
}

// Search returns a single device result page or an unpaged filtered search.
// There is no total count or cursor in Netdisco's response.
func (s *Devices) Search(ctx context.Context, opts DeviceSearchOptions) ([]DeviceSearchResult, error) {
	query, err := opts.query()
	if err != nil {
		return nil, err
	}
	var limit int
	if opts.Page != nil {
		limit = opts.Page.Limit
	}
	return s.searchPage(ctx, query, limit, make(map[netip.Addr]struct{}))
}

// The IP filter also matches aliases and prefixes. Every result must identify
// a device, but its canonical IP need not equal the requested address.
func (s *Devices) searchPage(ctx context.Context, query url.Values, limit int, seen map[netip.Addr]struct{}) ([]DeviceSearchResult, error) {
	rows, err := get[[]DeviceSearchResult](ctx, s.owner(), apiPath("search", "device"), query)
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(rows) > limit {
		return nil, invalidResponse("device search exceeded the requested page size")
	}
	for i := range rows {
		ip, parseErr := netip.ParseAddr(rows[i].IP)
		if parseErr != nil || ip.Zone() != "" || rows[i].MAC != nil && !validMAC(*rows[i].MAC) {
			return nil, ErrIdentityMismatch
		}
		ip = ip.Unmap()
		if _, exists := seen[ip]; exists {
			return nil, ErrIdentityMismatch
		}
		seen[ip] = struct{}{}
	}
	return rows, nil
}

// All lazily visits device search pages, defaulting to 100 records per request.
// Filters are captured when All is called. It makes no request until iteration
// starts. Each page is validated before yielding its first row. Iteration stops
// when the consumer breaks, the context ends, or a short page arrives. Offset-based
// pagination is not a snapshot: concurrent server inventory changes may shift it.
func (s *Devices) All(ctx context.Context, opts DeviceSearchOptions) iter.Seq2[DeviceSearchResult, error] {
	page := PageOptions{Limit: 100}
	if opts.Page != nil {
		page = *opts.Page
	}
	opts.Page = &page
	baseQuery, queryErr := opts.query()
	return func(yield func(DeviceSearchResult, error) bool) {
		if ctx == nil {
			yield(DeviceSearchResult{}, invalidArgument("context is required"))
			return
		}
		if queryErr != nil {
			yield(DeviceSearchResult{}, queryErr)
			return
		}
		seen := make(map[netip.Addr]struct{})
		current := page
		query := baseQuery.Clone()
		for {
			if err := ctx.Err(); err != nil {
				yield(DeviceSearchResult{}, err)
				return
			}
			query.Set("offset", strconv.Itoa(current.Offset))
			rows, err := s.searchPage(ctx, query, current.Limit, seen)
			if err != nil {
				yield(DeviceSearchResult{}, err)
				return
			}
			for _, row := range rows {
				if err := ctx.Err(); err != nil {
					yield(DeviceSearchResult{}, err)
					return
				}
				if !yield(row, nil) {
					return
				}
			}
			if len(rows) < current.Limit {
				return
			}
			if current.Offset > math.MaxInt-len(rows) {
				yield(DeviceSearchResult{}, errors.New("netdisco: device pagination offset overflow"))
				return
			}
			current.Offset += len(rows)
		}
	}
}
