package netdisco

import (
	"context"
	"errors"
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
		return PortRef{}, errors.New("netdisco: port name is required")
	}
	return PortRef{device: device, name: name}, nil
}

// Device returns the canonical device address.
func (ref PortRef) Device() netip.Addr { return ref.device }

// Name returns the original port name.
func (ref PortRef) Name() string { return ref.name }

func validateDevice(ip netip.Addr) error {
	if !ip.IsValid() || ip.Zone() != "" {
		return errors.New("netdisco: unscoped device IP is required")
	}
	return nil
}

func deviceObject[T any](ctx context.Context, c *Client, ip netip.Addr, relation string) (T, error) {
	if err := validateDevice(ip); err != nil {
		var zero T
		return zero, err
	}
	parts := []string{"object", "device", ip.String()}
	if relation != "" {
		parts = append(parts, relation)
	}
	return readObject[T](ctx, c, apiPath(parts...))
}

func portObject[T any](ctx context.Context, c *Client, ref PortRef, relation string) (T, error) {
	if !ref.device.IsValid() {
		var zero T
		return zero, errors.New("netdisco: invalid port reference")
	}
	parts := []string{"object", "device", ref.device.String(), "port", ref.name}
	if relation != "" {
		parts = append(parts, relation)
	}
	return readObject[T](ctx, c, apiPath(parts...))
}

// Singular relations have identifying columns, even for sparse rows. Lists
// may legitimately be empty. A joined neighbor or master has its own identity.
func readObject[T any](ctx context.Context, c *Client, path string) (T, error) {
	result, err := get[T](ctx, c, path, nil)
	if err != nil {
		return result, err
	}
	if !hasIdentity(&result) {
		var zero T
		return zero, errors.New("netdisco: object response missing identity")
	}
	return result, nil
}

func hasIdentity(row any) bool {
	switch obj := row.(type) {
	case *Device:
		return obj.IP != ""
	case *DevicePort:
		return obj.IP != "" && obj.Port != ""
	case *DevicePortPower:
		return obj.IP != "" && obj.Port != ""
	case *DevicePortProperties:
		return obj.IP != "" && obj.Port != ""
	case *DevicePortWireless:
		return obj.IP != "" && obj.Port != ""
	case *LastNode:
		return obj.MAC != ""
	default:
		return true
	}
}
