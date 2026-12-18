import type {
  State,
  Model,
  Plan,
  Workflow,
  AgentCatalog,
  Binding,
  AgentSpec,
  Machine,
  Assignment,
} from "./types"
import defaults from "../packages/contracts/agent-defaults.json"
import workflowTemplates from "../packages/contracts/workflow-templates.json"
export const emptyCatalog = (): AgentCatalog => ({
  Version: 1,
  Agents: structuredClone(defaults),
  Workflows: structuredClone(workflowTemplates),
  Assignments: [],
})
export const stepKey = (w: Workflow, id: string) => [w.ID, w.Revision, id].join(".")
export const stepKeys = (w: Workflow) => w.Steps.map((step) => stepKey(w, step.ID))
export const workflowRef = (w: Workflow) => w.ID + "." + w.Revision
export const getStep = (p: Plan | undefined, key: string) =>
  p?.Workflow?.Steps.find((step) => stepKey(p.Workflow!, step.ID) === key)
export const stepName = (s: State, key: string) =>
  key === "Feature Architect"
    ? "Feature architecture"
    : key === "QA Agent"
      ? "Verification planning"
      : key === "Product Owner"
        ? "Task suggestions"
        : getStep(s.Plan, key)?.Name || key
export function defaultAgent(s: State, key: string) {
  if (key === "Feature Architect") return "architect"
  if (key === "Independent Reviewer") return "reviewer"
  if (!s.Plan?.Workflow) {
    const matches = s.Assigned?.filter((b) => b.Spec.Role === key) || []
    if (matches.length > 1) return ""
    if (matches.length === 1) return matches[0].AgentID
  }
  return getStep(s.Plan, key)?.AgentID || key.toLowerCase().replaceAll(" ", "-")
}
export const profileMatches = (a: Model, b: Model) =>
  a.ID === b.ID &&
  a.Name === b.Name &&
  a.Label === b.Label &&
  a.Effort === b.Effort &&
  a.Engine === b.Engine
export const eligible = (s: State, profile: Model) =>
  (s.Engines || []).some(
    (e) => e.Key === profile.Engine && e.Installed && s.Auth?.[e.Key]?.Value === "ok",
  ) && (s.Models || []).some((m) => profileMatches(m, profile))
export const availableModels = (s: State) => (s.Models || []).filter((m) => eligible(s, m))
export const teamProject = (s: State) => (s.Phase === "active" ? s.Current.ID : "")
export const teamRoles = (s: State) =>
  s.Phase === "active"
    ? [
        "Product Owner",
        ...(s.SupportsPlanning ? ["Feature Architect"] : []),
        ...(s.Plan?.Roles || []),
        ...(s.SupportsProfiles ? ["QA Agent"] : []),
        ...(s.SupportsChecks ? ["Independent Reviewer"] : []),
      ]
    : []
export function attach(s: State, c: AgentCatalog): State {
  const Assigned: Binding[] = [],
    Bindings: Record<string, Binding> = {}
  const Team = c.Teams?.find((t) => t.Machine === s.ID && t.Project === teamProject(s))
  for (const item of c.Assignments) {
    if (item.Machine !== s.ID) continue
    const Spec = c.Agents.find((a) => a.ID === item.AgentID)
    if (Spec) Assigned.push({ ...item, Spec })
  }
  for (const key of teamRoles(s)) {
    const id = Team?.Members[key] || defaultAgent({ ...s, Assigned }, key)
    const b = Assigned.find((b) => b.AgentID === id)
    if (b) Bindings[key] = b
    else if (s.Scheduled) {
      const Spec = c.Agents.find((a) => a.ID === id)
      if (Spec)
        Bindings[key] = { Spec, AgentID: id, Machine: "", MachineName: "Automatic", Profiles: [] }
    }
  }
  return { ...s, Assigned, Bindings, Team }
}
export const needsChoice = (s: State, key: string) => !s.Bindings?.[key] && !!s.Assigned?.length
export const ready = (s: State, role: string) => {
  const b = s.Bindings?.[role]
  if (s.Scheduled && b) return true
  return !!(s.SupportsAgents && b?.Profiles.length && b.Profiles.every((m) => eligible(s, m)))
}
export function pendingSteps(
  p: Plan,
  t: { Priority: string; Status: string; Results?: unknown[] },
) {
  const applicable = p.Roles.filter((key) => {
    const step = getStep(p, key)
    return !step || step.When === "always" || step.When === t.Priority
  })
  return t.Status === "waiting" ? applicable.slice(t.Results?.length || 0) : applicable
}
export function assignmentStatus(item: Assignment, m?: Machine) {
  if (!m?.Online) return "Offline"
  if (!m.State.SupportsAgents) return "Update CLI"
  if (!item.Profiles.length) return "Needs models"
  if (!item.Profiles.every((p) => eligible(m.State, p))) return "Check access"
  if (m.State.Checked?.[item.Profiles[0].ID]?.Value === "quota") return "Quota reached"
  return "Configured"
}
export const blankSpec = (): AgentSpec => ({
  ID: "",
  Name: "",
  Skills: "",
  Tools: "",
  Knowledge: "",
  Purpose: "",
  Instructions: "",
  Output: "",
  Revision: 0,
})
