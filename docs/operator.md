# cude 0.27.0-preview.3 operator guide

For the Docker installation start with the [quick start](../README.md). These instructions also describe the optional native CLI for a combined local hub and runner. Follow [Organizations](organizations.md) to create independent workspaces in one Hub.

## Native mode and first project

Download the binary for the host from a running Docker hub or build it locally. Examples assume the matching executable is in the current directory and has execute permission.

| Platform | Native hub with a local runner |
| --- | --- |
| macOS on Apple Silicon | `./cude-darwin-arm64 runner start --name dev-01` |
| macOS on Intel | `./cude-darwin-amd64 runner start --name dev-01` |
| Linux x86-64 | `./cude-linux-amd64 runner start --name dev-01` |
| Linux ARM64 | `./cude-linux-arm64 runner start --name dev-01` |

1. Keep the process running. Open the **private dashboard** URL printed in your terminal, including the fragment. Treat that link like a password. It changes each time the panel starts.
2. From **Machines**, open your runner, select **CLI Auth** and check the installed CLI tools and authentication status. Sign in directly from the runner account on that machine. cude never asks you to paste provider credentials into the dashboard.
3. Open **Workflows** to inspect the available steps, or create a workflow for your team. You can finish configuring agents after project setup.
4. Open **Projects → New project** and choose your machine. Choose **Use integrations** for connected resources, **Explore locally** to inspect configured targets or **Ready to Use** for a starter. See the [integration guide](cude-Integrations-v1.3.md) for provider registration.
5. Review the project goal and the suggested workflow revision. Select a different revision or request optional model advice as needed. **Approve and install** creates a local directory. Only the bundled starter tests run automatically.
6. In **Agents**, assign the agents required by your workflow to the same runner. Configure an authenticated model per assignment. Set project-specific overrides in **Team** if needed.
7. In **Tasks**, choose **Add task** or **Suggest tasks**. Task suggestions default to Product Owner and can use another assigned agent. Use **Add to backlog** to accept a suggestion. Select **Run agents** on a task, check the draft and request changes or save the reviewed version.

Press Ctrl+C to stop the runner. Restart it with the same data directory, hub address and discovery flags to restore the workspace. A change to the discovery scope starts a separate working context. Keep a separate `--data` directory for each scope you want to retain.

### Access a remote runner

The native dashboard binds to loopback on port 7341 by default. Docker uses host port 7411 in this preview. For Docker, use 7411 at both ends of this example. From your laptop you can forward that port over an existing SSH connection.

```sh
ssh -N -L 7341:127.0.0.1:7341 user@server
```

Open the URL printed on the server in your laptop browser. Keep the dashboard and secrets private. The binaries are unsigned development builds. To build locally, use the commands below.

### Connect another machine

These examples assume native mode. In Docker, use the commands displayed by the pairing dialog for the current host port. Use `runner start` for a combined panel and runner. Use `hub` to start a panel with no machines. You can manage definitions before the first runner connects. Assignments and project setup require a connected runner.

1. Choose **Machines → Connect machine** in the panel and select the transport. Generate a pairing code after starting the join command. Each code works once and expires in five minutes. Generating a new code replaces the previous one.
2. From the additional machine, establish a tunnel to the panel host, for example `ssh -N -L 7341:127.0.0.1:7341 user@panel-host`.
3. In a separate terminal on that machine, run `./cude-linux-amd64 runner join --hub http://127.0.0.1:7341 --name dev-02`. Use the matching binary and provide the code at the prompt. Subsequent joins reuse the local machine key for that origin.

The panel can control each paired machine. Invite only trusted operators. Keep the default `~/.cude` directory private and dedicated to cude. It holds machine keys, agent settings, project boards, local results and activity. The machine registry on the panel stores key hashes. One runner can own a given data directory at a time.

## Single Sign On

The private dashboard link printed by the hub works before setup and remains available to the hub owner for recovery after enabling SSO. Treat that link like a password. It gives local administrator access, so share only the sign-in URL from Invitations. The local identity is separate from the OIDC user directory. The private link rotates on each hub restart.

### Configure the provider

1. Start the hub on its own origin. Local use defaults to `http://127.0.0.1:7411` with Compose. For a team, set `CUDE_PUBLIC_URL` to the external root origin, such as `https://hub.example.org`. Forward that HTTPS origin to the local hub. Preserve cookies, authorization and origin headers. Avoid logging authorization codes, URL queries, cookies or request bodies. Restrict outbound access to trusted providers and apply rate limits at the reverse proxy.
2. Open **Settings → Single Sign On** with the private administrator link. Copy **Redirect URI** and register the exact value in a confidential OpenID Connect client. The initial workspace uses `/auth/oidc/callback`. Each additional workspace uses `/o/<id>/auth/oidc/callback`. Use a provider with HTTPS discovery, a signing key set, authorization code flow, S256 PKCE, and client secret basic or post authentication. Supply the precise tenant issuer URL. The hub must trust its TLS certificate.
3. Cude requests `openid profile email`. The provider must return a stable subject and a verified email, either through the ID token or a matching UserInfo response. The email verification claim must be boolean true. A display name is optional. Configure the provider to require the appropriate organization membership and authentication factors.
4. Enter **Issuer URL**, **Client ID** and **Client secret**. Enable SSO and save. This verifies discovery, endpoint schemes and supported client authentication. The first sign-in checks actual credentials. A blank secret preserves the stored value only for the same issuer and client ID. An issuer with existing users cannot be replaced in the UI. A different client can change pairwise subject values. Plan identity migration before replacing a client.
5. Invite your verified email as Admin. Use a separate browser profile to test the link and check the new entry in Users and Activities before inviting others. If login fails, check the exact redirect URI, issuer, client credentials, matching email, verified claim, invite status and clock. Keep the private administrator link available.

### Access and invitations

| Role | Scope |
| --- | --- |
| Member | Workspace projects, tasks, project teams, shared resources, personal MCP clients and activity history |
| Admin | Member permissions plus SSO, users, invitations, Runner enrollment and tools, shared agents, integrations, subscription settings, approval policies and audit verification |
| Local administrator | Hub owner with installation-wide access via the private dashboard link, including organization creation and recovery |

Invite only trusted operators. Members can request work across the organization using configured resources. See [access and revocation](security.md). Organization membership controls access within the Hub. There are no project-specific permissions.

Invitations last seven days. The sign-in link is shared and contains no invitation token. Send it through a channel you control. The address must be verified by the provider. The first matching sign-in atomically consumes a pending invitation and binds the account to a digest of issuer and subject. A new subject using the same address cannot take over an account. Changed email addresses require administrator review outside the automatic login flow. Revoke a pending invitation or renew an expired one from Invitations. Reissuing an invitation for a suspended user does not reactivate the account. Use **Users → Manage** instead. This release retains up to 5,000 invitation records per organization.

MCP clients use the same Hub at `/mcp`. [Configure expiring tokens and check access](mcp.md). Route this path through the same HTTPS origin. Forward Authorization and MCP headers, disable caching and redact headers and bodies from logs. A backup may restore previously revoked token digests. Review and revoke restored grants before reconnecting clients.

The hub stores encrypted access settings, user records, invitations and recent activity in `identity.bin` and uses `identity.key` in its private data directory. Back up these files together. Protect the entire directory against unauthorized reads. SSO secrets are write-only in the API. Changing the provider configuration ends SSO sessions, revokes SSO users' MCP grants and invalidates in-flight sign-ins. Sessions expire after eight hours or on hub restart. Suspending a user or changing their role invalidates that user's existing sessions. A user cannot suspend or demote themselves. Account sign-out ends the cude session. The provider may still have its own session. Stopping running work requires a separate action.

### Activity attribution

The hub records who requested an operation. For OIDC sessions it captures a stable local identifier, provider method, role, name and email at the time of the request. The **Initiated by** column shows name and email. Use the actor filter or search. Machine-bound encrypted references accompany commands, so updated runners can return events without receiving the user's plaintext profile. The hub ignores identity fields supplied by a runner. Local administrator and automatic events have separate labels. Unknown older events remain unattributed.

Each organization retains its latest 500 events and returns the newest 100 on the workspace feed. Each runner reports up to 60 additional events. Runner results can be temporarily unavailable after hub restart until reconnection. Use **Settings → Audit integrity** to verify the retained Hub records and compare a checkpoint saved outside the Hub. This check excludes Runner reports. For long-term compliance auditing, a separate retention and integrity solution is required.

## Manage global agents

The agent catalog is shared across projects and machines in one organization. It lives in that organization’s private directory in `agent-catalog.json`. Back up this directory before upgrading. Keep secrets and personal information out of specs. The hub sends the selected spec to the runner, which includes it in the model request.

1. Select **New agent**. Choose **Start from scratch** or copy a Product Owner, Architect, Developer or Reviewer template. The template supplies editable defaults. Any agent can take any step.
2. Use **Edit spec** to change the name, purpose, instructions and expected output. Saving increments the revision for future runs on all assigned machines. In-flight runs keep their initial snapshot. The catalog retains the latest definition and previous revisions saved since upgrading to 0.4. Use **Version history** to review and restore a revision. The restored spec receives a new version number. Completed task steps retain the agent name, ID, revision and model.
3. Choose **Assign machine** for each target. An assignment connects a global agent to that machine's own model order. Each project can select an alternative assigned agent for a step without changing the shared workflow.
4. Use **Configure models** or **Edit models** on that assignment. Only profiles from installed, authenticated CLI tools on that machine are eligible. An assignment marked **Needs models** cannot run. See **Machines → Agents** on the selected machine for assignments and a **Manage** shortcut.
5. Select **Unassign** to remove a machine assignment after confirmation. Other assignments and the global agent remain available. Reassigning starts with an empty model order.

**Skills**, **Tools** and **Knowledge** provide guidance in the agent spec. They grant no execution privileges, connections or automatic file access. Each step's output type controls the structured response consumed by the runner.

## Workflows

Choose **Workflows → Templates** for Solo development, Reviewed development or Planned development. Create a copy to preserve a starter. In **Workflows**, edit a saved workflow or start a new one. Use the up and down buttons or drag a step to change its position. Give each step a name, agent, output and condition. Select **Always** or a single priority such as **P1**. A workflow contains 1 to 16 sequential steps.

Analysis adds context, drafting produces a module or multi-file patch and review evaluates the draft. Every workflow needs an unconditional draft before any review. Cude Runner executes only steps applicable to the current task priority. A person reviews the final draft in all workflows. The system has no deployment step.

The catalog stores revisions. **Versions → Review and restore** copies a historical revision into a new revision. Projects keep their selected step sequence and default agent IDs. To switch, finish pending reviews and running or paused work, then select **Development pipeline → Apply workflow**. Check **Team** after switching. Step overrides belong to a specific workflow revision. Future runs use the current agent specs and machine model assignments. Completed results retain the agent revision and model used.

### Upgrading to 0.7

Stop and back up the hub volume and every runner directory first. Update the hub and the Cude Runner binaries together. Keep the same hub origin, local data directory, identity and scope flags. The executable remains `cude`. New examples use `cude runner join`, `cude runner start` and `cude runner auth`. The shorter commands from previous releases are still recognized.

The first load of an older catalog adds the workflow templates and missing default agents. It retires untouched first revisions of the built-in setup and exploration agents, their assignments and pre-project setup teams. Edited definitions, existing project team selections and older boards remain available. Migration is persisted on the next successful catalog change. Projects created with older versions can keep their imported steps until you choose a new workflow. Use a matching runner for new project setup and workflow changes.

### Upgrading from 0.3

The native hub reads the previous catalog. Back up the hub data directory and each runner data directory before changing versions. Keep the original hub origin and machine key to reuse a runner identity. For a new Docker installation, the named volume starts empty. Existing native files are never imported from the host automatically. Continue using the old native hub data directory with the new native executable if you want to retain the existing installation in place.

### Upgrading from 0.2

 Upgrade the hub and runner binaries together. Existing project boards are retained. Earlier project-specific model orders do not authorize a machine-wide selection. Assign and configure agents once per machine before the next AI operation. The old route command is disabled.

## Integration pages

**Integrations → AI** opens at `?page=integrations&panel=ai`. Use it for CLI setup defaults and independent machine sign-ins. **Integrations → Development** opens at `?page=integrations&panel=development`. Use it for GitHub, GitLab, Azure DevOps, Cloudflare, Figma and Infisical access. Project resource links and development OAuth callbacks open this second page automatically. Older callback links remain supported. The browser restores resource filters when returning through history.

For **Figma**, follow the [OAuth setup steps](cude-Integrations-v1.3.md#figma). The hub keeps the file keys private. Adding links prepares a selection. Confirm **Review access → Save access** to share file and folder names across the organization. Choose a subset in **Projects → New project**. Remove unavailable links and refresh before granting access again.

The secondary sidebar touches the organization sidebar beneath the header. The page title belongs to the right column. On mobile, use the labeled left drawer to switch pages.

## Machine details

Select a machine in **Machines**. The first section is **CLI Auth**. Switch to **Agents** to see assignments, spec versions and model priority. **Access** explains disconnection and opens a separate confirmation. Removing the machine leaves local CLI sessions in place. The hosted dashboard keeps the selected section in the URL. Narrow screens use a section drawer.

## Install tools at enrollment

In **Integrations → AI**, choose a provider and select **Install by default**. The private hub saves tool identifiers and a revision in `tool-defaults.json`. Only a paired runner can fetch these defaults through its runner endpoint. **Machines → Connect machine** lets you override them. The generated join command can include the following options.

| Runner option | Effect |
| --- | --- |
| `--tools organization` | Read the current organization defaults on startup after pairing. New defaults apply on the next launch with this flag. |
| `--tools claude,codex,gemini,opencode` | Install exactly the missing tools in this list. Omit any tools you do not need. |
| `--tools none` or no tools flag | Skip automatic installation. Existing tools stay available. |
| `--interactive-login` | Allow the authenticated operator to start the supported native sign-in commands while the runner has an interactive terminal. Use only on a trusted terminal. |

The runner looks for existing executables before downloading. It stages pinned archives from the npm registry under its private data directory. Gemini also uses a private Node.js runtime from nodejs.org. Packages are checked against the embedded [release manifest](../internal/relay/tool-releases.json) before unpacking. Allow outbound HTTPS and sufficient disk space for the downloads, extracted files and temporary staging. The release targets macOS and Linux on amd64 and arm64. Use a standard glibc Linux distribution for the managed Linux binaries. Each CLI remains subject to its publisher's terms and platform requirements. No provider binaries are shipped in the cude archive.

A failed download leaves enrollment intact. Check **CLI Auth** for individual errors and select **Install** to retry. Updates appear when a newer runner ships a different pinned version. **Remove** is available only for tools managed by cude. Removing a tool does not sign out its account, remove the tool from your join command or change organization defaults. A later automatic install can put it back.

## Subscription sign-in

Use [Subscriptions and model access](provider-reliability.md) to bind an owner, share capacity across Runner sessions and check the exact profile before starting development.

Open **Integrations → AI** and select a provider. The dialog lists machines reporting that CLI. Choose the interactive runners that need access and start sign-in. Follow each provider's instructions in the corresponding runner terminal. Each request targets a machine ID and its current version. A failed or offline machine does not authorize another one. **CLI Auth** offers the same action for an individual machine. No provider login page, one-time code or session file is relayed by the hub.

For a service without an attached terminal, open a separate terminal as the same operating system user. Run `cude runner auth claude`, `cude runner auth codex`, `cude runner auth gemini` or `cude runner auth opencode`. Substitute the downloaded binary for `cude`. For a custom data directory, use `./cude-linux-amd64 runner auth --data /path/to/runner opencode`. Use the same CLI configuration paths as the runner. Return to **CLI Auth** and refresh status.

| CLI | Native flow | What the check establishes |
| --- | --- | --- |
| Claude Code | [Claude account sign-in](https://code.claude.com/docs/en/cli-reference) | The native status reports a logged-in Claude.ai session. Follow [Anthropic's usage conditions](https://code.claude.com/docs/en/legal-and-compliance). |
| Codex | [ChatGPT device login](https://developers.openai.com/codex/auth/) | Device login must be enabled. Check the code only in your own terminal. The native status must report ChatGPT. |
| Gemini CLI | [Sign in with Google](https://geminicli.com/docs/get-started/authentication/) | Use the account linked to the plan, then exit with `/quit`. Cude checks the selected Google method in the user settings. **Verify with request** sends a small request that can consume quota. |
| OpenCode | [OpenAI provider with ChatGPT](https://opencode.ai/docs/providers/) | This adapter uses the OpenAI OAuth entry in the OpenCode v1 account list. Choose ChatGPT during login. Codex and OpenCode maintain separate sessions. Other OpenCode providers and Go billing are outside this adapter. |

The dashboard reports sign-in and verification results. It cannot establish the paid tier, account ownership or exact quota. Native login menus are controlled by providers. Choose subscription access there. Cude does not request API keys for these CLI integrations. The operator is responsible for use within subscription terms. Each machine must have its own authorized session. The hub cannot revoke a local provider login. Use that provider's controls to sign out.

## Configure models

**Refresh status** detects installs and checks Claude, Codex and OpenCode. Gemini keeps the last known verification while the Google method is selected. A successful model invocation confirms profile access at that time.

Under **Agents**, select an agent and its machine assignment. Set a primary model and up to two distinct fallbacks. For example, the offline preview uses Claude Fable 5.2 with high effort, then Codex GPT-5.5 with high effort, then Gemini 3.5 Flash for the Product Owner. These profile names are examples. The runner reports its built-in and custom profiles, and a successful request confirms access. Choose only providers authorized to receive the same input.

- A recognized quota or rate limit retries the unfinished step on the next configured model. During a call, **Switch to** can also advance to the next model. Completed steps remain in the task.
- When the last model hits its limit, the task waits. Edit the model order on that machine or wait for quota, then resume the task. Changing the task itself restarts its work.
- For direct workflows, authentication failures and unrecognized failures stop the run. The Hub can reassign scheduled work after an expired session. Model calls use separate processes. Native provider conversations are never imported. A handoff carries the application’s structured step input, prior results and draft. Each attempt can consume quota.
- An optional `models.json` in the data directory extends the catalog on restart. Use a unique ID and a model name recognized by your CLI. Omit effort for Gemini and OpenCode. For OpenCode, set `Engine` to `opencode` and use an explicit `openai/<model>` identifier available to your ChatGPT account.

```json
[
  {
    "ID": "codex-medium",
    "Engine": "codex",
    "Name": "gpt-5.5",
    "Label": "GPT-5.5 / medium",
    "Effort": "medium"
  }
]
```

## Choose discovery scope

Provide the targets when launching the runner. For example, replace the sample directory with the path you want to inspect.

```sh
./cude-linux-amd64 runner start --name dev-01 --project /srv/catalog
```

Review **What Explore can inspect** in **Explore locally**. Cude Runner checks a bounded set of names, including CI files, manifests, Wrangler configuration, Terraform file names and component directories. It skips repository file contents, Terraform state and environment files. This path requires no AI login. Connected resources and template setup skip local discovery.

Optional remote reads use dedicated, narrowly scoped read-only credentials in the runner environment. Use your secret manager. Keep values out of commands, screenshots and task descriptions. A missing credential or failed read is reported as unavailable. Check every target, especially a custom GitLab host, before supplying access.

| Target flag | Local tool | Environment variable | Information used |
| --- | --- | --- | --- |
| `--github owner/repo` | `gh` | `CUDE_GITHUB_READ_TOKEN` | Repository metadata |
| `--gitlab group/repo` and optional `--gitlab-host` | `glab` | `CUDE_GITLAB_READ_TOKEN` | Project metadata |
| `--azure org/project/repo` | `az` with the Azure DevOps extension installed | `CUDE_AZURE_READ_TOKEN` | Repository metadata |
| `--worker name --cf-account ACCOUNT_ID` | `wrangler` and Node.js | `CUDE_CF_READ_TOKEN` | Deployment count |

Cude Runner prepares an initial suggestion without contacting a model. Expand **AI-assisted setup** to request optional advice from a verified CLI session. The recommendation request contains project type and, when available, a result count and broad flags for multiple projects, cloud, infrastructure as code and CI. The request excludes the goal, file contents, paths, branch names and credentials. It can consume subscription quota. A valid reply suggests one of three starter workflows and provides a reason. You retain the final choice. You can continue manually if the model fails.

## Installation and review boundaries

**Ready to Use** skips discovery. After approval, Cude Runner applies the chosen starter locally. No model or setup agent is required. Node.js 22+ is required for the Node.js API and Cloudflare Worker tests. A failed setup leaves existing workspaces intact. The Worker starter creates no cloud resources. For a local Worker preview, install Wrangler separately.

Each setup writes `projects/<plan-id>/agents.json` and a board under the data directory. An Explore project starts with a separate review workspace. Starter projects include an example module and tests. At most 30 tasks are supported per project. Activity is bounded to recent events.

The default **Standalone module** mode drafts one JavaScript module at a time. Selected models can receive shared resource metadata, the goal, task, criteria, feedback, previous notes and current module. The baseline is the starter module or the most recently accepted standalone module. An Explore project initially has an empty baseline. cude does not automatically ingest existing code. Inspect generated code before use. Approving a draft saves `accepted-<task-id>.mjs`. Drafts are never automatically executed, merged or deployed. Applying and testing a reviewed change in a real repository remains a separate decision.

## Execution history

Run `cude runner executions --limit 5` locally. To allow workspace members to read existing and future execution records from an online Runner, start it with `cude runner start --share-executions`. Open **Executions** within the project, then open a run to inspect model attempts and cleanup. See [sharing, measurement scope and recovery](agent-execution.md#view-executions-in-the-workspace). This option is independent of repository access and VM permissions.

## Repository check profiles

Use [Check profiles](check-profiles.md) with a shared branch and a mapped full clone. Assign a QA Agent to request a strategy. Administrators can store rules for each repository. Discovery is on demand and does not run project commands. Check runs execute saved rules and optional independent QA commands as the Runner account. Configure VM access and use trusted clones. Keep private logs out of shared backups.

## Repository workspaces

Before upgrading, check each existing GitHub and GitLab grant. Any member of a trusted hub can request a task against a shared repository if the provider permits file reads. Remove any selection you cannot share with the whole team, trusted runners and configured model providers. Back up hub and runner data. Upgrade both components together. Older runners cannot start repository tasks and downgrading with new boards can lose fields. Existing custom agent specs stay intact. Update any instructions that require only JavaScript output.

In **Tasks → Run agents**, select **Repository files**. Enter the exact branch name and 1–8 distinct existing paths relative to one shared repository. Connected projects are limited to the project selection. Other projects can use the current organization selection. Reads require a fresh connection, an active project, a compatible idle runner and configured workflow assignments.

- The hub resolves the branch to a commit on each new run. GitHub reads a bounded tree and the selected regular blobs. Truncated or oversized trees cannot be used. GitLab requests individual files at the resolved SHA. The hub checks object IDs and byte counts. Partial or unverified snapshots are discarded. Refresh access or reduce scope if a read fails.
- Use small UTF-8 source files or Markdown. The limit is 24 KiB total for input and 24 KiB for nonempty replacements, with a separate 96 KiB encoded patch limit. Supported extensions are `c cc cpp cs css go h hpp html java js jsx kt md mjs php py rb rs scss sql swift ts tsx vue`. Paths use ASCII letters, digits, underscores, dots, hyphens and directory separators. Hidden paths, spaces, traversal, some sensitive names and binary content are rejected. These checks cannot identify all secrets. Inspect every selection before sharing it.
- A fresh private directory contains only those files and any proposed replacements. The runner passes source as untrusted text to the assigned models, separate from the CLI working directory. Credentials stay on the hub. Prior drafts from other tasks are excluded. The Runner removes its temporary directory after the run. See [Runner execution history](agent-execution.md#inspect-local-executions) for measurements and interrupted work. An optional [local worktree](agent-execution.md#use-a-local-git-worktree) uses the same selected files and verified base.
- On a quota interruption, resume with the same repository, branch, paths and base commit. If the branch moved, edit the task to reset the checkpoint and start a fresh run. Requesting changes and running again also reads a fresh base. The runner does not layer accepted patches onto a new task. Apply changes externally before planning dependent work.
- **Review draft** shows the base commit, paths and the proposed diff. Open the short commit identifier to reveal the full SHA. Approving the displayed revision saves `accepted-<task-id>.patch` on the runner. The board and dashboard retain the patch, including any removed and context lines. Task conversations can include that patch. Revoking access cannot recall data already sent to a runner or provider.
- Download the approved patch from **View version**. In a separate clean checkout at the displayed commit, inspect the patch, then use `git apply --check <patch-file>` before deciding whether to apply it manually. This preview supports changes to existing text files only. It never clones history, runs generated code or tests, pushes, merges or starts external pipelines. Local approval cannot complete a feature.

## Review a deliverable

Choose the output when creating a task. Code can use a standalone module or repository files. A document or report produces Markdown and saves as `accepted-<task-id>.md` on approval. Reports require explicit confirmation of inputs, cases, results and the absence of blocking failures. Markdown never becomes the baseline of a later JavaScript task.

The runner parses changed Go files and checks JavaScript modules with Node's syntax checker in an empty temporary directory. Missing Node or other languages yield an unavailable check. Markdown receives a nonempty text check only. No project test suite or generated program is executed. Confirm that the displayed revision is still current before approval. A stale approval is rejected. For the advisory comparison and limitations see [feature verification](features.md).

## Build and verify

Use Go 1.25 or newer, Node.js 22+ and npm. The Go executable embeds `ui/dist`. Rebuild the UI after source changes.

```sh
npm ci
npm run build
go test -race -count=1 ./...
go vet ./...
mkdir -p bin
go build -trimpath -o bin/cude ./cmd/cude
./bin/cude runner start --name dev-01
```

The race detector requires a supported platform and C toolchain. Use the checksum shown during pairing to verify a downloaded runner binary.

## Feature planning

Use **Features → Draft plan** on the active project. Configure the Product Owner and Feature Architect in Team. Review the proposal before adding tasks and approving development. See [Feature planning and review](feature-planning.md) for reviewer separation, revision limits, human questions and final targets.

## Service health

Use **Settings → Operations** to review this organization's capacity and save an aggregate report. Check `/livez` and `/readyz` separately. Use the local Hub and Runner diagnostics commands in the [incident guide](operations.md). The existing Compose check remains on `/healthz`.

## Hub scheduling

Use a fresh installation with matching Runners. Configure slots, labels, shared model limits and development setup in the [scheduling guide](scheduling.md). Review access before automatic checkout.

## Project status

Open the original Runner to change project status. The Hub can execute scheduled work on other eligible Runners.

Choose the project by name and machine. The hub addresses it by runner ID and project ID. The runner can change status on a saved board without switching its current board. The status survives reconnects and restarts.

| Starting state | Confirmed action | Result |
| --- | --- | --- |
| Unfinished with no job in progress | Cancel project | Canceled, read only in Projects |
| Canceled in Projects | Reopen project | Editable with its existing task states |
| Complete or canceled | Archive project | Read only in Archived, previous status retained |
| Archived | Restore project | Back in Projects, still canceled if it was canceled before archiving |

A project can be archived as complete only when all features have confirmed acceptance and every task belongs to a completed feature. See [feature verification](features.md). A missing summary has unavailable counts. A known empty board has zero tasks and can be canceled.

For a running project, **Cancel** first offers **Stop job**. This can discard unsaved output. After the runner stops, the project stays open until you confirm **Cancel project**. Choosing **Keep project** at this point leaves the stopped job stopped. If another project or a machine operation owns the runner, wait for that operation to finish.

Canceled and archived projects retain their tasks, drafts, approvals, files and conversations. Open one to read its history. Changes to the team, tasks, workflow and conversation are blocked while the project is read only. These controls do not remove files or reverse previously accepted work. Restore and reopen never launch an agent.

For an offline runner, wait for reconnection. For stale data, close the dialog and check the refreshed status before retrying. If confirmation times out, check the project list and Activities before attempting the action again. A missing or unreadable board must be recovered on the original runner. Archiving is a list change and provides no separate backup.

## Task conversations

Use matching 0.27.0-preview.3 components. Members of the active organization can see its conversations.

1. Open a project on its original machine. Select a task and open **Conversation**. The thread belongs to that task across workflow steps. **Overview** shows criteria and progress. **Review draft** opens the candidate separately.
2. Select an assigned agent in the composer. The list includes the planning agent, the assigned QA Agent and agents bound to this project's workflow, with duplicate identities shown once. A global spec alone does not grant a machine assignment. Resolve missing assignments in **Team** and configure authenticated models for this machine under **Agents**.
3. Expand **Task context** to check the assignment, spec revision and model order. Enter plain text up to 1,500 UTF-8 bytes. Enter inserts a line break. Use **Send**, Ctrl+Enter or Command+Enter to submit.
4. The Hub gives conversations priority when a slot is available. A recognized rate limit can send the same context to another configured model. Inspect Jobs for status.
5. To act on advice, use the normal task actions such as **Request changes**. Chat has no command to edit code, change workflow state, approve, merge or deploy. A confirmed answer is advisory and may be incorrect.

Each request can send the selected spec, the project goal, this task's title, priority, status, criteria, feedback, generated code or the repository patch, agent results, your question and up to six recent question/answer pairs to the assigned provider. Earlier replies from other agents on this task are included. Other task conversations, integration payloads and provider credentials are excluded from that context. Planning and development prompts do not automatically include the chat. Never paste secrets. Providers may have separate retention policies.

The runner persists the newest 20 successful exchanges per task with its board and active state. A pair includes the question, answer (up to 4,000 UTF-8 bytes), time, agent ID and name, spec revision, CLI and model. The Hub receives active board data through the existing authenticated channel. With [project history](project-history.md) enabled, the encrypted snapshot of each revision can retain older exchanges after they leave the active window. The activity feed records operation and model information without message bodies. This window does not erase historical backups. The offline review keeps example messages only in page memory.

## Git planning

Use the [read-only Git planning guide](git-planning.md) with a matching Runner. Custom policies require the PostgreSQL-backed Hub and an administrator. No provider permission change is required. To prepare a real commit locally, follow [Create a local review bundle](git-planning.md#create-a-local-review-bundle). The original Runner needs Git and a trusted full clone. Regenerate plans after upgrading.

## Cude Bot sandbox checks

Use [the sandbox guide](bot-preflight.md) for private credential input, inspection, rotation and removal. Only the managed Linux Hub exposes the local control socket. Cude never provisions a bot from an existing OAuth connection. A restart clears all temporary bindings. To check a task branch and its first review request after an interrupted sandbox operation, use [cude hub bot status](bot-preflight.md#inspect-an-interrupted-operation) with the plan and the local bundle receipt.

## Offline review

After `npm run build`, open the interactive preview or the two-width review under `ui/preview/` in a browser. The two-width review opens **Settings → MCP**. Try creating and revoking a synthetic token. In **Projects → Verification**, try the results filter and project policy. Open the **Validate search queries** task and choose **Review draft** to see two changed files. Select **Request changes** to explore the next run. Choose **Features** in the project navigation. Open a feature to inspect its required tasks and merge checks. In **Settings**, choose **Single Sign On**. Explore **Users** and **Invitations**, then filter **Activities** by actor. Open **Projects**, cancel Catalog API, read its task history, archive the project and restore it from **Archived**. Choose **Reopen** to resume editing. Try the running example to inspect the two confirmations. On narrow screens, open **Project lists** to switch lists. Use **Integrations → Development** to test a sample Figma link and **AI** to inspect CLI subscriptions. Select a project to inspect its development pipeline, then choose the sample new project state to try setup. Both files contain synthetic data and keep changes in memory. They cannot pair a real runner, install a project or approve a real job.
