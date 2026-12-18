# Contributing to cude

Read the [license](LICENSE) before contributing. Only submit material you are authorized to share. By intentionally submitting a contribution, you grant permission to include and distribute it under the Cude Personal Use License and to authorize organizational and commercial use of your contribution as part of Cude. You retain your copyright. Identify any third-party material and its license. For company-sponsored work, [contact the developer first](PERMISSIONS.md).

Use English for code, identifiers, comments, UI text, tests and documentation. Run all commands from the repository root. Local development requires Node.js 22+ with npm, Go 1.25+ and a C toolchain for race detection. The hub and CLI embed the compiled UI, so build it before running Go on a clean checkout.

```sh
npm ci
npm run build
go test -race -count=1 ./...
go vet ./...
mkdir -p bin
go build -trimpath -o bin/cude ./cmd/cude
docker compose config --quiet
```

Run `python3 scripts/test-cli.py` to check the Bash installer, simulated Compose lifecycle and a native runner with a disposable local endpoint. After any edit to `internal/relay/manager.sh`, update its pinned SHA-256 in `install.sh`. Run `node scripts/test-feature-ui.cjs` for feature and pairing UI changes. Run `python3 scripts/test-docker.py` with Docker available to test a clean installation. The script starts its own uniquely named Compose project on a temporary loopback port. It obtains a private link in memory, verifies the downloads, joins two disposable local runners, checks persistence and revocation, then removes only its own test project and volume. With Node.js 22+ on the host the script also installs three local template projects on two test runners, checks duplicate names and reopens an inactive board by ID. No active provider account is used. Do not run this test against a shared production Docker context.

## Feature navigation

Every distinct content area needs its own page, URL, heading and page-specific actions. Use the same rule in the application and offline reviews. The organization sidebar selects the feature. Within the feature, place secondary navigation on the left and the selected page title and content on the right. At desktop widths keep the full-height secondary sidebar flush against primary navigation below the header. Center only the right column. Use a labeled drawer opening from the left on narrow screens. Reuse [FeatureLayout and SectionNavigation](ui/feature-layout.tsx) and the shared spacing in [detail-navigation.ts](ui/detail-navigation.ts). Keep related tasks within the current page and mount sibling pages only when selected.

Exercise direct links, back and forward, refresh, keyboard focus and the mobile drawer. Confirm a delayed response cannot change an inactive page. Build first, then run `node scripts/test-machine-ui.cjs` and `node scripts/test-viewports.cjs` with jsdom 26.1.0 available to Node. With puppeteer-core available, set `CHROME_PATH` to Chromium Headless Shell and run `node scripts/test-task-ui.cjs` to check conversation, keyboard, viewport and review behavior. Run `node scripts/test-project-ui.cjs` to exercise project status, navigation and focus at 320, 390, 1024 and 1440 px. Optionally point `CAPTURE_DIR` at an existing empty directory to save synthetic desktop and mobile captures. Keep previous review files intact. The tests use synthetic records. See the [project rules](AGENTS.md).

## Access tests

Run `node scripts/test-operations-ui.cjs` with Puppeteer Core and Chromium after both builds. Set `CAPTURE_DIR` to an existing directory for synthetic 1440 × 940 and 390 × 844 captures. See [the operating guide](docs/operations.md) for the fault and load fixtures.

Run `node scripts/test-security-ui.cjs` after building both dashboards. It checks access revocation, MCP rotation, audit comparisons and responsive navigation with synthetic records. Set `CAPTURE_DIR` to an existing directory to save review images.

Run `node scripts/test-settings-ui.cjs` using the same browser environment as the project tests. Set `CUDE_TEST_SSO_BROWSER=1` for `go test -race -count=1 ./...` to run the hosted SSO browser test in addition to the protocol tests. It uses disposable loopback servers, a synthetic provider, short-lived test material and Chromium. Do not pass real credentials. Do not print authentication fragments, callback parameters, cookies or client secrets.

## Execution history tests

Run `node scripts/test-executions-ui.cjs` with the same browser environment for 320, 390, 1024 and 1440 px, keyboard, routing and state checks. Optionally point `CAPTURE_DIR` at an empty directory for synthetic screenshots. Run `CUDE_TEST_EXECUTION_BROWSER=1 go test -race -count=1 -run TestHubRunnerRoundTrip ./internal/relay` to exercise the built application against a temporary Hub and native Runner. This test passes only disposable loopback settings to the child process.

## Check profile tests

Run `go test -race -count=1 -run TestProfile ./internal/relay` with Git and Node available. Set `CUDE_TEST_POSTGRES` to an isolated test database to exercise sealed policy changes. Run `node scripts/test-profiles-ui.cjs` after building the UI for responsive profile discovery, keyboard navigation, custom commands, filtering and revision checks. The browser test supports `CAPTURE_DIR` and uses only synthetic data. Run `node scripts/test-check-runs-ui.cjs` for run details, filters, retry, keyboard and history. Run `go test -race -count=1 -run TestVerification ./internal/relay` for disposable Git candidates, multi-repository gates, report parsing, model fixtures, cancellation, recovery, MCP and sealed PostgreSQL evidence.

## Record lists

Use [ListTable](ui/list-table.tsx) for page, section and dialog collections. Use the same search, domain filters, summary, table headings, row dividers, empty state and reset behavior throughout. Keep stable IDs, draft edits and selection independent of the filtered index. Validate the compiled CSS and preserve header relationships when cells stack on narrow screens.

## Changes

- Update agent and workflow starters in `packages/contracts/agent-defaults.json` and `packages/contracts/workflow-templates.json`. Keep output contracts on workflow steps and let the operator choose any agent. Keep JSON field names consistent with the Go controller and `ui/types.ts`.
- Keep AI CLI calls on the runner. Organization connections and read-only provider requests belong to the hub. Use explicit input and output contracts, validate CLI profiles and retain human review boundaries.
- Keep the dashboard and preview on the same React components. Use shadcn/ui, Tailwind and the semantic light and dark tokens in `ui/theme.css`. Labels, icons and keyboard focus must convey state independently of color.
- New previews use synthetic data and a new review identifier. Attach desktop and mobile captures. Preserve older design records. Do not include real credentials, screenshots with private data, registry records or generated project files.
- Test disconnected machines, expired sign-ins, multiple matching agents, stale catalog edits and task resumption. Add regression tests for changed behavior.
- Include the problem, scope, verification steps, limitations and migration impact in a proposed change. Discuss new queues, event systems and changes to execution permissions before implementation.

## Reporting problems

Include the cude version, OS, CPU architecture and steps to reproduce. Redact all credentials, pairing codes, dashboard links, prompts and private project names. Report security issues privately to the installation owner or repository maintainer. Avoid public issue reports containing working credentials.
