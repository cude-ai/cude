import { useEffect, useRef, useState } from "react"
import {
  ArrowLeft,
  ArrowUpRight,
  Clock3,
  Cpu,
  HardDrive,
  MemoryStick,
  RotateCw,
} from "lucide-react"
import { Button } from "./components/ui/button"
import { between, line, Tag } from "./common"
import { ListTable } from "./list-table"
import { sampleExecutions } from "./execution-samples"
import type { ProjectRow } from "./directory"
import type { Scenario } from "./types"

type Timing = {
  id: string
  startedAt: string
  endedAt: string | null
  outcome: string
  cleanup: string
}
type Attempt = Timing & {
  agent: string
  agentRevision: number
  engine: string
  model: string
  cpuMicros: number | null
  peakRSSBytes: number | null
  sessionBytes: number | null
}
export type Run = Timing & {
  runner: string
  project: string
  task?: string
  operation: string
  workspace: string
  repository?: string
  baseCommit?: string
  interruptionDetectedAt?: string
  workspaceBytes: number | null
  attempts: Attempt[]
}
export type ExecutionPage = { runs: Run[]; more: boolean; partial: boolean }
type Props = {
  row: ProjectRow
  run?: string
  before?: string
  request: <T>(path: string, data: unknown, signal?: AbortSignal) => Promise<T>
  state: Scenario
  select: (run?: string, before?: string) => void
}

const missing = "Unavailable"
const operations: Record<string, string> = {
  task: "Task run",
  askTask: "Conversation",
  planTasks: "Task suggestions",
  runChecks: "Repository verification",
  scanProfile: "Check discovery",
}
const statuses: Record<string, string> = {
  review: "In review",
  quota: "Quota reached",
  switched: "Switched model",
  "login-required": "Sign-in required",
  "timed-out": "Timed out",
  "needs-attention": "Check files",
  removed: "Removed",
}
const label = (s: string) =>
  Object.hasOwn(statuses, s) ? statuses[s] : s.charAt(0).toUpperCase() + s.slice(1)
const stamp = (time: string) => new Date(time).toISOString().slice(0, 19).replace("T", " ") + " UTC"
const clock = (time: string) => stamp(time).slice(11, 19)
function interval(x: Run) {
  if (!x.endedAt) return stamp(x.startedAt)
  if (stamp(x.startedAt).slice(0, 10) !== stamp(x.endedAt).slice(0, 10))
    return stamp(x.startedAt) + " – " + stamp(x.endedAt)
  return stamp(x.startedAt).slice(0, 19) + "–" + clock(x.endedAt) + " UTC"
}
function Outcome({ value }: { value: string }) {
  const tone =
    value === "succeeded"
      ? "success"
      : value === "failed"
        ? "destructive"
        : ["running", "review"].includes(value)
          ? "info"
          : [
                "blocked",
                "quota",
                "timed-out",
                "interrupted",
                "login-required",
                "needs-attention",
              ].includes(value)
            ? "warning"
            : "neutral"
  return <Tag v={tone}>{label(value)}</Tag>
}
function bytes(n: number | null) {
  if (n === null) return missing
  if (n < 1024) return n + " B"
  const unit = Math.min(4, Math.floor(Math.log(n) / Math.log(1024)))
  return Number((n / 1024 ** unit).toFixed(2)) + " " + ["B", "KiB", "MiB", "GiB", "TiB"][unit]
}
function elapsed(row: Timing) {
  if (!row.endedAt) return row.outcome === "running" ? "In progress" : missing
  const ms = Date.parse(row.endedAt) - Date.parse(row.startedAt)
  if (ms < 0) return missing
  if (ms < 1000) return ms + " ms"
  const seconds = Math.floor(ms / 1000)
  return (seconds >= 60 ? Math.floor(seconds / 60) + "m " : "") + (seconds % 60) + "s"
}
function cpu(n: number | null) {
  if (n === null) return missing
  if (n < 1000) return n + " μs"
  if (n < 1000000) return Number((n / 1000).toFixed(1)) + " ms"
  return Number((n / 1000000).toFixed(2)) + " s"
}
// A missing invocation invalidates its aggregate. Never sum memory peaks.
function measured(run: Run, key: "cpuMicros" | "peakRSSBytes") {
  if (!run.attempts.length) return null
  let result = 0
  for (const attempt of run.attempts) {
    const value = attempt[key]
    if (value === null) return null
    result = key === "cpuMicros" ? result + value : Math.max(result, value)
  }
  return result
}
const shortId = (x: Run) => x.id.slice(-8)
const subtle = "text-xs text-muted-foreground"
const title = (x: Run, row: ProjectRow) => {
  const task = row.active && x.task ? row.host.State.Tasks?.find((t) => t.ID === x.task) : undefined
  return task?.Title || (x.task ? "Task " + x.task : operations[x.operation])
}
function ExecutionTable({
  rows,
  row,
  open,
}: {
  rows: Run[]
  row: ProjectRow
  open: (id: string) => void
}) {
  return (
    <ListTable
      label="Executions"
      scope="executions"
      rows={rows}
      rowKey={(x) => x.id}
      searchText={(x) =>
        [
          title(x, row),
          x.id,
          x.task,
          x.repository,
          x.baseCommit,
          operations[x.operation],
          x.cleanup,
          ...x.attempts.flatMap((a) => [a.agent, a.model, a.engine, a.outcome]),
        ].join(" ")
      }
      filters={[
        { label: "Execution outcome", all: "All outcomes", value: (x) => label(x.outcome) },
        { label: "Workspace type", all: "All workspaces", value: (x) => label(x.workspace) },
      ]}
      empty="No executions on this page. Run a task, ask an agent or request task suggestions to create a record."
      columns={[
        {
          title: "Execution",
          cell: (x) => (
            <div className="grid gap-1">
              <button
                className="inline-flex max-w-full items-center gap-1.5 text-left font-semibold underline-offset-4 hover:underline"
                onClick={() => open(x.id)}
                aria-label={"Open " + title(x, row) + " · " + shortId(x)}
              >
                {title(x, row)}{" "}
                <ArrowUpRight aria-hidden="true" className="size-3.5 text-muted-foreground" />
              </button>
              <span className={subtle}>
                {x.task ? operations[x.operation] + " · " : ""}
                {stamp(x.startedAt).slice(0, 16)} UTC
              </span>
            </div>
          ),
        },
        { title: "Outcome", cell: (x) => <Outcome value={x.outcome} /> },
        {
          title: "Workspace",
          cell: (x) => (
            <div className="grid justify-items-start gap-1">
              {label(x.workspace)}
              {x.cleanup === "needs-attention" ? (
                <Outcome value={x.cleanup} />
              ) : (
                <span className={subtle}>{label(x.cleanup)}</span>
              )}
            </div>
          ),
        },
        { title: "Attempts", cell: (x) => x.attempts.length },
        { title: "Elapsed", cell: elapsed },
        { title: "CPU time", cell: (x) => cpu(measured(x, "cpuMicros")) },
        { title: "Peak memory", cell: (x) => bytes(measured(x, "peakRSSBytes")) },
      ]}
    />
  )
}

function ExecutionDetail({ x, row }: { x: Run; row: ProjectRow }) {
  const measures = [
    { name: "Elapsed", value: elapsed(x), Icon: Clock3 },
    { name: "CPU time", value: cpu(measured(x, "cpuMicros")), Icon: Cpu },
    { name: "Peak memory", value: bytes(measured(x, "peakRSSBytes")), Icon: MemoryStick },
    { name: "Workspace files", value: bytes(x.workspaceBytes), Icon: HardDrive },
  ]
  return (
    <>
      <div className="grid gap-2">
        <div className={line}>
          <h2>{title(x, row)}</h2>
          <Outcome value={x.outcome} />
        </div>
        <p className="text-sm">
          {x.task && operations[x.operation] + " #" + x.task + " · "}{" "}
          <span className="inline-block">{interval(x)}</span>
        </p>
        {x.cleanup === "needs-attention" && (
          <div
            role="status"
            className="rounded-md border bg-warning p-3 text-sm text-warning-foreground"
          >
            {x.interruptionDetectedAt &&
              "Interruption detected " + stamp(x.interruptionDetectedAt) + ". "}
            Check active processes and remaining workspace files on the Runner before retrying. No
            automatic retry is scheduled.
          </div>
        )}
      </div>
      <dl
        aria-label="Run measurements"
        className="grid grid-cols-2 gap-4 rounded-lg border p-4 @2xl:grid-cols-4"
      >
        {measures.map(({ name, value, Icon }) => (
          <div className="grid min-w-0 content-start gap-1" key={name}>
            <dt className="flex items-center gap-1.5 text-xs text-muted-foreground">
              <Icon className="size-4" aria-hidden="true" />
              {name}
            </dt>
            <dd className="text-lg font-semibold tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
      <div className="grid min-w-0 gap-3">
        <h2>Model attempts</h2>
        <ListTable
          label="Model attempts"
          scope="attempts"
          rows={x.attempts}
          rowKey={(a) => a.id}
          searchText={(a) => [a.id, a.engine, a.model, a.agent, a.cleanup].join(" ")}
          filters={[
            { label: "Attempt outcome", all: "All outcomes", value: (a) => label(a.outcome) },
            { label: "Model CLI", all: "All CLIs", value: (a) => label(a.engine) },
          ]}
          empty="No model attempt was recorded for this run."
          columns={[
            {
              title: "Agent and model",
              cell: (a) => (
                <div className="grid gap-1">
                  <strong>
                    {a.agent || "Unspecified agent"}
                    {a.agentRevision ? " · v" + a.agentRevision : ""}
                  </strong>
                  <span className={subtle}>
                    {label(a.engine)} · {a.model}
                  </span>
                </div>
              ),
            },
            { title: "Outcome", cell: (a) => <Outcome value={a.outcome} /> },
            {
              title: "Time (UTC)",
              cell: (a) => (
                <div className="grid gap-1 tabular-nums">
                  <span title={stamp(a.startedAt)}>{clock(a.startedAt)}</span>
                  <span className={subtle} title={a.endedAt ? stamp(a.endedAt) : undefined}>
                    {elapsed(a)}
                  </span>
                </div>
              ),
            },
            { title: "CPU time", cell: (a) => cpu(a.cpuMicros) },
            { title: "Peak memory", cell: (a) => bytes(a.peakRSSBytes) },
            {
              title: "Session files",
              cell: (a) => (
                <div className="grid gap-1">
                  {bytes(a.sessionBytes)}
                  <span className={subtle}>{label(a.cleanup)}</span>
                </div>
              ),
            },
          ]}
        />
        <p className="text-sm">
          CPU time is the sum across model calls. Peak memory is the highest value for a single
          call. Both exclude sign-in checks. File sizes are measured just before cleanup.
        </p>
      </div>
      <div className="grid min-w-0 gap-2 border-t pt-4 text-sm">
        <div className={line}>
          <h2>{label(x.workspace)} workspace</h2>
          <Tag v={x.cleanup === "needs-attention" ? "warning" : "neutral"}>{label(x.cleanup)}</Tag>
        </div>
        {x.repository && (
          <p>
            Repository {x.repository} · Base commit <code>{x.baseCommit}</code>
          </p>
        )}
        <p>
          Run ID <code>{x.id}</code>
        </p>
      </div>
    </>
  )
}

export function Executions({ row, run, before, request, state, select }: Props) {
  const machine = row.host.State.ID
  const project = row.project.ID
  const heading = useRef<HTMLHeadingElement>(null)
  const [data, setData] = useState<ExecutionPage>()
  const [error, setError] = useState("")
  const [reload, retry] = useState(0)
  const [loading, setLoading] = useState(true)
  const running = data?.runs.some((x) => x.outcome === "running")
  const invalid = [run, before].some((v) => v !== undefined && !/^[0-9]{19}-[0-9a-f]{24}$/.test(v))
  const unavailable =
    state === "stale"
      ? "Refresh the workspace to read execution history."
      : !row.host.Online
        ? "The Runner is offline. Reconnect it to read execution history."
        : !row.host.State.ShareExecutions
          ? "Execution history is local. The machine owner can enable access for workspace members by starting an updated Runner with --share-executions."
          : invalid
            ? "Invalid execution link. Return to the latest executions."
            : ""
  useEffect(() => {
    if (!running || unavailable || loading || __PREVIEW__) return
    const handle = window.setTimeout(() => retry((i) => i + 1), 5000)
    return () => window.clearTimeout(handle)
  }, [loading, unavailable, running])
  useEffect(() => {
    heading.current?.focus({ preventScroll: true })
  }, [])
  useEffect(() => {
    if (unavailable) {
      setData(undefined)
      return
    }
    const controller = new AbortController()
    setLoading(true)
    setError("")
    const source = __PREVIEW__
      ? Promise.resolve(sampleExecutions(state, machine, project, run, before))
      : request<ExecutionPage>(
          "executions",
          {
            Machine: machine,
            Project: project,
            Run: run,
            Before: run ? undefined : before,
          },
          controller.signal,
        )
    source
      .then((p) => {
        if (controller.signal.aborted) return
        if (
          p.runs.some((x) => x.runner !== machine || x.project !== project || (run && x.id !== run))
        )
          throw Error()
        setData(p)
      })
      .catch((e) => {
        if (controller.signal.aborted) return
        setData(undefined)
        setError(
          e.message === "denied"
            ? "Workspace access changed. Sign in again."
            : "Could not read the execution history. Check the Runner connection and refresh.",
        )
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    return () => {
      controller.abort()
    }
  }, [machine, project, run, before, request, state, unavailable, reload])
  return (
    <section className="grid min-w-0 gap-5" aria-busy={!unavailable && loading}>
      <header className={between}>
        <div className="grid gap-1">
          <h1 className="focus-visible:outline-none!" tabIndex={-1} ref={heading}>
            {run ? "Execution details" : "Executions"}
          </h1>
          <p className="text-sm">
            {row.project.Name} · {row.host.State.Name}
          </p>
        </div>
        <div className={line}>
          {(run || before) && (
            <Button
              variant="outline"
              onClick={() => select(undefined, run && !invalid ? before : undefined)}
            >
              <ArrowLeft aria-hidden="true" />
              {run ? "Executions" : "Latest"}
            </Button>
          )}
          {!unavailable && (
            <Button variant="outline" disabled={loading} onClick={() => retry((i) => i + 1)}>
              <RotateCw aria-hidden="true" />
              Refresh
            </Button>
          )}
        </div>
      </header>
      {unavailable ? (
        <p role="status">{unavailable}</p>
      ) : error ? (
        <p role="alert">{error}</p>
      ) : (
        <>
          {loading && !data && <p role="status">Reading execution history from the Runner…</p>}
          {running && (
            <p role="status" className="text-sm">
              Refreshing while a run is in progress. Measurements appear when each model call ends.
            </p>
          )}
          {data?.partial && (
            <p role="status">
              Some records could not be verified and were skipped. Inspect the Runner history
              locally.
            </p>
          )}
          {data &&
            (run ? (
              data.runs[0] ? (
                <ExecutionDetail x={data.runs[0]} row={row} />
              ) : (
                <p role="status">This execution is no longer available for this project.</p>
              )
            ) : (
              <>
                <ExecutionTable rows={data.runs} row={row} open={(id) => select(id, before)} />
                <div className={between}>
                  <p className="max-w-prose text-sm">
                    Newest first. Search and filters apply to this page. Open a run to inspect model
                    attempts, resource usage and cleanup.
                  </p>
                  {data.more && (
                    <Button
                      variant="outline"
                      onClick={() => select(undefined, data.runs.at(-1)?.id)}
                    >
                      Older executions
                    </Button>
                  )}
                </div>
              </>
            ))}
        </>
      )}
    </section>
  )
}
