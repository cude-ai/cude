# Moving an earlier installation to cude

The project name is **cude**. Its website is [cude.ai](https://cude.ai). Each installation has its own private hub URL. Use that URL for runner enrollment and the public origin of that hub for provider callbacks.

## From 0.27.0-preview.8 to 0.28.0-preview.8

Follow the [distribution and recovery guide](distribution.md). Keep work paused until the Hub and all Runners are upgraded. Existing features retain their identities, revisions and decisions. After writing typed records, return to 0.27 only by restoring the coordinated pre-upgrade backup. Earlier clients cannot preserve new work item metadata. See [Work Items](work-items.md).

## From 0.26.0-preview.8 to 0.27.0-preview.8

Follow the [verified distribution and recovery guide](distribution.md). Keep a coordinated backup and both images until all organizations pass their checks. Install the new manager first. The default Hub update now verifies a tagged bundle with the GitHub CLI. A trusted local `--source` checkout remains available. Use the 0.27 manager for `cude hub rollback` and `cude runner rollback` before restoring the old manager. Both releases use storage format 2.

## From 0.25.0-preview.8 to 0.26.0-preview.8

Drain work and take a coordinated backup of Hub, database and Runner state. Save each organization's audit checkpoint outside the Hub. Update the management CLI, Hub and Runners together. Storage stays at format 2. Existing schedules, CLI sessions and machine limits require no migration. Compare the checkpoint, verify the intended pause state and check `/readyz` in each organization before resuming work.

See [operations and recovery](operations.md) for the read-only diagnostics commands. Review local Runner health separately. For rollback, restore the matching binaries and coordinated backup.

## From 0.24.0-preview.8 to 0.25.0-preview.8

Drain work. Back up the Hub, database, private keys, Runner state and matching binaries together. Check that private key and identity files are regular files accessible only to their owner (mode `0600`). Replace symlinks with the correct private files before restarting. Upgrade the CLI, Hub and Runners together. Storage stays at format 2.

Review [organization roles](security.md) before resuming the queue. Administrators now manage machine pairing, shared agents, grants and subscription settings. Review old MCP grants and reconnect any revoked Runner using a fresh identity. The next Hub event incorporates the retained history into the audit chain. Save a separate checkpoint for each organization.

Restore the coordinated backup for rollback. Older binaries cannot enforce access revisions, retired identities or audit continuity. Review restored credentials and compare external checkpoints before reconnecting clients.

## From 0.23.0-preview.1 to 0.24.0-preview.8

Drain work and take a coordinated backup of Hub, database and Runner data with the matching binaries. Update the management CLI, Hub and Runners together. Storage stays at format 2. Existing connection groups remain organization-wide and previously unbound Runner sessions keep independent capacity. Review [subscription owners, sharing and routes](provider-reliability.md) in each organization before resuming the queue. Check model access on the updated Runners. No CLI credentials are transferred. Restore the coordinated backup for rollback since previous versions cannot enforce personal bindings or interpret the new recovery evidence.

## From 0.22.0-preview.9 to 0.23.0-preview.1

Stop writers and back up the Hub, PostgreSQL and Runner data together. Keep the matching binaries. This release retains format 2, the organization directory and current project identities. Update the CLI, Hub and Runners together before using [feature planning](feature-planning.md). Existing jobs and manually created tasks keep their review flow. Automatic task revisions default to zero. Review autonomous project settings and model assignments before requesting a plan. Restore the complete pre-update backup for rollback. Older clients cannot preserve new plan and review fields.

## From 0.22.0-preview.8 to preview.9

Back up both Hub and database volumes together before updating. Preview.9 keeps format 2, registers the initial workspace in the organization directory and preserves existing projects, jobs and Runner registrations. The CLI setup owner may rename that workspace and create [additional organizations](organizations.md). Install matching Runners and use fresh data directories for each new workspace. Restore the complete pre-update backup to roll back.

## 0.22.0-preview.8 breaks storage compatibility

Use a separate fresh installation, including new Hub, PostgreSQL and Runner data directories. There is no automatic conversion from format 1. An existing database is refused. Preserve previous volumes, keys and binaries together for rollback. The historical upgrade instructions below only apply to their named versions. See [Hub scheduling](scheduling.md).

## Fresh installation

Install the [management CLI](../README.md#install-the-cude-cli) and run `cude hub install`. Compose uses project `cude` and a separate `hub-data` volume by default. Docker publishes the hub on loopback port 7411. Set `CUDE_PORT` if that port is in use. The management CLI stores settings in `~/.local/share/cude`. The native runner uses `~/.cude` for its private data by default. A fresh installation does not import other installations.

## Upgrade from 0.20 to 0.21.0-preview.8

Upgrading from preview.1 keeps saved rules. They become active gates for matching repository drafts. Review policies, Runner account privileges and trusted membership before running checks. Earlier suggestions alone cannot trigger a run. Completed features stay closed. No checks execute during migration.

Finish active work. Back up the Hub data, PostgreSQL and all Runner directories together. Update the CLI, Hub and Runners while retaining their data paths and enrollment. There is no SQL schema migration. Existing boards start without check profiles. The Hub adds the QA Agent starter to earlier catalogs without overwriting existing specs or changing assignments. Assign a model only if you want AI advice. Existing project workflows, task approvals and completed features keep their previous meaning.

[Scan repository checks](check-profiles.md) on demand after mapping a trusted clone. No scan or model request runs during upgrade. A previous binary may discard profiles. Restore the matching backup when rolling back.

## Upgrade from 0.19 or the first 0.20 preview to 0.20.0-preview.2

Finish active work. Back up Hub data, PostgreSQL and each Runner directory. Update the CLI, Hub and Runners together. Retain the current enrollment and data directory. No database migration or local repository binding is required. New [execution records](agent-execution.md#inspect-local-executions) begin with the first eligible action after upgrading. The Runner preserves leftover job directories on restart. Inspect warnings before retrying interrupted work. Include the local execution history in backups. Existing records stay readable on the Runner. Sharing is disabled by default. To enable [the Executions page](agent-execution.md#view-executions-in-the-workspace) for one session, use `cude runner start --share-executions` after updating all components.

## Upgrade from 0.14 through 0.18

Finish active work. Back up the Hub, database, private settings and each Runner directory together. Run `cude update` on each machine, `cude hub update` on the Hub and `cude runner update` on each Runner. Keep the existing enrollment and data paths. Older projects retain their revisions and default to hybrid branching with manual merge authority. Use a matching 0.19 Hub and Runner for [Git planning](git-planning.md). Custom planning settings require the PostgreSQL-backed Hub. Preserve that database during migration. Importing an orphaned board with custom settings into a new Hub is blocked until its history is recovered. Verify personal MCP access and the exact project history after recovery.

## Upgrade from 0.13

Read the [storage and recovery guide](project-history.md). Stop idle Runners and preserve the original Hub volume and Runner directories. Update the management CLI first, then the Hub, then each Runner. Keep the existing enrollment. Wait for project imports to finish and compare task counts, feature scopes and acceptance before resuming work. Future upgrades must preserve both persistent volumes. Never use an older binary with migrated data.

## Upgrade from 0.11 or 0.12

Back up Hub and Runner data and finish any active job. Update the management CLI on every machine with `cude update`. Run `cude hub update` on the Hub. Stop each idle Runner, run `cude runner update` and reconnect with `cude runner start`. Keep the same data directories and enrollment.

Check existing project counts and acceptance history first. Older runners cannot supply the comparison. Earlier approvals keep their original meaning. Existing scopes have no inferred task links or final targets. For open work, edit scope deliberately and verify merges again. Confirmed history stays locked. Review shared repository read access before comparing file contents. Restore the pre-upgrade backup if a rollback is required. Older runners may discard new fields when saving a board.

## Upgrade from 0.10

Back up both data directories and stop active work. Run `cude update` on each machine, `cude hub update` on the hub and `cude runner update` on each runner. Restart runners with `cude runner start`. Unconfirmed features now require fresh access to every linked repository at acceptance. Existing completed features retain their original evidence. To stay on a specific version, extract the tagged source and use `bash install.sh --source .` and `cude hub update --source .` from that directory.

## Upgrade from 0.9

Stop active work and back up the original Compose volume, private environment file and runner data. Set the same `COMPOSE_PROJECT_NAME` on the first managed install. Put the original private configuration in `$CUDE_HOME/hub/hub.env` before installation. The default `CUDE_HOME` is `~/.local/share/cude`. Use `cude hub install` once, then `cude hub update` for future revisions. The CLI keeps the source directory of previous builds. Remove obsolete source snapshots only after verifying the upgrade. Never delete the volume during updates.

Install a matching managed runner against the same trusted URL, using the original `--data` path. Previously approved drafts remain locally approved. They do not gain merge evidence automatically. Existing archives are preserved. An older runner needs an update before archiving new projects.

## Existing Devrelay installation

| Setting | Earlier release | cude |
| --- | --- | --- |
| Executable | `devrelay` | `cude` |
| Runner downloads | `devrelay-<os>-<arch>` | `cude-<os>-<arch>` |
| Native data directory | `~/.devrelay` | `~/.cude` or the explicit `--data` argument |
| Container volume mount | `/var/lib/devrelay` | `/var/lib/cude` |
| Configuration names | `DEVRELAY_*` | `CUDE_*` |
| Public hub origin | `DEVRELAY_PUBLIC_URL` | `CUDE_PUBLIC_URL` |

1. Keep the existing installation running separately when evaluating this preview. Use fresh runner directories and distinct loopback ports. Changing the product name never authorizes a data transfer.
2. Before a deliberate migration, stop the old hub and runners. Back up the entire hub volume and each runner's data directory. Retain the old installation for rollback. Keep the encrypted integration store and its key together in the same private backup.
3. For an existing Docker hub, use a private copy of its volume for the new installation, with the original `data` directory at the root of the volume. The new hub reads `/var/lib/cude/data` inside the container. Preserve ownership and permissions. Do not mount one writable volume into two active hubs.
4. Update the environment variable names for the hub and any optional runner discovery configuration. Preserve the hub address, including the port, for existing pairings. Check the exact callback shown by each integration. Finish pending sign-in flows again after switching. The public website is independent of these settings.
5. Update automation and service commands. For a native runner, the existing explicit data directory can be retained after backup. For example, use `--data "$HOME/.devrelay"` on the same host, with the same hub address and scope. Only one runner may own a data directory at a time. Existing boards can reference their original absolute paths.
6. Open the fresh private dashboard link. Verify the machine inventory, assignments, provider status and boards. A change to the hub origin or a fresh machine identity can require a new pairing. Existing agent login sessions stay on their original machines.

A regression test uses synthetic data to check that the encrypted v1 store still opens. No real installation was migrated as part of this release. Earlier design reviews and their captures keep the name they used at the time.
