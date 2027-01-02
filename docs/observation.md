# Reading port and endpoint evidence

Choose a read by the evidence you need. The counts below assume successful requests with no authentication recovery. Each operation has one deadline and leaves discovery and queue state unchanged. Separate GETs can see different inventory revisions.

| Operation | Business GETs | Result |
| --- | ---: | --- |
| `Ports.State(ctx, ref)` | 3 | Canonical device address, exact port name, ifIndex, admin and operational state, PVID, uplink flag and device discovery time |
| `Ports.Observe(ctx, ref)` | 7 | Device, port, properties, aggregate master, neighbor, VLAN memberships and active-only sightings with IPs |
| `Ports.ObserveBatch(ctx, refs)` | 2 per device plus 5 per distinct port | One result for each input in order, including duplicates |
| `Nodes.BindingsByIP(ctx, ip)` | 1 | Exact bindings, including historical records and their individual VRFs |
| `Nodes.SightingsByMAC(ctx, mac)` | 1 | Current and historical locations for one nonzero 48-bit MAC |

## Check a link

Construct a `PortRef` with the inventory address and the exact, unescaped interface name. The SDK canonicalizes IPv4-mapped IPv6 device addresses before routing. Port names retain slashes, case and surrounding spaces.

```go
ref, err := netdisco.NewPortRef(netip.MustParseAddr("192.0.2.10"), "Gi1/0/1")
if err != nil {
    return err
}
state, err := client.Ports.State(ctx, ref)
if err != nil {
    return err
}
discovered, known, err := netdisco.ParseObservationTime(state.LastDiscover, zone)
if err != nil {
    return err
}
if known {
    fmt.Println(discovered)
}
```

A complete 404 for properties leaves `IfIndex` nil. Other read failures return a zero state and an error. Nil state fields remain unknown. An explicit zero PVID or false uplink flag is meaningful. The SDK projects only the fields shown in the table, even if the server sent additional device or port attributes.

Use `Observe` for membership details. The key contains the device, port, VLAN ID and native flag. The same VLAN can appear with both native flags. Repeating a complete key fails the collection, including when the two rows disagree about egress tagging.

## Group authorized evidence

Authorize each lookup before issuing it. Apply the caller's visibility policy separately to the learning router on each binding and the switch on each sighting. Include only permitted nested data. A visible switch alone cannot grant access to an IP association learned elsewhere.

```go
groups, err := netdisco.GroupNodeEvidence(allowedBindings, allowedSightings)
if err != nil {
    return err
}
for _, group := range groups {
    fmt.Println(group.MAC, len(group.Bindings), len(group.Sightings))
}
```

This function issues no requests. It visits bindings first, then sightings, preserving first-seen MAC order and each row's original spelling. Each group holds two independent lists. A binding with no visible sighting or a sighting with no visible binding still has a group. The result has its own top-level slices. Treat nested maps, pointers and slices as borrowed read-only data.

A single MAC can span several IPs, devices, ports, VRFs and times. A nil VRF means unknown and an empty VRF denotes the default routing table. No group selects a preferred endpoint, generates pairs between its lists or proves current attachment. Check each row's activity and observation time independently.

## Interpret times

`ParseObservationTime(raw, zone)` returns a UTC instant and preserves the raw field. Both RFC3339Nano and PostgreSQL-style timestamps accept fractional seconds up to nanosecond precision. An explicit `Z`, `+08`, `+0800` or `+08:00` offset takes precedence over the supplied location. Negative offsets work too.

* A nil or empty field returns a zero time, false and nil.
* A timestamp without an offset needs the installation's location. Pass nil if unknown. A valid local timestamp then returns a zero time, false and nil.
* Malformed values yield an error matching `ErrInvalidArgument`. With a known installation zone, skipped or repeated local times also produce this error unless an explicit offset resolves the instant.
* A valid instant returns true even when it lies in the future. The caller sets its own clock-skew and freshness policy.

Device discovery and node learning are independent events. A port's `lastchange` is in uptime ticks. Server-formatted ages are presentation text.

## Diagnose failures

Check the top-level error first. Batch preflight errors or cancellation discard all results. Then check each item's `Err` before using its observation. A failed item has a zero observation.

```go
if failure, ok := errors.AsType[*netdisco.ObservationError](item.Err); ok {
    fmt.Println(failure.Step, failure.Shared)
    if netdisco.IsNotFound(failure.Prior) {
        fmt.Println("port was missing before the device-wide failure")
    }
}
```

For composite reads, `IsNotFound(err)` identifies a direct, complete port GET 404. A device, membership or node-list 404 cannot establish port absence. Direct resource methods keep their own 404 semantics.

A failed device or shared node read, an authorization failure or an identity contradiction invalidates the device's batch. `Shared` marks this scope. For example, if Gi1 returns 404 and a later shared node lookup returns 503, the primary error on both ports describes the node lookup. Gi1 and its duplicates also retain the earlier 404 in `Prior`. Both causes remain inspectable through the Go error chain. Other devices keep their results. Avoid logging server messages or raw causes that could contain inventory or credential data.
