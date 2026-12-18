import { useState } from "react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import type { Machine, AgentCatalog } from "./types"

type Placement = { Selection?: string; Target?: string; Requires?: string[] }
type Project = Placement & { ReworkLimit?: number; Mode?: string; Setup?: string; Cleanup?: string }
type Agent = Placement & {
  Subscriptions?: string[]
  Models?: string[]
  Limit?: number
  Strategy?: string
}
type Runner = { Drain?: boolean; Projects?: string[]; Groups?: string[] }
export type Connection = {
  Owner?: string
  Disabled?: boolean
  SharedWith?: string
  Provider?: string
  Limit?: number
  Runners?: string[]
}
export type Policy = {
  Version: number
  Paused: boolean
  Runners: Record<string, Runner>
  Projects: Record<string, Project>
  Agents: Record<string, Agent>
  Unlinked?: Record<string, boolean>
  Connections: Record<string, Connection>
  Minutes: Record<string, number>
  Days: Record<string, number>
}
const units: Record<string, string> = {
  task: "Development",
  askTask: "Conversation",
  runChecks: "Quality gate",
  scanProfile: "Discovery",
  planTasks: "Planning",
  jobs: "Job summaries",
  attempts: "Attempts",
  failed: "Failed workspaces",
  cache: "Unused caches",
  logs: "Local logs",
}
const field = "grid min-w-0 content-start gap-2 text-sm font-medium"
const box = "grid min-w-0 gap-4 rounded-lg border p-5"
const grid = "grid min-w-0 gap-4 @2xl:grid-cols-2"
type Props = {
  policy: Policy
  busy: boolean
  machines: Machine[]
  catalog: AgentCatalog
  save: (p: Policy) => Promise<void>
}
const parts = (s: string) =>
  s
    .split(",")
    .map((x) => x.trim())
    .filter(Boolean)
export function SchedulingSettings({ policy, busy, machines, catalog, save }: Props) {
  const [edit, set] = useState<Policy>()
  const data = edit || policy
  const [group, selectGroup] = useState("Projects")
  const [selected, select] = useState("")
  const [connection, name] = useState("")
  const options: Record<string, [string, string][]> = {
    Projects: machines.flatMap((m) =>
      (m.State.Projects || []).map(
        (p) => [p.ID, p.Name + " · " + m.State.Name] as [string, string],
      ),
    ),
    Runners: machines.map((m) => [m.State.ID, m.State.Name]),
    Agents: catalog.Agents.map((a) => [a.ID, a.Name]),
    Connections: [
      ...Object.keys(data.Connections).map((k) => [k, k] as [string, string]),
      ["new", "Add a capacity group"],
    ],
  }
  const id = selected || options[group][0]?.[0] || ""
  const project = data.Projects[id] || {},
    agent = data.Agents[id] || {},
    runner = data.Runners[id] || {},
    pool = data.Connections[id] || {}
  const config = group === "Projects" ? project : agent
  const submit = async (form: HTMLFormElement) => {
    const f = new FormData(form),
      text = (k: string) => String(f.get(k) || "").trim(),
      number = (k: string) => Number(text(k))
    const next = structuredClone(data)
    const placement = {
      Selection: text("selection"),
      Target: text("target"),
      Requires: parts(text("requires")),
    }
    if (id && group === "Projects")
      next.Projects[id] = {
        ...placement,
        Mode: text("mode"),
        ReworkLimit: number("reworks"),
        Setup: text("setup"),
        Cleanup: text("cleanup"),
      }
    if (id && group === "Agents")
      next.Agents[id] = {
        ...placement,
        Models: parts(text("models")),
        Subscriptions: text("subscriptions")
          ? text("subscriptions")
              .split(",")
              .map((x) => (x.trim() === "*" ? "" : x.trim()))
          : undefined,
        Strategy: text("strategy"),
        Limit: number("limit"),
      }
    if (id && group === "Runners")
      next.Runners[id] = {
        ...runner,
        Groups: parts(text("groups")),
        Projects: parts(text("projects")),
      }
    if (id && group === "Connections") {
      const key = id === "new" ? connection.trim() : id
      if (!key || (id === "new" && Object.hasOwn(next.Connections, key))) return
      if (id !== "new" && text("remove")) delete next.Connections[key]
      else
        next.Connections[key] = {
          ...pool,
          Limit: number("limit"),
          Provider: text("provider"),
          Runners: parts(text("runners")),
        }
    }
    for (const values of [next.Minutes, next.Days])
      for (const key of Object.keys(values)) values[key] = number(key)
    await save(next)
    set(undefined)
    select("")
    name("")
  }
  const opt = (key: string, label: string, values: string[], value?: string) => (
    <label className={field}>
      {label}
      <NativeSelect name={key} defaultValue={value || values[0]}>
        {values.map((v) => (
          <option key={v} value={v}>
            {v[0].toUpperCase() + v.slice(1)}
          </option>
        ))}
      </NativeSelect>
    </label>
  )
  const input = (key: string, label: string, value?: string | string[], hint?: string) => (
    <label className={field}>
      {label}
      <Input
        name={key}
        defaultValue={Array.isArray(value) ? value.join(", ") : value || ""}
        placeholder={hint}
      />
    </label>
  )
  const num = (key: string, label: string, value?: number) => (
    <label className={field} key={key}>
      {label}
      <Input type="number" min={0} required name={key} defaultValue={value || 0} />
    </label>
  )
  return (
    <form
      className="grid min-w-0 gap-5"
      key={policy.Version}
      onChange={() => {
        if (!edit) set(policy)
      }}
      onSubmit={(e) => {
        e.preventDefault()
        submit(e.currentTarget)
      }}
    >
      <section className={box}>
        <h2>Placement and capacity</h2>
        <div className={grid}>
          <label className={field}>
            Configure
            <NativeSelect
              value={group}
              onChange={(e) => {
                selectGroup(e.target.value)
                select("")
              }}
            >
              {Object.keys(options).map((g) => (
                <option key={g}>{g}</option>
              ))}
            </NativeSelect>
          </label>
          <label className={field}>
            Scope
            <NativeSelect value={id} onChange={(e) => select(e.target.value)}>
              {options[group].map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </NativeSelect>
          </label>
        </div>
        <div key={id + group} className={grid}>
          {!id ? (
            <p>No matching records.</p>
          ) : (
            <>
              {(group === "Agents" || group === "Projects") && (
                <>
                  {opt(
                    "selection",
                    "Runner selection",
                    ["automatic", "preferred", "pinned", "group"],
                    config.Selection,
                  )}
                  {input("target", "Runner ID or group", config.Target)}
                  {input("requires", "Required capabilities", config.Requires, "git, node")}
                </>
              )}
              {group === "Projects" && (
                <>
                  {opt("mode", "Automation", ["supervised", "manual", "autonomous"], project.Mode)}
                  {opt(
                    "reworks",
                    "Automatic revisions per planned job",
                    ["0", "1", "2", "3"],
                    String(project.ReworkLimit || 0),
                  )}
                  {input(
                    "setup",
                    "Development setup command",
                    project.Setup,
                    "Detect dependencies automatically",
                  )}
                  {input("cleanup", "Cleanup command", project.Cleanup)}
                  <p className="text-sm text-muted-foreground @2xl:col-span-2">
                    Commands run as the Runner user. Only Autonomous mode retries review feedback
                    for tasks from adopted plans. Zero disables automatic revisions. Human approval
                    and merge decisions remain required.
                  </p>
                </>
              )}
              {group === "Agents" && (
                <>
                  {opt(
                    "strategy",
                    "Model selection",
                    ["priority", "fixed", "balanced"],
                    agent.Strategy,
                  )}
                  {input("models", "Ordered model IDs", agent.Models, "Use configured profiles")}
                  {input(
                    "subscriptions",
                    "Subscriptions in model order",
                    agent.Subscriptions?.map((v) => v || "*"),
                    "Any eligible subscription",
                  )}
                  {num("limit", "Session limit", agent.Limit)}
                  <p className="text-sm break-words @2xl:col-span-2">
                    Use one subscription name per model, in order. Use * for any eligible
                    subscription. Available subscriptions ·{" "}
                    {Object.keys(data.Connections).join(", ") || "None"}
                  </p>
                  <p className="break-all text-sm text-muted-foreground @2xl:col-span-2">
                    Available model IDs ·{" "}
                    {[
                      ...new Set(machines.flatMap((m) => m.State.Models?.map((x) => x.ID) || [])),
                    ].join(", ") || "None"}
                  </p>
                </>
              )}
              {group === "Runners" && (
                <>
                  {input("groups", "Groups", runner.Groups, "general, mobile")}
                  {input("projects", "Project IDs", runner.Projects, "All projects")}
                </>
              )}
              {group === "Connections" && (
                <>
                  {id === "new" ? (
                    <label className={field}>
                      Capacity group name (organization access)
                      <Input required value={connection} onChange={(e) => name(e.target.value)} />
                    </label>
                  ) : (
                    <label className="flex items-center gap-2">
                      <input type="checkbox" name="remove" />
                      Remove group on save
                    </label>
                  )}
                  {opt(
                    "provider",
                    "Provider",
                    ["claude", "codex", "gemini", "opencode"],
                    pool.Provider,
                  )}
                  {input("runners", "Runner IDs", pool.Runners)}
                  {num("limit", "Shared session limit", pool.Limit)}
                </>
              )}
            </>
          )}
        </div>
        <p className="break-all text-sm text-muted-foreground">
          Separate IDs and labels with commas. Runner IDs ·{" "}
          {options.Runners.map(([v, n]) => n + " (" + v + ")").join(", ") || "None"}
        </p>
        {group === "Runners" && (
          <p className="break-all text-sm text-muted-foreground">
            Project IDs · {options.Projects.map(([v, n]) => n + " (" + v + ")").join(", ")}
          </p>
        )}
      </section>
      {(
        [
          ["Execution limits in minutes", data.Minutes],
          ["Retention in days", data.Days],
        ] as const
      ).map(([label, values]) => (
        <section className={box} key={label}>
          <h2>{label}</h2>
          <div className={grid}>
            {Object.entries(values).map(([k, v]) => num(k, units[k] || k, v))}
          </div>
        </section>
      ))}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">
          Zero removes a limit. Save each scope before switching.
        </p>
        <Button disabled={busy || (!!edit && edit.Version !== policy.Version)}>
          Save scheduling settings
        </Button>
      </div>
      {edit && edit.Version !== policy.Version && (
        <Button variant="outline" type="button" onClick={() => set(undefined)}>
          Reload changed settings
        </Button>
      )}
    </form>
  )
}
