package netdisco

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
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

func validateDateRange(value string) error {
	if value == "" {
		return nil
	}
	start, end, ok := strings.Cut(value, " to ")
	from, firstErr := time.Parse(time.DateOnly, start)
	to, lastErr := time.Parse(time.DateOnly, end)
	if !ok || firstErr != nil || lastErr != nil || from.After(to) {
		return invalidArgument("expected an ordered YYYY-MM-DD to YYYY-MM-DD range")
	}
	return nil
}

// A bare address is a single-host subnet. An omitted subnet keeps server defaults.
func validateSubnet(value string, ipv4Only bool) error {
	if value == "" {
		return nil
	}
	var addr netip.Addr
	if strings.Contains(value, "/") {
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return invalidArgument("invalid subnet prefix")
		}
		addr = prefix.Addr()
	} else {
		var err error
		addr, err = netip.ParseAddr(value)
		if err != nil || addr.Zone() != "" {
			return invalidArgument("invalid subnet address")
		}
	}
	if ipv4Only && !addr.Is4() {
		return invalidArgument("unused address inventory requires IPv4")
	}
	return nil
}
