# Organization access and audit integrity

This guide covers 0.25.0-preview.8. The review covers the Hub, Runner and MCP access paths. Independent review, a live provider matrix and host recovery drills remain release work.

## Assign the least access that supports the work

| Action | Member | Organization Admin | CLI setup owner |
| --- | --- | --- | --- |
| Work on projects, tasks and project teams, request plans and run configured checks | Yes | Yes | Yes |
| Use selected repositories and manage personal MCP clients within role limits | Yes | Yes | Yes |
| Pair or retire Runners, install or remove tools, change shared agents and subscription settings | No | Own organization | All organizations |
| Manage integration grants, SSO, invitations, user access and audit checkpoints | No | Own organization | All organizations |
| Set check profiles and merge authority, authorize merges and confirm completion | No | Own organization | All organizations |
| Create or rename an organization | No | No | Yes |

Membership covers the organization's projects. Use [separate organizations](organizations.md) for separate trust domains. Assign distinct Runner installations, credentials and workspaces. The VM owner controls the operating system account, network access, files, commands and resource limits. A local command already in progress may have side effects even if the Hub later rejects its result.

The dashboard sends `X-Cude-Organization` with the workspace ID (`default` for the first organization). The Hub checks an explicit scope against the resolved route, rejects duplicate identity headers and ambiguous session cookies, and rejects query parameters on Hub API requests. Machine clients use their organization URL and bearer. A header does not grant access. Keep the owner link private. Use TLS and keep authorization headers, cookies, callback parameters, request bodies and login terminal output out of logs.

## Revoke or replace access

- **User** — In **Settings → Users → Manage**, choose **Sign out on all devices** to end that person's organization sessions and revoke MCP tokens. The user can sign in again. Choose **Suspend user** to block return. Each access change advances the account revision so restoring the prior role cannot revive old work. The Hub checks eligibility before dispatch and rejects stale scheduled results. Check active work on the VM separately.
- **SSO** — Replace a client secret in **Settings → Single Sign On**, test the new sign-in and retire the old secret at the provider. Keep owner recovery access available. Changing the provider configuration invalidates pending sign-ins, SSO sessions and SSO users' MCP grants in this organization. Ordinary browser sign-out affects the current session.
- **MCP** — In **Settings → MCP**, rotate your active token and copy the replacement once. Scope and expiry stay the same. Update the client immediately. An administrator can revoke another user's token. Review unassigned jobs and retry them under current access. See [MCP access](mcp.md).
- **Runner** — Revoke the old registration before pairing with a fresh identity. The Hub retains revoked identity fingerprints across restarts. A revoked key cannot enroll again. Review the VM and its local logins separately before reuse.
- **Provider** — Review the shared resource selection after reconnecting an integration. Members see selected resources on current grants. For a CLI subscription, end or replace the local session on each affected Runner and verify model access again. The Hub does not copy subscription credentials between machines.

These steps replace access credentials. They do not re-encrypt stored data with a new master key. Preserve matching keys and data together. If a data key may be exposed, isolate the installation and treat all secrets protected by it as compromised. Do not delete keys to force regeneration.

## Verify Hub history

1. Open **Settings → Audit integrity** as an administrator. Choose **Verify again**. A new or upgraded workspace creates its first checkpoint on the next recorded Hub event. Existing retained events enter the chain at that point. The Hub cannot verify their earlier history retroactively.
2. Copy the current checkpoint. Save it outside the Hub with the organization ID, time and event count. Repeat after access changes and before a backup.
3. After recovery select **Compare checkpoint** and paste the saved value. A current match identifies the same head. An earlier match places that checkpoint within the retained chain or at its boundary. An unmatched value can indicate another workspace, an older backup, replaced history or a checkpoint beyond retention.
4. If verification fails or a recent checkpoint is missing, preserve the current files, compare a coordinated backup and investigate before allowing more work. Check restored grants and retired Runner identities. A valid older backup can restore access that was revoked later.

The Hub retains 500 Hub events per organization. It hashes the previous digest, sequence and event using SHA-256. The encrypted identity store protects the retained events, boundary digest, count and current head. The Hub verifies the chain on load and checks for changes to the identity file before writes. An entire valid older store can pass internal verification after a restart. Keep external checkpoints and independent long-term records. Runner reports, repository evidence and third-party logs are outside this chain.

## Check on a disposable installation

Use two organizations, separate test accounts and disposable identities. Verify the following before expanding access.

- A Member can work on a task but cannot pair a Runner or change a grant. A mismatched workspace header fails.
- Suspending the account during sign-in or a scheduled run prevents stale access. Reactivation requires fresh credentials.
- A retired Runner cannot reconnect after Hub restart. Rotating a client invalidates its old token immediately.
- Verify and compare a saved checkpoint before and after a new event. Test recovery on an isolated copy.

See [upgrade notes](upgrade.md), [operational readiness](operational-readiness.md) and [contributor checks](../CONTRIBUTING.md).
