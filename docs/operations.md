# Operating the Hub and Runners

## First checks

Open **Settings → Operations** in the affected organization as an administrator. The snapshot is read-only. Choose **Refresh** for a new measurement or **Save report** to keep the displayed JSON. Check the observation time before comparing two reports. Only the selected organization's aggregate data is included. Reports omit names, identifiers, credentials, paths, prompts, task content and upstream errors. Treat workload and capacity figures as internal information.

From a managed installation, use the following commands. The first targets the initial organization. Replace the example ID with the 24-character ID in the workspace URL.

```sh
cude hub status
cude hub diagnostics
cude hub diagnostics --organization 0123456789abcdef01234567
cude runner diagnostics
```

The Hub command reads the owner key inside the Hub container and calls only the local server. It returns the same JSON as the page. A successful command means the report was obtained. Check `Ready` and `Findings` separately. If the container is down, check its status and storage before attempting recovery. The Hub process must be running to return a report.

On the Runner, diagnostics reads the configured data directory even with the Hub offline. Supply `--data DIR` to inspect another local directory. `Private` and `Jobs` check directory permissions. `Bound` checks the organization marker only. It cannot confirm current enrollment. `History` checks access to the execution directory, including an unused history. The newest 100 record files contribute to `Checked`, `Unreadable`, `Open`, `Interrupted` and `Cleanup`. `More` signals older files. Open records may still be running. This command never signs in, follows a final directory symlink, removes files or repairs state.

## Probe contract

Use GET or HEAD against the organization base URL, including `/o/<id>` for another workspace. Responses disclose only status. The successful GET body is `ok` followed by a newline. Failure returns 503. Unsupported methods return 405.

| Path | Question | Use |
| --- | --- | --- |
| `/livez` | Can the HTTP handler answer? | Distinguish a busy or unavailable dependency from a stopped process. |
| `/healthz` | Does the configured database respond to a ping? | Existing Compose check. Local boards require no database. |
| `/readyz` | Do private directory checks, the identity file, key and configured organization database binding pass? | Check again after an outage or restore. The database query has a one-second budget. |

These probes perform no writes. They cannot establish disk write capacity, provider availability, project correctness or eligibility for a specific job. Restrict probe traffic at the operator-managed proxy. A paused queue, offline Runner or expired subscription can prevent dispatch while the Hub remains ready.

## Interpret the snapshot

- `Online` counts heartbeats less than 12 seconds old. `Slots` sums valid advertised limits from online Runners. `Reserved` counts matched reservations, including stopping jobs. `Stranded` counts active reservations outside those slots, including offline machines. `Expired` counts active leases awaiting reconciliation. Opening the page never advances them.
- `Available` excludes reserved slots, drained Runners, board synchronization problems, pending direct commands and busy machines. It falls to zero while paused or unready. Model access, account capacity, repository mappings, dependencies and placement rules still apply. Physical VM resources remain under operator control.
- The queue card adds `Queued` and `Waiting`. It excludes held work, tasks explicitly waiting for approved prerequisites and future retries. Oldest age uses the original creation time. A five-minute age triggers a check. A long wait can be intentional.
- The first-assignment p95 is the nearest-rank 95th percentile of whole seconds from creation to first recorded assignment, among first starts in the past hour. Missing or invalid timestamps are excluded. Compare `Samples` with the displayed value. The dashboard shows a dash for no samples. Completion, failure and stale counts use current terminal states updated during that hour. Retention and retries can change the sample.

## Incident procedures

| Signal | Immediate action | Confirm recovery |
| --- | --- | --- |
| No liveness response | Check the local endpoint, container status and proxy separately. Preserve logs privately. | Check readiness and the latest audit checkpoint before restoring traffic. |
| Database unavailable | Check socket, volume, PostgreSQL status and free space. Keep the matching volumes together. Do not initialize a replacement database over existing state. | Compare organization readiness, project revisions, queue policy and the audit checkpoint after reconnecting. |
| Identity or registry failure | Stop new work, preserve the affected volume and compare permissions and matching keys with a trusted backup. | Follow [audit recovery](security.md). Recheck restored grants and revoked machines. |
| Offline or draining | Check the VM, local diagnostics, connectivity and organization binding. Review intentional drain settings. | Confirm new heartbeats and available slots in the intended organization. |
| Expired or unmatched lease | Wait for a worker poll. Check the original Runner and inspect any external effects from checks or setup hooks before retrying. | Confirm only the current lease can submit results and the project has one intended revision. |
| Delayed jobs or failed results | Inspect Jobs, task dependencies, resource conflicts and provider limits. Keep deliberate pauses in place until their owner clears them. | Compare two snapshots and confirm that eligible work progresses. |
| Interrupted work or cleanup warning | Inspect local execution history, owned directories and active processes. Preserve uncertain workspaces for manual review. | Check new execution records and confirm the source checkout is intact. Historical warnings remain visible. |

Record the incident start, affected workspace, last verified revision, first passing readiness check and time of the first successful operation. Track unavailable intervals separately from delayed jobs. Use [the recovery guide](project-history.md#restore-or-roll-back) for a coordinated restore. Review access before reconnecting Runners. Owners retain responsibility for downstream infrastructure.

## Repeatable targets

Run the [readiness checks](operational-readiness.md) on an isolated test host. The values below are regression budgets for the disposable fixtures. Measure the actual operator recovery objectives separately.

| Drill | Measurement and acceptance |
| --- | --- |
| Diagnostic reads | 100 synthetic Runners and 10,000 jobs, with 8 concurrent HTTP clients making 64 reads. Every report must agree on 400 active reservations and 100 free slots. Request p95 must stay within two seconds. |
| Interrupted lease write | Cancel a SQL write and reopen the saved Hub. Preserve committed jobs. After expiry, delay the retry, issue one new lease and reject the late result. The test advances a controlled clock. |
| PostgreSQL interruption | Stop the isolated database after stopping test Runners. Keep liveness available, report unavailable storage and recover within 60 seconds of starting the database. Verify the audit head and independent pause state. |
| Cold restore | Export stopped test volumes, import into new volumes and check readiness, catalog, history, metrics, membership of the Runner registry and the exact saved audit checkpoint within 180 seconds. Preserve all records measured at this stopped backup point. |

The [first complete preview drill](https://github.com/cude-ai/cude/actions/runs/50318605987) on an isolated GitHub-hosted Linux runner measured a diagnostics p95 of 171 ms across 64 requests, a database recovery time of 0.68 s and a stopped-volume restore time of 13.28 s. The database test preserved the audit head and independent queue state. The restore matched the saved project history and metrics. The diagnostic load used synthetic jobs and the restore used a small test dataset.

A stopped-volume copy contains no later writes. Measure the gap since the last usable backup to determine potential data loss for a live installation. Test real backup sizes, Runner data, account access and the supported host matrix before setting service commitments.
