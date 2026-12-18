import { useState, useEffect, useRef } from "react"
import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  CheckCircle2,
  Clock3,
  Layers3,
  Pause,
  Play,
  Server,
  TriangleAlert,
} from "lucide-react"
import { FeatureLayout, SectionNavigation } from "./feature-layout"
import { ListTable } from "./list-table"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { Tag, between, line } from "./common"
import { SchedulingSettings, type Policy } from "./scheduling-settings"
import type { Machine, AgentCatalog } from "./types"
const labels = {
  overview: "Overview",
  queue: "Queue",
  running: "Running",
  blocked: "Blocked",
  history: "History",
  capacity: "Capacity",
  connections: "AI connections",
  notifications: "Notifications",
  settings: "Scheduling settings",
}
export type JobPage = keyof typeof labels
export const jobPage = (p: string | null): JobPage =>
  p && Object.hasOwn(labels, p) ? (p as JobPage) : "overview"
const kinds: Record<string, string> = {
  task: "Development",
  askTask: "Conversation",
  runChecks: "Quality gate",
  scanProfile: "Discovery",
  planTasks: "Planning",
}
type Attempt = {
  Fault?: string
  Profile?: string
  RetryUntil?: string
  ReportedDelay?: boolean
  Name: string
  Runner: string
  Models: string[] | null
  Agents: string[] | null
  Start: string
  End: string
  Result: string
  Execution: string
}
type Job = {
  ID: string
  Title: string
  Kind: string
  Priority: string
  Status: string
  Reason: string
  ProjectName: string
  Project: string
  Version: number
  ProviderRecoveries?: number
  Reworks?: number
  ReworkLimit?: number
  PlanVersion: number
  Created: string
  Updated: string
  Attempts: Attempt[] | null
  Dependencies: string[] | null
  Task: string
}
type Capacity = {
  ID: string
  Name: string
  Slots: number
  Used: number
  Online: boolean
  Drain: boolean
  Groups: string[] | null
  Projects: string[] | null
  Capabilities: string[] | null
  Auth: Record<string, { Value: string }> | null
  LastSeen: string
}
type Notice = {
  ID: string
  Job: string
  Read: boolean
  Title: string
  Reason: string
  Kind: string
  At: string
}
type Pool = {
  ID: string
  Provider: string
  Limit: number
  Active: number
  LastSuccess: string
  Cooldown: string
}
type View = {
  Jobs: Job[]
  Capacity: Capacity[]
  Pools: Pool[]
  Notices: Notice[]
  Paused: boolean
  Muted: string[] | null
  Policy?: Policy
  Version: number
}
type Props = {
  panel: JobPage
  selected?: string
  admin: boolean
  machines: Machine[]
  catalog: AgentCatalog
  request: <T>(path: string, data: unknown, signal?: AbortSignal) => Promise<T>
  navigate: (panel: JobPage, detail?: string) => void
}
const time = (s: string) =>
  !s || s.startsWith("0001")
    ? "—"
    : new Date(s).toLocaleString("en-GB", {
        day: "numeric",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
      })
const title = (s: string) => s[0].toUpperCase() + s.slice(1)
const live = (j: Job) => ["running", "stopping"].includes(j.Status)
const ended = (j: Job) => ["canceled", "completed", "failed", "stale"].includes(j.Status)
const blocked = (j: Job) =>
  ["held", "failed", "stale"].includes(j.Status) ||
  (j.Status === "waiting" && !j.Reason.startsWith("Waiting for approved"))
function Badge({ status: s }: { status: string }) {
  return (
    <Tag
      v={
        s === "completed"
          ? "success"
          : s === "failed"
            ? "destructive"
            : s === "running"
              ? "info"
              : ["held", "waiting", "stale", "stopping"].includes(s)
                ? "warning"
                : "neutral"
      }
    >
      {title(s)}
    </Tag>
  )
}
function demo(): View {
  const ago = (m: number) => new Date(Date.now() - m * 60000).toISOString()
  const capacity = ["build-berlin", "workstation-02", "qa-linux"].map((Name, i) => ({
    Name,
    ID: "runner-" + i,
    Online: true,
    Slots: [6, 4, 2][i],
    Used: [2, 1, 1][i],
    Capabilities: ["git", "node", "go"],
    Groups: ["general"],
    Projects: null,
    Drain: false,
    Auth: { codex: { Value: "ok" } },
    LastSeen: ago(0),
  }))
  const jobs = [
    ["Validate cart totals", "Storefront", "runChecks", "running", "P1", "0", "qa-agent", "codex"],
    ["Add product filters", "Storefront", "task", "running", "P1", "1", "developer", "claude"],
    ["Prepare search index", "Catalog", "task", "queued", "P2"],
    ["Review API schema", "Inventory", "task", "waiting", "P2"],
    ["Update stock levels", "Inventory", "task", "running", "P2", "0", "developer", "codex"],
    [
      "Inspect checkout tests",
      "Storefront",
      "scanProfile",
      "running",
      "P2",
      "2",
      "qa-agent",
      "gemini",
    ],
    ["Write import guide", "Catalog", "task", "held", "P3"],
    [
      "Plan saved searches",
      "Catalog",
      "planTasks",
      "completed",
      "P2",
      "0",
      "product-owner",
      "claude",
    ],
    ["Check inventory limits", "Inventory", "runChecks", "failed", "P1", "2", "qa-agent", "gemini"],
    ["Prepare test data", "Inventory", "task", "completed", "P2", "1", "developer", "codex"],
  ].map(([Title, ProjectName, Kind, Status, Priority, index, agent, model], i) => {
    const runner = capacity[Number(index)]
    return {
      ID: "job-" + (921 - i),
      Title,
      ProjectName,
      Project: ProjectName,
      Kind,
      Status,
      Priority,
      Version: 1,
      Task: "task-" + i,
      PlanVersion: 3,
      Reason: runner
        ? Status === "running"
          ? "Assigned to " + runner.Name
          : Status === "failed"
            ? "Quality gate requires attention"
            : "Results recorded"
        : Status === "waiting"
          ? "Waiting for approved prerequisites"
          : Status === "held"
            ? "Select repository files on the task"
            : "Ready for assignment",
      Dependencies: Status === "waiting" ? ["task-4"] : [],
      Created: ago(i * 3 + 2),
      Updated: ago(i * 2),
      Attempts: runner
        ? [
            {
              Runner: runner.ID,
              Name: runner.Name,
              Models: [model],
              Agents: [agent],
              Start: ago(i * 3 + 1),
              End: Status === "running" ? "" : ago(i * 2),
              Result: Status,
              Execution: "example-" + i,
            },
          ]
        : [],
    }
  })
  return {
    Jobs: jobs,
    Capacity: capacity,
    Pools: ["codex", "claude", "gemini"].map((Provider, i) => ({
      ID: ["Engineering", "Development", "Testing"][i],
      Provider,
      Active: [2, 1, 1][i],
      Limit: 4,
      LastSuccess: ago(i * 12 + 4),
      Cooldown: "",
    })),
    Notices: jobs.filter(blocked).map((j) => ({
      ID: j.ID,
      Job: j.ID,
      Kind: "blocked",
      Title: j.Title,
      Reason: j.Reason,
      Read: false,
      At: j.Updated,
    })),
    Paused: false,
    Muted: [],
    Version: 1,
    Policy: {
      Version: 1,
      Paused: false,
      Minutes: { task: 60, askTask: 10, runChecks: 60, scanProfile: 15, planTasks: 30 },
      Days: { jobs: 180, attempts: 90, failed: 7, cache: 30, logs: 14 },
      Agents: {},
      Connections: {},
      Projects: {},
      Runners: {},
    },
  }
}
export function Jobs({ panel, selected, admin, machines, catalog, request, navigate }: Props) {
  const [view, setView] = useState<View | undefined>(() => (__PREVIEW__ ? demo() : undefined))
  const [error, setError] = useState("")
  const [busy, saving] = useState(false)
  const seq = useRef(0)
  useEffect(() => {
    if (__PREVIEW__ || busy) return
    const controller = new AbortController()
    const refresh = async () => {
      const id = ++seq.current
      try {
        const data = await request<View>("jobs", {}, controller.signal)
        if (id === seq.current) {
          setView(data)
          setError("")
        }
      } catch (e) {
        if (id === seq.current && !controller.signal.aborted) setError((e as Error).message)
      }
    }
    refresh()
    const timer = setInterval(refresh, 4000)
    return () => {
      clearInterval(timer)
      controller.abort()
      seq.current++
    }
  }, [panel, selected, busy])
  async function send(
    Op: string,
    ID = "",
    Version = view?.Version,
    extra: Record<string, unknown> = {},
  ) {
    if (!view || busy) return
    setError("")
    if (__PREVIEW__) {
      const data = structuredClone(view),
        job = data.Jobs.find((j) => j.ID === ID),
        runner = data.Capacity.find((r) => r.ID === ID)
      if (Op === "policy") data.Policy = extra.Policy as Policy
      if (Op === "pause" || Op === "resume") data.Paused = Op === "pause"
      if (runner) runner.Drain = Op === "drain"
      if (job) {
        if (Op === "priority") job.Priority = String(extra.Priority)
        if (["start", "retry", "cancel"].includes(Op))
          job.Status = Op === "cancel" ? "canceled" : "queued"
      }
      if (Op === "mute") data.Muted = extra.Muted as string[]
      if (["read", "readAll", "unread"].includes(Op))
        data.Notices.forEach((n) => {
          if (n.ID === ID || Op === "readAll") n.Read = Op !== "unread"
        })
      setView(data)
      return
    }
    saving(true)
    try {
      setView(await request<View>("jobs", { Op, ID, Version, ...extra }))
    } catch (e) {
      setError((e as Error).message)
    } finally {
      saving(false)
    }
  }
  const jobs = view?.Jobs || [],
    capacity = view?.Capacity || []
  const active = jobs.filter(live),
    queue = jobs.filter((j) => ["queued", "waiting"].includes(j.Status)),
    attention = jobs.filter(blocked)
  const open = capacity.reduce(
    (v, r) => v + (r.Online && !r.Drain ? Math.max(0, r.Slots - r.Used) : 0),
    0,
  )
  const unread = view?.Notices.filter((n) => !n.Read).length
  const current = selected ? jobs.find((j) => j.ID === selected) : undefined
  const rows =
    panel === "running"
      ? active
      : panel === "blocked"
        ? attention
        : panel === "history"
          ? jobs.filter(ended)
          : panel === "queue"
            ? queue
            : jobs.filter((j) => !ended(j))
  const counts: Partial<Record<JobPage, number>> = {
    running: active.length,
    queue: queue.length,
    blocked: attention.length,
    notifications: unread,
  }
  const items = (Object.keys(labels) as JobPage[])
    .filter((k) => admin || k !== "settings")
    .map((id) => ({ id, label: labels[id], count: counts[id] }))
  const detail = (j: Job) => navigate(panel, j.ID)
  const descriptions: Record<JobPage, string> = {
    overview: "Track development work across projects and Runners.",
    queue: "Ready jobs and work waiting for prerequisites or capacity.",
    running: "Active sessions and jobs waiting to stop.",
    history: "Completed, failed, canceled and superseded jobs.",
    blocked: "Work that needs attention before it can continue.",
    capacity: "Drain a Runner to finish its current work without taking new jobs.",
    connections: "Session limits apply across all Runners sharing a subscription.",
    notifications: "Review decisions, blocked jobs and Runner availability.",
    settings: "Set placement, shared limits and project defaults for new work.",
  }
  const cards = [
    ["running", "Running", active.length, Activity],
    ["queue", "Queued", queue.length, Layers3],
    ["blocked", "Blocked", attention.length, TriangleAlert],
    ["capacity", "Free slots", open, Server],
  ] as const
  return (
    <FeatureLayout
      id="jobs-content"
      label="Job pages"
      navigation={
        <SectionNavigation
          label="Job pages"
          controls="jobs-content"
          items={items}
          current={panel}
          select={(k) => navigate(k)}
        />
      }
    >
      {error && <p role="alert">{error}</p>}
      {!view ? (
        !error && <p role="status">Loading jobs…</p>
      ) : selected ? (
        <section className="grid min-w-0 gap-5">
          <div>
            <Button variant="ghost" onClick={() => navigate(panel)}>
              <ArrowLeft /> {labels[panel]}
            </Button>
          </div>
          {!current ? (
            <h1>Job unavailable</h1>
          ) : (
            <>
              <header className={between}>
                <div className="grid gap-2">
                  <div className={line}>
                    <h1>{current.Title}</h1>
                    <Badge status={current.Status} />
                  </div>
                  <p>{current.Reason}</p>
                </div>
                <div className={line}>
                  {!live(current) && !ended(current) && (
                    <NativeSelect
                      aria-label="Job priority"
                      value={current.Priority}
                      disabled={busy}
                      onChange={(e) =>
                        send("priority", current.ID, current.Version, { Priority: e.target.value })
                      }
                    >
                      {["P1", "P2", "P3"].map((p) => (
                        <option key={p}>{p}</option>
                      ))}
                    </NativeSelect>
                  )}
                  {current.Reason === "Manual start" && current.Status === "held" && (
                    <Button
                      disabled={busy}
                      onClick={() => send("start", current.ID, current.Version)}
                    >
                      Start job
                    </Button>
                  )}
                  {["failed", "canceled"].includes(current.Status) && (
                    <Button
                      disabled={busy}
                      onClick={() => send("retry", current.ID, current.Version)}
                    >
                      Retry job
                    </Button>
                  )}
                  {!ended(current) && current.Status !== "stopping" && (
                    <Button
                      variant="outline"
                      disabled={busy}
                      onClick={() => send("cancel", current.ID, current.Version)}
                    >
                      Cancel job
                    </Button>
                  )}
                </div>
              </header>
              <dl className="grid gap-5 rounded-lg border p-5 sm:grid-cols-2 xl:grid-cols-3">
                {[
                  ["Project", current.ProjectName],
                  ["Operation", kinds[current.Kind]],
                  ["Priority", current.Priority],
                  ["Created", time(current.Created)],
                  ["Plan revision", current.PlanVersion || "—"],
                  ["Provider recoveries", String(current.ProviderRecoveries || 0)],
                  ...(current.Kind === "task"
                    ? [
                        [
                          "Automatic revisions",
                          (current.Reworks || 0) + " of " + (current.ReworkLimit || 0),
                        ],
                      ]
                    : []),
                  ["Job ID", current.ID],
                  ["Prerequisites", current.Dependencies?.join(", ") || "None"],
                ].map(([key, v]) => (
                  <div key={key} className="min-w-0">
                    <dt className="text-sm text-muted-foreground">{key}</dt>
                    <dd className="mt-1 break-all font-medium">{v}</dd>
                  </div>
                ))}
              </dl>
              <h2>Attempts</h2>
              <ListTable<Attempt>
                label="Job attempts"
                rows={current.Attempts || []}
                rowKey={(a) => a.Start + a.Runner}
                searchText={(a) => [a.Name, a.Models, a.Agents, a.Execution].join(" ")}
                filters={[{ label: "Result", all: "All results", value: (a) => a.Result }]}
                columns={[
                  { title: "Runner", cell: (a) => a.Name },
                  { title: "Agents", cell: (a) => a.Agents?.join(", ") || "—" },
                  { title: "Models", cell: (a) => a.Models?.join(", ") || "—" },
                  { title: "Started", cell: (a) => time(a.Start) },
                  { title: "Finished", cell: (a) => time(a.End) },
                  {
                    title: "Result",
                    cell: (a) => (
                      <div className="grid gap-1">
                        <Badge status={a.Result} />
                        {a.Fault && (
                          <span className="text-xs">
                            {a.Profile} · {a.Fault.replaceAll("-", " ")}{" "}
                            {a.RetryUntil && (
                              <span className="block">
                                {a.ReportedDelay ? "Provider retry" : "Local retry"} ·{" "}
                                {time(a.RetryUntil)}
                              </span>
                            )}
                          </span>
                        )}
                      </div>
                    ),
                  },
                  {
                    title: "Local execution",
                    cell: (a) => (
                      <span className="break-all font-mono text-xs">{a.Execution || "—"}</span>
                    ),
                  },
                ]}
                empty="No attempts recorded yet."
              />
            </>
          )}
        </section>
      ) : (
        <>
          <header className={between}>
            <div className="grid gap-1">
              <div className={line}>
                <h1>{panel === "overview" ? "Jobs overview" : labels[panel]}</h1>
                {panel === "overview" && (
                  <Tag v={view.Paused ? "warning" : "success"}>
                    {view.Paused ? "Paused" : "Scheduling active"}
                  </Tag>
                )}
              </div>
              <p className="text-sm text-muted-foreground">{descriptions[panel]}</p>
            </div>
            {admin && panel === "overview" && (
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => send(view.Paused ? "resume" : "pause")}
              >
                {view.Paused ? <Play /> : <Pause />}
                {view.Paused ? "Resume scheduling" : "Pause scheduling"}
              </Button>
            )}
            {panel === "notifications" && (
              <Button variant="outline" disabled={busy || !unread} onClick={() => send("readAll")}>
                <CheckCircle2 />
                Mark all as read
              </Button>
            )}
          </header>
          {panel === "overview" && (
            <>
              <div className="grid grid-cols-2 gap-3 @3xl:grid-cols-4">
                {cards.map(([id, text, value, Icon]) => (
                  <button
                    key={id}
                    type="button"
                    className="grid gap-3 rounded-lg border p-4 text-left hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                    onClick={() => navigate(id)}
                  >
                    <span className="flex items-center justify-between gap-2 text-sm text-muted-foreground">
                      {text}
                      <Icon aria-hidden className="size-4" />
                    </span>
                    <span className="text-3xl font-semibold tabular-nums">{value}</span>
                  </button>
                ))}
              </div>
              <div className={between}>
                <h2>Current jobs</h2>
                <Button variant="ghost" size="sm" onClick={() => navigate("history")}>
                  <Clock3 />
                  View history
                </Button>
              </div>
            </>
          )}
          {panel === "settings" ? (
            admin && view.Policy ? (
              <SchedulingSettings
                policy={view.Policy}
                machines={machines}
                catalog={catalog}
                busy={busy}
                save={(p) => send("policy", "", p.Version, { Policy: p })}
              />
            ) : (
              <p>Administrator access required.</p>
            )
          ) : panel === "notifications" ? (
            <>
              <div className={line}>
                {["review", "blocked", "offline", "feature"].map((k) => (
                  <label className="flex items-center gap-2 text-sm" key={k}>
                    <input
                      type="checkbox"
                      checked={!view.Muted?.includes(k)}
                      onChange={(e) =>
                        send("mute", "", view.Version, {
                          Muted: e.target.checked
                            ? view.Muted?.filter((x) => x !== k)
                            : [...(view.Muted || []), k],
                        })
                      }
                    />
                    {title(k)}
                  </label>
                ))}
              </div>
              <ListTable<Notice>
                label="Notifications"
                rows={view.Notices}
                rowKey={(n) => n.ID}
                searchText={(n) => n.Title + " " + n.Reason}
                filters={[
                  {
                    label: "Read status",
                    all: "All notifications",
                    value: (n) => (n.Read ? "Read" : "Unread"),
                  },
                ]}
                columns={[
                  {
                    title: "Event",
                    cell: (n) => <span className={n.Read ? "" : "font-semibold"}>{n.Title}</span>,
                  },
                  { title: "Reason", cell: (n) => n.Reason },
                  { title: "Time", cell: (n) => time(n.At) },
                  {
                    title: "Actions",
                    cell: (n) => (
                      <div className={line}>
                        {n.Job && (
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => navigate(panel, n.Job)}
                          >
                            Open job
                          </Button>
                        )}
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => send(n.Read ? "unread" : "read", n.ID)}
                        >
                          {n.Read ? "Mark unread" : "Mark read"}
                        </Button>
                      </div>
                    ),
                  },
                ]}
                empty="No notifications."
              />
            </>
          ) : panel === "capacity" ? (
            <ListTable<Capacity>
              label="Runner capacity"
              rows={capacity}
              rowKey={(r) => r.ID}
              searchText={(r) => [r.Name, r.ID, r.Capabilities, r.Groups].join(" ")}
              filters={[
                {
                  label: "Runner status",
                  all: "All statuses",
                  value: (r) => (!r.Online ? "Offline" : r.Drain ? "Draining" : "Available"),
                },
              ]}
              columns={[
                {
                  title: "Runner",
                  cell: (r) => (
                    <div>
                      <strong>{r.Name}</strong>
                      <p className="text-xs text-muted-foreground">
                        {r.Groups?.join(", ") ||
                          (r.Projects?.length
                            ? r.Projects.length + " selected projects"
                            : "All projects")}
                      </p>
                    </div>
                  ),
                },
                {
                  title: "Status",
                  cell: (r) => (
                    <Tag v={!r.Online ? "neutral" : r.Drain ? "warning" : "success"}>
                      {!r.Online ? "Offline" : r.Drain ? "Draining" : "Online"}
                    </Tag>
                  ),
                },
                {
                  title: "Slots in use",
                  cell: (r) => (
                    <span className="tabular-nums">
                      {r.Used} / {r.Slots}
                    </span>
                  ),
                },
                { title: "Capabilities", cell: (r) => r.Capabilities?.join(", ") || "—" },
                {
                  title: "AI access",
                  cell: (r) =>
                    Object.entries(r.Auth || {})
                      .map(([k, s]) => k + " · " + s.Value)
                      .join(", ") || "—",
                },
                { title: "Last heartbeat", cell: (r) => time(r.LastSeen) },
                ...(admin
                  ? [
                      {
                        title: "Scheduling",
                        cell: (r: Capacity) => (
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={busy}
                            onClick={() => send(r.Drain ? "enable" : "drain", r.ID)}
                          >
                            {r.Drain ? "Enable" : "Drain"}
                          </Button>
                        ),
                      },
                    ]
                  : []),
              ]}
              empty="Connect a Runner to see its capacity."
            />
          ) : panel === "connections" ? (
            <ListTable<Pool>
              label="AI connections"
              rows={view.Pools}
              rowKey={(p) => p.ID}
              searchText={(p) => p.ID + " " + p.Provider}
              filters={[{ label: "Provider", all: "All providers", value: (p) => p.Provider }]}
              columns={[
                { title: "Capacity group", cell: (p) => p.ID },
                { title: "Provider", cell: (p) => p.Provider },
                { title: "Sessions", cell: (p) => p.Active + " / " + (p.Limit || "Unlimited") },
                {
                  title: "Cooldown until",
                  cell: (p) => (Date.parse(p.Cooldown) > Date.now() ? time(p.Cooldown) : "—"),
                },
                { title: "Last success", cell: (p) => time(p.LastSuccess) },
              ]}
              empty="No AI connections reported."
            />
          ) : (
            <ListTable<Job>
              key={panel}
              label="Jobs"
              scope={"jobs-" + panel}
              rows={rows}
              rowKey={(j) => j.ID}
              searchText={(j) =>
                [j.ID, j.Title, j.ProjectName, j.Attempts?.at(-1)?.Name, j.Reason].join(" ")
              }
              filters={[
                { label: "Project", all: "All projects", value: (j) => j.ProjectName },
                { label: "Status", all: "All statuses", value: (j) => title(j.Status) },
                { label: "Priority", all: "All priorities", value: (j) => j.Priority },
              ]}
              columns={[
                {
                  title: "Job",
                  cell: (j) => (
                    <button
                      type="button"
                      onClick={() => detail(j)}
                      className="group grid gap-1 text-left"
                    >
                      <span className="font-medium group-hover:underline">{j.Title}</span>
                      <span className="text-xs text-muted-foreground">
                        {j.ProjectName} · {kinds[j.Kind]}
                      </span>
                    </button>
                  ),
                },
                { title: "Priority", cell: (j) => j.Priority },
                { title: "Status", cell: (j) => <Badge status={j.Status} /> },
                {
                  title: "Runner",
                  cell: (j) =>
                    live(j) || ended(j) ? j.Attempts?.at(-1)?.Name || "—" : "Unassigned",
                },
                {
                  title: "Updated",
                  cell: (j) => (
                    <span className="whitespace-nowrap text-muted-foreground">
                      {time(j.Updated)}
                    </span>
                  ),
                },
                {
                  title: "Details",
                  cell: (j) => (
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={"Open " + j.Title}
                      onClick={() => detail(j)}
                    >
                      Open
                      <ArrowUpRight />
                    </Button>
                  ),
                },
              ]}
              empty="No jobs in this view."
            />
          )}
        </>
      )}
    </FeatureLayout>
  )
}
