# Repository check profiles

Cude 0.21.0-preview.1 adds repository discovery and QA planning. A profile describes the checks a project wants to use. It supplies no execution evidence. Saving rules leaves task approvals, feature completion and merge authority unchanged.

## Scan a repository

1. Share a GitHub or GitLab repository in **Integrations → Development**. For a connected project, use one of the resources selected at setup.
2. On the project's Runner, [map a trusted full clone](agent-execution.md#use-a-local-git-worktree) with `--worktree-repo`. Keep that clone up to date yourself. Its current branch, index and working files can differ from the branch being analyzed.
3. For an AI strategy, assign **QA Agent** to the machine and configure a verified model in **Agents**. You can override the assignment for **Verification planning** in **Team**. No change to a pinned development workflow is needed.
4. Open **Projects → your project → Check profiles**. Pick a repository and branch. Use **With QA Agent** for a separate model session or **Inventory only** to avoid a model call. Select **Scan repository**. Inspect the resulting revision, commit, detected tools, estimated test file count and suggestions.
5. Rescan after changes to manifests, tests or tooling. A repository has one current profile per project. Scanning another branch replaces the observations for that repository. Rescanning with inventory only removes the previous AI advice from the current revision. Both modes retain the administrator's saved rules. Use **Show suggestions** to compare them.

The Hub checks the current project and shared grant, reads the branch head by numeric repository ID and sends its exact commit to the Runner. It rechecks the grant and project before delivery. Only the Runner chooses a clone path. The Runner borrows immutable objects in a temporary Git repository. It skips symlinks, submodules and common dependency and output directories. It never fetches missing objects or runs proposed commands during discovery. If the commit is missing, update the clone and scan again. A malformed manifest, invalid QA reply or canceled scan leaves the previous profile intact.

## Understand suggestions

| Evidence | Possible plan |
| --- | --- |
| Node package scripts, dependencies, lockfiles and package manager declarations | Use the nearest package manager. Suggest locking installs and known check, build, format, lint, test and coverage scripts in their package directories. |
| Go modules | Vet, tests and optional race detection |
| Python project markers with test files, or a pytest configuration | A pytest invocation at the package root |
| Maven, Gradle and Cargo projects | Tool-specific test commands |
| Other markers including Dockerfiles, .NET projects, Terraform files and documentation | Tool identification and possible QA advice. Add custom checks when appropriate. |
| Unknown project | Empty suggestions are allowed. There is no inferred pass. |

These are heuristics. A test file count comes from file names and says nothing about successful tests or coverage. Conflicting lockfiles without a recognized package manager declaration leave the package without automatic commands. A scan fingerprints recognized manifests, configuration files and test entries. Normal task workspaces retain their separate source selection limits.

The QA model receives its assigned specification, tool names, test file count and suggested commands with relative package directories. The inventory excludes file contents, script bodies, local clone paths, environment values and the saved owner policy from this request. A model can return a strategy and additional checks. Review the model's assumptions against the repository. Treat suggestions as untrusted project data. Every trusted workspace member can read the stored commands and arguments. Keep credentials and sensitive values out of profiles.

## Configure quality rules

A Hub administrator controls the stored rules in this preview. A workspace member can request a scan. A scan cannot edit saved commands, change their required status or lower a saved threshold.

- **Quick** marks proposed static checks and dependency setup as required. Other detected checks become optional. Inspect the list for projects without static checks.
- **Standard** uses the proposed requirement for each matching step.
- **Full** marks every listed check as required.
- For custom checks, choose **Add check**, enter a name, repository-relative directory, executable and a JSON array of arguments, then select **Add to rules**. Use `.` for the root. For example, use `pnpm` with `["run","test:contract"]`. Remove and add a step to change its command. Quick and Standard preserve unmatched custom requirements.

Choose **All checks must pass** (default) or **No new regressions**. Set minimum coverage from 0 to 100. Zero leaves the minimum disabled. Save the complete ordered list with **Save rules**. Filtered-out rows keep their edits. Reopen or discard an outdated draft before editing the new revision. These settings describe future verification behavior. Regression comparison requires a comparable baseline and coverage requires a measured report.

The preview supports up to 100 profiles and 512 KiB of profile data per project. Each suggestion or owner list supports 64 checks and 24 KiB of JSON. A check has up to 32 arguments of at most 1,024 bytes each. A Git listing is limited to 4 MiB. A scan reads up to 256 package.json files, at most 512 KiB each and 2 MiB together. Exceeding these bounds fails the scan instead of returning a partial plan.

## Access and history

Scans occupy the current Runner slot. Stop a scan using the existing project job controls. The Runner records the commit and model attempts in [execution history](agent-execution.md). The working board stores the latest profile. On a PostgreSQL-backed Hub, successful scans and owner edits also create encrypted project revisions. The Hub checks the authorized repository, commit or exact owner policy and rejects unrelated edits. Back up the Hub, database and Runner together.

Use [MCP](mcp.md) with the current machine, project, Runner version and catalog version. These example IDs are synthetic. Replace them using `cude_machines` and `cude_integrations`.

```json
{"name":"cude_discover_checks","arguments":{"machine":"runner-id","project":"project-id","version":14,"catalogVersion":5,"repository":"github:123","branch":"main","revision":0,"withQA":true}}
```

Use revision zero only for initial discovery. Wait for the Runner version to advance, check failure and storage status and read `cude_verification_profiles` before subsequent calls. An administrator can replace the policy with the full ordered list.

```json
{"name":"cude_save_verification_profile","arguments":{"machine":"runner-id","project":"project-id","version":15,"repository":"github:123","branch":"main","revision":1,"policy":{"Regression":"all-pass","MinimumCoverage":0,"Steps":[{"Name":"Unit tests","Directory":".","Command":"go","Args":["test","./..."],"Required":true}]}}}
```

## Remaining 0.21 work

The machine owner controls VM permissions, access, installed tools and resources. The planned command runner uses the machine account without per-command approvals or Cude-managed VM limits. Separate worktrees keep files apart. They do not isolate credentials or network access. Profiles specify which results count toward quality decisions. They are not a command allowlist.

The next steps are exact candidate worktrees and local command execution, structured results, comparable baselines, deterministic quality gates, independent feature QA and review, UI and MCP evidence, then upgrade and end-to-end testing. An agent opinion cannot override a failed required check. A required criterion without evidence remains unresolved. Every required change still needs a verified merge into its intended branch. All downstream pipelines and deployments stay outside Cude.
