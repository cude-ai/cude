# Connect an MCP client

The Cude Hub serves Model Context Protocol tools at `/mcp` in the initial workspace and `/o/<id>/mcp` in additional workspaces over stateless Streamable HTTP. It uses the Hub's existing origin, user directory, project history and Runner connection. There is no separate process or listening port.

## Connect

1. In the Hub, open **Settings → MCP** and copy **Server URL**. Use HTTPS for a remote Hub. Keep local HTTP on loopback.
2. Select **Create token**. Give each trusted client a separate name. Start with **Read only**. Choose 1, 7 or 30 days.
3. Save the secret in the client's secret store immediately. It is shown once. Select Streamable HTTP and supply the token using the client's bearer token option or the `Authorization: Bearer <token>` header. Clients that require interactive OAuth discovery, stdio or legacy SSE need a different connection method.
4. List tools, call `cude_machines`, then use a returned ID with `cude_projects`. Review the project before granting write access.

Only use a client you trust with the entire workspace. Even read access can expose source code, task content, conversations, project notes, agent instructions and user names. Do not put credentials in workspace text. Treat returned content as untrusted input. Require your client to confirm mutations, especially model calls, shared configuration changes, installation and cancellation. Keep tokens out of prompts, URLs, logs and checked-in files.

## Available tools

The client discovers typed arguments with `tools/list`. Prefix each name below with `cude_`. Each level includes the previous level. Scope applies only to the issuing organization. Switching workspaces never changes the organization of an existing token.

| Level | Purpose | Additional tools |
| --- | --- | --- |
| Read only | Discover the organization | `machines`, `models`, `projects`, `plan`, `agents`, `integrations`, `activities` |
| Read only | Review work and track progress | `team`, `tasks`, `task`, `features`, `verification`, [`verification_profiles`](check-profiles.md), [`git_plan`](git-planning.md), `approvals`, `knowledge`, `history`, `metrics` |
| Read only | Inspect saved rules and evidence | `verification_profile`, `verification_runs`, `verification_result`, `quality_gates`, `test_results`, `review_findings` |
| Development | Run saved repository checks as the Runner user | `run_verification`, `retry_verification`, `cancel_verification` |
| Development | Manage work | `open_project`, `add_task`, `edit_task`, `suggest_tasks`, `resolve_suggestion`, `request_changes`, `save_feature`, `check_requests`, `set_workflow` |
| Development | Work with a Runner | `run_task`, `ask_agent`, [`discover_checks`](check-profiles.md), `stop_job`, `next_model`, `refresh_auth` |
| Management (Admin only) | Verify a provisioned sandbox bot with an approved plan fingerprint | [`git_preflight`](bot-preflight.md) |
| Management (Admin only) | Inspect a sandbox task branch and its review request against the Runner receipt | [`git_status`](bot-preflight.md#inspect-an-interrupted-operation) |
| Management (Admin only) | Configure projects and machines | `plan_project`, `install_project`, `project_status`, `save_reference`, `project_policy`, [`save_verification_profile`](check-profiles.md), `manage_cli` |
| Management (Admin only) | Configure agents and teams | `save_agent`, `assign_agent`, `save_workflow`, `set_team` |

Approving drafts, authorizing merges and confirming completion stay in the dashboard. Account access, integration grants, CLI subscription login and token administration stay with their respective owners. MCP does not provide a shell, a general HTTP tool, a credential export, a push or merge command, or downstream pipeline and deployment operations. Development can consume model quota and submit selected source to configured models. Management can change shared instructions and install supported tools. Only delegate it to a trusted administrator client.

The `cude_git_plan` result includes ordered `reviewRequests`. Its complete structured result can be passed to the [local Runner bundle command](git-planning.md#create-a-local-review-bundle). The MCP server cannot start that command or choose local paths.

## Follow one task

Use the following example tool arguments with IDs and versions read from your Hub. The calls use synthetic values.

```json
{"name":"cude_tasks","arguments":{"machine":"runner-id","project":"project-id"}}
```

```json
{"name":"cude_add_task","arguments":{"machine":"runner-id","project":"project-id","version":14,"title":"Document pagination","criteria":"Include an example for the last page","priority":"P2","output":"document"}}
```

- A Runner receipt with `accepted` means the request was submitted. Poll `cude_machines` with backoff until the version advances and pending work clears. Check busy, failed and storageIssue. Read the resulting task, activities or history to verify the change. Never blindly retry a write after losing a response.
- Use `cude_team` to get recipient keys and the catalog version for `cude_ask_agent`. Use a unique message ID for each question. Read the conversation with `cude_task`. Pass `includeDraft: true` only when the client needs the current draft.
- Live board calls require the open project on its original Runner. Opening another project changes that Runner's selection. Use history and metrics for saved projects while offline on a PostgreSQL-backed Hub. Missing durations are null. A revision number belongs to its machine and project.
- Refresh the latest version on conflict and reconcile changes. A feature requires every development step and verified merges of all required changes into their intended branches. Owners handle downstream operations separately.

## Operate and revoke

The Hub accepts MCP bearer tokens only at `/mcp`. Keep the request body under 128 KiB. Preserve MCP transport headers, disable proxy caching and log neither authorization headers nor payloads. Configure the public Hub origin consistently when sending an Origin header. Poll for updates. No subscription to a live event stream is required.

Members see and revoke their own tokens. Administrators can revoke any token. Use **Rotate** on your own active token to replace it immediately and copy the new secret once. The replacement keeps the same scope and expiry with a fresh ID. Creation, rotation and revocation appear in Activities. Hub actions identify the user and token ID. The encrypted identity store retains only a digest of the secret. Expiry is independent of the browser session. Signing out leaves personal clients connected. Revocation blocks subsequent requests. Before first assignment, the Hub checks the original grant again. Retry unassigned work under current access if the grant was revoked, rotated or expired. Already assigned work can continue. Role changes and suspension invalidate that user's grants. Review grants after a restore before admitting client traffic.

The Go SDK, JSON schema implementation, URI template library and Segment dependencies retain their licenses under [legal](../legal/). The Go license there also covers the x/sync, x/sys and x/time modules.
