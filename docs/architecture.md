# Client architecture

The public surface is one Go 1.27 package. `New` builds one `Client` per identity and tenant. The [operation matrix](operations.md) maps the pinned Netdisco 2.117002 contract to the eight service handles and `Client.Statistics`. The client owns transport policy and authentication. Callers own workflow decisions, including reconciliation, scheduling and device policy.

## Resource identity and results

`netip.Addr` identifies an unscoped device address. A validated `PortRef` pairs that address with the original interface name. It is comparable and safe to use as a map key. The path encoder handles slashes, Unicode and dot-only names. Typed object helpers compare addresses by value after unmapping IPv4 and require an exact port-name match. They validate entire scoped collections before returning them. A neighbor resolves to another device. A LAG master can change the port on the same device. A topology center, when present, must identify the requested device. An empty relation does not establish parent existence.

Open search terms, report parameters and plugin actions remain strings. Input objects and response models serve different purposes. In particular the client preserves IP, MAC, textual VLAN, speed and timezone-unspecified timestamp fields in responses. Nullable columns keep their pointers. `models_device.go`, `models_port.go`, `models_node.go` and `models_topology.go` group related wire records. Topology preserves links to absent nodes, mixed presentation scalars and opaque HTML.

`NodeSearchResult` privately selects MAC collections, address matches or the empty result. A `NodeAddressMatch` privately selects an IP or NetBIOS row. Callers can inspect the kind or use two-value accessors. They receive shared views and must synchronize any modifications. The streaming JSON decoder reads the top-level object once. Decoders validate into temporary values before publication. The bounded reader remembers a read failure across token lookahead. Typed array decoders distinguish omitted collections from empty arrays and reject explicit null collections in the search envelope. Column-presence checks avoid copying arbitrary raw fields for each address row.

`users_decode.go` distinguishes a missing role from an explicit false value using private pointer fields. A token hint must be present and may be null. A token grant must confirm the username and carry the actual permanence flag. Account policies and concurrency between independent API clients belong to callers.

## Request and session ownership

- `client.go` handles configuration, URL construction, timeouts and transport ownership. `http.RoundTripper` is the injection point for TLS configuration, delegated authentication, contract tests and integration recording.
- `request.go` checks local preconditions, snapshots the encoded body and applies one operation deadline. Every permitted attempt gets a fresh HTTP request and reader. Authentication recovery uses the status of the actual response. The whole call can bootstrap the tenant session once and refresh credentials once. See [upstream contracts](upstream-contract.md) for the exact boundaries.
- `auth.go` exposes login and logout. `session.go` owns a private token and cookie jar per generation. A candidate session is published under a mutex only after a complete, valid exchange for the current generation. No network I/O holds that mutex. Logout reads current cookies through a read-only view and replaces the observed session only after the expected acknowledgement.
- Concurrent credential callers share one time-bounded exchange. The shared context retains caller values. Each waiter respects its own cancellation and deadline. Before dispatch and again before installing a session, the client checks the waiters' cancellation channels under the session lock. This covers cancellation before the caller can reacquire the lock. When the last waiter leaves, the request is canceled. Its late result cannot update current credentials or cookies, and a new exchange waits for it to finish.
- `codec.go` bounds successful response reads and normalizes typed scalars and JSONB. `errors.go` keeps sensitive query values, raw transport text and server messages out of ordinary error strings while retaining causes. `ErrWriteUnconfirmed` describes the requested mutation. A failed implicit login cannot confer that marker on a pending data write.

## Business boundaries

`Ports.ObserveBatch` groups inputs by canonical management address in first-seen order. A per-device index maps each port name to its first result. Each distinct port reads its five scoped resources once. One validated active-node list supplies all successful ports on the device. A fully successful batch with D devices and P distinct ports uses 2D + 5P business requests before any authentication recovery. No worker goroutines or long-lived observation caches are involved. Duplicate entries receive independent copies. The batch is a sequence of reads and cannot provide an atomic inventory snapshot.

Device lookup, authentication, identity validation and shared node failures discard that device's observations. A port-specific HTTP failure is confined to that port. Context cancellation or expiration of the single operation deadline discards the entire batch.

`Devices.All` captures the caller's filters when created. Each traversal has its own pagination state. It shares whole-page validation with `Devices.Search`, including the requested row limit and the identity of each result. It fetches lazily and synchronously, stopping on a consumer break, cancellation, a short page, an error or offset overflow. A per-call timeout limits each page. Use a parent context for an overall scan deadline. Inventory can change between offsets.

`queue_delete.go` separates bounded listing from filter-based removal, explicit acknowledgement of wider skiplist effects and deliberate full removal. `devices_import.go` checks the batch and mandatory fields without imposing address or VLAN policy. Tenant body writes are blocked before authentication unless the installation has been explicitly opted in.

`reports.go` owns generic execution, discovery and immutable route IDs. The five `reports_*.go` business files place named calls, options and row shapes together by domain. `Reports.Run[T]` preserves custom schemas and repeated parameters. `Reports.List` filters by deployment prefix and tenant. Neither defines a general-purpose HTTP escape hatch.

## Verification

Tests exercise public behavior through synthetic transports, HTTP fixtures and a disposable deployment. `testing/synctest` controls login and deadline interleavings. The independent Swagger snapshot checks the [matrix](operations.md) through its manifest. Integration records successful requests and checks selected business effects in two databases. See the [review](review.md) for measured costs, assumptions and remaining limits.
