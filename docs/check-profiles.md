# Repository check profiles

Cude 0.21.0-preview.8 runs repository-specific checks against task drafts and combined feature changes. A scan produces suggestions. Saving a policy activates quality gates for that repository in this project. A member can then start a run. Saved rules from preview.1 also apply after upgrade.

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

Choose **All checks must pass** (default) or **No new regressions**. Set minimum coverage from 0 to 100. Zero leaves the minimum disabled. Save the complete ordered list with **Save rules**. Filtered-out rows keep their edits. Reopen or discard an outdated draft before editing the new revision. Use **Max. drop** to limit the loss of coverage in percentage points. A blank field disables this comparison. Zero allows no drop. Regression comparison requires a comparable baseline and coverage requires a measured report.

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

## Run checks on a task

1. Use a mapped full clone and a saved profile for the exact branch and commit used by the task. Avoid advancing the profile to a different commit while that work is still in review. Recreate a draft against the current base if it has moved.
2. Open **Check runs → Quality gates** or review the draft in **Tasks** and select **Run checks**. The Runner validates the repository grant and the Hub uses the active project, version, assignment and integration generation. Client actions select a subject. They cannot supply a clone path, snapshot or command.
3. The Runner borrows local objects, checks out the pinned commit in a full temporary worktree, replays the patch, verifies the file hashes and records the Git tree. It runs the saved steps in order. Setup, build, type, lint, test, integration, end-to-end and custom steps all use the same executable and argument contract. Avoid checks that edit tracked files. Tracked state and index changes invalidate the run.
4. Use **Cancel verification** to stop the active run. **Retry** creates a fresh attempt with current inputs. The Runner has one exclusive slot and a 12-minute overall deadline, including worktrees, baseline checks and agent calls. Canceling stops the command process group. A forced shutdown leaves an interrupted record and may leave files to inspect using [execution history](agent-execution.md). An interrupted retry cannot revive a previous pass.
5. Inspect **Run history → Details**. Summary shows the decision, Steps shows command outcomes, Tests compares cases, Coverage shows line coverage and Review includes assessments and findings. Logs identifies private Runner directories. Evidence identifies the revision, environment, base, candidate and profile. Rerun stale checks before approving.

Commands run as the Runner account with its environment, tools, network and filesystem access. The machine owner controls VM permissions, installed tools, isolation and resource limits. A worktree separates files and has no sandbox properties. A command can affect state outside it. Use only trusted projects, collaborators and models. Cude imposes no command allowlist or per-command approval. Set the executable to `sh` and supply `["-c","..."]` for shell syntax. Arguments otherwise pass directly to the executable. Never place secrets in saved commands, test names or agent output.

## Produce measured evidence

Each command gets two fresh absolute file paths. Write test results to `CUDE_TEST_REPORT` and line coverage to `CUDE_COVERAGE_REPORT`. Example shell commands for a configured project follow.

```sh
go test -json ./... > "$CUDE_TEST_REPORT"
```

```sh
python -m pytest --junitxml="$CUDE_TEST_REPORT" --cov --cov-report="xml:$CUDE_COVERAGE_REPORT"
```

Use one command per step. JUnit XML, Jest or Vitest assertion JSON, Go test JSON streams and Playwright JSON are supported. Standard output containing only a complete supported report can supply test cases. Ordinary command output uses the exit status. Explicit invalid or empty report files make evidence unavailable. A missing executable, inaccessible directory or shell exit 126 or 127 indicates unavailable tooling. An ordinary nonzero exit indicates failure. Project-specific configuration errors may need diagnosis in local logs.

The coverage parser reads LCOV line counts or a Cobertura XML line rate. Set a minimum above zero to require measured coverage. Each measured saved step must meet the minimum. A drop limit requires comparable baseline and candidate reports from the same step. Project owners choose which suites publish coverage.

**No new regressions** runs the same policy on an untouched base in a second worktree. It compares test identities within each step, executable fingerprints, report formats and exit status. An unchanged failing set or a subset of prior failures produces a warning only with comparable structured evidence. A new failure blocks approval. Lost tests, additional skips, unreadable results and unexplained baseline failures cannot pass required checks. A successful command without a structured report on either side supplies exit evidence only. Use explicit report paths for case comparison. **All checks must pass** requires every required step to pass. Optional failures produce warnings. A successful required repository check can supply evidence when local syntax parsing is unsupported. A known syntax failure still blocks.

## Independent QA and code review

Enable **Require QA Agent** or **Require independent review** in the saved policy. Assign verified models to QA Agent and Reviewer. Team can override both assignments. Each enabled role must have a different agent identity from the draft author and from the other independent role. The same model can serve separate agents.

QA receives the acceptance criteria, project references, patch, strategy, prior review and measured outcomes. It can supply extra commands, including commands that write temporary tests. The Runner executes those commands under the same account. A separate assessment compares observations with the plan. Supplemental checks are required. The reviewer evaluates the evidence and returns a verdict and categorized findings with severity, location and recommended action. Missing assessments, unmet criteria, requests for changes or human review and open high or critical findings block progression. Lower-severity findings remain visible as warnings. Agent decisions cannot override required checks. Use **Request changes** to return a draft for manual rework. Past findings stay attached to their reviewed revision.

## Verify the entire feature

Approve each task locally after its checks. Link required changes and mark a final target in each repository. Open **Approvals → Check revisions**, then **Run feature checks**. The mapped clones must include the final request heads. The Runner reconstructs all repository patches on their common base. Conflicting replacements, missing repository profiles, different base commits within one repository, missing objects or any final tree that differs from the assembled draft prevent approval. This preview does not attempt conflict resolution. A legacy feature without managed head review uses verified merge evidence.

The gate binds the Runner and project to the task or feature, revisions, relevant knowledge and prerequisites, acceptance criteria, repository profiles and reviewed heads. A new run supersedes earlier attempts for that subject. Changed inputs or a changed Runner environment fingerprint require fresh verification. The Hub checks provider heads again at authorization. Completed features retain their history. A pass grants no Git authority. The [approval workflow](approvals.md) still requires human decisions and verified merges of every required change into its intended branch. Cude never manages downstream pipelines or deployments.

## Retention and access

The Runner stores private output under `verification/<run>/<step>/` inside its data directory. Each stream retains up to 1 MiB. Explicit reports are read up to 8 MiB each with up to 100,000 unique test identities. The Runner owner manages local retention. Keep credentials and sensitive fixtures out of output. Sharing execution metadata does not share raw logs.

The Hub receives aggregate counts, bounded case samples, findings, timestamps, CPU and peak RSS readings when available, command and executable hashes, and input fingerprints. Test case samples contain up to 24 entries per step with failures first. Large runs omit samples above 256 KiB. Results still above 512 KiB become unavailable. The live board retains up to 64 attempts and 2 MiB of evidence, dropping older retries first. PostgreSQL retains sealed project revisions. A missing active result requires a new run.

Read evidence using `cude_quality_gates`, `cude_verification_profile`, `cude_verification_runs`, `cude_verification_result`, `cude_test_results` and `cude_review_findings`. Use the live machine and project for every call. Run detail tools also take `run`. Development access permits `cude_run_verification` with exactly one of `task` or `feature`, and `cude_retry_verification` with `run`. Include the current Runner version and catalog version. Use `cude_cancel_verification` with the current Runner version. Poll for completion before reading the decision.
