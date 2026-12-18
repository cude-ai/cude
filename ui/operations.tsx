import { useEffect, useState } from "react"
import { Activity, Download, RefreshCw } from "lucide-react"
import { Button } from "./components/ui/button"
import { ListTable } from "./list-table"
import { Tag, between, fmt, line } from "./common"
import type { MCPProps } from "./mcp-access"

type Snapshot = {
  Version: string
  Observed: string
  UptimeSeconds: number
  Ready: boolean
  Database: string
  DatabaseMS: number
  Registry: boolean
  Identity: boolean
  Scheduling: boolean
  Paused: boolean
  Registered: number
  Online: number
  Draining: number
  Syncing: number
  Slots: number
  Reserved: number
  Available: number
  Stranded: number
  Queued: number
  Waiting: number
  Held: number
  Retrying: number
  Active: number
  Expired: number
  Prerequisites: number
  OldestSeconds: number
  WaitP95Seconds: number
  Samples: number
  Completed: number
  Failed: number
  Stale: number
  Findings: string[]
}

const advice: Record<string, [string, string, string]> = {
  database: ["Storage", "Database unavailable", "Check PostgreSQL and the matching Hub volume. Verify readiness before resuming work."],
  identity: ["Storage", "Identity check failed", "Preserve the Hub files and compare the last trusted audit checkpoint."],
  registry: ["Storage", "Registry unavailable", "Check the Hub data mount, ownership and private directory permissions."],
  offline: ["Runners", "Runner offline", "Check the last heartbeat in Machines and run local Runner diagnostics."],
  sync: ["Runners", "Sync pending", "Check the project history and Runner connection before retrying."],
  expired: ["Queue", "Lease expired", "Check the next worker poll. Inspect any external effects before a manual retry."],
  stranded: ["Queue", "Unmatched reservations", "Check offline Runners and recent slot changes. Wait for lease reconciliation."],
  paused: ["Queue", "Queue paused", "Review the scheduling policy in Jobs and confirm why the queue was paused."],
  capacity: ["Queue", "No free slots", "Check active work, drained Runners and concurrency in Jobs."],
  backlog: ["Queue", "Backlog over five minutes", "Review the oldest jobs for placement constraints and subscription limits."],
  outcomes: ["Results", "Unsuccessful jobs", "Review failed and stale jobs from the past hour before retrying."],
}

function sample(): Snapshot {
  return {
    Version: "0.26.0-preview.8", Observed: new Date().toISOString(), UptimeSeconds: 185940,
    Ready: true, Database: "ready", DatabaseMS: 8, Registry: true, Identity: true,
    Scheduling: true, Paused: false, Registered: 5, Online: 4, Draining: 1, Syncing: 0,
    Slots: 16, Reserved: 9, Available: 4, Stranded: 0, Queued: 2, Waiting: 1, Held: 1,
    Retrying: 0, Active: 9, Expired: 0, Prerequisites: 2, OldestSeconds: 387,
    WaitP95Seconds: 41, Samples: 78, Completed: 69, Failed: 1, Stale: 0,
    Findings: ["offline", "backlog", "outcomes"],
  }
}

const help = "text-sm text-muted-foreground"
function duration(seconds: number) {
  const minutes = Math.floor(seconds / 60)
  if (minutes >= 60) return Math.floor(minutes / 60) + "h " + (minutes % 60) + "m"
  return (minutes ? minutes + "m " : "") + (seconds % 60) + "s"
}

function download(view: Snapshot) {
  const blob = new Blob([JSON.stringify(view, null, 2)], { type: "application/json" })
  const link = document.createElement("a")
  link.href = URL.createObjectURL(blob)
  link.download = "cude-operations-" + view.Observed.slice(0, 10) + ".json"
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}

function Overview({ view: v }: { view: Snapshot }) {
  const findings = v.Findings.map((code) => {
    const [area, issue, action] = advice[code] ?? ["Hub", "Unknown check", "Check component versions."]
    return { code, area, issue, action }
  })
  const cards = [
    ["Online Runners", v.Online + " / " + v.Registered, v.Draining + " draining"],
    ["Free slots", v.Available + " / " + v.Slots, v.Reserved + " reserved"],
    ["In queue", v.Queued + v.Waiting, "Oldest " + duration(v.OldestSeconds)],
    ["Wait time · p95", v.Samples ? duration(v.WaitP95Seconds) : "—", v.Samples + " starts in 1h"],
  ]
  return (
    <>
      <div className="grid min-w-0 gap-4 rounded-lg border p-4 sm:p-5">
        <div className={between}>
          <div className={line}>
            <Activity aria-hidden="true" className="size-5" />
            <h2>Hub readiness</h2>
            <Tag v={v.Ready ? "success" : "destructive"}>{v.Ready ? "Ready" : "Unavailable"}</Tag>
          </div>
          <span className={help}>Uptime {duration(v.UptimeSeconds)}</span>
        </div>
        <div className={line}>
          {v.Database === "local" ? <Tag v="neutral">Local boards</Tag> :
            <Tag v={v.Database === "ready" ? "success" : "destructive"}>
              {v.Database === "ready" ? "PostgreSQL · " + v.DatabaseMS + " ms" : "PostgreSQL unavailable"}
            </Tag>}
          <Tag v={v.Identity ? "success" : "destructive"}>Identity store</Tag>
          <Tag v={v.Registry ? "success" : "destructive"}>Runner registry</Tag>
          {v.Paused && <Tag v="warning">Queue paused</Tag>}
        </div>
        <p className="text-xs text-muted-foreground">Checked {fmt(v.Observed)} · Hub {v.Version}</p>
      </div>
      {v.Scheduling ? (
        <section className="grid min-w-0 gap-3" aria-labelledby="capacity-title">
          <h2 id="capacity-title">Capacity and demand</h2>
          <dl className="grid min-w-0 grid-cols-2 gap-3 lg:grid-cols-4">
            {cards.map(([label, value, note]) => (
              <div key={label} className="grid min-w-0 content-start gap-1 rounded-lg border p-3 sm:p-4">
                <dt className={help}>{label}</dt>
                <dd className="text-2xl font-semibold tracking-tight tabular-nums">{value}</dd>
                <dd className="text-xs text-muted-foreground">{note}</dd>
              </div>
            ))}
          </dl>
          <div className="grid gap-1 text-sm">
            <p>{v.Active} active · {v.Held} on hold · {v.Prerequisites} awaiting prerequisites · {v.Retrying} in retry delay</p>
            <p className={help}>Last hour · {v.Completed} completed · {v.Failed} failed · {v.Stale} stale</p>
          </div>
        </section>
      ) : (
        <p className={help}>{v.Online} of {v.Registered} Runners online. Scheduled jobs require PostgreSQL.</p>
      )}
      <section className="grid min-w-0 gap-3" aria-labelledby="findings-title">
        <h2 id="findings-title">Recommended checks</h2>
        <ListTable
          label="Operational checks"
          scope="operations"
          rows={findings}
          rowKey={(f) => f.code}
          searchText={(f) => [f.area, f.issue, f.action].join(" ")}
          filters={[{ label: "Area", all: "All areas", value: (f) => f.area }]}
          columns={[
            { title: "Area", cell: (f) => f.area },
            { title: "Finding", cell: (f) => <span className="font-medium">{f.issue}</span> },
            { title: "Next step", cell: (f) => f.action },
          ]}
          empty="No issues detected in this snapshot."
        />
      </section>
    </>
  )
}

export function Operations({ request, locked }: Pick<MCPProps, "request" | "locked">) {
  const [view, set] = useState<Snapshot>()
  const [busy, wait] = useState(true)
  const [failed, fail] = useState(false)
  const [revision, refresh] = useState(0)
  useEffect(() => {
    let current = true
    async function read() {
      wait(true)
      fail(false)
      try {
        const next = __PREVIEW__ ? sample() : await request<Snapshot>("operations", {})
        if (current) set(next)
      } catch {
        if (current) {
          set(undefined)
          fail(true)
        }
      } finally {
        if (current) wait(false)
      }
    }
    void read()
    return () => { current = false }
  }, [request, revision])
  return (
    <section className="grid min-w-0 gap-6" aria-labelledby="operations-title">
      <div className={between}>
        <div>
          <h1 id="operations-title">Operations</h1>
          <p className={"mt-1 " + help}>Check service health and queue capacity for this organization.</p>
        </div>
        <div className={line}>
          <Button variant="outline" disabled={busy || locked} onClick={() => refresh((i) => i + 1)}>
            <RefreshCw />Refresh
          </Button>
          <Button disabled={!view || busy || locked} onClick={() => view && download(view)}>
            <Download />Save report
          </Button>
        </div>
      </div>
      {busy && <p role="status">Checking services…</p>}
      {failed && <p role="alert">Could not read diagnostics. Check your access and refresh.</p>}
      {view && <Overview view={view} />}
    </section>
  )
}
