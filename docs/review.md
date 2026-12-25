# Review of go-netdisco v0.2.0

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
