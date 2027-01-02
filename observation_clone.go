package netdisco

import (
	"bytes"
	"maps"
	"slices"
)

// The first result owns the decoded data. Detach mutable fields only when
// sharing a device or repeating a port. The full-model copy test exercises
// every field, including optional relations and nested custom values.
func (o PortObservation) clone() PortObservation {
	o.Device = o.Device.clone()
	o.Port = o.Port.clone()
	if o.Neighbor != nil {
		o.Neighbor = new(o.Neighbor.clone())
	}
	if o.AggregateMaster != nil {
		o.AggregateMaster = new(o.AggregateMaster.clone())
	}
	if o.Properties != nil {
		o.Properties = new(o.Properties.clone())
	}
	o.VLANs = slices.Clone(o.VLANs)
	for i := range o.VLANs {
		v := &o.VLANs[i]
		detach(&v.Creation, &v.LastDiscover, &v.VLANType)
	}
	o.Nodes = slices.Clone(o.Nodes)
	for i := range o.Nodes {
		o.Nodes[i] = o.Nodes[i].clone()
	}
	return o
}

func (d Device) clone() Device {
	detach(&d.Creation, &d.DNS, &d.Description, &d.Contact, &d.Name, &d.Location,
		&d.Layers, &d.MAC, &d.Serial, &d.ChassisID, &d.Model, &d.PS1Type, &d.PS2Type,
		&d.PS1Status, &d.PS2Status, &d.Fan, &d.Vendor, &d.OS, &d.OSVersion, &d.Log,
		&d.SNMPClass, &d.SNMPEngineID, &d.VTPDomain, &d.VTPMode, &d.LastDiscover,
		&d.LastMACSuck, &d.LastARPNip)
	detach(&d.Uptime, &d.Slots, &d.SNMPVersion)
	detach(&d.IsPseudo, &d.PAEIsEnabled)
	d.CustomFields = cloneFields(d.CustomFields)
	d.Tags = slices.Clone(d.Tags)
	if d.PoE != nil {
		p := new(*d.PoE)
		detach(&p.CapablePorts, &p.PoweredPorts, &p.DisabledPorts, &p.ErroredPorts)
		detach(&p.PowerCommitted, &p.PowerDelivering)
		d.PoE = p
	}
	return d
}

func (p DevicePort) clone() DevicePort {
	detach(&p.Creation, &p.FirstSeen, &p.Description, &p.Up, &p.UpAdmin, &p.Type,
		&p.Duplex, &p.DuplexAdmin, &p.Speed, &p.SpeedAdmin, &p.Name, &p.MAC, &p.STP,
		&p.RemoteIP, &p.RemotePort, &p.RemoteType, &p.RemoteID, &p.SlaveOf, &p.VLAN)
	detach(&p.MTU, &p.PVID, &p.LastChange)
	detach(&p.IsUplink)
	p.CustomFields = cloneFields(p.CustomFields)
	p.Tags = slices.Clone(p.Tags)
	return p
}

func (p DevicePortProperties) clone() DevicePortProperties {
	detach(&p.ErrorDisableCause, &p.RemoteVendor, &p.RemoteModel, &p.RemoteOSVersion,
		&p.RemoteSerial, &p.RemoteDNS, &p.PAEAuthConfigState, &p.PAEPortControl,
		&p.PAEPortStatus, &p.PAESessionUser, &p.PAESessionMAB, &p.PAELastEAPOLSource)
	detach(&p.RemoteIsDiscoverable, &p.RemoteIsWAP, &p.RemoteIsPhone, &p.FastStart,
		&p.PAEIsAuthenticator, &p.PAEIsSupplicant)
	detach(&p.RawSpeed, &p.IfIndex)
	return p
}

func (n NodePortContext) clone() NodePortContext {
	detach(&n.PortIsUplink, &n.PortIsMaster, &n.PortRemoteIsWAP, &n.PortRemoteIsPhone, &n.NeighborIsDevice)
	detach(&n.PortRemoteIP, &n.PortSlaveOf, &n.LAGRemoteIP)
	detach(&n.PortMACCount)
	return n
}

func (n Node) clone() Node {
	n.NodePortContext = n.NodePortContext.clone()
	detach(&n.Active)
	detach(&n.TimeFirst, &n.TimeRecent, &n.TimeLast)
	n.IPs = slices.Clone(n.IPs)
	for i := range n.IPs {
		ip := &n.IPs[i]
		detach(&ip.DNS, &ip.TimeFirst, &ip.TimeLast, &ip.VRF)
		detach(&ip.Active)
		ip.SeenOnRouterFirst = cloneFields(ip.SeenOnRouterFirst)
		ip.SeenOnRouterLast = cloneFields(ip.SeenOnRouterLast)
	}
	n.Wireless = slices.Clone(n.Wireless)
	for i := range n.Wireless {
		w := &n.Wireless[i]
		detach(&w.Uptime, &w.MaxRate, &w.TXRate, &w.SignalStrength, &w.SignalQuality, &w.RXPackets, &w.TXPackets, &w.RXBytes, &w.TXBytes)
		detach(&w.TimeLast)
	}
	if n.NetBIOS != nil {
		b := new(*n.NetBIOS)
		detach(&b.IP, &b.Name, &b.Domain, &b.User, &b.TimeFirst, &b.TimeLast)
		detach(&b.Server, &b.Active)
		n.NetBIOS = b
	}
	if n.Manufacturer != nil {
		m := new(*n.Manufacturer)
		detach(&m.Company, &m.Abbrev, &m.First, &m.Last, &m.Range)
		detach(&m.Bits)
		n.Manufacturer = m
	}
	return n
}

func cloneFields(fields JSONFields) JSONFields {
	cloned := maps.Clone(fields)
	for k, raw := range cloned {
		cloned[k] = bytes.Clone(raw)
	}
	return cloned
}

// detach replaces each non-nil scalar pointer with an independent copy.
func detach[T string | int64 | bool | float64](fields ...**T) {
	for _, f := range fields {
		if *f != nil {
			*f = new(**f)
		}
	}
}
