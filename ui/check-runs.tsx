import { Play, RotateCw, ArrowLeft, Square, ChevronRight } from "lucide-react"
import { Button } from "./components/ui/button"
import { ListTable } from "./list-table"
import { between, line, Tag } from "./common"
import type { State, Action } from "./types"

export type Gate = {
  Task: string
  Feature: string
  Title: string
  Run: string
  Status: string
  Reason: string
  Runnable: boolean
}
type Case = { Name: string; Status: string; Change: string; DurationMS: number }
type Step = {
  Name: string
  Directory: string
  Status: string
  Required: boolean
  Reason: string
  Log: string
  Format: string
  DurationMS: number
  Exit: number
  ToolHash: string
  CommandHash: string
  Truncated: boolean
  Coverage: number | null
  Tests: {
    Passed: number
    Failed: number
    Skipped: number
    NewFailures: number
    ExistingFailures: number
    Removed: number
    Added: number
    Fixed: number
    Cases: Case[] | null
  }
}
type Author = { Agent: string; Model: string; Revision: number; Verdict: string }
type Finding = {
  Severity: string
  Category: string
  File: string
  Line: number
  Description: string
  Recommendation: string
  Status: string
}
type Repository = {
  Repository: string
  Revision: number
  Base: string
  Heads: string[] | null
  Tree: string
  Fingerprint: string
  Status: string
  Reason: string
  Steps: Step[] | null
  Baseline: Step[] | null
  QA: null | (Author & { Plan: string; Assessment: string })
  Review: null | (Author & { Summary: string; Findings: Finding[] })
}
export type CheckRun = {
  ID: string
  Task: string
  Feature: string
  Title: string
  Machine: string
  Project: string
  Started: string
  Finished: string
  Status: string
  Reason: string
  Binding: string
  Environment: string
  Revisions: Record<string, string>
  Repositories: Repository[] | null
}
type Props = {
  s: State
  run?: string
  detail?: string
  stale: boolean
  locked: boolean
  navigate: (detail?: string, run?: string) => void
  dispatch: (a: Action) => Promise<boolean>
}
const label = (s: string) => s.charAt(0).toUpperCase() + s.slice(1).replaceAll("-", " ")
const views = ["summary", "steps", "tests", "coverage", "review", "logs", "evidence"]
const subject = (g: Gate | CheckRun) => (g.Task ? "Task" : "Feature")
const percent = (n?: number | null) => (n == null ? "Unmeasured" : n.toFixed(1) + "%")
const duration = (ms: number) => (ms < 1000 ? ms + " ms" : (ms / 1000).toFixed(1) + " s")
const when = (date: string) => new Date(date).toLocaleString()
function Result({ value }: { value: string }) {
  return (
    <Tag
      v={
        ["passed", "approved", "verified"].includes(value)
          ? "success"
          : value === "failed"
            ? "destructive"
            : value === "pending"
              ? "info"
              : "warning"
      }
    >
      {label(value)}
    </Tag>
  )
}
function Facts({ items }: { items: [string, number | string][] }) {
  return (
    <dl className="grid grid-cols-2 gap-3 rounded-lg border p-4 sm:grid-cols-4">
      {items.map(([name, value]) => (
        <div key={name}>
          <dt className="text-xs text-muted-foreground">{name}</dt>
          <dd className="mt-1 text-lg font-semibold tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  )
}
export function CheckRuns({ s, run, detail, stale, locked, navigate, dispatch }: Props) {
  const gates = s.Quality || [],
    runs = s.Plan?.Verifications || []
  const active = runs.find((v) => v.ID === run)
  const start = (g: Gate) => (
    <Button
      size="sm"
      variant={g.Run ? "outline" : "default"}
      disabled={locked || !g.Runnable || s.Checking}
      onClick={() => dispatch({ Op: "runChecks", TaskID: g.Task, FeatureID: g.Feature })}
    >
      {g.Run ? <RotateCw /> : <Play />}
      {g.Run ? "Retry" : "Run checks"}
    </Button>
  )
  if (stale || !s.SupportsChecks)
    return (
      <p role="status">
        {stale
          ? "Reconnect the Runner to refresh verification."
          : "Update the Hub and Runner to run project checks."}
      </p>
    )
  const gate = gates.find((g) => g.Task === active?.Task && g.Feature === active?.Feature)
  const history = detail === "history"
  const page = views.includes(detail || "") ? detail! : "summary"
  const count = (status: string) => gates.filter((g) => g.Status === status).length
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid min-w-0 gap-1">
          {run && (
            <Button
              className="justify-self-start"
              variant="ghost"
              size="sm"
              onClick={() => navigate("history")}
            >
              <ArrowLeft />
              Run history
            </Button>
          )}
          <h1>{run ? active?.Title || "Run unavailable" : "Check runs"}</h1>
          <p className="text-sm">
            {active
              ? subject(active) + " · " + when(active.Started)
              : s.Current.Name + " · Verify repository drafts and combined feature changes."}
          </p>
        </div>
        {s.Checking ? (
          <Button variant="outline" onClick={() => dispatch({ Op: "stopChecks" })}>
            <Square />
            Cancel verification
          </Button>
        ) : (
          active && gate && start(gate)
        )}
      </header>
      {s.Checking && (
        <p role="status" className="rounded-lg border p-3 text-sm">
          {s.Busy}
        </p>
      )}
      {run ? (
        active ? (
          <>
            <nav aria-label="Run details" className="flex flex-wrap gap-1 border-b pb-3">
              {views.map((v) => (
                <Button
                  size="sm"
                  key={v}
                  variant={page === v ? "secondary" : "ghost"}
                  aria-current={page === v ? "page" : undefined}
                  onClick={() => navigate(v, run)}
                >
                  {label(v)}
                </Button>
              ))}
            </nav>
            <div className={line}>
              <Result value={active.Status} />
              <p className="text-sm">{active.Reason}</p>
            </div>
            {(!gate || gate.Run !== active.ID || gate.Status === "stale") && (
              <p role="status" className="text-sm">
                Historical evidence. Check the current gate before making a decision.
              </p>
            )}
            <Details v={active} page={page} />
          </>
        ) : (
          <p role="status">Open Run history to select available evidence.</p>
        )
      ) : (
        <>
          <nav className={line} aria-label="Verification pages">
            {["gates", "history"].map((v) => (
              <Button
                key={v}
                variant={history === (v === "history") ? "secondary" : "ghost"}
                aria-current={history === (v === "history") ? "page" : undefined}
                onClick={() => navigate(v)}
              >
                {v === "history" ? "Run history" : "Quality gates"}
              </Button>
            ))}
          </nav>
          {history ? (
            <ListTable
              label="Run history"
              scope="check_history"
              rows={runs}
              rowKey={(v) => v.ID}
              searchText={(v) => [v.Title, v.ID, v.Status, v.Reason].join(" ")}
              filters={[
                { label: "Run result", all: "All results", value: (v) => label(v.Status) },
                { label: "Run scope", all: "All scopes", value: subject },
              ]}
              columns={[
                {
                  title: "Scope",
                  cell: (v) => (
                    <div>
                      <strong>{v.Title}</strong>
                      <p>{subject(v)}</p>
                    </div>
                  ),
                },
                { title: "Finished", cell: (v) => when(v.Finished) },
                { title: "Result", cell: (v) => <Result value={v.Status} /> },
                {
                  title: "Evidence",
                  cell: (v) => (
                    <Button size="sm" variant="outline" onClick={() => navigate("summary", v.ID)}>
                      Details
                      <ChevronRight />
                    </Button>
                  ),
                },
              ]}
              empty="No verification runs recorded."
            />
          ) : (
            <>
              <Facts
                items={[
                  ["Active gates", gates.length],
                  ["Passed", count("passed")],
                  ["Warnings", count("warning")],
                  ["Needs attention", gates.length - count("passed") - count("warning")],
                ]}
              />
              <ListTable
                label="Quality gates"
                scope="quality"
                rows={gates}
                rowKey={(g) => g.Task + "/" + g.Feature}
                searchText={(g) => [g.Title, g.Reason, g.Status, subject(g)].join(" ")}
                filters={[
                  { label: "Gate status", all: "All statuses", value: (g) => label(g.Status) },
                  { label: "Gate scope", all: "All scopes", value: subject },
                ]}
                columns={[
                  {
                    title: "Work item",
                    cell: (g) => (
                      <div className="grid gap-1">
                        <strong className="font-medium">{g.Title}</strong>
                        <p className="text-xs text-muted-foreground">{subject(g)}</p>
                      </div>
                    ),
                  },
                  { title: "Quality gate", cell: (g) => <Result value={g.Status} /> },
                  {
                    title: "Decision",
                    cell: (g) => (
                      <div className="grid justify-items-start gap-1">
                        <span>{g.Reason}</span>
                        {g.Run && (
                          <Button
                            size="sm"
                            variant="link"
                            className="h-auto p-0"
                            onClick={() => navigate("summary", g.Run)}
                          >
                            View evidence
                            <ChevronRight />
                          </Button>
                        )}
                      </div>
                    ),
                  },
                  { title: "Action", cell: start },
                ]}
                empty="Save rules in Check profiles and create a repository draft to start verification."
              />
              <p className="text-xs text-muted-foreground">
                Checks run with the machine account’s access. Required failures block approval. A
                pass still requires review and verified merges.
              </p>
            </>
          )}
        </>
      )}
    </section>
  )
}

function Details({ v, page }: { v: CheckRun; page: string }) {
  const repos = v.Repositories || []
  const steps = repos.flatMap((r) =>
    (r.Steps || []).map((s, i) => ({ ...s, repo: r.Repository, base: r.Baseline?.[i] })),
  )
  const all = steps.concat(
    repos.flatMap((r) =>
      (r.Baseline || []).map((s) => ({ ...s, repo: r.Repository, base: undefined })),
    ),
  )
  const tests = steps.flatMap((s) =>
    (s.Tests.Cases || []).map((c, i) => ({
      ...c,
      step: s.Name,
      repo: s.repo,
      id: s.Log + "/" + i,
    })),
  )
  const sum = (
    key:
      | "Passed"
      | "Failed"
      | "NewFailures"
      | "Fixed"
      | "Added"
      | "Removed"
      | "ExistingFailures"
      | "Skipped",
  ) => steps.reduce((n, s) => n + s.Tests[key], 0)
  if (page === "summary" || page === "evidence")
    return (
      <>
        {page === "summary" ? (
          <Facts
            items={[
              ["Steps", steps.length],
              ["Tests passed", sum("Passed")],
              ["Tests failed", sum("Failed")],
              ["Duration", duration(Date.parse(v.Finished) - Date.parse(v.Started))],
            ]}
          />
        ) : (
          <div className="grid gap-2 rounded-lg border p-4 text-sm break-all">
            <strong>Recorded inputs</strong>
            <p>
              Runner · {v.Machine} / {v.Project}
            </p>
            <p>Run · {v.ID}</p>
            <p>Input fingerprint · {v.Binding}</p>
            <p>Environment · {v.Environment}</p>
          </div>
        )}
        <ListTable
          label={page === "summary" ? "Repository results" : "Repository evidence"}
          rows={repos}
          rowKey={(r) => r.Repository}
          searchText={(r) => [r.Repository, r.Tree, r.Base, r.Status].join(" ")}
          filters={[
            { label: "Repository status", all: "All statuses", value: (r) => label(r.Status) },
          ]}
          columns={[
            {
              title: "Repository",
              cell: (r) => (
                <div>
                  {r.Repository}
                  <p>Profile v{r.Revision}</p>
                </div>
              ),
            },
            { title: "Result", cell: (r) => <Result value={r.Status} /> },
            {
              title: page === "summary" ? "Decision" : "Revision evidence",
              cell: (r) =>
                page === "summary" ? (
                  r.Reason
                ) : (
                  <div className="grid gap-2 break-all font-mono text-xs">
                    <p>Base · {r.Base}</p>
                    <p>Tree · {r.Tree || "Unavailable"}</p>
                    <p>Inventory · {r.Fingerprint}</p>
                    <p>Reviewed heads · {r.Heads?.join(", ") || "None"}</p>
                  </div>
                ),
            },
          ]}
          empty="No repository evidence available."
        />
        {page === "evidence" && (
          <ListTable
            label="Draft revisions"
            rows={Object.entries(v.Revisions)}
            rowKey={(r) => r[0]}
            searchText={(r) => r.join(" ")}
            filters={[{ label: "Task", all: "All tasks", value: (r) => r[0] }]}
            columns={[
              { title: "Task", cell: (r) => r[0] },
              { title: "Revision", cell: (r) => <code className="break-all">{r[1]}</code> },
            ]}
          />
        )}
      </>
    )
  if (page === "tests")
    return (
      <>
        <Facts
          items={[
            ["New failures", sum("NewFailures")],
            ["Existing failures", sum("ExistingFailures")],
            ["Fixed", sum("Fixed")],
            ["Skipped", sum("Skipped")],
          ]}
        />
        <p className="text-sm">
          {sum("Added")} added · {sum("Removed")} removed. Counts cover reported cases. The list
          shows a sample with failures first.
        </p>
        <ListTable
          label="Test cases"
          rows={tests}
          rowKey={(c) => c.id}
          searchText={(c) => [c.Name, c.step, c.Change, c.repo].join(" ")}
          filters={[
            { label: "Test result", all: "All results", value: (c) => label(c.Status) },
            { label: "Change", all: "All changes", value: (c) => c.Change || "None" },
          ]}
          columns={[
            {
              title: "Test",
              cell: (c) => (
                <div>
                  {c.Name}
                  <p>
                    {c.repo} · {c.step}
                  </p>
                </div>
              ),
            },
            { title: "Result", cell: (c) => <Result value={c.Status} /> },
            { title: "Change", cell: (c) => c.Change || "—" },
            { title: "Duration", cell: (c) => duration(c.DurationMS) },
          ]}
          empty="No structured cases in this run. Check Steps for command outcomes."
        />
      </>
    )
  if (page === "review") {
    const rows = repos.flatMap((r) =>
      (r.Review?.Findings || []).map((f, i) => ({
        ...f,
        repo: r.Repository,
        id: r.Repository + "/" + i,
      })),
    )
    return (
      <>
        <ListTable
          label="Independent assessments"
          rows={repos.filter((r) => r.QA || r.Review)}
          rowKey={(r) => r.Repository}
          searchText={(r) => [r.Repository, r.QA?.Assessment, r.Review?.Summary].join(" ")}
          filters={[
            {
              label: "Verdict",
              all: "All verdicts",
              value: (r) => r.Review?.Verdict || "No review",
            },
          ]}
          columns={[
            { title: "Repository", cell: (r) => r.Repository },
            {
              title: "QA",
              cell: (r) =>
                r.QA ? (
                  <div>
                    <strong>{label(r.QA.Verdict)}</strong>
                    <p>{r.QA.Plan}</p>
                    <p>{r.QA.Assessment}</p>
                    {r.QA.Agent} v{r.QA.Revision} · {r.QA.Model}
                  </div>
                ) : (
                  "Unavailable"
                ),
            },
            {
              title: "Review",
              cell: (r) =>
                r.Review ? (
                  <div>
                    <strong>{label(r.Review.Verdict)}</strong>
                    <p>{r.Review.Summary}</p>
                    {r.Review.Agent} v{r.Review.Revision} · {r.Review.Model}
                  </div>
                ) : (
                  "Unavailable"
                ),
            },
          ]}
          empty="No independent assessment recorded."
        />
        <ListTable
          label="Review findings"
          rows={rows}
          rowKey={(f) => f.id}
          searchText={(f) =>
            [f.repo, f.Category, f.File, f.Description, f.Recommendation].join(" ")
          }
          filters={[{ label: "Severity", all: "All severities", value: (f) => label(f.Severity) }]}
          columns={[
            { title: "Severity", cell: (f) => label(f.Severity) + " · " + f.Status },
            { title: "Location", cell: (f) => f.repo + " · " + f.File + " #" + f.Line },
            { title: "Finding", cell: (f) => f.Category + " · " + f.Description },
            { title: "Recommendation", cell: (f) => f.Recommendation },
          ]}
          empty="No findings recorded."
        />
      </>
    )
  }
  const logs = page === "logs",
    coverage = page === "coverage"
  return (
    <>
      {logs && (
        <p className="text-sm break-all">
          Only on the Runner · verification/{v.ID}/. Each folder contains stdout and stderr. Raw
          output may contain sensitive data.
        </p>
      )}
      <ListTable
        label={logs ? "Runner logs" : coverage ? "Line coverage" : "Check steps"}
        rows={logs ? all : steps}
        rowKey={(s) => s.Log}
        searchText={(s) => [s.Name, s.repo, s.Directory, s.Log, s.Reason].join(" ")}
        filters={[
          { label: "Step result", all: "All results", value: (s) => label(s.Status) },
          { label: "Repository", all: "All repositories", value: (s) => s.repo },
        ]}
        columns={[
          {
            title: "Step",
            cell: (s) => (
              <div>
                <strong>{s.Name}</strong>
                <p>
                  {s.repo} · {s.Directory} · {s.Required ? "Required" : "Optional"}
                </p>
              </div>
            ),
          },
          ...(logs
            ? [
                { title: "Local folder", cell: (s: Step) => s.Log },
                { title: "Capture", cell: (s: Step) => (s.Truncated ? "Truncated" : "Bounded") },
              ]
            : coverage
              ? [
                  {
                    title: "Baseline",
                    cell: (s: Step & { base?: Step }) => percent(s.base?.Coverage),
                  },
                  { title: "Candidate", cell: (s: Step) => percent(s.Coverage) },
                  {
                    title: "Change",
                    cell: (s: Step & { base?: Step }) =>
                      s.Coverage != null && s.base?.Coverage != null
                        ? (s.Coverage - s.base.Coverage).toFixed(1) + " pp"
                        : "—",
                  },
                ]
              : [
                  {
                    title: "Result",
                    cell: (s: Step) => (
                      <div>
                        <Result value={s.Status} />
                        <p>{s.Reason}</p>
                      </div>
                    ),
                  },
                  { title: "Exit", cell: (s: Step) => (s.Exit < 0 ? "—" : s.Exit) },
                  {
                    title: "Duration",
                    cell: (s: Step & { base?: Step }) => (
                      <div>
                        {duration(s.DurationMS)}
                        {s.base && <p>Base · {duration(s.base.DurationMS)}</p>}
                      </div>
                    ),
                  },
                ]),
        ]}
        empty="No recorded steps."
      />
    </>
  )
}
