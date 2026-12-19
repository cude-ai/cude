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
| 0.18 | Time to verified merge, review delays, Runner utilization and scoped MCP access |
| 0.19 | [Cude Bot and Git operations](git-planning.md). Validate the approved patch, project policy, provider identity and protected branches before any writes. Rehearse branches, commits, pushes, PRs and MRs, review replies, conflicts and authorized merges in designated repositories. |
| 0.20 | [Agent Execution & Workspace Management](agent-execution.md). Delivered in previews 1 and 2. Task workspaces, Git worktrees, process management, owned cleanup, interruption recovery, execution history and resource measurements are covered by [acceptance tests](agent-execution.md#verification). Machine owners control host access and resource limits. |
| 0.21 | [Project verification and quality gates](check-profiles.md). Preview 8 runs saved checks and independent QA in temporary worktrees. It compares test and coverage reports, records review findings and gates approvals on current task and feature evidence. |
| 0.22 | [Hub scheduling](scheduling.md). Preview 8 adds persistent jobs, dependency-aware placement, concurrent slots, shared capacity, cancellation, recovery and fenced results. Preview 9 adds [independent organizations](organizations.md) with owner-only creation, distinct memberships, separate Runner installations and organization switching. Requires format 2. |
| 0.23 | [Feature planning and review](feature-planning.md). Preview 1 connects Product Owner and Architect proposals to scheduled development, technical review, product recommendations and bounded rework. Require human decisions and verified final changes for planned code across repositories. |
| 0.24 | [Subscription management and recovery](provider-reliability.md). Previews 1–8 add classified CLI failures, login isolation, model probes, subscription ownership and shared capacity, bounded fallback, resumable steps, Hub monitoring and a dedicated-account test harness. Live account verification remains an environment-specific release check. |
| 0.25 | [Organization access and audit integrity](security.md). Previews 1–8 tighten roles and workspace scope, invalidate stale sign-ins and Runner identities, limit shared provider data, rotate MCP tokens and verify retained Hub history against saved checkpoints. |
| 0.26 | [Operations and recovery](operations.md). Previews 1–8 add liveness and readiness probes, scoped Hub and local Runner reports, an administrator dashboard, concurrent load tests and timed database interruption and recovery drills. |
| 0.27 | [Verified distribution and recovery](distribution.md). Previews 1–8 add source-bound release bundles, Hub and Runner recovery, a four-target native matrix and a cross-version Compose drill. |
| 0.28 | [Work items](work-items.md). Shared planning, dependencies, scheduling, bug triage, regression evidence and verified completion for features, bugs, improvements, technical debt and research. |
| 0.29 | Revisit provider writes for Cude Bot under project Git policy and verified authorization. |
| 0.30 | Review identity and authentication readiness before the release candidate. |
| 1.0 RC | Run the complete acceptance matrix on a clean installation and an upgraded one. Document evidence, remaining risks and owner decisions. |
| 1.0 | Release only after production readiness review and acceptance of all required evidence. |

See the [operational readiness checklist](operational-readiness.md) for the evidence and remaining release gates. Milestones describe goals. Check the README for the capabilities of the checked-out revision. Discuss changes to the execution or queue architecture before implementation.
