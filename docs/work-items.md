# Work Items

Cude 0.28 uses the same project, task queue and completion policy for five kinds of work. Choose **Projects → Work Items**. Each view has a link, search and filters. Open a row to see the approved plan, linked tasks, change targets and evidence. Existing feature bookmarks still resolve.

| Type | Planning focus |
| --- | --- |
| Feature | Observable acceptance criteria and edge cases |
| Bug | Failure evidence, cause, fix and regression |
| Improvement | Current behavior, measurable gain and compatibility |
| Technical debt | Maintenance risk and preserved behavior |
| Research | A report or document with sources, alternatives and a recommendation. Link its reviewed document change for completion. |

A task belongs to at most one work item. Keep up to 100 items and 30 tasks on a board. Each scope has up to 20 changes. **Relationships** can reference only this project. A related item can already be completed. Its history stays intact. A blocking link holds the open target's merge authorization and completion. A prerequisite holds development of the dependent item until the prerequisite is complete. Circular waits involving tasks and work items are rejected together.

## Report and resolve a bug

1. Choose **New work item → Bug** or start in **Bugs**. A short natural-language title is enough. An empty acceptance criterion defaults to the expected behavior or the title with a verification reminder. Severity defaults to major. Blocker, critical, major, minor and trivial describe impact. P0–P3 govern scheduling independently. P0 is reserved for bugs and precedes normal queued work without interrupting running jobs.
2. Use **Edit scope → Triage and diagnosis**. Add the version, environment, repository and a reference to a log, screenshot or issue when useful. Only text references are stored. Keep secrets and personal data out of reports. Choose **Needs information** while facts are missing. Record observed and expected behavior plus reproduction steps or explain the alternative evidence.
3. Record the root cause and fix plan or request **Draft plan** for a Product Owner and Architect proposal. Check the proposed diagnosis against available evidence. A planning agent cannot certify reproduction. Discard a pending proposal before changing scope. A human administrator adopts the plan and starts development. The Hub selects eligible Runners. Single-task minor and trivial fixes at P2 or P3 without a blocking link skip the additional product recommendation. Explicit project steps and separate technical review for planned tasks remain in effect.
4. In **Regression verification** enter the exact test case name shown by the required check. Use a comparable baseline policy such as **No new regressions**. The latest valid check of the reviewed changes must show the same test failing before and passing after with matching command and tool identities. The sample retains up to 24 cases per step. If a comparable case is unavailable, explain why, describe the observed result after the fix and list every reviewed source commit ID separated by spaces. Manual evidence is a human assertion reviewed in Approvals. It never replaces required project checks. Editing the scope resets decisions and merge evidence. Recheck revisions after edits.
5. The administrator reviews current revisions under the project's combined or separate acceptance policy. Verify each merge and complete the item only after all required tasks, final targets, acceptance and checks pass. No deployment, external pipeline or provider write is invoked.

### Independent findings

A failed required code review with a high or critical open finding and a concrete file and line can add a linked backlog bug. The reference identifies the run and location. The reviewer is recorded as reporter. High becomes major, critical stays critical and both start at P1. The Hub reconstructs the result and deduplicates repository, path, line and normalized description. Reports from bug work do not recursively create bugs. At capacity, findings remain in Check runs. Review failures still require resolution. A report never creates a running job.

## API, history and compatibility

Use `cude_work_items` with read access to inspect types, current blockers and records. With work access use `cude_report_bug` for intake or `cude_save_work_item` for full replacement. Use the current machine, project and version. Supply the original item ID for edits. Refresh after every request. Existing `cude_features` and `cude_save_feature` remain available. Metrics count open, completed and review-discovered items from the last observed board in the selected window.

Storage format 2 retains the Features collection. Missing Work means feature. Original JSON, decision manifests, history and job scopes remain unchanged until edited. Both components should run 0.28 before enabling new work. Follow [upgrade and rollback instructions](upgrade.md). Keep backups until the verified cutover. The older version cannot round-trip typed records.

## Acceptance checks

Run `npm run build` and `go test -race ./...`. With Puppeteer Core and Chromium configured, run `node scripts/test-work-items-ui.cjs` and `node scripts/test-feature-ui.cjs`. The Compose smoke test exercises bug intake over MCP through a real Hub, database and Runner. The distribution workflow separately rehearses upgrade and recovery from 0.27.
