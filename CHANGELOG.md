# Changelog

## [0.8.0] - 2027-01-02

### Added

- Evaluate authorized IP or MAC evidence with `LocateEndpoint`. Supply the time, maximum age and lookup completeness. The result retains historical rows, distinguishes uncertainty from conflicts and exposes a single position only when supported.
- Apply `BindingsForIP` and `SightingsForMAC` to existing node search results with your own archive policy.
- Reuse `PortObservation.State` locally. `PortState.AssessLink` interprets administration, operation, spanning tree and error-disable evidence separately.

### Changed

- Both link projections treat zero ifIndex as unknown and reject out-of-range indices. Topology reads reject missing lists and malformed addresses while preserving links beyond a VLAN filter.
- Exact lookups reject invalid learning router addresses and negative port MAC counts. See [migration notes](docs/migration.md) for behavior and struct changes.

## [0.7.0] - 2027-01-01

### Added

- Read link state, ifIndex and discovery time with `Ports.State` in three business requests. Use `ParseObservationTime` to resolve timestamps and `GroupNodeEvidence` to group visible IP bindings and sightings by MAC.
- Inspect `ObservationError` for the failed resource, batch scope and any earlier port failure.

### Changed

- For composite port reads, `IsNotFound` now confirms only a missing port. Check [migration notes](docs/migration.md) before using absence to evict state.
- Reject incomplete named reports, unusable report filters, duplicate VLAN memberships, zero MACs in exact lookups and login grants naming another account. Custom `Reports.Run[T]` keeps caller-defined schemas.
- Route IPv4-mapped device addresses consistently across inventory, import and device job operations.

## [0.6.0] - 2027-01-01

### Breaking changes

- Use `*netip.Prefix` for both network report subnet filters and `*DateRange` for the two reports and node searches. Parse text with `ParseSubnet` and `ParseDateRange`. See [migration notes](docs/migration.md).

### Added

- Look up exact IP bindings and MAC sightings with `Nodes.BindingsByIP` and `Nodes.SightingsByMAC`. Both include historical evidence.

### Fixed

- Reject unusable search terms, wrong VLAN joins, malformed neighbors, self-referential aggregation masters, out-of-scope or duplicate network report rows, and mismatched SSID report shapes.
- Keep nested transport failures local to their port. Avoid JSON round trips when copying batch observations. See [measurements](docs/review.md).

## [0.5.1] - 2026-12-27

- Upgrade development checks to go-standards v1.4.0. Validate the module declaration, tracked workspaces and effective architecture rules. The Netdisco API is unchanged.

## [0.5.0] - 2026-12-26

- Synchronize the Go 1.27 development checks with go-standards v1.3.0. Run CI on Linux amd64 and macOS arm64.
- Add `Ports.ObserveBatch` with a shared deadline, independent results and per-device reuse. Keep `Ports.Observe` for a single reference.
- Distinguish the failed request phase and use `IsNotFound` to recognize a complete business read 404. Require explicit VLAN identifiers and valid port BSSIDs.
- Add optional debug logging with `WithLogger`. Leave cleanup of borrowed HTTP pools to their owners. See [migration notes](docs/migration.md).

## [0.4.0] - 2026-12-26

- Add `Ports.Observe`, `PortObservation` and explicit current, historical and unknown `Activity` values on sightings and IP bindings.
- Reject dropped filters, topology VLAN zero, duplicate inventory identities, malformed port and endpoint rows, mismatched job lists and incomplete queue counts. See [migration notes](docs/migration.md).

## [0.3.1] - 2026-12-25

- Reject device filters that Netdisco can silently discard, including a scalar `"0"` and malformed or zero MACs. Validate IP filters and OSI layer numbers before login.
- Check pagination limits and device identities before returning or yielding a page. Validate VLAN membership and reject explicitly inactive rows on active-only node lists.
- Keep late login responses from replacing the current token or cookies after every caller cancels. Report invalid login encoding as `ErrInvalidArgument`. Keep a delegated login's uncertain write separate from an unsent data write.

## [0.3.0] - 2026-12-25

- Change `ARPImport.IP` to `netip.Addr` and `NodeIP.VRF` to `*string`. See [migration costs and examples](docs/migration.md).
- Reject ambiguous device queries and invalid import data, VLANs, dates and subnet values before I/O.
- Add `ErrInvalidArgument`, `ErrInvalidResponse` and `ErrIdentityMismatch`. Reject mismatched resource identities, incomplete user records and grants without a permanence flag.
- Stream node-search envelopes and retain the original response size or read failure across JSON lookahead.

## [0.2.1] - 2026-12-25

- Reject missing hosts before opening a connection and check read cancellation after decoding.
- Isolate logout on a fresh standard transport to avoid retrying a state-changing GET on a stale connection.
- Redact tokens, client pointers and HTTP error diagnostics in ordinary formatting and structured logs. Treat explicit JSON output as sensitive.
- Reject installation URLs ending in an API or tenant path. Pass the tenant through `WithTenant`.
- Keep oversized HTTP errors inspectable through `HTTPError` and `ErrResponseTooLarge`. Authentication recovery requires a completely read error body.
- Isolate new logins after logout from earlier credential exchanges.
- Require the requested username in successful administrative token acknowledgements. See [migration notes](docs/migration.md).
- Verify seeded fields for all 35 typed reports, import payloads and inline custom fields against Netdisco 2.117002.

## [0.2.0] - 2026-12-25

### Breaking changes

- Use `netip.Addr` for device object operations and `NewPortRef` for port identity. Response fields retain upstream text.
- Separate listing from deletion. Reject empty deletion options and require explicit acknowledgement for job-only filters. Add `Queue.Clear` and `Devices.ClearJobs`.
- Replace mutable node search discriminators with `Kind()` and two-value accessors. Preserve omitted and explicitly empty collections.
- Disable tenant-prefixed JSON writes before login by default. Only verified deployments should opt in with `WithTenantBodyWrites()`. See the [migration table](docs/migration.md).

### Reliability and performance

- Add `ErrWriteUnconfirmed` and `ErrTenantBodyWriteDisabled`. Validate write acknowledgements, required import fields, returned grants and singular object identities.
- Keep login tokens and cookies in the same session. Share one bootstrap and one refresh per call with at most three business attempts.
- Reject IPv6 unused-address enumeration in the typed IP inventory report and reject malformed encoded JSONB.
- Remove per-match JSON maps in node search and the per-request device-field allowlist map. See [measurements](docs/review.md).
- Restrict authentication recovery to response statuses received from the current request.
- Keep request queries, transport details and server messages out of default request errors. Causes and `HTTPError.Message` remain available for explicit inspection.

## [0.1.2] - 2026-11-16

- Reject missing or null deletion counts rather than reporting an unconfirmed zero.
- Isolate shared credential exchanges from individual caller cancellation.
- Snapshot lazy device queries and separate device and node search responsibilities.

## [0.1.1] - 2026-11-11

- Adopt go-standards v1.0.2 through a shared lint configuration, explicit import boundaries and `make check`.
- Keep the Go 1.27 generic report method API and the independent Netdisco/PostgreSQL integration covering all 79 default operations.


## [0.1.0] - 2026-11-07

First versioned release of `github.com/gatework/go-netdisco`, targeting
Netdisco 2.117002 and requiring Go 1.27 or newer.

### Added

- All 79 default Netdisco operations: 31 object, 4 search, 34 report,
  5 queue, 3 general and 2 user operations.
- Business modules for devices, ports, nodes, VLANs, reports, authentication,
  users and the job queue, plus persisted statistics.
- Typed report rows, generic custom reports, installation report discovery,
  nullable inventory data and typed node-search variants.
- Lazy device pagination, tenant selection and bounded tenant-session recovery.
- Context deadlines, response limits, inspectable HTTP errors and coordinated
  credential refresh without replaying ambiguous writes.
- Independent upstream contract fixtures and disposable Netdisco/PostgreSQL
  integration tests covering all 79 default operations.

### Changed

- Module path changes from `github.com/orange-cloudfoundry/go-netdisco` to
  `github.com/gatework/go-netdisco`.
- Construction uses `New` and options; network operations take a context and
  are grouped by business capability. The former public HTTP helpers and
  compatibility aliases are removed. See [migration](docs/migration.md).
- The module uses the Go standard library with no external runtime dependencies.

### Fixed

- Failed login no longer leaves a falsely authenticated cache entry.
- Credential refresh reconstructs request bodies and preserves Basic login auth.
- Integer decoding preserves large values and rejects malformed scalar strings.
- Queue deletion rejects literal `"0"` filters that upstream would silently drop.

### Compatibility notes

Queue/import acceptance is distinct from backend completion. Logout is not
proof of remote token revocation; use `Users.RevokeToken`. The pinned upstream
has observed multi-worker tenant/session limitations. Integration uses one web
worker and synthetic data without collector workers or real devices. See
[upstream contracts](docs/upstream-contract.md) and
[local verification](docs/verification.md).

[0.5.0]: https://github.com/gatework/go-netdisco/releases/tag/v0.5.0
[0.4.0]: https://github.com/gatework/go-netdisco/releases/tag/v0.4.0
[0.3.1]: https://github.com/gatework/go-netdisco/releases/tag/v0.3.1
[0.3.0]: https://github.com/gatework/go-netdisco/releases/tag/v0.3.0
[0.2.1]: https://github.com/gatework/go-netdisco/releases/tag/v0.2.1
[0.2.0]: https://github.com/gatework/go-netdisco/releases/tag/v0.2.0
[0.1.2]: https://github.com/gatework/go-netdisco/releases/tag/v0.1.2
[0.1.1]: https://github.com/gatework/go-netdisco/releases/tag/v0.1.1
[0.1.0]: https://github.com/gatework/go-netdisco/releases/tag/v0.1.0
