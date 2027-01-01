package netdisco

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode"
)

var (
	// ErrInvalidArgument reports a local validation failure before transmission.
	ErrInvalidArgument = errors.New("netdisco: invalid argument")
	// ErrInvalidResponse reports a successful HTTP response that violates the wire contract.
	ErrInvalidResponse = errors.New("netdisco: invalid response")
	// ErrIdentityMismatch means an object was missing its identity or belonged
	// to a different resource. It also matches ErrInvalidResponse.
	ErrIdentityMismatch error = identityMismatchError{}
)

// IdentityMismatch lets consumers supporting older SDKs recognize the
// condition with errors.As while they migrate to the sentinel.
type identityMismatchError struct{}

func (identityMismatchError) Error() string          { return "netdisco: resource identity mismatch" }
func (identityMismatchError) Unwrap() error          { return ErrInvalidResponse }
func (identityMismatchError) IdentityMismatch() bool { return true }

func invalidArgument(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidArgument, reason)
}

func invalidResponse(reason string) error {
	return fmt.Errorf("%w: %s", ErrInvalidResponse, reason)
}

func validVLAN(vlan int) bool { return vlan >= 0 && vlan <= 4095 }

// DateRange is an inclusive pair of calendar dates without a time zone.
// Construct one with ParseDateRange. The zero value is invalid.
type DateRange struct{ text string }

// ParseDateRange parses "YYYY-MM-DD to YYYY-MM-DD", including a single day.
func ParseDateRange(value string) (DateRange, error) {
	start, end, ok := strings.Cut(value, " to ")
	from, firstErr := time.Parse(time.DateOnly, start)
	to, lastErr := time.Parse(time.DateOnly, end)
	if !ok || firstErr != nil || lastErr != nil || from.Year() == 0 || from.After(to) {
		return DateRange{}, invalidArgument("expected an ordered YYYY-MM-DD to YYYY-MM-DD range")
	}
	return DateRange{text: value}, nil
}

// Valid reports whether both calendar dates were parsed successfully.
func (d DateRange) Valid() bool { return d.text != "" }

// String returns Netdisco's date pair or the empty string for the zero value.
func (d DateRange) String() string { return d.text }

// MarshalText encodes a valid range using the API's calendar format.
func (d DateRange) MarshalText() ([]byte, error) {
	if !d.Valid() {
		return nil, invalidArgument("invalid date range")
	}
	return []byte(d.text), nil
}

// UnmarshalText replaces d only after both dates have been validated.
func (d *DateRange) UnmarshalText(text []byte) error {
	dates, err := ParseDateRange(string(text))
	if err != nil {
		return err
	}
	*d = dates
	return nil
}

func setDateRange(q url.Values, dates *DateRange) error {
	if dates != nil {
		if !dates.Valid() {
			return invalidArgument("invalid date range")
		}
		q.Set("daterange", dates.String())
	}
	return nil
}

// ParseSubnet accepts a CIDR prefix or a bare, unscoped host address.
// Bare addresses receive /32 or /128. Prefixes retain their address bits.
func ParseSubnet(value string) (netip.Prefix, error) {
	if strings.Contains(value, "/") {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return netip.Prefix{}, invalidArgument("invalid subnet prefix")
		}
		return prefix, nil
	}
	addr, err := netip.ParseAddr(value)
	if err != nil || addr.Zone() != "" {
		return netip.Prefix{}, invalidArgument("invalid subnet address")
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func validateSearchTerm(q string) error {
	switch strings.TrimSpace(q) {
	case "", "0", "false":
		return invalidArgument("search term would be dropped by the server")
	}
	return nil
}

// The node and VLAN plugins require a word character even in wildcard mode.
func validateNameSearch(q string) error {
	if err := validateSearchTerm(q); err != nil {
		return err
	}
	if !strings.ContainsFunc(q, func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) }) {
		return invalidArgument("search term requires a word character")
	}
	return nil
}
