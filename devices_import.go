package netdisco

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// NodeImport is one forwarding-table entry. VLAN is always sent explicitly;
// Netdisco's worker defaults an omitted VLAN to zero, unlike its Swagger text.
type NodeImport struct {
	Port string `json:"port"`
	VLAN int    `json:"vlan"`
	MAC  string `json:"mac"`
}

// ARPImport is one ARP or IPv6 neighbor entry. DNS is optional.
type ARPImport struct {
	MAC string  `json:"mac"`
	IP  string  `json:"ip"`
	DNS *string `json:"dns,omitzero"`
}

// ImportNodes submits forwarding entries to the macsuck queue route. A nil
// error means the HTTP route responded successfully; its empty acknowledgment
// does not prove queue insertion or completed processing and contains no job ID.
func (s *Devices) ImportNodes(ctx context.Context, ip netip.Addr, entries []NodeImport) error {
	if err := validateDevice(ip); err != nil {
		return err
	}
	if len(entries) == 0 {
		return errors.New("netdisco: at least one node entry is required")
	}
	for i, entry := range entries {
		if strings.TrimSpace(entry.Port) == "" || strings.TrimSpace(entry.MAC) == "" {
			return fmt.Errorf("netdisco: node entry %d requires port and MAC", i)
		}
	}
	_, err := send[emptyAck](ctx, s.owner(), http.MethodPut, apiPath("object", "device", ip.String(), "nodes"), nil, entries)
	return err
}

// ImportARPs submits ARP entries to the arpnip queue route. The response cannot
// confirm queue insertion or completed processing and contains no job ID.
func (s *Devices) ImportARPs(ctx context.Context, ip netip.Addr, entries []ARPImport) error {
	if err := validateDevice(ip); err != nil {
		return err
	}
	if len(entries) == 0 {
		return errors.New("netdisco: at least one arp entry is required")
	}
	for i, entry := range entries {
		if strings.TrimSpace(entry.IP) == "" || strings.TrimSpace(entry.MAC) == "" {
			return fmt.Errorf("netdisco: arp entry %d requires ip and MAC", i)
		}
	}
	_, err := send[emptyAck](ctx, s.owner(), http.MethodPut, apiPath("object", "device", ip.String(), "arps"), nil, entries)
	return err
}
