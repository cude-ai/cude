# Development roadmap

Cude is a source-available, self-hosted workspace for agent-assisted software development. A project can remain active across many features. A feature finishes only when all required development steps are satisfied and every required change is verified as merged into its intended target branch.

Project owners run all downstream pipelines and deployments manually outside Cude. Cude must never trigger, retry, schedule, approve or manage these operations. This applies to agents, workflow steps, APIs, integrations and the UI.

## Planned milestones

| Milestone | Outcome |
| --- | --- |
| 0.10 | Feature scope, required tasks, acceptance criteria and completion rules |
| 0.11 | Repository bindings and read-only verification of pull requests and merge requests |
| 0.12 | Isolated workspaces and multi-file changes against an actual checkout |
| 0.13 | Diff review, local verification and revision-bound approvals |
| 0.14 | Durable central project records, audit history and migration |
| 0.15 | Dependencies and bounded parallel work across runners |
| 0.16 | Approval inbox and explicit decisions from conversations |
| 0.17 | Versioned project knowledge and agent context |
| 0.18 | Time to verified merge, review delays and runner utilization |
| 1.0 | Recovery, upgrades, compatibility, security review and documentation |

See the [operational readiness checklist](operational-readiness.md) for the evidence and remaining release gates. Milestones describe goals. Check the README for the capabilities of the checked-out revision. Discuss changes to the execution or queue architecture before implementation.
