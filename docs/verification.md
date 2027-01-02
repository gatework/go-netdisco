# Verification records

## 2027-01-02 · SDK v0.8.0 candidate

- Compared the public API with v0.7.0 via `apidiff`. Only additions were reported. Review [migration notes](migration.md) for keyed literals and stricter response checks.
- With `GOWORK=off` on macOS arm64, Go 1.27.5 passed `make check workflows` and integration-tagged vet and lint. Go 1.27.0 passed the unit suite. Short fuzz runs covered all seven targets.
- The Netdisco 2.117002 fixture covered all 79 default operations, including a VLAN-filtered map and endpoint evidence on an aggregate member. Unit tests cover clock, archive, visibility and identity edge cases.
- Temporary net-mcp v0.32.0 and Motor v0.7.0 copies exercised consumer behavior, including net-mcp's current-only searches and Motor's netops packages with PostgreSQL and Redis. These runs used disposable data and did not poll production equipment.

## 2027-01-01 · SDK v0.7.0 candidate

- Compared the exported surface with v0.6.0 using `apidiff`. All declarations are additive. The [migration guide](migration.md) covers behavior changes that compilation cannot detect.
- On macOS arm64, the candidate passed `make check workflows` on Go 1.27.5, integration-tagged vet and lint, unit tests with Go 1.27.0 and short fuzz runs for all six targets.
- The disposable 2.117002 stack passed `make integration` with the independent 79-operation manifest. A temporary net-mcp v0.32.0 copy passed the internal packages, selected CLI checks and Docker tests after migration. Synthetic bad rows were tested separately from visibility checks. IPv6 /64 size survived JSON projection and numeric validation.
- These runs use stored inventory and disposable services. They do not sample production switches.

## 2027-01-01 · SDK v0.6.0 candidate

- Local Go 1.27.5 on macOS arm64 passed `make check`, `make workflows` and integration-tagged vet and lint. The checks used an isolated temporary directory for the lint lock.
- `make integration` passed all 79 default operations on the pinned Netdisco 2.117002 and PostgreSQL fixture. Exact lookup found the seeded binding and active and historical port sightings. The host-prefix inventory and masked subnet tests are described in the [contract](upstream-contract.md).
- The [allocation comparison](review.md) used an in-memory transport. The fixture ran without collection workers. These checks cover stored evidence and queue effects only. They do not establish live device behavior or remote CI status.

## 2026-12-25 · SDK v0.2.1 and v0.3.0 release checks

- Exported each SDK package with `apidiff` and compared v0.2.0 against v0.2.1, then v0.2.1 against v0.3.0. The patch had no incompatible Go declarations. The second comparison reported `ARPImport.IP`, `NodeIP.VRF` and the promoted `NodeIPSearchResult.VRF`. Behavioral changes require the [separate migration checks](migration.md).
- Ran the compatibility patch independently from v0.2.0. The v0.2.1 and v0.3.0 candidates each passed `make check`, minimum Go 1.27.0 unit tests and disposable integration coverage of all 79 operations on macOS arm64. The main checks used Go 1.27.5.
- Tested the gateway with `GOWORK=off` and its published SDK pin. In separate temporary module files, replaced only the SDK with the compatibility and development worktrees. All three variants passed the gateway Netdisco package's race suite. The full gateway Docker test passed with the pin and the v0.3.0 worktree, including 35 typed report shapes with seeded values.
- Ran shuffled race tests with Go 1.27.3 on Linux arm64 in a container using a temporary vendored gateway build and the v0.3.0 SDK. Compiled the adjacent Motor device package with a temporary SDK replacement. This last check exercised compilation only.
- No production endpoint, live switch or long-running discovery worker was used. See the [review](review.md) for the scope of allocation measurements and [upstream contract](upstream-contract.md) for operational limits.

## 2026-12-25 · v0.2.0 release checks

Local checks were run against the working tree based on `c0ce530`. The [review](review.md) records the behavior changes and paired benchmark results. The [migration table](migration.md) covers the public API.

| Local check | Observed result |
| --- | --- |
| Go 1.27.5, `GOWORK=off go build ./...` and `make check` | Passed standard sync, formatting, tidy diff, vet, pinned lint, architecture check, shuffled race suite, vulnerability check and module verification |
| Go 1.27.0, `go test -count=1 -shuffle=on ./...` | Passed at the minimum version |
| `go vet -tags=integration ./...`, `golangci-lint run --build-tags=integration` | Passed with zero lint issues |
| `make workflows`, `sh -n script/integration`, `git diff --check` | Passed |
| Go 1.27.5, `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` | No vulnerabilities found with v1.11.0 |
| `go test -coverprofile=... ./...` | 92.7% statement coverage in the default suite |
| Focused race and shuffle checks, 50 repetitions | Passed concurrent refresh, waiter cancellation, abandoned login, logout ordering, shared recovery budget, write deadline and simultaneous iterator reuse |
| Fuzz targets, 3 seconds each with two workers | Passed `FuzzNodeSearchResult`, `FuzzJSONFields`, `FuzzWireScalars`, `FuzzPortPath` and `FuzzReportRef` |
| `make integration` with race detection | All 79 default operations, 34 default reports plus one custom report, user lifecycle and tenant isolation passed. The fixture removed its containers, network and volume. |
| Downstream compatibility | Compiled a consumer’s device package with `go test -run '^$'` in a temporary workspace resolving this checkout. No downstream test cases ran. |

GitHub could not allocate hosted ARM64 runners for the initial release checks.
The v0.2.0 release uses macOS Intel on GitHub and local macOS ARM64 for
the same checks. Future runs default to `macos-latest` when the temporary
runner selection is unset.

The host's default Go 1.27.4 failed `make vuln` with four standard-library findings. The local scan reported [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052), [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051), [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049) and [GO-2026-7038](https://pkg.go.dev/vuln/GO-2026-7038). The same tree passed on Go 1.27.5. The minimum-version test is a compatibility check. The repository keeps `go 1.27.0` in `go.mod`.

The shared Makefile selects the local toolchain. To reproduce the patched check in one shell command, put the selected Go binary first on the path for that command.

```sh
PATH="$(GOTOOLCHAIN=go1.27.5 go env GOROOT)/bin:$PATH" make check
```

Integration used the digest-pinned Netdisco 2.117002 web image with one worker and two PostgreSQL databases. It checked default queue insertion, one job per import action, job-only filters causing wider skiplist deletion and the independent tenant's remaining state. The lab database starts with a queued job because this installation cannot preserve forwarded JSON bodies. Patched tenant deployments were simulated only with injected HTTP transports. No backend worker, real device collection, production service, remote CI or release is covered.

## Historical record · 2026-11-07

Working branch: `refactor/netdisco-2.117-api`, based on `6ccf7f0875d46b9855a49c26e69eda9e1bd16909`.
Upstream: Netdisco 2.117002 / `29324b9b89be895d12cb2614143fc14c4b61ae88`.

| Check | Result |
| --- | --- |
| `GOWORK=off GOTOOLCHAIN=go1.27.0 go test ./...` | Pass on the minimum language/toolchain version |
| `GOWORK=off GOTOOLCHAIN=go1.27.3 go test -race -shuffle=on ./...` | Pass |
| `GOWORK=off GOTOOLCHAIN=go1.27.3 go vet ./...` | Pass |
| golangci-lint v2.15.0, including `--build-tags=integration` | 0 issues |
| gopls v0.24.0 diagnostics / modernization checks | No diagnostics on production and contract test files |
| `govulncheck@latest` using Go 1.27.3 | No vulnerabilities found |
| `go mod tidy` | No change; no external runtime dependencies or go.sum |
| `actionlint`, shell syntax, `git diff --check` | Pass |
| Pinned Swagger checksum/version and derived operation manifest | Pass, 79 operations |
| Fresh `GOTOOLCHAIN=go1.27.3 ./script/integration -v` | Pass with `-race`; all 79 default operations observed successfully |

The final integration run used unique project
`go-netdisco-integration-1794070218-90490`, a fresh real schema and synthetic data.
It passed after the final production decoder/filter changes. The script removed
its containers, network and database volume. Earlier investigation projects were
also removed.

The integration uses one web worker. Upstream multi-worker session behavior,
logout versus explicit revocation, queued imports versus completed processing,
and the real-device verification boundary are described in
[upstream contracts](upstream-contract.md). No production devices or collector
workers were used. This record captures local checks before publication. Current remote CI and
publication evidence is recorded in [GitHub Actions](https://github.com/gatework/go-netdisco/actions)
and [Releases](https://github.com/gatework/go-netdisco/releases). No deployment
or real-device acceptance is implied by these checks.

### Earlier node decoding measurement

`go test -run '^$' -bench BenchmarkNodeSearchDecode -benchmem -count=10 -benchtime=100ms` measures the public `encoding/json` compatibility path with 100 and 10,000 address matches. On Go 1.27.4 / darwin arm64 / Apple M5, a top-level token-stream decoder candidate reduced B/op by 8.5% and 7.9%, but increased time by 14.3% and 18.1% (benchstat, n=10). That candidate was rejected at the time. The later review tested a different implementation. These synthetic results do not establish production HTTP throughput or peak-memory improvements. The benchmark remains for future comparisons.
