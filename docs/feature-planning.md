# Feature planning and review

Version 0.23.0-preview.1 connects a feature proposal to the existing [Hub queue](scheduling.md) and [approval inbox](approvals.md). Use a PostgreSQL-backed Hub and matching 0.23 Runners. Work stays in the active organization. Existing tasks keep their workflow. This feature is optional.

## Start with an outcome

1. Open a project, choose **Features** and save the desired outcome and acceptance criteria. You can start with an empty task list. Request a plan before checking request revisions or authorizing a merge.
2. In **Team**, assign distinct agents to Product Owner and Feature Architect. The default agent IDs are `product-owner` and `architect`. Assign a developer and separate reviewers. Configure models in **Jobs → Scheduling settings**. One eligible Runner must be able to perform the steps in a given job. Different jobs may use different Runners.
3. Choose **Draft plan**. Add constraints or existing decisions, then select **Request plan**. Members may initiate a proposal. Track the planning job in **Jobs**. The Product Owner supplies the outcome, task priorities and measurable criteria. The Architect supplies design, implementation and test approaches, output types, repository IDs and dependencies.
4. Return to the feature. An administrator can **Revise plan** with feedback, **Discard plan**, or add the entire proposal to the backlog. A question must be answered through a revision or the proposal discarded. Clear filters that hide proposed tasks before approval. A revision replaces the pending proposal only after validation.
5. The Hub validates one to six new tasks, up to 30 total on the board. Dependencies point to earlier rows in the proposal. Each connected code task names a repository already in the project. Document and report tasks have no repository. Duplicate titles, invalid dependencies, stale scope and changed proposal content prevent adoption. If the board changed, request a revision.
6. Adoption creates backlog tasks together, records the approved brief on each task and advances the feature scope. Existing tasks remain in place. Tasks from an adopted plan stay with the feature and retain their output type. Select exact files for connected code tasks. Choose **Approve development plan** to queue the backlog. Manual mode holds the jobs for an explicit start.

## Review and revision limits

Development follows the pinned workflow. A technical review follows the last draft if the workflow did not already provide one. The Product Owner then assesses the candidate against the brief, local check and review notes. Authors cannot act as reviewers. The Product Owner's recommendation is separate from task approval, required repository checks and the human acceptance decision.

| Project setting | Planning | Development |
| --- | --- | --- |
| Supervised (default) | Return a revision request to a person | Stop for feedback |
| Manual | Return a revision request to a person | Hold new development jobs for start and stop for feedback |
| Autonomous | Allow one extra Product Owner and Architect round when the Architect requests revision | Allow the configured number of additional attempts for a blocked planned task |

Set **Automatic revisions per planned job** under the project's scheduling settings. The default is zero. Choose up to three. Each consuming revision stays on the same job. The Hub persists the counter and checkpoint across restarts. Raising the setting cannot increase an existing job's allowance. Lowering it or leaving Autonomous mode can invalidate queued revisions. Identical candidate and feedback stop the loop. A failed local check can trigger a revision. Required repository checks remain separate. Inspect failed runs and request changes before starting new work.

A request for a human decision always stops the attempt. In **Features → Open questions**, an administrator chooses **Answer**, saves a response and explicitly starts the task again when ready. An answer cannot authorize a merge. Check the job details for the attempt history, remaining work and any model availability problems. Planning and development use the existing subscription groups, deadlines and fallback rules. The revision limit counts additional review attempts per job. It is not a monetary or token cap. Each attempt can consume subscription quota and repeat project setup and cleanup commands.

## Verify the outcome

Review each draft and run any [required checks](check-profiles.md). A dependent job waits for current, approved prerequisites and applicable gates. For each planned code task, link its files to a final request in the same repository under **Edit scope**. Include intermediate requests required by your branch strategy. Verify every required merge into its specified branch. Cude compares the approved files at the linked merge commits. A missing target, unrelated request, stale revision, failed check or unmatched file keeps the feature open. Local module checks alone cannot prove a repository merge.

The administrator follows the project's combined or separate acceptance policy. The final decision requires current provider evidence across the entire scope. Deployment and external pipeline operation stay with the project owners outside Cude.

## Reproduce the checks

Use a disposable database for `CUDE_TEST_POSTGRES` and run `go test -race -count=1 -run TestDelivery ./internal/relay`. The scheduled test uses a simulated model CLI and exercises planning, automatic revision, restart recovery, review, dependency release and a human question. After `npm run build`, run `node scripts/test-planning-ui.cjs` with Puppeteer and Chromium available. The offline preview uses synthetic examples.
