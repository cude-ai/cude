# Runner scheduling

## Eligibility

Prerequisites are tasks in the same project. Add or remove them in the task editor while the task is editable. The Hub and Runner reject duplicates, missing IDs, self-links and cycles. Filtering the picker retains hidden selections. Selecting a prerequisite in the overview opens that task. Other projects may have tasks with the same title or local identifier.

A prerequisite releases dependent work when its currently approved output matches the stored review revision and a passing local check. The child records its prerequisite IDs in its review revision. Agents receive the approved prerequisite titles and revision references. This keeps local progress independent of final feature acceptance. Verified repository merges are still required for completion. An older approval without matching checks cannot release dependent work.

## Concurrency

The existing authenticated command and poll protocol uses one exclusive slot per enrolled Runner. Two projects on different Runners can make progress concurrently. An active Runner rejects a second job. A project remains bound to its original Runner. There is no automatic project migration, cross-machine checkout sharing or background retry. Keep repository changes in isolated workspaces and review coordinated changes together before merge.

The bundled Hub advances a PostgreSQL generation for each task grant. A sealed permit binds the installation, machine, project, task, generation, initiating actor and expected board revision. The Runner has twelve minutes for a task. The slot expires after fifteen minutes to allow for result delivery. The Hub consumes the grant and records the result in one transaction. Repeating an identical committed snapshot is safe. A superseded or expired grant cannot change the stored revision. Older command results cannot replace a newer live machine version.

If a task is interrupted, check its last saved revision before retrying. A conflicting local board pauses mutation. Preserve both copies and follow the [recovery guide](project-history.md). Never clear a generation or overwrite a database row to unblock work. A standalone Hub without PostgreSQL provides local dependency checks but lacks persistent slot fencing.

## Verification

Run the Go race suite against a disposable PostgreSQL schema. The isolated Compose test starts two native Runners with simulated model responses. Both must be busy at the same time and submit independent checked drafts. A third request to a busy machine must fail. The browser test covers prerequisite filtering, navigation and keyboard selection at four widths.
