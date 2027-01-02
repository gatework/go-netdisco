# Upstream contract and verification

The baseline is [Netdisco 2.117002, commit 29324b9b89be895d12cb2614143fc14c4b61ae88](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88). The [operation matrix](operations.md) lists the reviewed requests, results, roles and effects. The [official-demo Swagger snapshot](../testdata/upstream/swagger-2.117002.json) has independent [provenance and a SHA-256](../testdata/upstream/provenance.json). Its [operation manifest](../testdata/upstream/operations-2.117002.json) defines the supported default routes; it is not generated from the client's registry.

| Swagger category | Default operations | Public interface |
| --- | ---: | --- |
| Objects | 31 | `Devices`, `Ports`, `Nodes` |
| Search | 4 | `Devices.Search`, `Ports.Search`, `Nodes.Search` (also `BindingsByIP` and `SightingsByMAC`), `VLANs.Search` |
| Reports | 34 | 35 typed `Reports` methods; SSID summary/detail share one route |
| Queue | 5 | `Queue.Status`, `Backends`, `Jobs`, `Submit`, `Delete` / `Clear` |
| General | 3 | `Auth.Login`, `Auth.Logout`, `Client.Statistics` |
| User | 2 | `Users.List`; `IssueToken` and `RevokeToken` share one POST route |
| **Total** | **79** | |

`Reports.List` also reads Swagger discovery. Installation-defined reports use `Reports.Run[T]`. UI-only pages, HTML controls, backend commands and a CLI are outside this client contract. Later Netdisco releases and changed custom report schemas require new evidence.

## Source and runtime differences

Handlers and database result schemas take precedence when Swagger descriptions disagree with the pinned runtime. Relevant source modules include [Web/API](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/API), [search plugins](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Search), [report plugins](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Report), [configured reports](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/share/config.yml), and [database models](https://github.com/netdisco/netdisco/tree/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB).

| Contract | Pinned behavior retained by the client |
| --- | --- |
| Authentication | Invalid/missing tokens yield 401; valid identities without the required role yield 403. Login uses Basic auth; ordinary calls use Bearer auth. There is no assumed one-hour token cache. |
| Token lifetime | Login may renew an existing token. Permanent status and ACL are returned grants; there is no invented expiry timestamp. A token ACL restricts source addresses. |
| Tenant authentication | The outer `/t/{tenant}/...` route may return 401 before the inner route can read a token. The client may bootstrap once through default-tenant statistics. A fully read 404 can establish a session. HTTP error bodies above 4096 bytes are incomplete for recovery purposes. A credential refresh can follow a further 401 within the same budget. No write is redirected to the default tenant. |
| Session limitations | Logout's 200 is not proof of remote revocation. Multi-worker tests also observed tenant/session failures after denied requests; independent Python reproduced the logout discrepancy. The client bounds recovery and surfaces remaining failures. It does not promise to repair upstream worker/session state. |
| User database | User listing reads the selected tenant; token issuance/revocation acts in the default authentication database and must acknowledge the requested username. |
| User evidence | User listing requires each role flag, the token-only and permanent flags, a string ACL and a present hint (null or eight bytes). A successful issuance must carry the actual permanence flag, even if false. |
| Device search | The server ignores fuzzy `q` alongside explicit filters. The SDK rejects this combination and requires explicit `MatchAll: new(true)` to combine IP with other filters. Repeated filters remain repeated. A page needs both limit and offset; the client rejects nonpositive limits. IP is included in explicit projections. |
| Device filters | In the two-device fixture a paged scalar `q=0`, `name=0`, `vendor=0` or an invalid or all-zero MAC returned both devices. Repeated `vendor=0&vendor=none` returned no devices. A layer outside 1..7 can produce a server error. The SDK checks these inputs before I/O. |
| Node lists | Device and VLAN lists default to active sightings. An explicit `active=false` contradicts an active-only request. VLAN membership uses a numeric comparison while retaining the original text. |
| Other searches | They are unpaged. Omitted booleans can behave differently from UI/Swagger defaults. Node search has MAC-mode, address/name-mode and empty-array shapes. A present collection must be an array. Omitted optional node relations stay nil and requested empty relations retain `[]`. |
| Object absence | Singular objects generally return 404. Some relation/node queries return empty arrays for missing parents; the client does not turn these into existence claims. |
| Scalar representation | Booleans may be JSON booleans, 0/1 or corresponding strings. Numeric columns may be strings. Invalid numeric strings and quoted `"null"` are errors. SQL nulls remain nil in nullable fields. |
| Timestamps and JSONB | Timestamp/interval text is preserved. JSONB may arrive as an object or encoded JSON string. Raw JSON values preserve large integer precision. |
| Joined rows | Port/VLAN search joins, SSID detail's `port`, and AP clients' `ports` are objects. Runtime fixtures verify these cardinalities. |
| SSID report | Missing `ssid` means summary; present `ssid`, including empty text, means port detail. |
| IP inventory | Default limit is 256, capped at 8192; there is no offset. Including unused addresses (`Never`) is supported only for IPv4. The typed method rejects this flag on recognized IPv6 addresses and prefixes to avoid the server’s fallback to `0.0.0.0/32`. |
| Subnet report | `AgeInvert` is accepted but ignored by this release. |
| VLAN reports | Chunk size groups VLAN strings within rows, not pages. |
| Topology | Filtering can leave links referencing missing nodes. Color and position representations can vary; HTML descriptions remain opaque text. |
| Queue listing | Newest-first, optional limit, no offset. Status windows use integer `m`, `h`, `d` units. |
| Queue deletion | Deletes matching jobs and skiplist records; only device/action/backend constrain the skiplist. Counts include jobs only. Literal `"0"` string filters cannot be represented reliably and are rejected locally. |
| Imports | Node imports explicitly send VLAN; omitted worker VLAN defaults to 0 despite the Swagger description. Empty HTTP acknowledgment cannot prove queue insertion or processing. |
| HTTP retries | One deadline covers at most three business attempts, one default statistics bootstrap and one credential refresh. The initial lazy login is separate. The client never replays an ambiguous result, a body-read failure, a nested transport status or a malformed acknowledgement. |

## Inventory and observation boundaries

The [web hooks](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web.pm) trim fuzzy queries and discard scalar false text. A filtered device page can become an inventory listing. The [neighbor plugin](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Device/Neighbors.pm) skips VLAN filtering for zero.

The [node search plugin](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Search/Node.pm) can return historical bindings through the manufacturer fallback. Inspect activity even when archived rows were not requested. [Port VLAN membership](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/Result/DevicePortVlan.pm) includes the native flag in its key. Keep repeated VLAN numbers with different native flags. The [port timestamp calculation](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/ResultSet/DevicePort.pm) uses uptime ticks. Do not treat lastchange as a collection timestamp.

The [discovered node report](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Report/NodesDiscovered.pm) drops zero IDs and zero elements in lists of neighbor types. The [multi-node port report](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Report/PortMultiNodes.pm) treats VLAN zero as an unrestricted query. Both methods reject these inputs before dispatch. [Port utilization](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/Result/Virtual/PortUtilization.pm) counts mutually exclusive groups. The total may include other ports.

The web hook removes scalar `false` on searches and reports only. The [port search](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Search/Port.pm) takes the VLAN branch for decimal terms below 4096. Larger numbers remain eligible for text matching. The [VLAN search](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/Plugin/Search/VLAN.pm) always treats decimal queries as VLAN IDs. Exact node lookups request archived records and disable partial matching, device-port matching and vendor fallback. The server checks NetBIOS names before IP addresses. A NetBIOS-only hit leaves the requested binding unresolved.

The [IP inventory query](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/ResultSet/DeviceIp.pm) uses strict containment (`<<`) and selects one row per IP before limiting the result. A seeded address in the 2.117002 fixture appears in its /24 and in `Nodes.BindingsByIP`, while its own /32 returns no rows. The same strict operator applies to IPv6. Empty host-prefix inventory results cannot establish absence. The [subnet utilization query](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/Result/Virtual/SubnetUtilization.pm) uses inclusive containment (`<<= ?::cidr`). The SDK masks host bits for that report and validates unique returned network prefixes.

## Tenant forwarding and writes

The pinned [tenant route](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web.pm#L716-L727) forwards a request internally. The installed Dancer `Request::forward` copies parameters and headers, but the new request has an empty raw body. The [queue handler](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/API/Queue.pm) treats that as an empty batch. In the two-database fixture, a single discover submission returned success under the lab prefix and produced zero jobs there. The same default-database call produced one. A forwarded ARP import created an arpnip row, which alone cannot prove payload preservation.

The client blocks `Queue.Submit`, `Devices.ImportNodes`, `Devices.ImportARPs`, `Users.IssueToken` and `Users.RevokeToken` for a selected tenant before login or dispatch. `errors.Is(err, ErrTenantBodyWriteDisabled)` distinguishes the local refusal. Only opt in with `WithTenantBodyWrites()` after checking raw payload preservation for the actual installation. A 200 response or row count alone is insufficient. Login remains unprefixed. Query-only deletion, reads and logout do not require the option.

The [global deletion handler](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/API/Queue.pm#L156-L176) and [device handler](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/Web/API/Objects.pm#L220-L243) delete jobs and skiplist records separately. A whole backend/device row can match an action if its action set overlaps. Job-only options require `AllowBroaderSkiplist`. A zero job count does not establish an unchanged skiplist.

## Logout and cancellation

Netdisco exposes logout as a state-changing GET. With a standard `*http.Transport` the SDK sends it over a fresh transport clone using the session cookie jar, then closes the clone's idle connections. This avoids a retry caused by reusing a stale connection. A custom `RoundTripper` must supply its own single-attempt policy. Client timeouts cover the whole call. Context cancellation while decoding a buffered read is checked before returning the result. It cannot interrupt arbitrary custom decoder code. An already confirmed write keeps its acknowledgement.

## Outcome handling

| Evidence | Client behavior |
| --- | --- |
| Invalid input, canceled context before handoff, disabled tenant write or failed implicit login | No data write dispatched. An unsuccessful refresh after a rejected operation also does not mark the original write uncertain. |
| A complete 401 from the relevant exchange | Only the bounded authentication path can repeat a business request. No refresh on a static token. |
| Definite client rejection such as 400, 403 or 404 | Preserve `HTTPError` and return without replay. An explicit false submission or revocation result is a negative acknowledgement. |
| Transport failure after dispatch, interrupted success body, HTTP 408, 5xx, unexpected redirect or success status, malformed or contradictory acknowledgement | `errors.Is(err, ErrWriteUnconfirmed)` is true for mutations, including explicit login and logout. Inspect the underlying cause and non-200 status. No automatic replay. |
| Expected HTTP 200 | Require a valid token, affirmative submission or revocation, nonnegative deletion count, or an empty JSON object for logout and imports. Preserve the difference between route acknowledgement and downstream execution. |

## Evidence and limits

`go test -race -shuffle=on ./...` exercises public interface contracts against HTTP fixtures: concurrency, login recovery, cancellation, body ownership, errors, encoded paths/queries, nullable data, node variants, topology and lazy page termination. The snapshot integrity test checks the pinned version, checksum and manifest independently of implementation routes. Report tests invoke every named report against the snapshot's routes.

`./script/integration -v` runs a fresh, digest-pinned Netdisco 2.117002 and PostgreSQL deployment with real schema version 104. The suite records successful public HTTP calls against the independent 79-operation manifest, including all default reports, custom report discovery/execution, object relations, search modes, tenant isolation, permissions, queue writes/imports, deletion, user creation and explicit token revocation. All 35 named report methods must match seeded fields. The fixture checks import payloads, inline device and port field readback and scoped port-control denials. A fresh client's 401 proves explicit revocation.

The web fixture uses **one worker**: multi-worker session behavior described above remains an upstream limitation, not a passing integration claim. No collection scheduler or backend worker is running. Imports are verified as queued records, never as real-device discovery. Live devices, arbitrary deployment plugins, reverse proxies and production authentication providers were not exercised. Prefix and encoded-path handling are covered by local HTTP contracts.

See [integration setup](../internal/integration/README.md) for isolation and cleanup. CI runs tests, vet, lint, vulnerability checks and the same live integration script. A local pass does not imply that remote CI, a release or deployment has run.
