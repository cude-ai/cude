# cude

[cude.ai](https://cude.ai) · [Roadmap](docs/roadmap.md) · [Security](SECURITY.md) · [Personal use license](LICENSE) · [Upgrade notes](docs/upgrade.md)

**Personal, non-commercial use only.** Companies and other organizations need [prior written permission from the developer](PERMISSIONS.md), including for internal evaluation. [Read the license](LICENSE).

**Self-hosted agent workspace • 0.28.0-preview.8 • Developer preview**

Run a private dashboard with Docker. Connect your own macOS or Linux machines. Create shared agent specs, select the CLI and model order on each machine, and choose a different team for each project.

## Work Items

Open **Projects → Work Items** to plan a feature, report a bug, improve behavior, track technical debt or investigate a question. Read the [work item guide](docs/work-items.md) for reproduction, agent findings, dependencies and regression evidence. Existing feature links still work.

### Planning

Open **Work Items → select an item → Draft plan** to ask the Product Owner and Architect for a proposal. An administrator reviews the scope before development starts. Planned tasks get technical review and a Product Owner recommendation. Autonomous projects can opt into up to three additional revisions per job. Each planned code task must be linked to a verified final request in its own repository. See [Feature planning and review](docs/feature-planning.md).

## Organizations

The CLI setup owner can create organizations from the Hub header. Configure Runners, agents, integrations and invitations separately for each organization. Members with several active memberships can switch from the same menu. See [Organizations](docs/organizations.md) for identity matching, access and storage.

Administrators can revoke a user's sessions in **Settings → Users** and retire a Runner in **Machines**. Use **Settings → Audit integrity** to verify Hub history. Each user can rotate their own MCP tokens. See [organization access and audit integrity](docs/security.md) and [upgrade notes](docs/upgrade.md) before updating from 0.24.

## Operations

Use **Settings → Operations** or `cude hub diagnostics` to check organization readiness, available Runner slots, queue delays and recovery signals. Run `cude runner diagnostics` locally during an outage. See [probes and incident procedures](docs/operations.md).

## Hub scheduling

**Upgrading from 0.22.0-preview.8 or preview.9** keeps the existing organization and its data. Back up the Hub and database volumes together before updating. Earlier storage formats require a fresh installation. See [upgrade notes](docs/upgrade.md). Start a matching Runner with `cude runner start --concurrency 4`. Configure models and shared capacity under **Jobs → Scheduling settings**. Approve a feature development plan to enqueue independent work. See the [scheduling guide](docs/scheduling.md) for automatic checkout, setup commands, recovery and human approval boundaries.

## Repository check profiles

Open [Projects → your project → Check profiles](docs/check-profiles.md) to inspect a shared branch in a mapped Runner clone. Discover checks across packages, request an independent QA strategy and save custom commands, requirements, coverage and regression settings. Open **Check runs** to run saved checks on repository drafts and combined feature changes. Review test regressions, coverage, optional independent QA and code review before approval. Commands execute directly as the Runner user. Map only trusted clones.

## Runner execution history

Run `cude runner executions --limit 5` on a Runner to inspect local task attempts, outcomes, cleanup and resource measurements. To share those records with authenticated workspace members for one session, start the managed Runner with `cude runner start --share-executions` and open [Projects → your project → Executions](docs/agent-execution.md#view-executions-in-the-workspace). Web access is optional and requires an online Runner.

Optionally [bind a local clone](docs/agent-execution.md#use-a-local-git-worktree) for a detached task worktree at the exact source commit. Scheduled repository jobs can also use a cached clone with local Git authentication. The machine owner controls host access and resource limits.

## Git planning and local review

Use [Cude Bot planning](docs/git-planning.md) to check a reviewed patch against the current GitHub or GitLab branch. Hybrid branching and manual merge authority are the defaults. Use the [sandbox bot preflight](docs/bot-preflight.md) to verify a dedicated identity, repository and review requirements. On the original Runner, [create a local Git bundle](docs/git-planning.md#create-a-local-review-bundle) from the approved changes. The bundle contains one task branch and one commit. If a response was lost during sandbox testing, [inspect the task branch and review request](docs/bot-preflight.md#inspect-an-interrupted-operation) before retrying. Remote writes stay disabled.

## Connect an MCP client

Open **Settings → MCP** on the Hub. Create one expiring token per trusted client, starting with **Read only**. Copy the server URL and select Streamable HTTP with a bearer token. Use HTTPS for remote connections. See the [MCP guide](docs/mcp.md) for all 55 tools, access levels, monitoring and limits.

## Install the Cude CLI

For official releases, [verify the installer and source commit](docs/distribution.md#choose-a-trust-source) on the Hub host and each Runner. The shortcut below trusts the bootstrap script directly. The installer supports Bash on macOS and Linux. It requires curl and either sha256sum or shasum. It installs the management CLI in `~/.local/bin` without sudo or shell profile changes.

```bash
curl -fsSL https://raw.githubusercontent.com/cude-ai/cude/v0.28.0-preview.8/install.sh | bash
```

If that directory is outside your PATH, use `export PATH="$HOME/.local/bin:$PATH"` in your shell or call `"$HOME/.local/bin/cude"` directly. To inspect the installer and install from a reviewed checkout, run `bash install.sh --source .` in the repository root.

### Install the hub

The hub host needs a running Docker engine, Compose v2 with `--wait` support and tar. The default install uses an authenticated GitHub CLI to verify the matching release archive and uses its prebuilt Hub and Runner executables. Docker needs access to image registries.

```bash
cude hub install
```

Open the private dashboard link shown in your terminal. Keep it secret. The default binding is `127.0.0.1:7411`. Use `cude hub install --source .` to build from a trusted checkout. The CLI setup identity owns this installation and can create [additional organizations](docs/organizations.md). To preserve settings across updates, put integration settings in `~/.local/share/cude/hub/hub.env` and run `cude hub restart`. Keep this file private. The old Compose project name `cude` and its data volume are reused by default. See [upgrade notes](docs/upgrade.md) before moving existing installations.

### Install a runner

From **Machines → Connect machine**, use the generated command for the active organization and the URL for the Runner network. The example below connects a Runner on the Hub host to the initial organization. For any additional organization, use the generated URL, `CUDE_HOME` and data directory even on the same host. Keep that `CUDE_HOME` for updates and restarts.

```bash
cude runner install --hub http://127.0.0.1:7411
cude runner start
```

Generate a pairing code and paste it at the prompt. The code is used only on first connection. Keep the runner in the foreground. For a remote machine, use a trusted HTTPS hub or the SSH tunnel shown in the dashboard. The CLI detects Linux or macOS and AMD64 or ARM64. It downloads the native runner from your hub and verifies its SHA-256 checksum. Add `--official` to require GitHub provenance before the binary can run. This setting persists across updates. Docker is only required on the hub host. The optional alias `cude agent` points to `cude runner`.

### Update

Follow the [upgrade and rollback guide](docs/distribution.md#upgrade-from-0260-preview8) for the supported 0.26 transition. Back up both persistent volumes, runner data and private configuration first. Review the [project history migration](docs/project-history.md) before upgrading. Finish active work, stop the foreground runners and update the CLI on each machine. Update the hub before updating runners. A runner update uses the binaries provided by that hub.

```bash
cude update --version 0.28.0-preview.8  # From a verification-aware manager
cude hub update      # On the hub host
cude runner update   # On each runner
cude runner start    # Reconnect with the saved settings
```

CLI updates affect Cude itself. Cude never starts or manages the external pipelines or deployments of your projects. Project owners run those manually after merge.

## Project knowledge

Open **Projects → Knowledge** to [version a contract, decision, specification or reference](docs/knowledge.md). Assign it to the tasks that need it. Changes return affected tasks and their dependents to the backlog. Completed features keep their references.

## Task dependencies and parallel work

In **Tasks → Add task** or **Edit task**, expand **Prerequisites** to select required work. The overview links to each prerequisite and shows how many are ready. Each one needs a locally approved revision with passing checks. Completing a feature still requires its verified merges.

Independent tasks can run concurrently on one or more eligible Runners. The bundled Hub records the start and finish of each committed task run and rejects superseded or expired results. See [execution limits and recovery](docs/scheduling.md).

Review the [operational readiness checklist](docs/operational-readiness.md) before upgrading or restoring an installation.

## Development metrics

Open **Projects → Metrics** for review wait, time to verified merge, unique verified requests, failed local checks, reopened work and Runner utilization. The latest 30 project revisions are available even when the Runner is offline. See [measurement definitions and coverage](docs/development-metrics.md).

## Organization workspace

Open **Projects → History** to inspect [saved revisions](docs/project-history.md), reviewers and verification results even when a Runner is offline. The bundled Hub uses PostgreSQL 17 through a private socket. It exposes no database port.


Select the organization name in the header to switch between your active memberships. Only the CLI setup owner can create and rename organizations. Each starts with its own built-in templates, empty Runner registry and separate integrations. See [Organizations](docs/organizations.md) for membership, provider and Runner setup. The sidebar opens **Projects**, **Agents**, **Workflows**, **Machines**, **Activities**, **Integrations** and administrator **Settings** across that organization. Projects opens first. A machine selection is local to the operation that needs it. Open a project to see its development pipeline, tasks and **Manage team**.

This preview uses the Compose project `cude` and host port `7411` by default and reuses the data volume of the same Compose project. Back up the hub volume and runner directories before upgrading. Choose a separate Compose project and port for an isolated test. Use a separate runner directory, for example `--data "$HOME/.cude-test"`, when testing a second installation. Check existing shell overrides before starting. Avoid reusing a registry or joining an existing runner directory to a second hub.

**Integrations** opens **AI** for subscription access and CLI installation defaults. Select **Development** to manage code repositories, design files and infrastructure. Each page has a separate address. Secondary navigation sits to the left of the page heading and content on desktop. Use the left drawer on narrow screens.

## Invite the team with OpenID Connect

1. Keep the private dashboard link for initial setup and recovery. For remote sign-in, set `CUDE_PUBLIC_URL` to the HTTPS origin of the hub and restart the hub behind your reverse proxy.
2. In **Settings → Single Sign On**, copy the redirect URI into the provider’s confidential web client. Enter the issuer URL, client ID and secret. Select **Enable Single Sign On** and **Save changes**.
3. In **Invitations**, invite your own verified email as **Admin**. Copy the sign-in link and open it in a separate private window. The first successful sign-in accepts the matching invitation. Cude does not send mail.
4. Use **Users** for roles, suspension and access restoration. **Activities** shows the person initiating an operation. Read the [SSO guide](docs/operator.md#single-sign-on) for required claims, privileges, session behavior and limits.

## Connect a machine

1. Open **Machines → Connect machine**. For a remote machine, select **SSH tunnel** and enter the SSH destination of the hub host, such as `operator@hub.example.com`. The runner must already have SSH access to that host. Run the displayed tunnel command on the runner and leave it open. For a runner on the Docker host, select **This computer**.
2. Install the CLI on the runner. Choose Claude Code, Codex, Gemini CLI or OpenCode as needed. Review the terminal prompt option and use the generated `cude runner install --hub URL` command. Optionally add `--name build-01` or `--data /absolute/private/path`. Run `cude runner start`. The pairing code is single-use and expires after five minutes.
3. Keep the runner and any tunnel running. Run `cude runner start` to reconnect. Use a distinct `CUDE_HOME` and `--data` directory for another hub or runner, particularly when reusing local tunnel ports. Choose only trusted hosts. The binaries are unsigned and the manifest is served from the same hub.
4. Under **Machines**, open the matching machine and select **CLI Auth** to verify the installed CLI sessions. Use **Integrations → AI** to start a separate sign-in on each selected interactive runner. Follow the prompts on each machine. Gemini verification sends a small request. A successful model invocation confirms profile access.

If you operate a trusted HTTPS reverse proxy, expose the hub at the root of its own HTTPS origin and preserve the Authorization header. Open the dashboard using the trusted HTTPS origin and its private fragment. The wizard will use that HTTPS origin. cude accepts HTTPS or loopback HTTP. It does not configure DNS, certificates or SSH access.

## Organization integrations

Use **Integrations → Development** to connect GitHub, GitLab.com, Azure DevOps, Cloudflare, Figma and Infisical Cloud. Each connection requires the operator's own provider registration or machine identity. Follow the [integration guide](docs/cude-Integrations-v1.3.md) to register callbacks and configure only the providers you want. The hub works without these optional registrations. For Figma, authorize `file_metadata:read` and add up to ten file links. Only the approved file and folder names are available as design context. This release does not read Figma layers or render designs.

## CLI installation and subscription sign-in

**Integrations → AI** stores the default tool selection for the organization. A runner started with `--tools organization` checks those defaults on startup. A specific selection, such as `--tools claude,codex,gemini,opencode`, takes precedence. Omitting the flag installs nothing automatically. Existing installations are preserved. The runner can also install, update and remove its own packages from **Machines → CLI Auth**.

The optional `--interactive-login` flag allows the trusted dashboard operator to start native sign-in in the runner terminal. This is a separate session on each machine. Cude never imports or distributes subscription files. The [operator guide](docs/operator.md) covers supported accounts, headless access and verification.

## Run a project

Open **Projects → New project** and select a connected, idle machine. If a proposal is already open, use **Resume setup**. Cude Runner handles three setup paths without a dedicated AI agent or a model login.

- **Connected resources** uses metadata from the repositories, projects or zones you select under Development integrations.
- **Explore locally** checks the read-only scope configured on the machine. Check the listed targets before starting.
- **Ready to Use** prepares a Node.js API or Cloudflare Worker starter. The local starter tests require Node.js 22+ on the runner.

Review the suggested development workflow. You can choose a different saved revision or use **AI-assisted setup** to request a recommendation from an authenticated CLI. This optional request uses subscription quota. Confirm the goal and workflow before selecting **Approve and install**. Installation creates a separate local workspace.

## Configure development

1. In **Agents**, start with an empty spec or copy Product Owner, Architect, Developer, Reviewer or QA Agent. Customize instructions, expected output and guidance. Assign each agent to the target machine and choose a primary model and up to two fallbacks there.
2. In **Workflows**, create an ordered list of steps or copy a starter from **Templates**. Choose an agent, output and priority condition for each step. The same agent can appear several times. Drafts require human approval.
3. For an existing project, open **Development pipeline** to preview a revision and select **Apply workflow**. Saving an organization workflow leaves existing projects pinned to their selected revision. Use the project team page to override the agent for an individual step.
4. In **Tasks**, add work manually or ask an assigned agent for suggestions. Run the applicable steps, then request changes or save the reviewed module, patch, document or report on the runner. The Hub can move unfinished scheduled work to an eligible model after a rate limit or expired login. Review [subscription ownership and recovery](docs/provider-reliability.md) before sharing capacity.

5. Open **Conversation** on a task to ask one agent at a time. Review **Task context** before sending. The agent can use the current draft and recent replies from other agents on that task. Replies do not change a task, approve a draft or trigger a workflow. See [task conversations](docs/operator.md#task-conversations) for retention, sharing and recovery.

## Work on repository files

1. Share a GitHub repository or GitLab.com project in **Integrations → Development**. For GitHub, enable read-only Contents on the GitHub App. GitLab uses the existing `read_api` registration. Check existing grants before upgrading a shared hub.
2. Open **Projects → Tasks → Run agents**. Select **Repository files**, choose the repository and branch, then enter up to eight existing source or Markdown paths, one per line. The selected files must fit in 24 KiB total. The default **Standalone module** still drafts `index.mjs`.
3. Check that the selected code may be shared with the runner, workspace members and configured model providers, including fallbacks. Exclude secrets. The hub resolves one commit and reads the selected files using its integration. The runner receives no integration credentials.
4. Open **Review draft** to see the base commit and inspect the proposed changes. Approval saves a local patch on the runner. Use **View version → Download patch** to retrieve it. Review, test and apply it manually in your own checkout. See [repository workspaces](docs/operator.md#repository-workspaces) for limits and recovery.

## Track a feature through merge

1. Open a project and choose **Work Items → New work item**. Define its outcome, priority and acceptance criteria. Link required tasks. Each task belongs to at most one feature.
2. Add every required GitHub pull request or GitLab merge request, with its shared repository, request number and intended target branch. Link the code tasks covered by each request. Mark the changes that reach the final target. A draft can be saved before the requests exist.
3. Approve the required local drafts. In **Projects → Approvals**, choose **Check revisions** and inspect the repository, target and commit of every request. An administrator records the decision. [Acceptance modes](docs/approvals.md) apply to newly saved scopes on the PostgreSQL Hub.
4. Merge the reviewed revisions in the repository. Cude uses read-only GitHub pull request and GitLab API permissions. Use **Verify merge** for each request. Resolve remaining requirements in **Verification**.
5. Under the combined policy, choose **Verify and complete**. With separate acceptance, confirm the product outcome after integration. The Hub reads every merge again before completing the feature.

Open **Projects → Verification** to compare current task status with revision checks. For new managed scopes, outstanding checks block completion. Existing scopes retain their previous rules. Missing checks and unlinked changes stay unresolved. The default **Hybrid** policy applies to newly saved scopes. Admins can choose **Strict** or **Autonomous** per project. These choices show the next review step. Cude never dispatches a reviewer automatically in this preview.

See [feature verification](docs/features.md) for limitations and the scope of integration access.

## Cancel or archive a project

Use the action on the project row. Check the project and machine names in the confirmation.

- **Cancel** makes an unfinished project read only. For a running job, confirm **Stop job** first and then decide whether to cancel the project.
- **Archive** moves a completed or canceled project to **Projects → Archived**. Completion requires at least one completed work item and coverage of every project task by completed features. A local approval alone never counts as a merge.
- **Restore** returns the project to the regular list. A canceled project stays read only until you select **Reopen**.

The runner keeps the files, tasks, drafts, conversation and approvals. Restoring or reopening a project does not start work. See the [operator guide](docs/operator.md#project-status) for upgrade and recovery instructions.

## Availability and upgrades

The project list combines summaries from all runners. Working boards stay on their original machines. The bundled Hub can show saved project summaries and revision history after a restart. Reconnect the original Runner to change a project or read its recent local events. Use matching 0.28.0-preview.8 Hub and Runner versions. Review agent specs for single-module instructions. The original `join`, `start` and `auth` commands remain available in the native executable. Use `cude runner` commands with the management CLI. See the [operator guide](docs/operator.md) before migrating. Missing totals display as unavailable. Each runner reports at most 60 recent events. Activities can be filtered by machine or project without changing other pages.

## Operations

| Goal | Command or action |
| --- | --- |
| Open the current dashboard again | `cude hub dashboard` |
| Check service health | `cude hub status` |
| Rotate the private dashboard link | `cude hub restart`, then retrieve the new link |
| Stop the hub and retain its data | `cude hub stop` |
| Upgrade or restart after a stop | For a cude upgrade, back up data, run `cude hub update`. For older project names see [Upgrade notes](docs/upgrade.md) |
| Remove access | **Machines → Access → Revoke access** on an idle machine. Use `cude runner start --pair` to create a fresh identity. |
| Inspect the current build | `cude hub version` |

Hub data lives on the Compose volume `hub-data` under `/var/lib/cude/data`. The volume holds the machine registry, agent and workflow definitions, version history, model assignments and project team choices. When configured, it also holds encrypted provider state and its key. Protect the entire volume. The second volume, `project-data`, holds PostgreSQL project revisions, including encrypted board snapshots, decisions and evaluations. Working boards, checkouts, private machine keys and accepted files remain in the runner data directory, normally `~/.cude`. Stop all writers before backing up these locations together. Keep both volumes during routine upgrades. A new machine identity creates a separate project context. The old identity's offline assignments can be removed in Agents.

## Scope of this release

Use trusted machines for each organization. The Hub owner administers the whole installation. A registered runner reports task data, conversation history, generated drafts and status to the hub. CLI accounts and discovery tokens remain on the runner. Every member can initiate work on machines registered to their organization and manage its development resources. Admins also control organization access. The Hub separates organization data. Machine owners manage OS permissions, credentials and network access. Deployment stays outside Cude. Any workspace member can send selected source files from a shared repository to the assigned models. Only share repositories that all members and these providers may access. Review generated code before use.

## Local previews

Run `npm ci` and `npm run build` to generate `ui/preview/cude-DR24-v1.0.html` and the two-width review. The examples use synthetic data. Changes stay in memory and never contact providers.

## Source and documentation

| Path | Purpose |
| --- | --- |
| `install.sh` and `internal/relay/manager.sh` | Management CLI installer, hub and runner lifecycle |
| `cmd/cude` | Go entry point for hub, runner and local modes |
| `internal/relay` | Enrollment, assignment, workflow, provider adapters and tests |
| `packages/contracts` | Shared templates and verification example for Go and TypeScript |
| `ui` | React, TypeScript, shadcn/ui and Tailwind workspace |
| `scripts/test-docker.py` | Isolated Compose and runner integration test |
| [AI subscriptions](docs/provider-reliability.md) | Runner sign-in, model checks, shared capacity, fallback and live verification |
| [Operator guide](docs/operator.md) | Discovery scope, authentication, fallback and native builds |
| [Contributing](CONTRIBUTING.md) | Build and test from source |

Cude is source-available under the [Cude Personal Use License](LICENSE). [Permission requests and earlier releases](PERMISSIONS.md). Third-party notices and retained licenses are in `legal/`. The [brand asset record](legal/brand-assets.md) identifies third-party marks separately.
