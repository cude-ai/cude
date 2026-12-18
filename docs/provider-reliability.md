# Subscription management and recovery

The PostgreSQL Hub manages scheduling policy inside one organization. A subscription is a named declaration that particular Runner logins use the same provider account. Cude cannot confirm that two sessions belong to the same external account or that the plan permits sharing. Use a separate Runner installation, data directory and OS identity for each trust boundary. The machine operator controls filesystem, command and network access. A user with shell access to a Runner may be able to use its CLI sessions outside Cude.

## Enroll and verify

1. In **Integrations → AI**, choose CLI defaults. Install the selected clients on each Runner. Use [native sign-in](operator.md#subscription-sign-in) in the Runner terminal. Never paste passwords, device codes, API keys or auth files into Cude.
2. As an administrator, open **Integrations → Subscriptions**. Choose a unique name, CLI, owner, concurrent job limit and participating Runners. The new form defaults to the current user and one concurrent job. A personal subscription is eligible for jobs initiated by its owner. Use organization access only for a plan that permits it. One Runner and CLI pair can belong to one subscription. Finish running jobs before changing assignments.
3. For Codex and OpenCode sessions drawing from one ChatGPT plan, create the Codex subscription first. Link OpenCode to it with the same owner. Both consume one shared pool of concurrent jobs. Pausing the parent pauses both. A limit of zero removes the additional Cude cap. External applications and native CLI usage are outside this accounting.
4. Open **Integrations → Model access**. Review the Runner, CLI, session and last result. An administrator with access or the assigned personal owner can select **Verify access**. Confirming sends a short tool-free request for a JSON readiness answer with a 90-second deadline. It may consume quota. No project input is included. Each profile is tested separately. The CLI default delegates model choice to the CLI. A past success cannot guarantee current availability. An explicit model rejection excludes that Runner profile for 30 minutes or until a successful recheck.
5. Under **Jobs → Scheduling settings**, set the agent's ordered model IDs. Optionally pair each position with a subscription name. Use `*` for any permitted subscription. Fixed routing uses the first position only. Priority selects the first eligible position and balanced routing prefers a less occupied pool. Runner selection, role requirements and project constraints still apply.

The legacy Connections editor creates organization-wide pools. Existing unbound sessions retain independent capacity by Runner and CLI. Review these sessions before inviting more members. Unlinking a previously bound session blocks Cude routing until it is reassigned. It does not sign out the CLI or invalidate the provider's tokens. To revoke access, pause or unlink the binding, then revoke the native session at its source. Sign in again on the Runner to replace an expired session. Make sure the new identity matches the owner before resuming.

## Scheduled jobs

| Signal | Scheduling response | Operator action |
| --- | --- | --- |
| Login required or expired | Exclude the affected Runner and CLI session until its auth status is refreshed. Other healthy sessions remain eligible. | Check the Jobs notification. Sign in locally and verify again. |
| Quota or rate limit | Cool down the shared subscription. Use a recognized relative retry delay bounded to 5 seconds through 24 hours, otherwise estimate five minutes. | Inspect the retry time and source in Jobs. The Hub cannot infer a remaining balance or exact reset time. |
| Busy or temporarily unavailable | Exclude the affected Runner and CLI for one minute or a bounded reported retry delay. | Confirm connectivity and availability. |
| Unsupported or unavailable model | Exclude that profile on the affected quota group for 30 minutes. | Review model and effort settings. A manual probe does not erase the group's scheduled cooldown. |
| Invalid output or unknown failure | Stop automatic provider recovery. | Inspect the task and local CLI before a manual retry. |

The Hub records safe failure classes, timestamps, profile IDs and group activity. Last activity reflects retained scheduled attempts. Model access also shows explicit checks. Subscription names are historical identifiers. Avoid reusing a name for an unrelated account. The Hub stores neither native session files nor raw CLI diagnostics in this view.

A job may recover automatically up to three times. An eligible alternate can run immediately. Otherwise the job waits for availability. Manual retry starts a new recovery budget. Quality checks with external effects require inspection before retry. Direct single-Runner workflows retain their original fallback rules. A completed step, accepted Product Owner planning input or saved review draft can survive provider changes. Uncheckpointed calls may repeat. A retry cannot approve a proposal, bypass a required reviewer or mark a feature merged.

## Verify the release

The standard suite starts disposable CLI programs with deterministic replies. Run the following against an isolated test database after building the UI. The UI script uses Puppeteer Core and Chromium Headless Shell with `CHROME_PATH` set.

```sh
go test -count=1 -race -run '^TestProvider' ./internal/relay
node scripts/test-provider-ui.cjs
```

Live provider access is a separate check. Use a disposable Runner OS account with dedicated subscription logins and the intended CLI binaries on PATH. The test creates temporary Cude state and uses the CLI's existing native login. Select only the built-in profile IDs provisioned for the account. The example requests one check per client.

```sh
CUDE_TEST_LIVE_PROVIDERS=dedicated \
CUDE_TEST_LIVE_MODELS=gpt55-high,fable52-high,gemini35-flash,opencode \
go test -count=1 -v -run '^TestProviderLive$' ./internal/relay
```

Record date, OS, CLI version, profile ID and the sanitized outcome per client. Record skipped and unavailable combinations explicitly. Keep account identifiers and credentials out of evidence. On two disposable Runners, repeat with one session signed out, then restore and verify it. Confirm the other Runner remains eligible. Use simulated quota responses to test cooldown and recovery without exhausting live plans. Before enabling automatic selection in a new environment, confirm the required model choices work with its designated accounts.
