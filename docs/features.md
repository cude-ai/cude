# Feature verification

A feature groups the tasks and repository changes needed for one outcome. The project owner determines scope and reviews the result. The hub reads merge records using the organization's Development integrations. It never writes to the provider or triggers pipelines or deployments.

## Record scope

1. Open a project on an online, updated runner. Go to **Features** and choose **New feature**.
2. Enter a unique title, priority and testable acceptance criteria. Link the required project tasks. A task may belong to one feature at a time.
3. For each required change choose a shared GitHub repository or GitLab project, the intended target branch and a pull or merge request number. Use the project-local merge request number on GitLab. Connected projects are limited to their selected resources.
4. Save the scope. You can start with an empty task list or no changes. Either gap keeps the feature open. Saving the scope again increments its revision and clears all earlier merge evidence.

A feature can contain up to 30 tasks and 20 changes. A project can contain up to 100 features. Use smaller, independently reviewable outcomes when approaching these limits.

## Verify the result

- Approve every required task after local review. A saved local result does not verify a repository change.
- Review and merge changes in the Git provider. Select **Verify merge** for each request in Cude. GitHub needs pull request read access for the selected repository. GitLab needs `read_api`. The hub retains integration credentials. Runners receive merge evidence only.
- The provider must report a merge into the exact repository ID and target branch, a matching request number, a valid source head SHA, a merge or squash commit SHA and a merge time. A closed request without a merge does not qualify. If the provider omits required evidence the check remains incomplete. Check the connection, permissions and target, then retry.
- Inspect the recorded revisions against the acceptance criteria. **Confirm acceptance** locks the feature. Cude checks merge facts. The reviewer determines whether all necessary changes have been included and whether the merged code satisfies the criteria. The file comparison below is advisory. Existing confirmation and archive rules remain in force.

For example, a feature can require a client pull request targeting `main` and a service merge request targeting `stable`. Both task approvals and both branch-specific checks must succeed before the final confirmation. Verifying one of the two leaves the feature open.

## Compare task and feature results

Open **Verification** in an active project with an online 0.13 runner. The Hub derives this comparison from a snapshot. **Completed** counts tasks already covered by confirmed features. **Passed** counts tasks whose own recorded checks pass. The feature count also requires a final change, coverage of every request, a valid merge into each declared target and passing results for all required tasks. Acceptance still requires human review in **Features**. Neither a merge nor a passing comparison closes work automatically.

- In **Edit scope**, select the tasks covered by each change. One request can cover multiple tasks and a task can require multiple requests. The key combines the shared repository ID and request number. Scope edits invalidate prior observations.
- For a task merged into a feature branch, link that request to the task. Mark the separate request from the feature branch into the destination as **Final change for this feature**. The task can pass while the final request remains open. For a direct merge, use the same request for both purposes.
- **Verify merge** reads the provider record. For linked, approved repository patches, the Hub also reads the changed files at the recorded merge commit and compares their full contents with the approved version using SHA-256. Use **Recheck** after approving a draft or restoring read access. An inaccessible or missing file, old draft, unsupported check or missing mapping cannot pass. A task currently has a single repository draft. Use a separate task for each repository.
- **Ready** means all recorded requirements for that task passed. **Waiting** identifies pending work. **Blocked** indicates a failure. **Unavailable** indicates missing, stale or unsupported evidence. Expand the reasons or open a task or feature to inspect it. Historical approvals remain intact.

An administrator can open the policy dialog in **Verification**. Each new scope revision keeps the policy in effect when saved. An exact match passes the file comparison in all modes. A difference blocks **Strict**. **Hybrid** calls for reviewer assessment and human escalation when needed. **Autonomous** requires reviewer evidence. These last two remain pending on differences. This preview provides guidance only and cannot dispatch agents, accept a mismatch or grant merge authority.

A match only covers the selected paths. It cannot establish that other files are safe, that the project builds, or that acceptance criteria are met. Checks reflect explicit reads. Run project tests separately.

## Ownership and limitations

A project qualifies for completion only if it has at least one feature, every feature is confirmed and every task is covered. Completed and canceled projects can be archived. Existing archived records remain available. Handle regressions after acceptance as new work.

At final acceptance the hub re-reads every linked request with the current organization permissions. The source head, merge commit, merge time, target repository, branch and request must match the evidence that was reviewed. A changed project scope or permission grant invalidates the pending decision. Up to four requests run at once with a ten-second total deadline. Failed or incomplete checks leave the feature open.

If access expired, refresh **Integrations → Development** and confirm the same repository is shared. If a revision changed, save the scope again to discard the earlier checks, verify each request and review the new revisions before confirming. Repeated acceptance never overwrites a completed feature.

Checks are explicit snapshots. Cude does not monitor later reverts or branch rewrites. A saved scope is the reviewer's declaration of the complete set of changes. Branch protection and merge decisions remain with the provider. Keep a backup of the runner's project data and the hub volume. Read the [upgrade notes](upgrade.md) before updating. For provider setup see the [integration guide](cude-Integrations-v1.3.md).
