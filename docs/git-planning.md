# Cude Bot and Git planning

0.19.0-preview.1 adds a read-only proposal for an approved repository task. The proposal describes an intended source branch, request target, final target, commit message and changed paths. The returned fingerprint identifies the proposal. It is not a signed authorization. Provider writes are disabled in every mode.

## Inspect a proposal

1. Open a project on its original 0.19 Runner with a currently shared GitHub or GitLab repository. Prepare a repository patch. Check the draft, its prerequisites and local checks in Cude and approve that exact revision. An unsupported syntax check blocks this preview.
2. Connect a [read-only MCP client](mcp.md). Use `cude_machines` and `cude_tasks` to obtain the machine, project, task, current Runner version and approved revision. Read effective settings with `cude_plan`.
3. Call `cude_git_plan` using these fields. Replace all example values with those from the current board.

```json
{"machine":"runner-id","project":"project-id","task":"task-id","version":14,"approvedRevision":"approved-revision-from-cude-tasks"}
```

The Hub checks the active project, pinned inputs, prerequisites, approved revision, syntax results and current repository grant. It fetches the source snapshot again, checks the exact base commit and reconstructs the approved files in memory. It compares their digests and regenerates the canonical patch. A moved branch, altered file, expired grant, changed Runner version or closed scope blocks planning. After a moved base, prepare a new patch and review the new revision. Never reuse an earlier approval for a different patch.

## Configure a project

Use a Management token owned by an administrator on the PostgreSQL Hub. Call `cude_project_policy` with the machine, open project and current version. Submit a single setting at a time and read the updated version before the next change. These controls are currently available through MCP. No new UI is required to use the default behavior.

| Policy | Value | Effect on proposals |
| --- | --- | --- |
| branching | hybrid (default) | Target a shared feature branch when another task in that feature has a workspace for the same repository and final branch. Otherwise target the final branch directly. |
| branching | task | Propose one task branch and one request directly to the intended destination. |
| branching | feature | Require an open feature. Propose a task request into a feature branch, followed by a final request into the intended destination. |
| mergeAuthority | manual (default) | The repository owner performs merges. |
| mergeAuthority | authorized-bot | Record a future preference for Cude Bot after explicit authorization. This setting cannot enable writes or approve a revision. |

Branch names include a hash of the Runner, project, repository and destination. Task branches include the approved revision. Feature branches include the scope revision. Proposals can change as task workspaces are added. Refresh before review. No existing request or feature decision is modified. For multi-repository work, inspect each task against its own source. A preview never establishes that a feature branch exists, a provider permits the operation or a merge is safe.

## Sandbox identity and protection checks

0.19.0-preview.2 adds [Cude Bot preflight](bot-preflight.md). On a managed Hub, an operator can provision a temporary read-only GitHub App or GitLab project bot binding. The CLI and Management MCP clients can check the current proposal fingerprint against provider evidence. No repository write is enabled.

## Create a local review bundle

Starting with 0.19.0-preview.3 an operator can package one approved task on its original Runner. The command creates a Git commit and exports the task branch in a private, incremental Git bundle. It does not update the source clone, connect to a remote, change a Cude task or establish merge evidence.

1. Update the CLI, Hub and Runner together. Obtain a fresh `cude_git_plan` after upgrading. The fingerprint now includes the review route.
2. Save the **structuredContent object** from the MCP result as `plan.json` in a private directory. Use the complete object, without the JSON-RPC envelope. The plan contains metadata, not a patch. Inspect the machine, project, repository, task, approved revision, files and targets.
3. On the original Runner, supply a trusted full clone with a regular `.git` directory. Its local destination branch must point at the plan's exact base. Use the same private data directory as the running Cude process. The default is `~/.cude`. Choose a new output file outside both directories.

```sh
umask 077
clone=/absolute/path/to/clone
review=$(mktemp -d)
cude runner bundle --repo "$clone" --out "$review/task.bundle" \
  --data "$HOME/.cude" < plan.json > "$review/receipt.json"
git -C "$clone" bundle verify "$review/task.bundle"
git bundle list-heads "$review/task.bundle"
```

Stop on any error. Match the advertised ref and commit against the receipt. The receipt includes a SHA-256 digest of the bundle bytes. Treat the bundle as private source code. Import it only in a separate trusted review clone containing the base commit. This example fetches into `FETCH_HEAD` without switching the working tree. It requires `jq`.

```sh
review_clone=/absolute/path/to/review-clone
ref=$(jq -er '.sourceBranch' "$review/receipt.json")
head=$(jq -er '.commit' "$review/receipt.json")
base=$(jq -er '.baseCommit' "$review/receipt.json")
git -C "$review_clone" fetch --no-tags "$review/task.bundle" "refs/heads/$ref" &&
  test "$(git -C "$review_clone" rev-parse FETCH_HEAD)" = "$head" &&
  test "$(git -C "$review_clone" rev-parse "$head^")" = "$base" &&
  git -C "$review_clone" diff --no-ext-diff "$base" "$head"
```

The Runner reconstructs the plan from its private state and verifies the approved patch against committed blobs. An isolated bare repository borrows the clone's object database. It preserves file modes, checks the changed paths and hashes, and discards its temporary index and objects after packaging. The synthetic Cude Bot author and committer use the parent commit time plus one second for repeatable commit IDs. This unsigned identity does not authenticate a provider bot or record the time of approval.

The command checks the local target and Runner state again before publishing the file. A matching local task branch can be reused. A divergent task branch, an intermediate branch beyond the base, an existing output file or an obsolete approval stops the operation. Refresh and review changed inputs instead of forcing an update. Use a single state for the machine in that data directory. Shallow clones, linked worktrees and alternate object stores are unsupported. The command has a 45-second Git budget and a 4 MiB output limit per Git command.

### Review routes

The ordered `reviewRequests` list names the proposed source and target of each GitHub pull request or GitLab merge request. Direct changes and the last request into the final target always require a human decision. With manual merge authority every step is manual. With authorized-bot selected, only the intermediate task-to-feature step can be proposed for automation. Provider rules still apply. No request is opened and no approval or merge is performed.

Local preparation cannot detect remote changes, expired grants or a revoked bot. Recheck the live plan and [bot evidence](bot-preflight.md) before any repository action. A bundle only represents an approved local snapshot.

## Recover context after an interruption

0.19.0-preview.4 adds [read-only task status](bot-preflight.md#inspect-an-interrupted-operation). If a sandbox operator loses a response after sharing a task branch or opening a request, compare a fresh plan with the original Runner receipt. The Hub reports the observed task branch and first review request. It never pushes, retries, opens or merges a request.

## Remaining 0.19 acceptance work

- Verify a distinct GitHub App installation and GitLab service identity against designated disposable repositories. Keep current read-only connections unchanged. Verify least privilege, service identity, protected branches, credential renewal, revocation and independent reviews.
- Prove branch creation and reuse, deterministic commits, safe pushes and request creation under concurrent changes and interrupted responses. Detect collisions and moved bases. Never force-push over someone else's work.
- Exercise review replies, conflict recovery, changed request heads and partial completion across repositories. Require fresh authorization and provider checks against the exact reviewed manifest before any bot merge.
- Keep the existing verified-completion rules. A successful request, local commit or approval cannot complete the feature. Downstream operations remain exclusively with the project owner.

The local Git test uses two independent working copies and a temporary bare repository with file-only transport. It compares native patch application with reconstructed files under identical commit metadata, retries the same push and checks that a conflicting push leaves the destination and reviewer commit unchanged. The bundle tests also import the actual Runner output in an independent clone, repeat a file-only push and check the resulting history with Git. The feature route exercises a local task merge while leaving the final destination unchanged. HTTP tests use synthetic GitHub and GitLab responses. These tests do not certify live write access.
