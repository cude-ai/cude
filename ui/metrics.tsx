import { useState, useEffect } from "react"
import { RotateCw } from "lucide-react"
import { Button } from "./components/ui/button"
import { ListTable } from "./list-table"
import { between } from "./common"
import type { ProjectRow } from "./directory"
import type { Scenario } from "./types"

type WindowSummary = {
  WorkItems?: Record<string, { Total: number; Completed: number; Discovered: number }>
  First: number
  Last: number
  From: string
  To: string
  Reviews: number
  Merges: number
  TimedMerges: number
  Runs: number
  ReviewSeconds: number | null
  MergeSeconds: number | null
  Utilization: number | null
  Reopened: number | null
  Failed: number | null
}
type Props = {
  row: ProjectRow
  request: <T>(path: string, data: unknown) => Promise<T>
  state: Scenario
}
type Measure = { name: string; area: string; value: string | null; detail: string }
const duration = (s: number | null) =>
  s === null
    ? null
    : s < 60
      ? Math.round(s) + " sec"
      : s < 3600
        ? Math.floor(s / 60) + " min"
        : Math.floor(s / 3600) + " h " + Math.floor((s % 3600) / 60) + " min"
function measures(m: WindowSummary): Measure[] {
  const scoped = m.First !== m.Last
  return [
    ...Object.entries(m.WorkItems || {}).map(([kind, c]) => ({
      name: kind === "technical-debt" ? "Technical debt" : kind[0].toUpperCase() + kind.slice(1),
      area: "Work items",
      value: String(c.Total - c.Completed) + " open",
      detail:
        c.Completed +
        " completed of " +
        c.Total +
        (c.Discovered ? " · " + c.Discovered + " from review" : ""),
    })),
    {
      name: "Review wait",
      area: "Review",
      value: duration(m.ReviewSeconds),
      detail: m.Reviews
        ? "Average across " + m.Reviews + " completed reviews"
        : "No review with both timestamps",
    },
    {
      name: "Time to verified merge",
      area: "Merge",
      value: duration(m.MergeSeconds),
      detail: m.TimedMerges
        ? "Average from linking to verification across " + m.TimedMerges + " requests"
        : "No requests with both timestamps",
    },
    {
      name: "Verified merges",
      area: "Merge",
      value: scoped ? String(m.Merges) : null,
      detail: "One count per repository and request",
    },
    {
      name: "Failed checks",
      area: "Quality",
      value: m.Failed?.toString() ?? null,
      detail: "Failed local revisions and failed verification runs",
    },
    {
      name: "Reopened work",
      area: "Review",
      value: m.Reopened?.toString() ?? null,
      detail: "Changes requested or previous results invalidated",
    },
    {
      name: "Runner utilization",
      area: "Capacity",
      value: m.Utilization === null ? null : m.Utilization.toFixed(1) + "%",
      detail:
        m.Utilization === null
          ? "No complete timing data"
          : "Project share of one Runner slot across " + m.Runs + " runs",
    },
  ]
}
const example: WindowSummary = {
  First: 13,
  Last: 42,
  From: "2026-12-16T08:00:00Z",
  To: "2026-12-17T08:00:00Z",
  Reviews: 6,
  Merges: 3,
  TimedMerges: 2,
  Runs: 9,
  ReviewSeconds: 1680,
  MergeSeconds: 8100,
  Utilization: 34.2,
  Reopened: 1,
  Failed: 0,
}
const stamp = (time: string) => new Date(time).toISOString().slice(0, 16).replace("T", " ")
export function Metrics({ row, request, state }: Props) {
  const ref = row.host.Records?.[row.project.ID]
  const [data, setData] = useState<WindowSummary>()
  const [error, problem] = useState("")
  const [loading, busy] = useState(false)
  const [reload, retry] = useState(0)
  const machine = row.host.State.ID
  const project = row.project.ID
  useEffect(() => {
    if (!ref || state === "stale") return
    let active = true
    busy(true)
    problem("")
    const result = __PREVIEW__
      ? Promise.resolve(
          state === "empty"
            ? {
                ...example,
                First: 42,
                From: example.To,
                ReviewSeconds: null,
                MergeSeconds: null,
                Reviews: 0,
                TimedMerges: 0,
                Runs: 0,
                Utilization: null,
                Reopened: null,
                Failed: null,
              }
            : example,
        )
      : request<WindowSummary>("metrics", { Machine: machine, Project: project, ID: ref.ID })
    result
      .then((report) => {
        if (active) setData(report)
      })
      .catch((e) => {
        if (active)
          problem(
            e.message === "denied"
              ? "Sign in again to view metrics."
              : "Could not read the saved revisions. Try again.",
          )
      })
      .finally(() => {
        if (active) busy(false)
      })
    return () => {
      active = false
    }
  }, [ref?.ID, ref?.Revision, machine, project, request, reload, state])
  return (
    <section className="grid min-w-0 gap-5" aria-busy={loading}>
      <header className={between}>
        <div className="grid gap-1">
          <h1>Development metrics</h1>
          <p className="text-sm">
            {row.project.Name} · {row.host.State.Name}
          </p>
        </div>
        <Button
          variant="outline"
          disabled={!ref || loading || state === "stale"}
          onClick={() => retry((i) => i + 1)}
        >
          <RotateCw aria-hidden="true" />
          Refresh
        </Button>
      </header>
      {!ref ? (
        <p role="status">No Hub record yet. Connect an updated Runner to import the project.</p>
      ) : state === "stale" ? (
        <p role="status">Refresh the workspace to read the latest metrics.</p>
      ) : error ? (
        <p role="alert">{error}</p>
      ) : (
        <>
          {loading && <p role="status">Reading saved revisions…</p>}
          {data && (
            <>
              <div className="grid gap-1 text-sm">
                {data.Last === data.First ? (
                  <p role="status">
                    One revision saved. A second revision is needed to measure changes.
                  </p>
                ) : (
                  <>
                    <strong>
                      Revisions {data.First}–{data.Last}
                    </strong>
                    <p>
                      {stamp(data.From)} to {stamp(data.To)} UTC
                    </p>
                  </>
                )}
              </div>
              <ListTable
                label="Project metrics"
                scope="metrics"
                rows={measures(data)}
                rowKey={(m) => m.name}
                searchText={(m) => [m.name, m.detail, m.area].join(" ")}
                filters={[
                  { label: "Metric area", all: "All areas", value: (m) => m.area },
                  {
                    label: "Data coverage",
                    all: "All results",
                    value: (m) => (m.value === null ? "Unavailable" : "Measured"),
                  },
                ]}
                empty="No metrics in this selection."
                columns={[
                  { title: "Metric", cell: (m) => <strong>{m.name}</strong> },
                  {
                    title: "Result",
                    cell: (m) =>
                      m.value === null ? (
                        <span className="text-muted-foreground">Unavailable</span>
                      ) : (
                        <span className="font-medium tabular-nums">{m.value}</span>
                      ),
                  },
                  { title: "Calculation", cell: (m) => m.detail },
                ]}
              />
              <p className="text-sm text-muted-foreground">
                Based on up to 30 saved revisions. Durations include only intervals observed from
                start to finish.
              </p>
            </>
          )}
        </>
      )}
    </section>
  )
}
