package netdisco

import (
	"context"
	"net/netip"
	"strings"
)

// Devices provides device inventory, discovery imports, and device search.
type Devices struct{ client *Client }

func (s *Devices) owner() *Client {
	if s == nil {
		return nil
	}
	return s.client
}

// Ports provides individual device ports, their relations, and port search.
type Ports struct{ client *Client }

func (s *Ports) owner() *Client {
	if s == nil {
		return nil
	}
	return s.client
}

// Nodes provides node sightings and node search.
type Nodes struct{ client *Client }

func (s *Nodes) owner() *Client {
	if s == nil {
		return nil
	}
	return s.client
}

// VLANs provides VLAN search across carrying devices.
type VLANs struct{ client *Client }

func (s *VLANs) owner() *Client {
	if s == nil {
		return nil
	}
	return s.client
}

// PortRef identifies a port on a specific device. Use NewPortRef to construct
// one. The zero value is invalid and is rejected before network I/O.
type PortRef struct {
	device netip.Addr
	name   string
}

// NewPortRef pairs an unscoped device address with the original, unescaped
// port name. Slashes and leading or trailing spaces in a name are preserved.
func NewPortRef(device netip.Addr, name string) (PortRef, error) {
	if err := validateDevice(device); err != nil {
		return PortRef{}, err
	}
	if strings.TrimSpace(name) == "" {
		return PortRef{}, invalidArgument("port name is required")
	}
	return PortRef{device: device.Unmap(), name: name}, nil
}

// Device returns the canonical device address.
func (ref PortRef) Device() netip.Addr { return ref.device }

// Name returns the original port name.
func (ref PortRef) Name() string { return ref.name }

func validateDevice(ip netip.Addr) error {
	if !ip.IsValid() || ip.Zone() != "" {
		return invalidArgument("unscoped device IP is required")
	}
	return nil
}

func devicePath(ip netip.Addr, relation string) string {
	if relation == "" {
		return apiPath("object", "device", ip.Unmap().String())
	}
	return apiPath("object", "device", ip.Unmap().String(), relation)
}

func deviceObject[T any](ctx context.Context, c *Client, ip netip.Addr, relation string) (T, error) {
	if err := validateDevice(ip); err != nil {
		var zero T
		return zero, err
	}
	return get[T](ctx, c, devicePath(ip, relation), nil)
}

func portObject[T any](ctx context.Context, c *Client, ref PortRef, relation string) (T, error) {
	if !ref.device.IsValid() {
		var zero T
		return zero, invalidArgument("invalid port reference")
	}
	parts := []string{"object", "device", ref.device.String(), "port", ref.name}
	if relation != "" {
		parts = append(parts, relation)
	}
	return get[T](ctx, c, apiPath(parts...), nil)
}

func validDeviceIP(value string) bool {
	ip, err := netip.ParseAddr(value)
	return err == nil && ip.Zone() == ""
}

func sameDevice(ip netip.Addr, value string) bool {
	actual, err := netip.ParseAddr(value)
	return err == nil && actual.Zone() == "" && actual.Unmap() == ip.Unmap()
}

func (ref PortRef) matches(ip, port string) bool {
	return sameDevice(ref.device, ip) && port == ref.name
}

// Decode the complete relation before returning any rows. Identifiers are
// checked against the path, including each row of a scoped collection.
func deviceRows[T any](ctx context.Context, c *Client, ip netip.Addr, relation string, matches func(*T) bool) ([]T, error) {
	rows, err := deviceObject[[]T](ctx, c, ip, relation)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if !matches(&rows[i]) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows, nil
}

func portRows[T any](ctx context.Context, c *Client, ref PortRef, relation string, matches func(*T, PortRef) bool) ([]T, error) {
	rows, err := portObject[[]T](ctx, c, ref, relation)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if !matches(&rows[i], ref) {
			return nil, ErrIdentityMismatch
		}
	}
	return rows, nil
}
