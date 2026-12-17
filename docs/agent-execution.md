# Agent Execution & Workspace Management

The scope for [milestone 0.20](roadmap.md) was approved on 17 December 2026. The first preview adds Runner-local execution records and optional Git worktrees. The [operator guide](operator.md#repository-workspaces) covers repository selection and review.

## Who controls the machine

The machine owner chooses where to install the Runner and which operating system account runs it. That account determines which files, network destinations, installed tools and existing CLI sessions are available to agent processes. The owner manages host security, credential access, separation between projects and any CPU, memory, disk or process limits.

Agents can use the resources available to the Runner account without privilege elevation. The Runner does not require Docker or a per-task sandbox. Host permission profiles, network filters, credential isolation, resource quotas and container management are outside the scope of 0.20. The bundled Hub's existing installation requirements remain unchanged.

Separate workspaces keep edits apart. Projects that share an account can still be readable from one another. For example, two tasks can edit the same file in separate worktrees, while both processes retain the account's access to both directories. The owner can use separate accounts or VMs when projects need different access.

## Inspect local executions

On the machine that ran the task, use the installed CLI or the native Runner. The management CLI uses the installation's saved data path. The native binary defaults to `~/.cude`. Pass `--data` to select another private Runner directory.

```sh
cude runner executions --limit 5
cude runner executions --runner RUNNER_ID --project PROJECT_ID --task TASK_ID
```

Replace the example IDs with the original identifiers. The filters are optional and combine with one another. The JSON result lists the newest runs first. The default limit is 20 and the allowed range is 1–100. `more` indicates another matching record. `unreadableRecords` counts unreadable records encountered while scanning. Preserve those files for inspection.

A task run, task conversation or task suggestion creates a private JSON file under `executions/` in Runner data. Records stay local until the owner removes them. No prompt, response body, command line, credential or local clone path is stored in this history. A run groups its agent attempts, including quota fallback and manual switches. An attempt can succeed even when a later validation blocks the draft. A task outcome of `review` means a human still needs to review the result. The history supplies no evidence of a merge.

| Field | Measurement |
| --- | --- |
| `attempts[].cpuMicros` | OS-reported user and system CPU time for the model CLI invocation in microseconds. Excludes sign-in probes. |
| `attempts[].peakRSSBytes` | OS-reported peak resident memory for that invocation in bytes. |
| `attempts[].sessionBytes` | Logical regular-file bytes in the CLI session directory just before its removal. |
| `workspaceBytes` | Logical regular-file bytes remaining at run cleanup, including private Git metadata when present. Excludes the original clone and symlink targets. |

A missing reading is `null`. Zero is a measured value. These readings describe the individual invocation or temporary directory. They do not measure total VM usage or impose limits.

## Use a local Git worktree

This step is optional. The machine owner can associate a numeric repository ID from the Development integration with a trusted, full local clone. Pass the flag once per repository to `runner install` or to a native `runner join` or `runner start`. When changing a managed installation, stop the idle Runner first, retain its Hub, data directory and other installation flags, and supply the complete list of mappings.

```sh
cude runner install --hub "$HUB_URL" --data "$HOME/.cude" \
  --worktree-repo "github:123=/absolute/path/to/first-clone" \
  --worktree-repo "gitlab:456=/absolute/path/to/second-clone"
cude runner start
```

The Hub continues to supply a commit and selected files through its existing read grant. The Runner verifies their bytes against objects in the specified clone. Missing Git, an unavailable commit, a shallow clone, alternate object storage or mismatched content blocks the configured run. Update the clone separately and review any changed base before retrying. Cude never fetches missing objects. A repository without a mapping continues to use the Hub snapshot.

The Runner creates a temporary bare repository that borrows local objects. Its detached worktree starts at the supplied commit, even if the user's current branch points elsewhere. The private index tracks the commit and marks unselected paths as skipped. Only selected files appear in the worktree. Drafts preserve executable modes. Resuming a quota checkpoint reconstructs the saved patch after validating its revision and file hashes. The original checkout, index, branch and worktree registrations remain untouched. Existing source limits still apply. Git command output is limited to 4 MiB, including the path list.

## Recover interrupted work

Each run uses `jobs/run-<id>` under the Runner data directory. Normal completion, failure and cancellation remove owned temporary directories. The Runner stops processes in the CLI's process group. Independently detached processes can outlive that group. A cleanup status of `needs-attention` calls for inspection.

After an abrupt exit, restarting the Runner marks unfinished runs and outstanding attempts as `interrupted` under the exclusive Runner lock. The detection timestamp is recorded separately from the unknown end time. The Runner reports leftover job directories and legacy project workspaces. It never signals a saved PID, deletes a leftover directory by name or automatically retries work on startup.

Before retrying, inspect the last saved board revision, check for active processes and preserve any needed files. Remove only confirmed abandoned temporary data while the Runner is stopped. Keep accepted outputs and the execution records. Check the original [scheduling and recovery rules](scheduling.md) if the local board differs from the Hub.

## What Cude manages

| Area | Acceptance check |
| --- | --- |
| Task workspaces | Run tasks with identical local IDs in two projects. Verify that Cude associates each working directory and output with the correct Runner, project, task and attempt. |
| Git worktrees | Prepare separate worktrees at the intended commits. Edit the same path in each. Verify that the edits stay separate and the user's original checkout, staged changes and current branch remain intact. |
| Process management | Start and cancel a task with child processes. Verify that Cude stops the processes it started for that run and leaves an unrelated interactive CLI session running. |
| Cleanup | Exercise success, failure and cancellation. Remove only temporary resources that Cude can identify as belonging to the run. Preserve user files, approved outputs and history. Report cleanup failures. |
| Crash recovery | Interrupt the Runner and restart it. Identify incomplete attempts and leftover workspaces. Preserve uncertain or active work and report what needs attention. Repeated recovery must neither duplicate work nor record success for an interrupted run. |
| Execution history | Trace each attempt to its project, task, agent and Runner. Record start, end, outcome and cleanup status without recording credential values. |
| Resource monitoring | Show available CPU, memory and disk usage with the measurement scope. Distinguish missing measurements from zero. Monitoring is informational and never throttles or stops a job. |

## Boundaries

Cude retains project authorization, repository grants, [Git policies](git-planning.md), [human approvals](approvals.md) and verified merge requirements. Host access grants no additional authority in Cude. This decision does not enable provider writes, change existing CLI tool permissions or introduce a general command interface.

Keep the [current scheduling model](scheduling.md) and task deadlines. Worktrees do not add parallel slots. Approved project checks belong to 0.21. Queue design, parallel execution and automated retries belong to the separate 0.22 discussion. Project owners continue to manage all downstream pipelines and deployments outside Cude.
