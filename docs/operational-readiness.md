# Operational readiness

Cude remains a developer preview. Run these checks on a disposable test host, with all real credentials removed. Keep owner-operated downstream infrastructure outside this exercise.

## Repeatable checks

| Area | Verification |
| --- | --- |
| Service health | Exercise the [operations drills](operations.md#repeatable-targets). Keep the measured latency, outage interval and cold restore time with the test environment details. Use a disposable local Docker engine. The script starts a separate loopback-only disposable PostgreSQL fixture for SQL tests when Go is available. |
| Access and audit | Follow the [two-organization checks](security.md#check-on-a-disposable-installation). Record the checkpoint before backup, compare after recovery and review all restored grants before reconnecting clients. |
| Distribution | Follow the [release evidence guide](distribution.md#release-evidence) and check the published attestations. The clean Compose test checks the release version, Hub license, permissions, every bundled legal notice and the hashes of all four downloadable Runner builds. |
| Recovery | The Compose test stops both synthetic Runners and the Hub and database. It exports each stopped data volume and restores it into a fresh, isolated Compose project. The restored Hub must read the original catalog, offline machines, project history and metrics. The old dashboard key must fail. |
| Update and restart | The test removes the isolated copy and starts the original installation through the CLI update path. It checks the same history before and after reconnecting the original Runner. The CLI test simulates failed and interrupted Compose commands, checks the original source pointer and private settings and exercises the following successful update. |
| Access | Verify the old admin link is invalid and one revoked Runner cannot reconnect or read records. Verify OIDC membership and expiry against the local test issuer. |
| Compatibility | Exercise existing boards without knowledge, ID collisions across Runners, same-board retries, stale grants and disabled legacy actions. The Hub rejects revisions that remove or rewrite saved project references. |
| Runner execution | Check [execution history](agent-execution.md#inspect-local-executions) on both disposable Runners. Compare the CLI with the opt-in Executions page, then check that disabling sharing stops web reads. Exercise cancellation with an unrelated process, a restart with interrupted work, an unexpected directory replacement, model fallback and independent SHA-1 and SHA-256 worktrees. Confirm a dirty source checkout is unchanged. |
| Local task bundle | Verify the MCP plan against saved Runner state. Import a two-file bundle, check the parent, file modes, content and repeated commit ID, then test stale branches, changed plans and output collisions. |
| Sandbox bot | Check approved revisions with a dedicated identity. The private control socket and read-only HTTP fixtures cover the automated checks. Record [live sandbox evidence](bot-preflight.md) separately before enabling any writes. |
| Provider failures | Use simulated tools and HTTP fixtures for quota fallback, failed authentication, invalid responses, stale decisions and partial merges. Never use customer repositories or accounts. Separately run the [opt-in live checks](provider-reliability.md#verify-the-release) under a dedicated test identity before claiming live compatibility. |

Run from a clean checkout with the Node and Go versions from CI, Docker Compose v2 and a dedicated Docker context.

```sh
npm ci
npm run build
go mod verify
go vet ./...
node scripts/test-executions-ui.cjs
node scripts/test-operations-ui.cjs
CUDE_TEST_SSO_BROWSER=1 CUDE_TEST_EXECUTION_BROWSER=1 go test -race -count=1 ./...
python3 scripts/test-cli.py
python3 scripts/test-docker.py
```

For the SQL-specific Go cases, set CUDE_TEST_POSTGRES to a disposable test database as described in [project history](project-history.md). For native subscription checks build a temporary executable and run the following commands.

```sh
testdir=$(mktemp -d)
go build -trimpath -o "$testdir/cude" ./cmd/cude
python3 scripts/test-subscriptions.py "$testdir/cude"
```

## Recover an interrupted upgrade

For the supported 0.26 to 0.27 transition, follow the [pending upgrade procedure](distribution.md#recover-a-failed-change). Stop writes and inspect the actual running version with `cude hub version` and `cude hub status`. An unchanged CLI pointer cannot establish which containers or database writes survived an interruption. Preserve the failed state separately. Follow [restore or roll back](project-history.md#restore-or-roll-back) on an isolated host and compare project IDs, head revisions, saved scopes, authorization records, machine assignments and task counts with the backup. Restore the matching Hub, PostgreSQL and Runner data together. Never connect the test copy to live Runners. Verify user membership, revoke stale sessions and repeat post-backup revocations before allowing normal access. Keep the original installation offline until the restored copy is accepted.

## Before declaring a stable release

- Rehearse cross-version upgrades and rollback with representative data volumes and matching Runner backups on supported hosts. Record measured recovery time and the acceptable recovery point.
- Obtain a separate security review of identity, socket and container isolation, Hub encryption keys, subscription handling, provider permissions and artifact integrity. Distribution checksums alone provide no independent signature.
- Test real provider identities in dedicated sandbox repositories before considering any bot writes. Current merge authorization records intent. A human performs the merge externally and Cude verifies the result.
- Retain the personal-use terms, third-party notices and the restriction on organizational use. Confirm release documentation matches the published tag.
