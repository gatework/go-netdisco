# Migrating go-netdisco

## From v0.7.x to v0.8.0

1. Use keyed `PortState` literals and allow the optional JSON fields `stp` and `error_disable_cause`. Both `Ports.State` and the new `PortObservation.State` return nil for a missing or zero ifIndex. Handle an out-of-range integer as `ErrInvalidResponse` at `ObservationStepProperties`. Keep the raw properties if the original integer is needed for diagnosis. See [link semantics](link.md).
2. Check errors before publishing topology. Empty maps must include both arrays. Preserve links whose endpoints are filtered from the node list. Malformed IPs invalidate the result. Exact address and MAC lookups also reject invalid learning router IPs and negative MAC counts.
3. Keep the existing network lookups to include archives. To reuse your own search options, call `BindingsForIP` or `SightingsForMAC` on a successful `NodeSearchResult`. Authorize each row before grouping. Only `LocateEndpoint` returns detached data throughout. Pass an explicit clock, positive freshness limit and completeness for the scope. Use `result.Unique` when present and inspect `result.Reasons` otherwise. [Example and status rules](observation.md#locate-an-endpoint) cover missing VRFs and partial lookups.

## From v0.6.x to v0.7.0

Existing method signatures remain available. Migrate code that infers absence from an HTTP status or substitutes zero for missing data. Applications coming from v0.5.x also need the filter changes below.

1. For `State`, `Observe` and each `ObserveBatch` entry, use `IsNotFound(err)` to decide whether the port itself is missing. Inspect `errors.AsType[*netdisco.ObservationError](err)` for the failed step. If `Shared` is true, discard this device's observations. `Prior` preserves an earlier port error for diagnosis. A matching 404 deep in the chain can belong to another resource.
2. Call `Ports.State` when only link state is needed. Treat missing properties as an unknown ifIndex. Supply the installation location to `ParseObservationTime` for offset-free timestamps and check both the error and the known flag. Group only authorized evidence. See the [port and endpoint guide](observation.md).
3. Provide complete named report rows. For example, `VLANInventory` needs `vlan`, `dcount` and `pcount`, with explicit zero values accepted. `SubnetUtilization` requires a network, its full address count, active count and percentage. IPv6 sizes can exceed `uint64`. Keep the floating-point representation in JSON adapters. Validate every row before publishing a page. A malformed table returns no rows and an error matching `ErrInvalidResponse`. Custom plugins can use `Reports.Run[T]` with their own schema and checks.
4. For port utilization, use an age from 1 through 31 and one of `days`, `weeks`, `months` or `years`. Omit either field to use its default. Check `ErrInvalidArgument` for blank report terms and scalar `"false"` filters that the server drops. `DiscoveredNodes` also rejects `"0"` in either neighbor filter. For `PortsWithMultipleNodes`, pass nil for all VLANs or 1 through 4095 for a single VLAN. The server ignores a filter of zero. Returned VLAN zero remains valid.
5. Expect unmapped IPv4 device paths, including imports and job removal. Correct duplicate membership keys at the source. The native flag is part of the key. A zero MAC cannot identify an endpoint. Verify account spelling when a login response identifies another user. Treat the unconfirmed exchange as a reconciliation case before retrying.

## From v0.5.x to v0.6.0

Update three option types before changing the version pin.

| Options | Field | Replacement for string input |
| --- | --- | --- |
| `NodeSearchOptions` | `DateRange` | `*netdisco.DateRange` |
| `IPInventoryOptions`, `SubnetUtilizationOptions` | `DateRange` | `*netdisco.DateRange` |
| `IPInventoryOptions`, `SubnetUtilizationOptions` | `Subnet` | `*netip.Prefix` |

Omit optional filters with nil. A supplied zero value is invalid. Parse only nonempty strings and propagate errors before issuing the request. Keep any application requirement for an explicit subnet.

```go
opts := netdisco.IPInventoryOptions{Limit: new(128)}
if subnetText != "" {
    prefix, err := netdisco.ParseSubnet(subnetText)
    if err != nil {
        return nil, err
    }
    opts.Subnet = &prefix
}
if dateText != "" {
    dates, err := netdisco.ParseDateRange(dateText)
    if err != nil {
        return nil, err
    }
    opts.DateRange = &dates
}
return client.Reports.IPInventory(ctx, &opts)
```

- Date pairs use inclusive `YYYY-MM-DD to YYYY-MM-DD` calendar dates. Bare addresses become /32 or /128. Subnet utilization sends a masked CIDR. IP inventory preserves the supplied prefix bits and rejects a wider all-zero IPv4 network that the server would silently replace. Use `Nodes.BindingsByIP` for individual hosts.
- The exact node methods include historical rows. Bindings and sightings are separate evidence. A NetBIOS-only response to an IP search returns `ErrIdentityMismatch`. Keep using `Nodes.Search` when you need name matching, a specific history policy, or the full variant. Apply existing access controls before any follow-up query.
- A blank search term, scalar `"0"` or `"false"` fails locally. Numeric port searches below 4096 and numeric VLAN searches require matching VLAN joins. IP inventory validates addresses, uniqueness and limits. Subnet utilization requires unique networks at or below the requested network. Both reports reject the whole result on a bad row.
- SSID details require the requested SSID, a valid IP and BSSID, and a joined port name. Preserve an explicitly empty SSID. The literal `"false"` is discarded by Netdisco and fails locally. Summaries require an explicit nonnegative count. Generic `Reports.Run[T]` keeps the caller's schema.
- In net-mcp v0.31.0, migrate node search in `internal/netdisco/search.go` and both report builders in `internal/netdisco/reports_network.go`. Update both rows of the numeric port fixture in `relations_test.go` with `"port_vlans":{"vlan":100}`. Add a 48-bit `bssid` to the SSID detail fixture in `reports_test.go`. Verify both scoped and unrestricted results in the consumer before upgrading.

## From v0.4.0 to v0.5.0

- The caller now closes an injected HTTP pool after all borrowers have finished. `client.CloseIdleConnections()` releases only the SDK's own pool. An injected nil transport still uses the shared default pool. A typed nil transport or a negative client timeout fails during construction.
- Use `errors.AsType[*netdisco.HTTPError](err)` through the new `*netdisco.RequestError` wrapper. Replace direct status checks for missing relations with `netdisco.IsNotFound(err)`. Authentication and bootstrap failures keep their own phase. A failed business-body decode has phase `PhaseDecode`. Continue checking `ErrWriteUnconfirmed` on mutations.
- Return an explicit `vlan` value for device VLANs and each present port or VLAN search join. Missing and null values fail. Explicit 0 remains valid. The port SSID route requires the same 48-bit BSSID as device SSIDs.
- `Ports.Observe` remains available. For multiple ports, split the input into calls of at most `MaxObserveBatchSize`. A call error means there are no results. Otherwise check each `PortObservationResult.Err` before projecting the observation. Keep any application-level retry policy outside the SDK.

## From v0.3.1 to v0.4.0

Existing method signatures are unchanged. Update transport fixtures and callers for these stricter checks.

- Omit filters intentionally for a complete inventory scan. A blank value, scalar `"false"` or fuzzy `" 0 "` can lose a filter upstream. Set `NeighborOptions.VLAN` to nil for no VLAN restriction. A zero value is still supported by node import.
- `Devices.All` retains one canonical IP per visited device. A repeated IP, even in mapped IPv4 form, aborts before yielding the conflicting page. Stage results until traversal completes before replacing a durable inventory.
- `NewPortRef` unmaps IPv4-mapped addresses. Supply the full MAC, switch address, exact port and original numeric VLAN text on sightings. Related IP rows require a matching MAC and valid IP. A nil VRF means unknown. The empty string selects the default table. Include the native and egress-tag flags on port VLAN rows.
- Use `Ports.Observe` to read relationships and check the activity of each sighting and binding independently. Use `Ports.Nodes` for history. A current flag alone provides no freshness guarantee.
- Queue responses must include nonnegative counts and the requested window (`"all time"` for an omitted window). Each listed job requires a distinct positive ID and every requested filter must match its row. A queue count cannot establish a device-side outcome.

## From v0.3.0 to v0.3.1

No exported signatures change. Check saved device searches and HTTP fixtures.

- A single `"0"` for a search field, including `Q` and `Vendors: []string{"0"}`, can turn a filtered page into an inventory listing. It now returns `ErrInvalidArgument`. Repeated exact values such as `Vendors: []string{"0", "lab"}` remain valid. To list all devices intentionally, use `Devices.All(ctx, netdisco.DeviceSearchOptions{})`.
- Use an unscoped IP or CIDR prefix, a nonzero 48-bit MAC and layers 1 to 7. The returned management IP may differ from an alias used for the search.
- Return a valid management IP on every device row and respect the page limit. A bad page returns `ErrInvalidResponse` before the caller receives any rows from it. Earlier pages may already have been consumed.
- Include the switch address and requested VLAN in each `Nodes.InVLAN` row. Numeric comparison preserves text such as `"0100"`. Set `ActiveOnly: new(false)` for device or VLAN history. For port history use `Ports.Nodes` or `Ports.NodesWithAge`. Missing activity remains unknown.

## From v0.2.1 to v0.3.0

The root import path, Go 1.27 minimum and `Reports.Run[T]` stay unchanged. Upgrade and test the patch line separately before moving callers to v0.3.0.

| Area | Migration cost | Required change |
| --- | --- | --- |
| ARP import builders | Compile-time change at each construction site | Parse `ARPImport.IP` with `netip.ParseAddr`. Reject invalid or zoned addresses before enqueuing. |
| Node IP consumers | Compile-time change at each string comparison or assignment | Apply the same change to promoted `NodeIPSearchResult.VRF`. Handle `NodeIP.VRF == nil` as unknown, `*VRF == ""` as the default VRF, and other strings as named VRFs. |
| Device queries | Review mixed options in saved searches and clients | Choose fuzzy `Q` or explicit field filters. Set `MatchAll: new(true)` when combining IP with a field. Run separate queries and merge by canonical IP for a union. |
| Test doubles and proxies | Contract change | Return the requested object keys on every row. Include all account role flags, token ACL, permanence and a null or eight-byte hint on lists. Return `permanent` on token grants. |
| Error policy | Review retry and reconciliation handlers | Inspect `ErrWriteUnconfirmed` first. `ErrInvalidArgument` is local. `ErrInvalidResponse` covers malformed data. `ErrIdentityMismatch` also matches `ErrInvalidResponse`. No retry is implied. |

An import builder can parse a caller-supplied address without panicking.

```go
ip, err := netip.ParseAddr(input)
if err != nil {
    return err
}
return client.Devices.ImportARPs(ctx, device, []netdisco.ARPImport{
    {IP: ip, MAC: "02:00:00:00:00:01", DNS: new("")},
})
```

Each entry needs a 48-bit MAC. Node imports require a nonblank port and VLAN in 0..4095. Zero is sent explicitly. For ARP imports, omit `DNS` to leave it unspecified or use `new("")` for an explicit empty name. Dates use an ordered `YYYY-MM-DD to YYYY-MM-DD` range. Address reports accept bare IP addresses or CIDR prefixes.

Replace `DeviceSearchOptions{Q: "edge", Vendors: []string{"lab"}}` with one of the following, depending on intent. A fuzzy search and a name filter have different semantics.

```go
fuzzy := netdisco.DeviceSearchOptions{Q: "edge"}
byName := netdisco.DeviceSearchOptions{
    Name: "edge", Vendors: []string{"lab"}, MatchAll: new(true),
}
byIP := netdisco.DeviceSearchOptions{
    IP: "192.0.2.10", Vendors: []string{"lab"}, MatchAll: new(true),
}
```

## From v0.2.0 to v0.2.1

Existing callers keep the same public signatures, Go version and module path. Budget for an additional connection during logout with a standard HTTP transport. Custom transports own their retry policy. Do not resubmit a failed logout without checking the result. Pass `*Client` to loggers and keep explicit JSON serialization of credentials out of logs. A delayed read decoder may still finish its work after cancellation, but its result is discarded.

Keep the installation root and proxy prefix in `New`, for example `netdisco.New("https://example.org/proxy", netdisco.WithTenant("lab"))`. Remove trailing `/api/v1` and `/t/{tenant}` from existing URLs, including encoded forms. Tenant body writes remain disabled by default.

Successful `Users.IssueToken` and `Users.RevokeToken` responses must contain the exact requested username, as returned by 2.117002. Update mocks accordingly. A missing or mismatched identity returns `ErrWriteUnconfirmed`. Inspect the account before making another request. Basic login has no such username requirement.

Error bodies larger than 4096 bytes satisfy `errors.Is(err, netdisco.ErrResponseTooLarge)` and preserve `HTTPError`. Incomplete 401 responses and incomplete tenant bootstrap 404 responses never trigger another business attempt. Calls started after logout wait for an older login to finish before obtaining a new session.

## From v0.1.2 to v0.2.0

The module path, Go 1.27 minimum, `New`, grouped services and the generic `Reports.Run[T]` signature stay in place. This is a direct v0 migration. Old call signatures have no compatibility aliases.

| v0.1.2 | Replacement | Migration rule |
| --- | --- | --- |
| `Devices.Get(ctx, ip)` and other device objects with a string IP | `Devices.Get(ctx, addr)` and corresponding methods | Parse once with `netip.ParseAddr`. Reject errors and scoped addresses. |
| `Nodes.OnDevice(ctx, ip, opts)` | `Nodes.OnDevice(ctx, addr, opts)` | `Nodes.InVLAN` still takes an integer VLAN. |
| `Ports.Get(ctx, ip, name)` and all port relations | `Ports.Get(ctx, ref)` and corresponding methods | Use `ref, err := netdisco.NewPortRef(addr, name)`. Pass the raw name including slashes. Read it through `ref.Device()` and `ref.Name()`. |
| `Devices.ImportNodes(ctx, ip, rows)`, `Devices.ImportARPs(ctx, ip, rows)` | Same methods with `addr` | Require a nonempty batch, MAC and either port or IP. Explicit VLAN zero, DNS omission and input order survive encoding. |
| `Queue.Jobs(ctx, JobFilter{...})` | Unchanged | A positive optional limit applies only to listing. |
| `Queue.Delete(ctx, JobFilter{...})` | `Queue.Delete(ctx, JobDeleteOptions{...})` | No limit. Confirm any job-only filters with `AllowBroaderSkiplist`. |
| `Devices.DeleteJobs(ctx, ip, DeviceJobsFilter{...})` | `Devices.DeleteJobs(ctx, addr, DeviceJobDeleteOptions{...})` | The address always restricts both sets. Action and backend can further restrict the skiplist. |
| Empty global or device deletion filter | `Queue.Clear(ctx)` or `Devices.ClearJobs(ctx, addr)` | Empty options always fail, even with the confirmation flag. Use full removal only when explicitly intended. |
| `result.Kind` | `result.Kind()` | The zero value is `NodeSearchEmpty` and marshals to `[]`. |
| `result.ByMAC`, `result.ByAddress` | `mac, ok := result.ByMAC()`, `addr, ok := result.ByAddress()` | Check the boolean. Decode fixture JSON instead of constructing conflicting field combinations. |
| `match.IP`, `match.NetBIOS` | `ip, ok := match.IP()`, `nb, ok := match.NetBIOS()` | A NetBIOS match can have an IP. Its discriminator is the presence of the nullable name column. |
| Unconditional writes with `WithTenant` | Handle `ErrTenantBodyWriteDisabled` | Keep the default guard on stock 2.117002. Only a verified fix to raw body forwarding justifies adding `WithTenantBodyWrites()`. |
| Treat every error as a failed write | Check `errors.Is(err, netdisco.ErrWriteUnconfirmed)` | Inspect underlying causes and HTTP errors. Reconcile before any retry. |
| `Reports.IPInventory` with IPv6 and `Never: new(true)` | Omit `Never` for IPv6 | The pinned implementation can substitute an unrelated IPv4 subnet. |

Device methods using an address include `Get`, `IPs`, `VLANs`, `Ports`, `Modules`, `PortVLANs`, `WirelessPorts`, `SSIDs`, `PoweredPorts`, `PowerModules`, `Neighbors`, both imports and job removal. Port references apply to all 15 port object routes. Search filters, job plugin payloads and returned addresses, MACs, timestamps, speeds and textual VLANs keep their original representations. See the [complete operation matrix](operations.md).

### Deletion requires two scope checks

First select the jobs. Then check which device skiplist records the same call will remove. A status, port, username or user IP limits only the job set. A status-only selection can remove **every skiplist record in the tenant**, even when the job count is zero. An action matches an entire record if the action belongs to its set.

```go
// Remove jobs for one device and action. Matching skiplist records also go.
n, err := client.Devices.DeleteJobs(ctx, addr, netdisco.DeviceJobDeleteOptions{
    Action: "discover",
})
if errors.Is(err, netdisco.ErrWriteUnconfirmed) {
    // Reconcile both jobs and skiplist before deciding whether to retry.
    return fmt.Errorf("check remote state for %s: %w", addr, err)
}
if err != nil {
    return err
}
fmt.Printf("removed %d jobs\n", n)
```

A tenant guard failure happens before credential exchange or HTTP dispatch. It does not imply a remote change. Changing tenants or silently dropping `WithTenant` could target a different database. The [upstream notes](upstream-contract.md) explain this boundary.

## From the original orange-cloudfoundry client

The module path is now `github.com/gatework/go-netdisco`, with minimum Go 1.27. This redesign removes the former public HTTP machinery and compatibility aliases. Callers must update imports, construction, contexts, methods and result types together.

### Construction and authentication

```go
// Before
client := netdisco.NewClient(endpoint, username, password, false)

// After: validates configuration; login is lazy.
client, err := netdisco.New(endpoint, netdisco.WithCredentials(username, password))
if err != nil {
    return err
}
defer client.CloseIdleConnections()
```

| Former interface | Replacement |
| --- | --- |
| `NewClient(endpoint, user, password, insecure)` | `New(endpoint, WithCredentials(user, password))` |
| `NewClientWithApiKey(endpoint, key, insecure)` | `New(endpoint, WithAPIKey(key))` |
| `Login()` | `Auth.Login(ctx)` returning `(Token, error)`; ordinary requests log in lazily |
| `AuthTransport`, `NewTransport` | Configure a standard `http.Client`/transport and pass `WithHTTPClient` |
| `NewRequest`, `Do`, `DoWithRetry`, `UnmarshalResponse` | Business module methods; custom reports use `Reports.Run[T]` |

There is no insecure-TLS constructor flag. Configure the intended certificate authorities in your transport. A supplied HTTP client's jar and redirect policy are not reused; session ownership belongs to the Netdisco client.

Remove application-side hourly login timers. Successful token exchanges update state, failed logins remain retryable, and simultaneous refreshes share an exchange. Non-401 failures no longer cause blind request replays. Response size and time limits are explicit options. Errors preserve inspectable causes.

### Business methods

Every method below takes `context.Context` as its first argument.

| Former method | Replacement |
| --- | --- |
| `ObjectDeviceByIP(ip)` | `Devices.Get(ctx, ip)` |
| `SearchDevice(query)` | `Devices.Search(ctx, options)` or lazy `Devices.All(ctx, options)` |
| `ReportsDeviceAddrNoDns()` | `Reports.DeviceAddressesWithoutDNS(ctx)` |
| `ReportsDeviceByLocation()` | `Reports.DevicesByLocation(ctx)` |
| `ReportsDeviceDnsMismatch()` | `Reports.DeviceDNSMismatches(ctx)` |
| `ReportsDevicePoeStatus()` | `Reports.DevicePoEStatus(ctx)` |
| `ReportsDevicePortUtilization(req)` | `Reports.PortUtilization(ctx, options)` |
| `ReportsNodeMultiIps()` | `Reports.NodesWithMultipleIPs(ctx)` |
| `ReportsPortHalfDuplex()` | `Reports.HalfDuplexPorts(ctx)` |
| `ReportsPortAdminDown()` | `Reports.AdministrativelyDownPorts(ctx)` |
| `ReportsPortMultiNodes(vlan)` | `Reports.PortsWithMultipleNodes(ctx, vlanPointer)`; `nil` means no VLAN restriction |
| `ReportsPortErrorDisabled()` | `Reports.ErrorDisabledPorts(ctx)` |
| `ReportsPortVlanMismatch()` | `Reports.VLANMismatches(ctx)` |

`SearchDeviceQuery` becomes `DeviceSearchOptions`. Repeated filters such as Layers, Models, Vendors and OSVersions are slices. Optional booleans are `*bool`. Projections use `[]DeviceField`, preserve canonical column spelling and automatically include IP. Set a positive `Page.Limit` and a nonnegative offset; `Devices.All` defaults to 100 rows per request. A device search requires a query, filter or page.

`MarkAsFreeIfDownForRequest` becomes `PortUtilizationOptions`. A nil options pointer leaves defaults to the server. The report rows are now specific types rather than partial `Device` values.

### Data and operational semantics

`DeviceDetails` is replaced by `Device`; projected searches return `DeviceSearchResult`. Former device/report/port structs are replaced with their operation's concrete return types. Initialisms use `IP`, `DNS`, `MAC`, `OS`, `VLAN`, `SSID`, `SNMP` and `APIKey`. Optional SQL values and projected columns are pointers: check for nil before reading them. Counts use integers, and power/ratios use floating point only where the source schema requires it.

Timestamp strings are not automatically parsed into `time.Time`. Netdisco's SQL timestamps lack a uniform timezone contract. Custom fields use `JSONFields` (`map[string]json.RawMessage`) to avoid rounding large numbers. Node search is a typed union because MAC and address/name searches have different response shapes.

Use `HTTPError.StatusCode` for 401/403/404 distinctions. Empty collections do not necessarily mean the parent exists; several upstream relation queries return an empty list for a missing parent. Missing singular objects generally return 404.

Default request errors omit query strings, transport details and server messages. Use `errors.Is` and `errors.As` to inspect causes. Treat `HTTPError.Message` and wrapped causes as sensitive. Only an actual HTTP 401 response can trigger authentication recovery.

`Auth.Logout` is session termination, while `Users.RevokeToken` is administrative revocation. Do not infer remote revocation from logout's 200 response. Queue/import acceptance, queue inspection and completed device processing are distinct stages. See [upstream contracts](upstream-contract.md) for the exact baseline's limitations.

### Earlier v0.1.2 reliability updates

The v0.1.2 patch retained its signatures. Queue and device job deletion require a non-null `deleted` count; malformed acknowledgments return an error and are never retried. `Devices.All` captures filters when created, while network access and errors remain lazy. Concurrent credential callers share an exchange with its own timeout; canceling one caller does not cancel other waiters. When all callers leave, the exchange is canceled before another may start.
