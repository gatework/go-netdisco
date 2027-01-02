# Review of go-netdisco and the Netdisco gateway

## SDK v0.8.0

The review followed a troubleshooting request from an address search to a switch port and the link evidence on that port. The HTTP surface still has 79 operations.

| Risk | Change and verification |
| --- | --- |
| Repeating a lookup to change archive policy could change the evidence. An older binding could sort ahead of the relevant one. | `node_lookup_test.go` reuses a single response. `endpoint_test.go` checks explicit selection, completeness, history, unknown VRFs, repeated keys, independent activity and nanosecond boundaries. |
| A live link could have STP blocking, or a switch might report a zero index. | `link_test.go` and `port_state_test.go` cover the separate signals, IF-MIB limits and equivalent local and network projections. |
| An incomplete topology could appear empty. Filtering by VLAN could leave legitimate links outside the displayed node set. | `devices_test.go` covers missing arrays and invalid addresses. The disposable server exercises filtered links and an aggregate member with a recent MAC sighting. |

Mixed compact, dotted and separated MAC spellings already parse on Go 1.27. The nested identity tests cover both equivalent and conflicting values. The duplicate compact parser was removed.

## SDK v0.7.0

We followed authentication and tenant routing through device and queue targets, then compared port, search and report evidence with the 2.117002 fixture. The [operation matrix](operations.md) still covers 79 operations. Composite reads use existing endpoints.

| Risk | Design and regression checks |
| --- | --- |
| Port dashboards fetched topology and endpoints just to show a link. A related 404 could cause a port eviction. | `Ports.State` uses three GETs. `port_state_test.go` and `observation_error_test.go` check scope, cancellation, retained causes and duplicate slots. |
| A flattened MAC lookup could pair old sightings with current IPs or lose VRFs. Local time during a clock change could identify two instants. | `GroupNodeEvidence` keeps two ordered lists per MAC. `ParseObservationTime` distinguishes an unknown zone from invalid data. See [observation semantics](observation.md). |
| Mapped IPv4 input reached different device paths. Repeated VLAN memberships could disagree on tagging. | `identity_test.go` covers equivalent addresses and membership keys from [DevicePortVlan](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/Result/DevicePortVlan.pm). Login grants also check an explicit account before session publication. |
| An invalid row could follow valid rows. Numeric zero masked missing columns. | `reports_integrity_test.go` exercises identities, joins, filters and measurements. Named reports use nullable wire columns where presence matters. The public rows retain their field types. [SubnetUtilization](https://github.com/netdisco/netdisco/blob/29324b9b89be895d12cb2614143fc14c4b61ae88/lib/App/Netdisco/DB/Result/Virtual/SubnetUtilization.pm) uses the entire address space. Large IPv6 values allow for decimal formatting on the wire. |

The SDK leaves visibility, freshness thresholds, retry decisions and selection of a preferred endpoint with the application. A successful sequence of GETs cannot establish a transactionally consistent inventory revision.

## SDK v0.6.0

The review followed login, tenant routing and retry limits through inventory, topology and report queries, then checked queue, import and user operations against the disposable fixture. No additional writes were introduced. The significant changes affect read evidence and result ownership.

| Finding | Regression coverage |
| --- | --- |
| A delegated transport's nested authorization error invalidated unrelated ports. | `TestObserveBatchDelegatedErrors` and `TestPorts_ObserveBatchFailureScope` distinguish delegated failures from direct denials. |
| Searches accepted dropped terms and unrelated VLAN joins. A caller had to distinguish IP bindings from NetBIOS name hits manually. | `TestRejectedSearchInputs`, `TestNumericVLANSearch` and `TestExactNodeLookupRejectsMismatches` cover local rejection and full-result validation. |
| Network reports trusted every row and SSID detail could silently decode a summary. | `TestIPInventoryScope`, `TestSubnetUtilizationScope` and `TestSSIDReportShapes` exercise wrong identities, duplicates, limits and response branches. |

On Go 1.27.5, macOS arm64, Apple M5, the following are medians from six 200 ms samples using the same synthetic transport. The baseline was `a60109d` with the repeated-port benchmark added. The candidate uses typed copies. Each batch contains 16 input positions. Host load varied, so these measurements describe allocations only.

| Input | HTTP calls per batch | Baseline bytes | Candidate bytes | Baseline allocations | Candidate allocations |
| --- | ---: | ---: | ---: | ---: | ---: |
| 16 distinct ports on one device | 82 | 313,562 | 283,484 | 3,466.5 | 3,252 |
| One port repeated 16 times | 7 | 137,888 | 62,062 | 1,284 | 620 |

```sh
GOWORK=off go test -run '^$' -bench '^BenchmarkObserve' -benchmem -count=6 -benchtime=200ms .
```

## SDK v0.3.1 and gateway v0.6.1

| Reproduced behavior | Regression check |
| --- | --- |
| A renewal could replace the token and cookie jar after every caller had canceled but before their goroutines resumed. | `TestLoginCancellationAtResponse` cancels in the transport, with and without a surviving caller. `TestDelegatedLoginDoesNotMarkUnsentWrite` checks the error reported to a data caller. |
| The [two-device fixture](upstream-contract.md) returned both devices for several unusable filters. A bad row later in a page could go unnoticed. | `TestDeviceSearchDoesNotBroadenUnrepresentableFilters` checks rejection before transport. `TestDeviceSearchValidatesPageBeforeYield` checks both entry points. The gateway tests typed inputs and validates rows after its visible count limit. |
| An active-only lookup could return an explicitly inactive sighting. An out-of-scope VLAN could appear in a successful result. | `TestActiveNodeRelations` and `TestVLANNodeIdentity` exercise activity, history and textual VLANs. The gateway's `TestInactiveSightings` also checks that location suggestions are suppressed. |
| A service token could still be delivered after authority changed during the upstream request. A directory rename could cause a false success. | Gateway tests `TestNetdiscoTokenHandoffAuthorization` and `TestServiceTokenPublication` use a local socket, a disposable security database or a stub issuer, and synthetic secrets. |
| A failed follow-up read hid an acknowledged deletion. | `TestNetdiscoVerifyPreservesDeletionReceipt` checks the receipt and count across a 503, a denial, conflicting data and recovery. The transport sees one DELETE. |

On Go 1.27.5, macOS arm64 and `GOMAXPROCS=2`, six samples of 150 iterations each gave the same median allocation counts as v0.3.0 for `BenchmarkClient/DevicePage100` (453) and `BenchmarkClient/DeviceProjection` (41). Concurrent host load made timing comparisons unreliable.

## v0.2.1 and v0.3.0

The review follows SDK requests through the managed gateway's permission checks, approval journal, dispatch, verification and local service-token delivery. Both SDK versions preserve Go 1.27 and `Reports.Run[T]`. See [migration costs](migration.md) for the changes that require caller edits.

| Priority | Reproduced behavior | Correction and regression coverage |
| --- | --- | --- |
| P0 | With SDK v0.2.0, a tenant DELETE followed by a 4097-byte 401, or a complete 401 and a 4097-byte bootstrap 404, issued two DELETE requests. | v0.2.1 propagates overflow and keeps the HTTP status inspectable. The gateway also protects its pinned dependency. `TestTenantDeleteRequiresCompleteRejection` counts one DELETE in both cases and two for the complete 4096-byte control case. |
| P0 | A state-changing GET logout on a reused HTTP/1 connection could be replayed after EOF. A missing account flag could appear to deny a privilege. | v0.2.1 isolates logout on standard transports. v0.3.0 requires complete user evidence. Gateway management reviews bind the effective ACL and recheck the account before dispatch. See `TestLogoutDoesNotReplayOnEOF`, `TestUserEvidence` and `TestNetdiscoFrozenAccountGrant`. |
| P1 | A valid response for a different resource passed presence checks. Truncated output could hide a misattributed row. | Typed device and port checks compare the requested keys on every scoped row. Neighbor and LAG relations have separate rules. See `TestResponseIdentity` and `TestRelationRejectsWrongParentAfterLimit`. |
| P1 | The server ignored mixed fuzzy queries. An IP predicate could override a requested OR. A read could succeed after a slow decoder exceeded its deadline. | Validate combinations before I/O and recheck read cancellation. See `TestSearchConstraints`, `TestInvalidParametersNeverReachTransport` and `TestReadDeadlineDuringDecoding`. |
| P1 | A delivered deletion acknowledgement could be lost on cancellation. The CLI exposed an empty target during token collection. | Keep confirmed receipts and zero counts in the journal. Publish a synced private file using a same-directory hard link. See `TestNetdiscoDeletionAcknowledgement` and `TestServiceTokenPublication`. |
| P2 | Buffering the complete node search envelope duplicated response data. JSON lookahead could hide an oversized response. | Stream the envelope, keep a present VRF with its row, and preserve the reader failure. See `TestNodeVRF` and `TestNodeSearchLimitAtTokenBoundary`. |

### Allocation measurements

Compared the pre-review working tree based on v0.2.0 with the v0.3.0 candidate on an Apple M5, macOS arm64, Go 1.27.5 and `GOMAXPROCS=2`. Both used the same public benchmarks, a synthetic transport, 200 ms samples and ten runs per case. Each block ran the baseline, candidate, candidate and baseline in sequence. `benchstat` reported the following medians.

| Benchmark | Before | After | Allocations per operation |
| --- | --- | --- | --- |
| Mixed IP and NetBIOS, 10,000 rows | 4.275 MiB | 2.273 MiB | About 45,100 to 45,080 |
| Address-only decode, 10,000 rows | 2.029 MiB | 2.029 MiB | About 20,030 in both |
| Device page, 100 rows | 119.4 KiB | 119.4 KiB | 453 in both |
| Projected empty search | 3.078 KiB | 3.102 KiB | 41 in both |
| VLAN report, 10,000 rows | 1.088 MiB | 1.088 MiB | About 10,050 in both |

Allocated bytes for the mixed client call fell 46.82%. The extra reader state costs 24 bytes on the small projected search. Wall-clock samples varied considerably under concurrent host load, so these measurements support no latency claim. The tests exercise synthetic responses and a disposable database. They cannot demonstrate physical device effects, a production proxy's forwarding behavior or delivery to a user's final secret manager.

## Historical review of go-netdisco v0.2.0

The baseline was the local v0.1.2 checkout at `c0ce530`, including in-progress request-status, error-redaction and integration-readiness fixes. The review covers the [79 default operations](operations.md), report discovery and the generic report extension. Public changes are summarized in the [migration table](migration.md).

## Findings and fixes

| Priority | Observed problem or exposure | Change and verification |
| --- | --- | --- |
| P0 | A prefixed POST returned success for a discover job while the lab queue stayed empty. The default database received its own one job. The Dancer forward lost the raw body. | Block five tenant body mutations before I/O. Require an explicit opt-in for verified deployments. `TestWritePreflight` covers zero dispatch. The integration suite uses a seeded lab job to test deletion independently. |
| P0 | Empty deletion parameters could purge everything. A job-only filter could clear every skiplist record even if the server reported zero jobs deleted. | Split listing, filtered deletion and full removal. Validate scope before dispatch. `TestDeletionScope` and the lab database verify job counts and distinct backend names across both tenants. |
| P0 | A transport failure, bad acknowledgement or 5xx could leave a caller unable to distinguish an unconfirmed write from a local refusal. | Mark uncertain operations with `ErrWriteUnconfirmed`. Preserve the cause and non-200 HTTP status. `TestWriteOutcomes` exercises 11 mutating entry points, one dispatch each, including logout over GET. |
| P1 | Re-entering tenant recovery after refresh allowed four business attempts on persistent 401s. A wrapped status could be mistaken for a response. | One bootstrap and one credential refresh per call. `TestCombinedRecoveryBudget`, `TestAuthRecoveryRequiresActualHTTPStatus` and `TestIncompleteTenantRecoveryDoesNotReplay` check counts, body reconstruction and failure boundaries. |
| P1 | A malformed login or abandoned exchange could affect the cookie jar independently of the cached token. | Publish one candidate generation after grant validation. Cancellation, stale completion, failed renewal and logout interleavings have deterministic tests using an injected transport. |
| P1 | Device and port strings could be transposed. Invalid imports reached the network and missing identities could decode as successful zero objects. | Use unscoped addresses and immutable port references. Validate required import fields only. Test all 28 object reads plus three object writes, including IPv6, escaped slashes, empty lists and malformed singular rows. |
| P1 | Public discriminators allowed impossible node combinations. Empty requested collections could vanish on marshal. | Private variants, two-value accessors, presence-aware decoding and atomic replacement. Exercise round trips, null names, conflicting schemas, malformed rows and omitted versus empty collections. |
| P1 | A syntactically valid response can still lose joined data or convey the wrong meaning. | Assert PoE aggregates and module power, raw interface speed, node bindings, SSID joins and VLAN membership counts in the fixture. Reject IPv6 unused-address enumeration in the typed report. |
| P2 | Address search allocated a raw JSON map per match. Projected device queries built a fresh allowlist map. | Use a small presence probe, typed row collections and a fixed list of device fields. Benchmark public decoding and in-memory HTTP calls separately. |

## Performance evidence

Go 1.27.5, darwin/arm64, Apple M5. The same benchmark file ran against both source trees. Ten paired samples alternated execution order, with `-benchmem` and 300 ms per benchmark per sample. Numbers below are benchstat medians. This shared host showed noticeable CPU variability. Allocation deltas were more stable.

| Workload | Median before → after | Bytes per operation | Allocations per operation |
| --- | --- | --- | --- |
| Address decode, 100 rows | 242.7 → 141.8 µs | 74.23 → 18.84 KiB | 916 → 211 |
| Address decode, 10,000 rows | 24.54 → 15.83 ms | 7.412 → 2.032 MiB | 90,050 → 20,030 |
| Mixed IP and NetBIOS client call, 10,000 rows | 27.39 → 18.96 ms | 9.663 → 4.279 MiB | 120,130 → 45,110 |
| Device page, 100 rows | 146.0 → 154.1 µs, inconclusive | 121.6 → 119.8 KiB | 456 → 453 |
| Projected empty device search | 6.476 → 5.722 µs | 4.895 → 3.080 KiB | 44 → 41 |
| VLAN report, 10,000 rows | 4.523 → 4.474 ms, inconclusive | 1.091 → 1.091 MiB | About 10,050 in both |

Allocation counts in the thousands are rounded. On the 10,000-address case, allocated bytes fell 72.58% and allocation count fell 77.75%. Median time fell 35.51%. The mixed client case used 55.72% fewer bytes. There was no statistically clear time change for the 100-device page or the VLAN report. Allow for approximately one extra allocation when checking nullable results in the large report.

The baseline allocation profile attributed 41.4% of sampled space to `reflect.mapassign_faststr0`. That entry disappeared from the top eight after removing the row map. Result construction and slice growth still allocate. CPU samples included substantial runtime and system activity. These synthetic measurements do not establish network throughput, peak resident memory or production latency.

To repeat, run the same harness in each checkout and compare the two text files with `benchstat`. The v0.1.2 tree needs v0.2.0's `search_bench_test.go` to include all client workloads.

```sh
go test -run '^$' -bench . -benchmem -benchtime=300ms -count=10 .
go test -run '^$' -bench '^BenchmarkNodeSearchDecode$/^10000$' -benchtime=1s \
  -o /tmp/netdisco.test -memprofile=/tmp/netdisco.mem -cpuprofile=/tmp/netdisco.cpu .
go tool pprof -top -alloc_space /tmp/netdisco.test /tmp/netdisco.mem
go tool pprof -top /tmp/netdisco.test /tmp/netdisco.cpu
```

## Evidence boundaries

The [verification record](verification.md) distinguishes the local toolchain, isolated integration, fuzzing and consumer compilation. The fixture covers one web worker and two synthetic databases. It has no scheduler, collector or backend worker. A queued import cannot prove completed discovery. Deployment-specific report schemas, patched forwarding, external authentication providers, production reverse proxies and live network devices require separate validation.
