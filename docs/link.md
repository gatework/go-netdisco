# Read and assess a link

Use `client.Ports.State(ctx, ref)` for a device, port and optional properties read. The three requests share one deadline. If you already have a successful `PortObservation` from `Observe` or `ObserveBatch`, call `observation.State()` locally. Both paths return the same fields for the same records. Check a batch item's error before using its observation.

```go
state, err := observation.State()
if err != nil {
    return err
}
link := state.AssessLink()
if link.Oper == netdisco.LinkStatusUp && link.STP == netdisco.STPStateBlocking {
    fmt.Println(state.Address, state.Port, "link up, spanning tree blocking")
}
```

The local projection checks the identities of the device, port and optional properties. It compares canonical IP addresses and exact, case-sensitive port names. It returns independent copies of the selected values. Changing a state field through a pointer leaves the observation intact.

## Interpret each signal independently

`AssessLink` reads the retained status words without making requests or consulting the clock. It trims surrounding whitespace and ignores case for comparisons. The original words remain in `PortState`. A missing, blank or unrecognized status maps to the corresponding unknown constant. Unknown has the empty string as its value.

| Field | Meaning |
| --- | --- |
| `Admin` | Configured interface state, one of `up`, `down` or `testing` when known |
| `Oper` | Recorded operational state, which also recognizes `dormant`, `notPresent` and `lowerLayerDown` |
| `STP` | Spanning tree state, including `disabled`, `blocking`, `discarding`, `listening`, `learning`, `forwarding` and `broken`. Explicit `none` and `notApplicable` remain distinct |
| `ErrorDisable` | A classification of the reported error-disable cause. Nil, blank and `unknown` yield `ErrorDisableUnknown`. The words `none` and `notApplicable` yield `ErrorDisableNone`. Any other nonempty cause yields `ErrorDisableReported` |

A port can be operationally up while spanning tree blocks forwarding. Examine `state.ErrorDisableCause` for the exact cause, including vendor-specific text. A value such as `loopback` may come from a different inventory revision than the link state. Decide freshness separately using the [observation time guidance](observation.md#interpret-times). `LastDiscover` belongs to the device. The API offers no atomic snapshot or live reachability guarantee.

## Validate the interface index

Use `IfIndex` for a device-scoped IF-MIB association only when present. Both state projections treat an absent properties record, a missing or null index and zero as unknown. Values from 1 through 2147483647 are accepted. A negative or larger value yields a zero state and an `ObservationError` at `ObservationStepProperties` matching `ErrInvalidResponse`. Raw `Ports.Properties` and `PortObservation.Properties` retain the original integer.

## Read topology alongside a port

`Devices.Neighbors` requires both `data.nodes` and `data.links` arrays, including on an empty map. Missing or null lists produce `ErrInvalidResponse`. Node IDs and both link endpoints must be unscoped IP addresses. Invalid addresses or a conflicting center node produce `ErrIdentityMismatch`. Errors discard the entire map.

A VLAN filter can remove nodes while leaving links to them in the result. The SDK preserves those links and the original IP spellings. Check visibility for both endpoints before displaying an edge. A map link alone supplies no proof of which physical port carries it.
