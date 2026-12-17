# Agent Execution & Workspace Management

The scope for [milestone 0.20](roadmap.md) was approved on 17 December 2026. The checks below describe the intended behavior. See the [README](../README.md) for what the current release supports.

## Who controls the machine

The machine owner chooses where to install the Runner and which operating system account runs it. That account determines which files, network destinations, installed tools and existing CLI sessions are available to agent processes. The owner manages host security, credential access, separation between projects and any CPU, memory, disk or process limits.

Agents can use the resources available to the Runner account without privilege elevation. The Runner does not require Docker or a per-task sandbox. Host permission profiles, network filters, credential isolation, resource quotas and container management are outside the scope of 0.20. The bundled Hub's existing installation requirements remain unchanged.

Separate workspaces keep edits apart. Projects that share an account can still be readable from one another. For example, two tasks can edit the same file in separate worktrees, while both processes retain the account's access to both directories. The owner can use separate accounts or VMs when projects need different access.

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
