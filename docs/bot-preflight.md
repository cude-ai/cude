# Cude Bot sandbox preflight

This preview checks whether a dedicated **read-only** identity can inspect the repository and protected destination of an approved [Git plan](git-planning.md). Use a disposable repository with synthetic code and no downstream automation. A successful result describes what Cude observed at one point in time. It cannot authorize a merge, prove that all provider rules are enforced, or guarantee a future write.

The bundled Linux Hub exposes a private control socket inside its container. The management CLI uses Docker Compose to reach it. There is no public management route. A Hub operator supplies a separate credential, held in memory for up to one hour. Reloading the Hub, replacing the binding or changing the corresponding Development connection invalidates it. The CLI shows binding metadata only. Avoid storing secrets in workspace files, prompts, command arguments, process environments or shell history. Keep tracing disabled.

## Prepare the workspace

1. Update the CLI, Hub and Runner together. Run `cude hub bot list` on the Hub host. A fresh Hub returns `[]`.
2. Share a disposable repository through the existing Development integration. Open the intended active project on its original Runner. Select only a repository that belongs to the project. Integrations keep their existing permissions.
3. Review a passing repository task and approve the exact patch in the dashboard. Use `cude_git_plan` to get the machine, project, repository, final target and fingerprint. Use the actual IDs in the examples below.
4. Choose one dedicated provider identity. Never reuse the personal OAuth session, CLI subscription login or a human access token. Cude rejects unsupported permissions.

### GitHub App

Use a separate GitHub App restricted to the test account and selected sandbox repositories. Grant read-only Contents and Metadata. The status command also requires read-only Pull requests. The preflight check can run without this permission. Disable all other permissions. Configure a protected destination with active branch rulesets requiring a pull request, at least one reviewer, dismissal of stale reviews, approval of the last push and a block on force pushes. Classic protection alone does not supply the ruleset evidence for this check.

The operator pins the numeric App, installation, owner and repository IDs. Pipe one JSON document to the command. The example uses `jq` and an existing protected RSA PEM file, outside the repository. The command line contains the file path only.

```sh
jq -n --rawfile key /secure/cude-sandbox.pem '{
  machine:"runner-id", project:"project-id", repository:"github:123", branch:"main",
  appId:456, installationId:789, ownerId:321, secret:$key
}' | cude hub bot set
```

Cude signs a short-lived assertion and checks the selected installation. It requests a temporary installation token scoped to one repository with read-only Contents. It checks the returned permissions, expiry, repository count, numeric ID and owner. Cude requests revocation of the temporary token even if a later check fails. If the exchange is interrupted before a token can be read, or if revocation cannot be confirmed, treat the token as potentially active until provider expiry. Removing the binding does not revoke the App key.

[GitHub App authentication](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app) · [Installations](https://docs.github.com/en/rest/apps/installations) · [Branch rules](https://docs.github.com/en/rest/repos/rules#get-rules-for-a-branch)

### GitLab project bot

Use a GitLab.com project access token with Reporter access and only the `read_api` scope. Pin the token ID and the associated bot user ID. The check requires an active project bot with the generated `project_<id>_bot_` username prefix and no inherited group role. A human token or a bot with broader privileges fails the check. The token must have an expiry date. Use a short lifetime and revoke it at GitLab after testing.

```sh
jq -n --rawfile token /secure/cude-project-token '{
  machine:"runner-id", project:"project-id", repository:"gitlab:123", branch:"main",
  userId:456, tokenId:789, secret:($token | rtrimstr("\n"))
}' | cude hub bot set
```

The final branch needs an explicit protection rule, no direct pushes, no forced pushes and at least one applicable review rule. All matching wildcard protections must also disallow pushes. Disable approvals by authors and committers. Prevent per-request overrides and reset approvals on new pushes. If the GitLab tier or role hides required evidence, the check stops. Do not expand an existing token to make a check pass. Only the first complete result set of fewer than 100 protection and approval rules is supported.

[Project access tokens](https://docs.gitlab.com/user/project/settings/project_access_tokens/) · [Protected branches](https://docs.gitlab.com/api/protected_branches/) · [Approval rules](https://docs.gitlab.com/api/merge_request_approvals/)

## Run a check

Use `cude_git_preflight` from a Management client, or pipe the same JSON into `cude hub bot check`. The fingerprint and approved revision must be the current 64-character values returned by `cude_git_plan`. Do not copy the synthetic placeholders verbatim.

```json
{
  "machine": "runner-id",
  "project": "project-id",
  "task": "task-id",
  "version": 14,
  "approvedRevision": "current-approved-revision",
  "fingerprint": "current-git-plan-fingerprint"
}
```

The Hub reloads the approved source through the original integration and checks the destination again using the bot. It verifies the current plan and grant before returning. A changed target, existing task branch, diverged intermediate branch, incomplete provider response, stale binding or missing review evidence blocks the check. An intermediate branch already at the approved base is reported separately. A branch reported as `not-found` is an observation, never permission to create or overwrite it.

The result includes the verified identity ID, repository, destination, base commit, observed review requirement, source state, plan fingerprint, timestamp and `writesEnabled: false`. Check Activities for the actor, MCP token ID when applicable, plan reference and outcome. Each binding accepts one check at a time. Re-read the plan after a conflict.

## Inspect an interrupted operation

Use this check when an operator loses a response during a sandbox push or review request. The Hub only observes the first route in the plan. For a shared feature that route goes from the task branch into the feature branch. Final review and verified feature completion remain separate.

Save a fresh `cude_git_plan` result as `plan.json` and use the original [bundle receipt](git-planning.md#create-a-local-review-bundle). Run the following on the Hub host in a private directory. Only the two metadata files are needed. Keep the bundle on the Runner.

```sh
set -o pipefail
jq -e --slurpfile receipt receipt.json '
  select(($receipt | length) == 1 and
         .fingerprint == $receipt[0].fingerprint and
         .sourceBranch == $receipt[0].sourceBranch and
         .baseCommit == $receipt[0].baseCommit) |
  {machine, project, task, version, approvedRevision, fingerprint,
   expectedHead: $receipt[0].commit}
' plan.json | cude hub bot status
```

A Management client can pass the same seven fields to `cude_git_status`. Use the full lowercase commit ID from the receipt as `expectedHead`. Never supply a credential or a repository URL. The ordinary preflight still rejects an existing task branch.

| Observation | Operator action |
| --- | --- |
| Source and request both `not-found` | Check the provider and access scope. Visibility and timing can hide a result. Never retry based on absence alone. |
| Source `at-expected-head`, request `not-found` | Inspect the existing branch and search the provider for earlier requests before taking action. |
| Request `open` | Inspect the reported PR number or MR IID, draft flag and conflict indication. Avoid creating a duplicate. |
| Request `closed` or `merged` | Review the recorded decision with the owner. Use the existing feature verification flow to establish completion. |
| Check blocked | Refresh the plan. Investigate changed refs, duplicate requests, missing access or mismatched files. A moved base requires a new patch and review. |

Conflict values are `unknown`, `conflicting` and `none-reported`. None of them authorizes a merge. Status can only return historical requests while the approved plan still applies. A normal merge that advances the base or the intermediate branch invalidates this comparison.

The Hub checks the dedicated identity, repository and destination rules. It searches all request states for the source, compares the list and details and repeats the search and branch reads. A fork, different target, changed head, ambiguous result or incomplete page blocks the check. When a branch or request is found, `filesChecked` indicates that the single parent, message, reported changed paths and blob contents matched the approved task. The expected commit ID comes from the operator. This check cannot authenticate a bundle, certify every tree mode or detect changes omitted by the provider. The response is a point-in-time observation. It contains no file contents, request text or provider credentials. Writes stay disabled.

## Remove access

```sh
printf '%s\n' '{"machine":"runner-id","project":"project-id","repository":"github:123"}' |
  cude hub bot remove
cude hub bot list
```

Repeat with the corresponding GitLab repository ID if applicable. Removing or rotating a binding invalidates in-flight evidence. Revoke the original credential separately at the provider. The operator can hold up to 64 bindings. Bindings never survive a Hub restart or appear in Runner state, the MCP tool catalog or backups.

## Acceptance boundary

Automated tests use synthetic provider replies and temporary local Git repositories. Dedicated live-provider acceptance is outstanding. Before enabling writes, independently verify provider identity, branch protection, review enforcement, repository transfer, cancellation and credential rotation in designated sandboxes. No external pipeline or deployment operations belong to Cude.
