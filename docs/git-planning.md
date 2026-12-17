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

## Remaining 0.19 acceptance work

- Verify a distinct GitHub App installation and GitLab service identity against designated disposable repositories. Keep current read-only connections unchanged. Verify least privilege, service identity, protected branches, credential renewal, revocation and independent reviews.
- Prove branch creation and reuse, deterministic commits, safe pushes and request creation under concurrent changes and interrupted responses. Detect collisions and moved bases. Never force-push over someone else's work.
- Exercise review replies, conflict recovery, changed request heads and partial completion across repositories. Require fresh authorization and provider checks against the exact reviewed manifest before any bot merge.
- Keep the existing verified-completion rules. A successful request, local commit or approval cannot complete the feature. Downstream operations remain exclusively with the project owner.

The local Git test uses two independent working copies and a temporary bare repository with file-only transport. It compares native patch application with reconstructed files under identical commit metadata, retries the same push and checks that a conflicting push leaves the destination and reviewer commit unchanged. HTTP tests use synthetic GitHub and GitLab responses. These tests do not certify live write access.
