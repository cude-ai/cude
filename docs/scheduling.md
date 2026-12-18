# Hub scheduling

Use a fresh PostgreSQL-backed Hub and matching Runners. Format 2 changes project identity and the execution protocol. The Hub refuses format 1 data. Keep previous volumes separate. The standalone development mode without a database retains the local command loop and has no central queue.

## Run a feature

1. Enroll a trusted Runner. Run `cude runner start --concurrency 4 --capabilities linux,frontend` to advertise four concurrent job slots and two additional labels. The default is one slot. Supported values are 1–64. Installed development tools and mapped repositories also contribute capabilities. A slot executes one job and one model step at a time.
2. Open **Jobs → Scheduling settings**. Select an agent and enter an ordered list of model IDs present on eligible Runners. A global model list removes the need to assign the agent to each machine. With no global list, the Hub uses explicitly configured machine profiles or the same exact profiles from the project machine. Sign in locally on each Runner.
3. Save a feature with its required tasks. Select repository files for each code task. The Hub reads and binds the base commit and selected files through the existing provider integration. An administrator chooses **Approve development plan**. The Hub adds new backlog tasks in a single transaction. An unscoped connected code task waits for file selection on the task. Documents and reports require no checkout. Standalone modules share index.mjs.
4. Follow **Jobs → Queue**, **Running** and **Blocked**. Open a row for its current reason, prerequisites, timestamps, attempts, model and local execution reference. Inspect local detail with `cude runner executions` on the executing machine. Use **Notifications** to track attention items, mute categories and mark items read. Read state belongs to the signed-in user.
5. Review the exact draft and run any required checks. A dependent task needs approved, revision-matching output, passing local checks and a current applicable quality gate. Reviewing an unrelated task does not stop scheduling. The task editor rejects missing, duplicate, self-referential and cyclic dependencies.

The default mode is supervised. Manual plans hold jobs for explicit start. In 0.23, autonomous projects allow one additional planning round and optional [bounded rework](feature-planning.md) for newly planned tasks. The default revision allowance is zero. Product Owner recommendations require human review. The merge setting is separate. Feature completion always requires all development steps and verified merges into all intended branches. Cude never operates external pipelines or deployments.

## Placement

The Hub chooses a Runner when workers poll. No inbound Runner port is needed. Runners default to all eligible projects. Configure selected project IDs, multiple group names and capabilities. Project and agent placement support automatic, preferred, pinned and group selection. Required capabilities and enrollment still apply. Draining stops new placements while current jobs finish. Pause suspends new assignments and permits result delivery.

The scheduler considers active slots, configured tools, CLI authentication, model profiles, subscription availability and locality. A conversation has precedence over background work. P1 through P3 age every ten minutes. Equal priorities prefer the least recently served project, then creation order and job ID. Tasks against the same source file, lockfiles, ordered migrations or the same standalone module are serialized. Independent files use separate worktrees. This version does not infer non-overlapping line ranges. Assemble and verify combined changes before merging.

In **Integrations → Subscriptions**, associate a CLI, owner and participating Runners with a capacity group. The optional OpenCode link shares a Codex group's limit and quota cooldown. One Runner/provider pair can belong to one group. Without a group each Runner/provider is tracked separately. Configure real shared subscriptions before starting jobs. Group membership changes require active work to finish. The Hub conservatively reserves one slot per distinct required agent and subscription for the duration of a job. Zero means no added limit. Slots and provider limits still apply.

Priority fallback selects the first eligible configured model. Fixed keeps the first profile. Balanced prefers the least used available group. A quota failure cools down the shared subscription for the reported retry delay or an estimated five minutes. An authentication failure isolates the affected Runner login until refreshed. See [subscription management and recovery](provider-reliability.md) for retry limits and checkpoint behavior. Cude does not infer remaining provider quota or distribute credentials. A validated task checkpoint carries completed steps, draft and checks to the next attempt. An interruption without a checkpoint may repeat model calls. Check provider usage after an outage.

## Repository access and development commands

A mapped full clone takes precedence. Without a mapping the Runner uses local Git authentication for the shared GitHub.com or GitLab.com repository. It caches the clone under its private data directory, fetches subsequent revisions and verifies the requested commit. The Hub does not send Git credentials. A mapped clone must already contain the required objects, including any reviewed heads. Use a mapped clone for a private host or a fork head unavailable from the project remote.

Development setup uses a separate detached checkout. The first matching root manifest selects pnpm, npm, Go or Python dependency installation. A project setup command replaces automatic detection. Optional cleanup runs even on setup failure. These shell commands and package scripts run as the Runner account. Only enroll machines and repositories trusted by your team. The machine owner controls host access, secrets, network and resource limits. Cude does not add per-command approval. Check runs use their own reproducible candidate and baseline trees and saved steps.

## Consistency and recovery

One Hub manages an installation. Each [organization](organizations.md) has its own queue, placement rules, subscription groups and Runner registry. Project IDs derive from the organization and project key. The original Runner remains the board editor and stores approved files. Other eligible machines can execute queued jobs, including while that editor is offline. Reconnect it to edit or view its synchronized local board.

The Hub keeps an in-memory scheduling index backed by authenticated, encrypted PostgreSQL records. Each mutation compares the expected row version. A job attempt has a random lease, a 90-second deadline and renewals roughly every 20 seconds. A Runner cancels its worker before an unrenewed lease expires. The Hub rejects a stale, duplicate, revoked or wrong-machine result. The terminal job update and project revision commit in one transaction. Only the matching task, conversation reply, suggestion set, profile or verification record is incorporated. Unrelated sibling results survive. On reconnect the editor can advance from a known earlier checksum across job-only revisions. Unknown board changes still require investigation.

The Hub checks effective task inputs, dependencies, project status, knowledge and feature scope before assigning or consuming a result. Changed inputs invalidate affected work. Review the changed scope and approve a new plan. Cancellation requests stop the affected process group. Jobs with uncertain setup or verification effects require inspection before manual retry. Safe interruptions have at most three retries after approximately 15 seconds, one minute and five minutes. A checkout failure before execution can move to another Runner. Repository test failures and user cancellations stop the job. A blocked review can trigger a new attempt only under the project's planned task revision policy.

Default deadlines are 60 minutes for development and checks, 30 for planning, 15 for discovery and 10 for conversation. A silent stage generates a warning after 15 minutes. Silence alone never cancels a job. Zero disables a deadline. Terminal summaries default to 180 days, attempt details to 90 days, local verification logs to 14 days, failed workspaces to seven days and unused caches to 30 days. Local pruning runs while idle and preserves unknown entries and verification summaries. Project evidence, accepted versions and audit history have independent lifetimes. Zero disables the corresponding age-based purge.

## Clients and verification

Use the native CLI or the management CLI with the Runner installed. Pass the private dashboard key on standard input. Keep it out of arguments and shell history.

```sh
cude jobs --hub http://127.0.0.1:7411 --op list < /private/path/dashboard-key
```

Mutations accept the current job ID and version for start, priority, retry and cancel. Use the scheduling version for pause, resume, drain and enable. The scoped MCP tools include cude_jobs, cude_job, cude_queue, cude_job_attempts, cude_job_dependencies, cude_blocked_jobs, cude_runner_capacity, cude_scheduling_status and cude_notifications. Work access can enqueue via cude_run_task, start held manual jobs, cancel, reprioritize, retry and mark notices read. Manage access controls pause, resume and Runner draining. Human decisions stay in the dashboard.

Run `go test -race -count=1 -run TestSched ./internal/relay` with CUDE_TEST_POSTGRES set to a disposable database. Run `node scripts/test-jobs-ui.cjs` after building the UI. The capacity simulation sorts 10,000 synthetic jobs and places 500 against 100 synthetic Runners. It does not measure PostgreSQL, network or provider latency. Use the isolated Compose suite for native two-Runner acceptance. Production load and live subscription behavior still need separate testing.
