# Project history and recovery

## Where data lives

Compose runs one Hub and one PostgreSQL 17 instance. Only the Hub and PostgreSQL mount the Unix socket. The database has no TCP listener. The application role owns its schema and has no cluster administration rights. Access to the Docker daemon or the socket grants access to the data. Use a private host.

- Keep the entire `hub-data` volume, including the registry, identity key, installation ID and storage binding.
- Keep the entire `project-data` volume. The Hub stores encrypted snapshots and revision summaries here. Identifiers, revision numbers, timestamps and checksums remain visible to the database. The socket volume is disposable.
- Keep each private Runner directory, including its original key, state, boards, workspaces and accepted files. A snapshot can include generated source, reviews and conversations. Treat both backups and the running Hub as sensitive. The history endpoint returns a limited view and never serves a checkout or conversation.

A standalone development Hub can opt in using `CUDE_DATABASE_URL` with a dedicated database and schema. Use a protected socket or TLS with certificate verification. Never share a database between installations. A Hub bound to a database refuses to start without it. A native Hub that has never been bound can still operate without history.

## Import and inspect

1. Stop idle Runners. Make an offline backup before updating the management CLI, Hub and Runners. Keep their existing enrollment and directories.
2. Start the new Hub and reconnect each updated Runner. On upgrade the Runner preserves old state and board files alongside the originals with a `.pre-0.14` suffix. A differing backup stops the upgrade. Preserve these files until the migration is verified.
3. The Hub imports the active board and requests missing inactive boards one at a time. Installation, machine identity and local project ID determine project identity. Names can repeat. Importing the same board again leaves the revision unchanged. The initial import records the system as actor. Earlier user identities are not inferred.
4. Open **Projects → History**. Inspect the task totals, last decisions and feature results. Select a revision to see the recorded evaluation. Filtering applies to one page of up to 30 revisions. A disconnected machine with saved records opens its history directly. Opening a revision never changes the working board.
5. The Runner still writes its working board. The Hub accepts completed snapshots using a project-specific revision permit and records the initiating user. A conflicting snapshot pauses changes on the machine. Preserve both copies and compare the latest known good backup before recovery. Never repair by deleting records or re-enrolling the Runner.

A local approval does not establish a merge. History reports the results saved at that time. It does not refresh provider state. Revoking a machine removes access to its history through the workspace. It does not purge the stored revisions. History has no automatic expiration. Monitor database growth and restrict backup access.

## Restore or roll back

1. Stop the Runners and Hub, then stop PostgreSQL. Record the Cude version, PostgreSQL major version, Compose project name and backup time. Preserve both volumes, private configuration and all Runner directories together using a consistent stopped-volume backup. Keep an encrypted copy off the host.
2. Rehearse on an isolated host with the same versions. Restore both volumes under the original Compose project name, preserving ownership and permissions. Restore private settings and the original Runner directories. Never start cloned Runners against the live Hub.
3. Start the Hub first. Check that offline projects, revision counts and recorded verification results match the backup. Reconnect one restored Runner at a time. Verify that reconnection creates no duplicate revisions. If the identity, key or database does not match, stop and recover a matching set.
4. For rollback, restore the previous binaries and complete pre-upgrade backup as a unit. Changes after that backup will be absent. Preserve the newer data separately. Never run two writers against the same installation.

## Local verification

Use a disposable PostgreSQL instance and set `CUDE_TEST_POSTGRES` to a keyword connection string with permission to create a test schema. Run `go test -count=1 -race ./...`. Run `python3 scripts/test-docker.py` with Docker Compose and Node.js installed for the two-Runner install, upgrade, offline history and revocation tests.
