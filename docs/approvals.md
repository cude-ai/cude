# Approval inbox

**Projects → Approvals** lists drafts awaiting local review and feature decisions for the selected project. The inbox uses the same working board as Tasks. An offline Runner can serve saved evidence through History but cannot accept new decisions.

## Planned tasks

The [planning proposal](feature-planning.md) and Product Owner review are recommendations. Use Features to answer escalations and link each planned code task to a final request in its own repository. The administrator still authorizes the reviewed revisions. All required merges and file comparisons must pass.

## Human review

- When repository rules are saved, use [Check runs](check-profiles.md) to resolve required gates before approving the draft.
- Open a draft to inspect it. Use **Conversation** to discuss the draft and **Review changes** or **Request changes** to start a decision. A chat message, agent reply or quoted instruction cannot approve or reject work. The separate decision action checks the displayed draft revision again.
- The administrator controls the acceptance policy, merge authorization and final confirmation. A member can review task drafts. Stored history identifies the initiating account, including OIDC users. A local administrator has a distinct identity.
- Update the management CLI, Hub and Runners together. The bundled PostgreSQL Hub pins the selected policy when a scope is saved. Existing scopes retain their rules until explicitly revised. The standalone development Hub without PostgreSQL retains its legacy review behavior.

## Acceptance modes

**Accept feature & merge** is the default for new managed scopes. A single human action records product acceptance and merge authorization in the same revision. **Separate acceptance** records only merge authorization before integration. After all required requests are verified, an administrator accepts the outcome. A project can change the default without rewriting previous decisions.

1. Complete local review of every required output. Each must have a passing check tied to that revision. Include acceptance criteria and an explicit mapping for code changes. Mark the final target changes.
2. Select **Check revisions**. The Hub reads the request numbers, repository IDs, intended branches and commit IDs from the existing GitHub or GitLab connection. A closed unmerged request or a draft cannot be authorized.
3. When gates apply, select **Run feature checks** for the reviewed heads. Inspect the complete list. Clear filters that hide rows before authorizing. The Hub reads the requests again, checks project and integration versions, and rejects changed heads. The decision covers the scope version, criteria, task approvals, request targets, verification policy and observed commits.
4. Perform authorized merges in the Git provider. Verify each merge separately in Features. A partial merge preserves the other decisions across restarts. A different head requires fresh review. Cude never reverts a successful merge. Re-saving a scope clears its decisions and observations.
5. Resolve missing evidence in Verification. For a newly managed scope, the recorded task checks, mappings and final changes must pass. Cude reads each merge again before it confirms completion. Existing legacy scopes remain under their original acceptance rules.

## Provider limits

This preview records authorization only. Cude Bot writes remain disabled. No existing connection gains new permissions. Provider identities, branch rules, independent reviews and conflict handling still need verification on a designated test repository for each provider before enabling Git writes. Repository owners handle their own automation and all downstream operations.
