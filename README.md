# cude

[cude.ai](https://cude.ai) · [Roadmap](docs/roadmap.md) · [Security](SECURITY.md) · [Personal use license](LICENSE) · [Upgrade notes](docs/upgrade.md)

**Personal, non-commercial use only.** Companies and other organizations need [prior written permission from the developer](PERMISSIONS.md), including for internal evaluation. [Read the license](LICENSE).

**Self-hosted agent workspace • 0.9.0-preview.1 • Developer preview**

Run a private dashboard with Docker. Connect your own macOS or Linux machines. Create shared agent specs, select the CLI and model order on each machine, and choose a different team for each project.

Run `npm ci` and `npm run build` to generate `ui/preview/cude-DR15-v1.0.html` locally with synthetic data. The website and your private hub have separate addresses.

The offline review opens **Settings → Single Sign On**. Switch to **Users** to change a role or **Invitations** to create a sample invitation. Filter **Activities** by actor. Use only example information in the offline review. The responsive review in `ui/preview/cude-DR15-viewports-v1.0.html` compares desktop and mobile layouts. Both files keep changes in memory. Reload to reset the examples.

## Organization workspace

Each hub represents one organization. The sidebar opens **Projects**, **Agents**, **Workflows**, **Machines**, **Activities**, **Integrations** and administrator **Settings** across that organization. Projects opens first. A machine selection is local to the operation that needs it. Open a project to see its development pipeline, tasks and **Manage team**.

This preview uses the Compose project `cude` and host port `7411` by default and reuses the data volume of the same Compose project. Back up the hub volume and runner directories before upgrading. Choose a separate Compose project and port for an isolated test. Use a separate runner directory, for example `--data "$HOME/.cude-test"`, when testing a second installation. Check existing shell overrides before starting. Avoid reusing a registry or joining an existing runner directory to a second hub.

**Integrations** opens **AI** for subscription access and CLI installation defaults. Select **Development** to manage code repositories, design files and infrastructure. Each page has a separate address. Secondary navigation sits to the left of the page heading and content on desktop. Use the left drawer on narrow screens.

## Start in one command

From the repository root or the extracted release directory, with Docker running and Docker Compose v2 with `--wait` support or newer installed, run the following in a POSIX shell.

```sh
sh start.sh
```

Open the **private dashboard link** printed in your terminal. Treat the full URL as a password. The first build needs internet access to fetch the base images, Go modules and locked npm dependencies. Go and Node.js run inside the image build. No account, domain, database server or environment file is required for the hub.

The command builds the UI and CLI from source, starts one hub, waits for health and retrieves a private URL. The hub listens on the Docker host's loopback interface at port 7411. To choose another port use `CUDE_PORT=7410 sh start.sh`. Keep using the same port for that installation. For multiple independent instances, also give each a different `COMPOSE_PROJECT_NAME`.

The dashboard starts with no machines. Even on the Docker host, explicitly join a runner to use AI tools. The container has no access to host project folders, the Docker socket or provider login files.

## Invite the team with OpenID Connect

1. Keep the private dashboard link for initial setup and recovery. For remote sign-in, set `CUDE_PUBLIC_URL` to the HTTPS origin of the hub and restart the hub behind your reverse proxy.
2. In **Settings → Single Sign On**, copy the redirect URI into the provider’s confidential web client. Enter the issuer URL, client ID and secret. Select **Enable Single Sign On** and **Save changes**.
3. In **Invitations**, invite your own verified email as **Admin**. Copy the sign-in link and open it in a separate private window. The first successful sign-in accepts the matching invitation. Cude does not send mail.
4. Use **Users** for roles, suspension and access restoration. **Activities** shows the person initiating an operation. Read the [SSO guide](docs/operator.md#single-sign-on) for required claims, privileges, session behavior and limits.

## Connect a machine

1. Open **Machines → Connect machine**. For a remote machine, select **SSH tunnel** and enter the SSH destination of the hub host, such as `operator@hub.example.com`. The runner must already have SSH access to that host. Run the displayed tunnel command on the runner and leave it open. For a runner on the Docker host, select **This computer**.
2. Select the runner platform. In a new, empty directory on the runner, download the CLI and check its SHA-256 digest with the commands in the panel. Continue only after a successful check. The hub serves matching Linux and macOS binaries for x86-64 and ARM64. They are unsigned development builds. A checksum from the same server checks integrity during transfer. Use a hub and source tree you trust.
3. Choose any combination of Claude Code, Codex, Gemini CLI and OpenCode, or leave all unchecked. Review the terminal prompt option and start Cude Runner with the displayed `runner join` command on that machine. Add `--name build-01` or a scoped `--project /path/to/repo` if needed. The CLI asks for a one-time code. Select **Generate pairing code** and paste the code at the prompt. It expires in five minutes. Generating a new code replaces the previous one.
4. Keep the runner and any tunnel running. Run the same join command to reconnect. The runner uses its local key for that exact hub origin. Use a distinct `--data` directory for a different hub or runner, particularly when reusing local tunnel ports.
5. Under **Machines**, open the matching machine and select **CLI Auth** to verify the installed CLI sessions. Use **Integrations → AI** to start a separate sign-in on each selected interactive runner. Follow the prompts on each machine. Gemini verification sends a small request. A successful model invocation confirms profile access.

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

1. In **Agents**, start with an empty spec or copy Product Owner, Architect, Developer or Reviewer. Customize instructions, expected output and guidance. Assign each agent to the target machine and choose a primary model and up to two fallbacks there.
2. In **Workflows**, create an ordered list of steps or copy a starter from **Templates**. Choose an agent, output and priority condition for each step. The same agent can appear several times. Drafts require human approval.
3. For an existing project, open **Development pipeline** to preview a revision and select **Apply workflow**. Saving an organization workflow leaves existing projects pinned to their selected revision. Use the project team page to override the agent for an individual step.
4. In **Tasks**, add work manually or ask an assigned agent for suggestions. Run the applicable steps, then request changes or save the reviewed module on the runner. Rate limits can move an unfinished step to the next configured model. Authentication failures stop the run.

5. Open **Conversation** on a task to ask one agent at a time. Review **Task context** before sending. The agent can use the current draft and recent replies from other agents on that task. Replies do not change a task, approve a draft or trigger a workflow. See [task conversations](docs/operator.md#task-conversations) for retention, sharing and recovery.

## Cancel or archive a project

Use the action on the project row. Check the project and machine names in the confirmation.

- **Cancel** makes an unfinished project read only. For a running job, confirm **Stop job** first and then decide whether to cancel the project.
- **Archive** moves a completed or canceled project to **Projects → Archived**. A complete project has at least one task and every task is approved.
- **Restore** returns the project to the regular list. A canceled project stays read only until you select **Reopen**.

The runner keeps the files, tasks, drafts, conversation and approvals. Restoring or reopening a project does not start work. See the [operator guide](docs/operator.md#project-status) for upgrade and recovery instructions.

## Availability and upgrades

The project list combines summaries from all runners. Boards stay on their original machines. An offline machine can have a cached record while the hub stays up. After a restart, a runner must reconnect to provide its project summaries and recent events. Upgrade the hub and Cude Runner together to 0.9.0-preview.1 for identity attribution on runner events. The original `cude join`, `cude start` and `cude auth` commands remain available. See the [operator guide](docs/operator.md) before migrating. Missing totals display as unavailable. Each runner reports at most 60 recent events. Activities can be filtered by machine or project without changing other pages.

## Operations

| Goal | Command or action |
| --- | --- |
| Open the current dashboard again | `docker compose exec -T hub /cude dashboard` |
| Check service health | `docker compose ps` |
| Rotate the private dashboard link | `docker compose restart hub`, then retrieve the new link |
| Stop the hub and retain its data | `docker compose down` |
| Upgrade or restart after a stop | For a cude upgrade, back up data, replace the source tree and run `sh start.sh`. For older project names see [Upgrade notes](docs/upgrade.md) |
| Remove access | **Machines → Access → Revoke access** on an idle machine. Use `runner join --pair` to create a fresh identity. |
| Inspect the current build | `docker compose exec -T hub /cude version` |

Hub data lives on the Compose volume `hub-data` under `/var/lib/cude/data`. The volume holds the machine registry, agent and workflow definitions, version history, model assignments and project team choices. When configured, it also holds encrypted provider state and its key. Protect the entire volume. Task boards, workspaces, private machine keys and accepted drafts stay under the runner data directory, normally `~/.cude`. Back up both while stopped. Do not remove the volume during routine upgrades. A new machine identity creates a separate project context. The old identity's offline assignments can be removed in Agents.

## Scope of this release

Use one trusted team and trusted machines per hub. Keep unrelated organizations on separate installations. A registered runner reports task data, conversation history, generated drafts and status to the hub. CLI accounts and discovery tokens remain on the runner. Every member can initiate work on any registered machine and manage shared development resources. Admins also control organization access. There is no tenant isolation within a hub, concurrent execution on one machine, automated Git merge or production deployment. Code generation currently covers a single JavaScript module per project. Review generated code before use.

## Source and documentation

| Path | Purpose |
| --- | --- |
| `cmd/cude` | Go entry point for hub, runner and local modes |
| `internal/relay` | Enrollment, assignment, workflow, provider adapters and tests |
| `packages/contracts` | Shared agent and workflow templates consumed by Go and TypeScript |
| `ui` | React, TypeScript, shadcn/ui and Tailwind workspace |
| `scripts/test-docker.py` | Isolated Compose and runner integration test |
| [Operator guide](docs/operator.md) | Discovery scope, authentication, fallback and native builds |
| [Contributing](CONTRIBUTING.md) | Build and test from source |

Cude is source-available under the [Cude Personal Use License](LICENSE). [Permission requests and earlier releases](PERMISSIONS.md). Third-party notices and retained licenses are in `legal/`. The [brand asset record](legal/brand-assets.md) identifies third-party marks separately.
