Run `./script/integration -v` from the repository root. Docker Compose and the
Go version in `go.mod` are required. The script creates a unique project, waits
for readiness, verifies the running Netdisco version, runs the public API tests
with the race detector, and removes that project's containers and volumes on
exit. PostgreSQL is not published; HTTP uses an ephemeral port on 127.0.0.1.

The three official images are pinned by multi-platform digest in `compose.yaml`.
Their release labels and the running Perl application identify Netdisco
2.117002. The upstream source reference is
`29324b9b89be895d12cb2614143fc14c4b61ae88`. PostgreSQL uses schema version 104.
The backend image only deploys the schemas and seeds data, then exits. No
backend worker or scheduler runs. The project bridge disables IP masquerading.

All accounts, passwords, tokens, cookie keys, MAC addresses, device names, and
addresses in this directory are synthetic test fixtures. They are suitable only
for these disposable localhost databases. The default database verifies one
queued job per import and reads the stored `subaction` through `Queue.Jobs`.
Both tuples must survive each batch, including an explicit VLAN zero, an IPv6
address and omitted DNS. The lab database starts with one discover job because
the stock tenant forward can lose raw POST and PUT bodies. Tenant body writes
stay disabled.

An operator with the `port_control` role scoped to 192.0.2.10 submits individual
`cf_owner` changes to a device and a port. Both are read back immediately.
The test also checks that the operator cannot change the other device or
enqueue a discover job, that a reader cannot change the port and that no jobs
are queued by these actions.

Unique backend names identify skiplist records on two devices in both
databases. The suite observes them through `Queue.Backends` before and
after action, device, status and full deletion. The lab and default jobs have
different actions so a read or delete against the wrong tenant is visible.
The count returned by a delete covers jobs alone. No worker execution or
real discovery is tested.

The suite checks all 79 method and path pairs against the independent
`testdata/upstream/operations-2.117002.json`. It excludes tenant bootstrap
traffic and requires the behavior checks to pass before reporting coverage.
Each of the 35 typed calls across 34 report routes must return a row with
specific seeded values. The suite also checks discovery of the exact set of
default and custom reports, a configured SQL report, read-only permissions,
credential login, token provisioning and revocation, tenant isolation,
pagination, port and node search variants, and optional relations.

`testdata/upstream/swagger-2.117002.json` is an independent official-demo
snapshot with its source and SHA-256 in `provenance.json`. The small JSON files
under `testdata/upstream/runtime-2.117002/` were captured from this pinned
runtime with the original seed data. They establish joined-object cardinality
and scalar representations. The expanded seed now exercises additional rows.

Netdisco's logout success is not a remote revocation guarantee. In the pinned
runtime, a token-only logout leaves the token valid; independent Python and Go
requests also observed cookie-backed logout leave it valid after preceding
denied requests. Tests use the administrative revocation endpoint and a fresh
client's subsequent 401 to prove revocation. Multiple web workers also showed
intermittent tenant-session failures after denied requests. The fixture uses one
worker for deterministic isolation; a passing suite does not claim to fix that
upstream multi-worker behavior. Recovery in the client remains bounded.
