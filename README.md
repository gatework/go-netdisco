# go-netdisco

A Go client for [Netdisco 2.117002](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88). Covers all **79 default HTTP operations**: inventory and relations, searches, reports, authentication, users, statistics and the job queue. Requires **Go 1.27+**, with no external runtime dependencies.

**Upgrading to v0.8.0** changes [ifIndex and topology validation](docs/migration.md). See the [operation matrix](docs/operations.md) for each route, input, result and role.

## Port observations

Use [`Ports.State`](docs/observation.md) for a link dashboard. It reads the device, the exact port and its optional properties under one deadline. No discovery jobs are scheduled.

```go
state, err := client.Ports.State(ctx, ref)
if err != nil {
    return err
}
at, known, err := netdisco.ParseObservationTime(state.LastDiscover, zone)
if err != nil {
    return err
}
if known {
    fmt.Println(state.Address, state.Port, at)
}
```

For endpoint investigations, filter bindings and sightings by the caller's access before passing them to `GroupNodeEvidence`. [LocateEndpoint](docs/observation.md#locate-an-endpoint) distinguishes conflicts, historical evidence and stale rows. Pass the caller's reference time, maximum age and lookup completeness.

With an existing observation, call [`obs.State()` and `state.AssessLink()`](docs/link.md) to interpret link and spanning tree states locally. A port can report up while spanning tree blocks it.

`Ports.Observe(ctx, ref)` combines the device, port, properties, aggregate master, neighbor, VLAN membership and active-only sightings with IP bindings. A missing optional relation yields nil. A failed read or identity conflict rejects the observation. The component reads share a deadline and can reflect different collection times.

```go
obs, err := client.Ports.Observe(ctx, ref)
if err != nil {
    return err
}
for _, n := range obs.Nodes {
    if n.Activity() == netdisco.ActivityCurrent {
        // Check n.TimeLast and each IP's own activity, VRF and timestamp.
        fmt.Println(n.Port, n.MAC, n.VLAN)
    }
}
```

See the [migration notes](docs/migration.md) for stricter inventory and queue checks.

## Usage

```sh
go get github.com/gatework/go-netdisco@v0.8.0
```

```go
package main

import (
    "context"
    "fmt"
    "log"
    "net/netip"
    "os"
    "time"

    netdisco "github.com/gatework/go-netdisco"
)

func main() {
    client, err := netdisco.New("https://netdisco.example.net",
        netdisco.WithAPIKey(os.Getenv("NETDISCO_API_KEY")),
    )
    if err != nil {
        log.Fatal(err)
    }
    defer client.CloseIdleConnections()

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()
    addr := netip.MustParseAddr("192.0.2.10")
    device, err := client.Devices.Get(ctx, addr)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(device.IP)
    if device.Name != nil {
        fmt.Println(*device.Name)
    }
}
```

Pass the installation root, including any reverse proxy prefix, **without** `/api/v1` or `/t/{tenant}`. `WithTenant("lab")` selects a data tenant. Login still uses the default authentication database. `WithCredentials(username, password)` enables lazy login and one credential recovery after a 401. Credentials and static tokens are mutually exclusive. Without either option, the client can use a `no_auth` deployment or an injected transport that supplies delegated authentication.

**Tenant writes are guarded.** On Netdisco 2.117002 the `/t/{tenant}` forward can drop JSON bodies while reporting success. With a tenant selected, submission, imports, issuance and revocation fail locally with `ErrTenantBodyWriteDisabled`. Only use `WithTenantBodyWrites()` after verifying that the installation preserves the raw request body. Reads, login, logout and DELETE remain available. The client never reroutes a data write to another tenant.

A client is safe for concurrent use. Create it once per identity and tenant; do not copy it or reassign its module fields. Every network method takes a context first. The default operation deadline is 30 seconds, including authentication; the default successful-response limit is 64 MiB (HTTP error responses over 4 KiB return `ErrResponseTooLarge` and cannot trigger authentication recovery). Adjust these with `WithTimeout` and `WithResponseLimit`.

`WithHTTPClient` borrows the supplied transport and timeout. The client creates its own cookie jar and disables redirects. Configure private certificate authorities on an injected transport. `CloseIdleConnections` releases only the SDK's own pool. The caller closes a shared pool when all borrowers finish.

`WithLogger(logger)` accepts an optional `*slog.Logger`. Debug events describe HTTP attempts using `component`, `method`, `stage` (request phase), `http_status`, `error_kind` and `duration_ms`. Paths, queries, identities, credentials, bodies and raw errors stay out of these events. A nil logger disables them.

## Business operations

| Module | Operations |
| --- | --- |
| `Devices` | Device lookup, IPs, ports, VLANs, modules, PoE, SSIDs, topology, node/ARP imports, job deletion, device search |
| `Ports` | Port lookup and state, single and batch observations, nodes and ages, VLANs, logs, power, wireless, properties, aggregate master, neighbor, last node, port search |
| `Nodes` / `VLANs` | Node sightings on a device/in a VLAN; MAC, IP, DNS, NetBIOS and VLAN searches |
| `Reports` | 35 typed methods for 34 report routes, generic custom reports, Swagger discovery |
| `Queue` | Status, backends, job listing, batch submission and deletion |
| `Auth` / `Users` | Login/logout, user listing, token issuance and explicit revocation |
| `Client.Statistics` | Latest persisted statistics |

Use `netip.ParseAddr` for external device identifiers. Pass the original interface name to `NewPortRef`. The client escapes each path segment once.

```go
ref, err := netdisco.NewPortRef(addr, "Gi1/0/24")
if err != nil {
    return err
}
port, err := client.Ports.Get(ctx, ref)
```

`Ports.ObserveBatch(ctx, refs)` reads 1 to 64 references under one deadline. Each device shares one inventory read and one active node list within the call. Duplicate ports share the underlying queries. Results follow input order and hold independently mutable data. Check both the call error and each result's `Err`. A successful read describes stored observations. Examine activity and timestamps separately for each sighting and IP binding.

Device search is the only paged search. `Search` returns one page. `All` exposes a lazy `iter.Seq2` with no prefetch and stops immediately on `break`.

```go
for device, err := range client.Devices.All(ctx, netdisco.DeviceSearchOptions{
    Vendors: []string{"cisco", "arista"},
    Fields: []netdisco.DeviceField{netdisco.DeviceFieldName, netdisco.DeviceFieldModel},
    Page: &netdisco.PageOptions{Limit: 100},
}) {
    if err != nil {
        return err
    }
    fmt.Println(device.IP) // IP is included automatically in projections.
}
```

Optional pointers distinguish omission from explicit false or zero, for example `Partial: new(false)`. Inventory changes can shift rows between paged requests.

For an exact address use `client.Nodes.BindingsByIP(ctx, addr)`. For an exact hardware address use `client.Nodes.SightingsByMAC(ctx, mac)`. Each method issues one logical search and includes historical rows. Check each row's `Activity()` and `TimeLast` independently. Retain distinct VRFs and all candidate ports until your application can determine scope and freshness. See the [runnable example](example_test.go).

Node search returns mutually exclusive variants. Check `result.Kind()` or use `rows, ok := result.ByMAC()` and `matches, ok := result.ByAddress()`. Each address match exposes `IP()` and `NetBIOS()` with the same two-value convention. An empty array has kind `NodeSearchEmpty`.

Use `DeviceSearchOptions.Q` on its own or select explicit filters. When combining IP and another filter, set `MatchAll: new(true)`. Invalid combinations fail locally with `ErrInvalidArgument`. An unexpected response identity matches both `ErrIdentityMismatch` and `ErrInvalidResponse`. No partial collection is returned on an identity error.

Nullable SQL fields and unselected projected columns use pointers. Timestamps and formatted durations remain strings because upstream supplies no uniform timezone contract. Textual VLAN and speed fields remain text. Numeric counts retain integer precision; observed numeric strings, 0/1 booleans, and string-encoded JSONB are decoded centrally.

## Reports

Use `ParseSubnet` and `ParseDateRange` for network report filters. Leave optional pointers nil to keep the server defaults. For a single host, use `Nodes.BindingsByIP` because the upstream IP inventory uses strict subnet containment and can omit a host queried with its own /32 or /128.

Named report methods return concrete row types. `SSIDSummary(ctx)` and `SSIDPorts(ctx, "")` deliberately differ: an absent SSID selects the summary, while an explicit empty SSID selects detail rows.

Custom reports have installation-specific schemas. Use your own row type, or `map[string]json.RawMessage` to preserve unknown values:

```go
type SiteCount struct {
    Site string `json:"site"`
    Count int64 `json:"count"`
}
rows, err := client.Reports.Run[SiteCount](ctx,
    netdisco.ReportRef{Category: "my-reports", Tag: "site-count"},
    url.Values{"site": {"north"}},
)
```

`Reports.List(ctx)` discovers report GET routes from the installation's Swagger, including custom reports. Discovery is not an authorization grant. Reports have no common pagination contract; IP inventory's limit and VLAN reports' string chunk size have separate meanings.

## Failures and writes

Use `errors.AsType[*netdisco.HTTPError](err)` to inspect HTTP status and `errors.Is` for context cancellation, transport causes or `ErrResponseTooLarge`. Treat wrapped errors and server messages as sensitive. A single call shares one deadline, at most one tenant bootstrap and one credential refresh. Only an actual 401 rejection can trigger another business attempt, up to three attempts total.

Use `netdisco.IsNotFound(err)` for a complete 404 on a business GET. On composite port reads, only the port GET can establish port absence. Inspect `errors.AsType[*netdisco.ObservationError](err)` for the failed step and batch scope. Inspect `errors.AsType[*netdisco.RequestError](err)` for the failing phase. A missing login endpoint or incomplete error body cannot prove absence of the requested object.

**Check `errors.Is(err, netdisco.ErrWriteUnconfirmed)` before retrying a write.** An interrupted request, 5xx or invalid acknowledgement can follow a remote change. Reconcile the queue, token or affected records first. The client does not poll or replay uncertain operations.

`Queue.Submit` acknowledges acceptance without returning job IDs. A worker may later reject the job. Imports require a nonempty batch, MAC plus port for nodes and MAC plus IP for ARPs. Netdisco validates formats. An empty import acknowledgement cannot prove queue insertion.

Use `JobFilter` to list jobs. Use `JobDeleteOptions` or `DeviceJobDeleteOptions` to delete. Only device, action and backend constrain skiplist records. An action matches the entire record, including other actions. Port, status, username and user IP require `AllowBroaderSkiplist: true`. **A status-only deletion can clear the entire tenant skiplist even when zero jobs match.** Empty selections fail. The dedicated full removals are `Queue.Clear(ctx)` and `Devices.ClearJobs(ctx, addr)`.

Keep credentials out of log fields. Ordinary `fmt` and `slog` output redacts `*Client`, `Token` and the message on `HTTPError`. Explicit JSON encoding of tokens and direct access to `APIKey` or `HTTPError.Message` still reveal sensitive data.

`Auth.Logout` discards the current local token and cookies after a valid acknowledgement. Use `Users.RevokeToken` for administrative revocation. Configured credentials remain available for subsequent login. Serialize logout with other calls when ordered shutdown matters.

## Verification

```sh
make check
make workflows
make integration
```

Use a patched Go toolchain for the full gate. The [verification record](docs/verification.md) includes the local Go 1.27.4 findings and the passing Go 1.27.5 command.

The integration script starts digest-pinned Netdisco 2.117002 and PostgreSQL, deploys real schemas, seeds synthetic data, runs the public client interface and tears down its containers and volumes. It binds only to localhost and starts no collection scheduler. Docker Compose is required. See the [review and benchmark results](docs/review.md), [verification and scope](docs/upstream-contract.md), [architecture](docs/architecture.md), and [domain glossary](GLOSSARY.md).

Release history is in [CHANGELOG.md](CHANGELOG.md); maintainers can follow the [release procedure](docs/releasing.md).
