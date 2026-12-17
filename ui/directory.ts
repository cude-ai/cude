import type { AgentCatalog, Machine, Project, ProjectStats, State } from "./types"
import { featureDone, scopeDone } from "./feature-data"
import { attach } from "./agent-data"

export type ProjectRow = {
  key: string
  project: Project
  host: Machine
  stats?: ProjectStats
  status: string
  agents?: number
  active: boolean
}
import type { Entry } from "./access-data"
export type ActivityRow = {
  key: string
  at: string
  text: string
  host?: Machine
  project?: Project
  actor?: Entry["Actor"]
}
export const projectKey = (id: string, p: string) => id + "~" + p
export const isCurrent = (m: Machine, p: Project) =>
  m.State.Phase === "active" && m.State.Current?.ID === p.ID

export function summarize(s: State): ProjectStats {
  const tasks = s.Tasks || []
  const count = (...statuses: string[]) => tasks.filter((t) => statuses.includes(t.Status)).length
  return {
    Workflow: s.Plan?.Workflow,
    Total: tasks.length,
    VerifiedScope: !!s.SupportsFeatures,
    Approved: count("accepted"),
    FeatureCount: s.Plan?.Features?.length || 0,
    CompletedFeatures: (s.Plan?.Features || []).filter((f) => featureDone(f, tasks)).length,
    Completed: tasks.filter((t) =>
      s.Plan?.Features?.some((f) => f.TaskIDs?.includes(t.ID) && featureDone(f, tasks)),
    ).length,
    Review: count("review"),
    Attention: count("blocked", "rejected", "error", "waiting"),
    Running: count("running"),
    Roles: ["Product Owner", ...(s.Plan?.Roles || [])],
    Updated:
      s.Events?.find((e) => e.ProjectID === s.Current.ID)?.At ||
      s.Projects?.find((p) => p.ID === s.Current.ID)?.Stats?.Updated ||
      "",
  }
}
const systemActor: Entry["Actor"] = {
  ID: "system",
  Name: "System",
  Email: "",
  Role: "",
  Method: "System",
}
export function activityRows(machines: Machine[], hub: Entry[] = []): ActivityRow[] {
  const rows: ActivityRow[] = hub.map((e, i) => ({
    key: "hub-" + e.At + "-" + i,
    at: e.At,
    text: e.Text.replaceAll("·", "/"),
    actor: e.Actor,
  }))
  return rows
    .concat(
      machines.flatMap((host) =>
        (host.State.Events || []).map((e, index) => ({
          key: host.State.ID + "-" + e.At + "-" + index,
          at: e.At,
          actor:
            e.Actor ||
            (e.Text === "Machine connected" || e.Text === "Checking CLI sessions"
              ? systemActor
              : undefined),
          text: e.Text.replaceAll("·", "/"),
          host,
          project: e.ProjectID ? host.State.Projects?.find((p) => p.ID === e.ProjectID) : undefined,
        })),
      ),
    )
    .sort((a, b) => Date.parse(b.at) - Date.parse(a.at))
}
export function projectRows(machines: Machine[], catalog: AgentCatalog): ProjectRow[] {
  return machines
    .flatMap((host) => {
      const s = host.State
      return (s.Projects || []).map((project) => {
        const active = isCurrent(host, project)
        const stats = active ? summarize(s) : project.Stats
        const status = !host.Online
          ? "Offline"
          : project.Canceled
            ? "Canceled"
            : !stats
              ? "Unavailable"
              : stats.Attention
                ? "Needs attention"
                : stats.Review
                  ? "In review"
                  : stats.Running
                    ? "In progress"
                    : !stats.Total
                      ? "Planning"
                      : scopeDone(stats)
                        ? "Complete"
                        : stats.Approved === stats.Total && !stats.FeatureCount
                          ? "Needs feature"
                          : stats.Approved === stats.Total
                            ? "Awaiting merge"
                            : stats.Approved
                              ? "In progress"
                              : "Planned"
        const plan = active
          ? s.Plan
          : stats
            ? ({
                ...s.Plan,
                Workflow: stats.Workflow,
                Roles: stats.Roles?.filter((key) => key !== "Product Owner") || [],
              } as State["Plan"])
            : undefined
        const state = attach({ ...s, Plan: plan, Phase: "active", Current: project }, catalog)
        const agents = stats?.Roles
          ? new Set(stats.Roles.map((key) => state.Bindings?.[key]?.AgentID).filter(Boolean)).size
          : undefined
        return { project, active, stats, host, status, agents, key: projectKey(s.ID, project.ID) }
      })
    })
    .sort(
      (a, b) =>
        (Date.parse(b.stats?.Updated || "") || 0) - (Date.parse(a.stats?.Updated || "") || 0) ||
        a.project.Name.localeCompare(b.project.Name),
    )
}
export function relativeTime(value?: string) {
  if (!value || !Number.isFinite(Date.parse(value))) return "Unavailable"
  const age = Math.floor((Date.now() - Date.parse(value)) / 60000)
  if (age < 0) return new Date(value).toLocaleString("en-GB")
  if (age < 1) return "Just now"
  if (age < 60) return age + "m ago"
  if (age < 1440) return Math.floor(age / 60) + "h ago"
  return Math.floor(age / 1440) + "d ago"
}
