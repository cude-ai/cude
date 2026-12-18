# Organizations in one Cude Hub

A Hub installation has one owner and one or more organization workspaces. The local administrator created during CLI setup is the Hub owner. The owner's private dashboard link opens that identity. It rotates at Hub restart. Anyone holding that link can act as the owner. Restrict access to the Hub host, Docker daemon and dashboard link. Give teammates the organization's invitation link.

## Create and switch

1. Open the owner's private dashboard with `cude hub dashboard`. Select **My organization** in the header and choose **Rename current** to name the first workspace.
2. Select **New organization**, enter a unique name and choose **Create organization**. The Hub opens the new organization as its first administrator. Renaming a workspace preserves its ID, membership, Runner URLs and callbacks.
3. Configure **Settings → Single Sign On** in that workspace and register the displayed redirect URI. Invite each user in **Settings → Invitations**. Existing users and pending invitations are never copied. Users must accept each invitation through the corresponding organization sign-in link.
4. Open **Machines → Connect machine** in the target organization. Follow its generated installation command. Configure each integration and assign the agents required by this organization.
5. Users with several active memberships select the organization name and choose **Switch**. Switching opens Projects and discards unsaved forms, filters and page selection. Running jobs continue in their original queue. Separate tabs can use different organizations.

| Capability | Hub owner | Organization Admin | Member |
| --- | --- | --- | --- |
| Create or rename an organization | Yes | No | No |
| Open workspaces | All workspaces created by the owner | Active memberships | Active memberships |
| Configure SSO, invitations and roles | Yes | Within that organization | No |
| Work on projects and assign project teams | Yes | Within that organization | Within that organization |
| Configure Runners, shared agents, integrations and subscription defaults | Yes | Within that organization | No |
| Check Hub audit integrity and revoke user sessions | Yes | Within that organization | No |

See [organization access and audit integrity](security.md) for role boundaries and recovery steps.

The Hub matches a returning person using the verified OIDC issuer and subject. Matching email alone cannot connect accounts. Providers issuing a different subject per client create separate account identities. Each organization has a separate SSO configuration and session. On a switch the target requests sign-in if its own session is absent, belongs to another account or has expired. Suspension removes that membership from the switcher. Roles, sessions and MCP tokens for other organizations stay independent. Sign out of each workspace when using a shared browser.

## Data ownership

A new organization receives fresh instances of the built-in agent and workflow templates. Custom specs, revisions, assignments, model settings and subscription groups stay in their source organization. Projects, task conversations, knowledge, history, merge evidence, approvals, jobs, notifications, machine registrations, integration grants, bot credentials, MCP tokens and audit events are scoped to one organization.

The original workspace keeps the root URL. Additional workspaces use `/o/<id>/`. Copy the server URL from **Settings → MCP** and register the exact URLs shown for OIDC and each development integration. Preserve the path prefix through any reverse proxy. Use the same organization URL without a trailing slash for `cude jobs --hub`. The owner can select a bot registry with `cude hub bot --organization <id> list`. Omitting the option targets the initial workspace.

Runner pairing codes, keys and local directories belong to a single organization. Use a fresh installation and working directory for each. The commands in the pairing dialog set a separate `CUDE_HOME` and `--data` for additional workspaces. Use the same values for subsequent starts and updates. Runner processes retain their OS account's access. Use separate accounts or VMs, checkouts and provider logins when machine-level separation is required.

## Provider configuration

The initial organization uses its existing environment variables. For additional organizations, get the organization ID from the switcher and set `CUDE_ORGANIZATION_PROVIDERS` in the private Hub environment file. Its value is a single JSON object indexed by organization ID. Each entry contains that organization's [provider settings](cude-Integrations-v1.3.md). Replace all example values before use.

```dotenv
CUDE_ORGANIZATION_PROVIDERS='{"0123456789abcdef01234567":{"CUDE_GITHUB_CLIENT_ID":"example-id","CUDE_GITHUB_CLIENT_SECRET":"example-secret"}}'
```

Restart the Hub after changing this file, then connect and select resources within each workspace. Missing or invalid settings leave the corresponding provider unconfigured. No credentials are inherited from the initial workspace. Keep this file and the Hub volumes private.

## Storage and upgrades

The bundled Hub continues to use one PostgreSQL database. The database binds the installation to its original volume. Organization keys partition projects, slots, revisions and jobs. Each additional organization has a separate private directory under `organizations/<id>`, including its own keys and encrypted access store. A standalone Hub without PostgreSQL uses an encrypted directory index and has no central job scheduler. Keep the Hub and PostgreSQL volumes, the environment file and each separate Runner directory when backing up. This preview assumes one trusted installation operator and uses application-level isolation. It does not isolate a workspace from the host or database administrator.

On first startup from preview.8 the Hub registers the existing workspace in the organization directory and updates its two foreign keys in one transaction. Existing project IDs, history, jobs and Runner keys remain attached to that workspace. Back up before upgrading and restore the complete matching backup when rolling back. Format 1 still requires a separate installation. There is no cross-organization move, copy, export or deletion action.

## Verification

Run `go test -race -count=1 -run TestOrganizations ./internal/relay` with `CUDE_TEST_POSTGRES` set to an isolated test database. Build the UI and binary, then run `node scripts/test-organizations-ui.cjs bin/cude` with Puppeteer Core and `CHROME_PATH` configured. The script starts a disposable native Hub and exercises the owner interface at four widths. The Compose test also enrolls a Runner into a second organization and checks both registries and scheduling policies after restart.
