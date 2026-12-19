import { Settings, SignIn, Account } from "./settings"
import {
  pages,
  sampleAdmin,
  sampleAccess,
  changeAccess,
  type Panel,
  type Actor,
  type Entry,
  type UpdateAccess,
} from "./access-data"
import { Jobs, jobPage, type JobPage } from "./jobs"
import { Workflows } from "./workflows"
import { defaultAgent } from "./agent-data"
import type { WorkflowChange, WorkflowPage } from "./types"
import { FeatureLayout, SectionNavigation, PageNotices } from "./feature-layout"
import { pageBody } from "./detail-navigation"
import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { createRoot } from "react-dom/client"
import { RefreshCw, ArrowRightLeft, ArrowLeft } from "lucide-react"
import { organizationPath } from "./route-params"
import {
  OrganizationSwitcher,
  type Organizations,
  type OrganizationAction,
} from "./organization-switcher"
import { WorkspaceShell, sectionOf } from "./workspace"
import { ProjectDirectory, MachineDirectory, Activities, NewProject } from "./organization"
import { projectRows, activityRows, projectKey, type ProjectRow } from "./directory"
import { clearDemoBoards } from "./fixture"
import { Button } from "./components/ui/button"

import { Integrations } from "./integrations"
import {
  routeParams,
  writeRouteParams,
  integrationPage,
  type IntegrationPage,
} from "./route-params"
import { demoConnections, resourcesFor, type Data } from "./connection-data"
import { GlobalAgents } from "./catalog"
import { attach, emptyCatalog } from "./agent-data"
import { TeamEditor } from "./team"
import { PairMachine } from "./pairing"
import { MachineDetails } from "./agents"
import { Knowledge } from "./knowledge"
import { Approvals } from "./approvals"
import { Executions } from "./executions"
import { Metrics } from "./metrics"
import { ProjectHistory } from "./project-history"
import { CheckRuns } from "./check-runs"
import { CheckProfiles } from "./check-profiles"
import { Verification } from "./verification"
import { Features } from "./features"
import { TaskWorkspace } from "./task-workspace"
import { Board, Setup } from "./projects"
import { Tag, Modal, line, between } from "./common"
import { demoMachines, demoCatalog, changeDemo, simulate, updateDemoTool } from "./fixture"
import type {
  Machine,
  MachinePanel,
  ToolDefaults,
  Page,
  Scenario,
  Action,
  Workspace,
  AgentCatalog,
  Change,
  TeamChange,
} from "./types"

if (__PREVIEW__ && !routeParams().has("page")) {
  const q = routeParams()
  q.set("page", "tasks")
  q.set("project", "sample~demo-01")
  q.set("panel", "history")
  q.set("runner", "offline")
  writeRouteParams(q, true)
}
const params = routeParams()
const preview = __PREVIEW__
let key = "",
  viewerID = ""
const loginResult = params.get("login")
if (!__PREVIEW__) {
  if (loginResult === "success") sessionStorage.removeItem("cude.dashboard")
  const fragment = location.hash.slice(1)
  key = /^[a-f0-9]{64}$/.test(fragment) ? fragment : sessionStorage.getItem("cude.dashboard") || ""
  if (key) sessionStorage.setItem("cude.dashboard", key)
  const clean = new URL(location.href)
  clean.hash = ""
  clean.searchParams.delete("login")
  history.replaceState(null, "", clean)
}
async function request<T>(path: string, data: unknown = {}, signal?: AbortSignal): Promise<T> {
  if (__PREVIEW__) throw new Error("offline")
  const res = await fetch(organizationPath + "/api/" + path, {
    signal,
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Cude-Organization": organizationPath.slice(3) || "default",
      ...(key
        ? { Authorization: "Bearer " + key }
        : { "X-Cude-Request": "workspace", "X-Cude-User": viewerID }),
    },
    body: JSON.stringify(data),
  })
  if (res.status === 409) {
    const message = await res.json().catch(() => ({}))
    throw new Error(message.Error || "This record changed. Check the latest status and try again.")
  }
  if (!res.ok)
    throw new Error(
      res.status === 403 || res.status === 401
        ? "denied"
        : res.status === 409
          ? "conflict"
          : "error",
    )
  return res.json()
}

type ProjectSection =
  | "knowledge"
  | "approvals"
  | "executions"
  | "metrics"
  | "history"
  | "checks"
  | "profiles"
  | "verification"
  | "features"
  | "tasks"
  | "pipeline"
  | "resources"
  | "team"
type Route = {
  jobs?: JobPage
  flows?: WorkflowPage
  repository?: string
  detail?: string
  run?: string
  before?: string
  revision?: number
  feature?: string
  task?: string
  section?: ProjectSection
  page: Page
  id: string
  archived?: boolean
  settings?: Panel
  panel?: MachinePanel
  integration?: IntegrationPage
}
function readRoute(): Route {
  const q = routeParams()
  if (__PREVIEW__ && !q.has("page")) return { page: "projects", id: "" }
  let page = q.get("page") as Page
  if (page === "history") page = "activities"
  if (
    ![
      "projects",
      "workflows",
      "agents",
      "machines",
      "activities",
      "jobs",
      "integrations",
      "settings",
      "setup",
      "tasks",
      "team",
      "machine",
    ].includes(page)
  )
    page = "projects"
  if (page === "jobs")
    return { page, id: "", jobs: jobPage(q.get("panel")), detail: q.get("detail") || undefined }
  if (page === "settings") {
    const panel = q.get("panel")
    return {
      page,
      id: "",
      settings:
        panel === "users" ||
        panel === "audit" ||
        panel === "mcp" ||
        panel === "invitations" ||
        panel === "operations"
          ? panel
          : "sso",
    }
  }
  if (page === "projects") return { page, id: "", archived: q.get("panel") === "archived" }
  if (page === "workflows") {
    const panel = q.get("panel")
    return {
      page,
      id: "",
      flows: panel === "templates" || panel === "versions" ? panel : "library",
    }
  }
  if (page === "team" && !q.get("project")) page = "setup"
  if (page === "integrations") return { page, id: "", integration: integrationPage(q) }
  if (page === "machine") {
    const panel = q.get("panel")
    return {
      page,
      id: q.get("machine") || "",
      panel: panel === "agents" || panel === "access" ? panel : "auth",
    }
  }
  const id = q.get("project") || q.get("machine") || ""
  if (page === "tasks") {
    const section = q.get("panel")
    if (section === "checks")
      return {
        page,
        id,
        section,
        run: q.get("run") || undefined,
        detail: q.get("detail") || undefined,
      }
    if (section === "profiles")
      return { page, id, section, repository: q.get("repository") || undefined }
    if (section === "executions")
      return {
        page,
        id,
        section,
        run: q.get("run") || undefined,
        before: q.get("before") || undefined,
      }
    if (section === "history")
      return {
        page,
        id,
        section,
        revision: /^[1-9][0-9]{0,12}$/.test(q.get("revision") || "")
          ? Number(q.get("revision"))
          : undefined,
      }
    if (section === "features") return { page, id, section, feature: q.get("feature") || undefined }
    return {
      page,
      id,
      section:
        section === "metrics" ||
        section === "knowledge" ||
        section === "approvals" ||
        section === "verification" ||
        section === "resources" ||
        section === "pipeline"
          ? section
          : "tasks",
    }
  }
  return { page, id: ["team", "tasks", "setup"].includes(page) ? id : "" }
}
function remember(route: Route, replace = false) {
  const query = routeParams()
  for (const k of [
    "project",
    "repository",
    "revision",
    "run",
    "detail",
    "before",
    "screen",
    "task",
    "feature",
    "layout",
    "inspect",
    "drawer",
    "machine",
    "panel",
    "search",
    "connections",
    "agent",
    "provider",
    "result",
    "source",
    "forProject",
    "activitySearch",
    "machineSearch",
    "projectSearch",
    "status",
  ])
    query.delete(k)
  for (const name of [...query.keys()])
    if (
      name.startsWith("list_") &&
      !(
        route.section === "features" &&
        name.startsWith("list_features_") &&
        query.get("page") === "tasks"
      )
    )
      query.delete(name)
  if (route.detail) query.set("detail", route.detail)
  if (route.run) query.set("run", route.run)
  if (route.before) query.set("before", route.before)
  if (route.repository) query.set("repository", route.repository)
  if (route.revision) query.set("revision", String(route.revision))
  if (route.feature) query.set("feature", route.feature)
  if (route.task) query.set("task", route.task)
  query.set("page", route.page)
  if (route.page === "jobs") query.set("panel", route.jobs || "overview")
  if (route.page === "settings") query.set("panel", route.settings || "sso")
  if (route.page === "projects" && route.archived) query.set("panel", "archived")
  if (route.page === "workflows") query.set("panel", route.flows || "library")
  if (route.page === "tasks" && route.section && route.section !== "tasks")
    query.set("panel", route.section)
  if (route.page === "integrations") query.set("panel", route.integration ?? "ai")
  if (route.page === "machine") query.set("panel", route.panel || "auth")
  if (route.id)
    query.set(
      route.page === "tasks" || (route.page === "team" && route.id.includes("~"))
        ? "project"
        : "machine",
      route.id,
    )
  writeRouteParams(query, replace)
}
function App() {
  const [organizations, setOrganizations] = useState<Organizations | undefined>(() =>
    __PREVIEW__
      ? {
          Current: "default",
          Owner: true,
          Choices: [
            { ID: "default", Name: "Northwind", Role: "Admin" },
            { ID: "second", Name: "Contoso Labs", Role: "Admin" },
            { ID: "third", Name: "Fabrikam", Role: "Admin" },
          ],
        }
      : undefined,
  )
  const changeOrganization: OrganizationAction = async (op, value) => {
    if (!organizations) return
    if (__PREVIEW__) {
      if (
        op !== "switch" &&
        organizations.Choices.some(
          (o) =>
            o.Name.toLowerCase() === value.toLowerCase() &&
            (op === "create" || o.ID !== organizations.Current),
        )
      )
        throw new Error("Choose a unique organization name.")
      const id =
        op === "create"
          ? "sample-" + organizations.Choices.length
          : op === "rename"
            ? organizations.Current
            : value
      const rows =
        op === "create"
          ? [...organizations.Choices, { ID: id, Name: value, Role: "Admin" }]
          : organizations.Choices.map((o) =>
              op === "rename" && o.ID === id ? { ...o, Name: value } : o,
            )
      setOrganizations({ ...organizations, Current: id, Choices: rows })
      if (op !== "rename") {
        setList(id === "default" ? demoMachines() : [])
        setState(id === "default" ? "full" : "empty")
        setCatalog(id === "default" ? demoCatalog() : emptyCatalog())
        setConnections(demoConnections(id !== "default", false))
        setActivity([])
        access.current = null
        nav("projects")
      }
      return
    }
    const result = await request<{ ID: string; Path: string }>(
      "organizations",
      op === "switch" ? { Op: op, ID: value } : { Op: op, Name: value },
    )
    if (op === "rename") {
      setOrganizations(await request<Organizations>("organizations", { Op: "list" }))
      return
    }
    // Never carry query filters, unsaved forms, in-flight responses or project IDs across workspaces.
    const root = result.ID === "default" ? "/" : "/o/" + result.ID + "/"
    if (
      (result.ID !== "default" && !/^[a-f0-9]{24}$/.test(result.ID)) ||
      (result.Path !== root && result.Path !== root + "auth/oidc/login")
    )
      throw new Error("Invalid organization path.")
    location.assign(result.Path)
  }
  useEffect(() => {
    const reload = (event: PageTransitionEvent) => {
      if (event.persisted) location.reload()
    }
    window.addEventListener("pageshow", reload)
    return () => window.removeEventListener("pageshow", reload)
  }, [])
  const [viewer, setViewer] = useState<Actor | undefined>(() =>
    __PREVIEW__ ? sampleAdmin : undefined,
  )
  const [activity, setActivity] = useState<Entry[]>([])
  const [loginScreen, showLogin] = useState(__PREVIEW__ && params.get("screen") === "login")
  const access = useRef<ReturnType<typeof sampleAccess> | null>(null)
  const update: UpdateAccess = !__PREVIEW__
    ? (change) => request("settings", change)
    : async (change) => {
        const data = changeAccess(access.current ?? sampleAccess(), change)
        access.current = data
        const op = change.Op
        if (op !== "list")
          setActivity((events) => [
            {
              At: new Date().toISOString(),
              Actor: viewer,
              Text: {
                invite: "Created invitation",
                revoke: "Revoked invitation",
                renew: "Renewed invitation",
                enable: "Restored access",
                disable: "Suspended user",
                role: "Changed role",
                signOutAll: "Revoked sessions and MCP tokens",
                save: "Updated Single Sign On",
              }[op],
            },
            ...events,
          ])
        return data
      }
  async function logout() {
    if (__PREVIEW__) {
      showLogin(true)
      return
    }
    await request("logout")
    sessionStorage.removeItem("cude.dashboard")
    location.replace(organizationPath + "/")
  }
  const [list, setList] = useState<Machine[]>(() => (__PREVIEW__ ? demoMachines() : []))
  const [catalog, setCatalog] = useState<AgentCatalog>(() =>
    __PREVIEW__ ? demoCatalog() : emptyCatalog(),
  )
  const [defaults, setDefaults] = useState<ToolDefaults>({ Version: 1, Tools: [] })
  const [connections, setConnections] = useState<Data | null>(() =>
    __PREVIEW__ ? demoConnections() : null,
  )
  const [chosen, setChosen] = useState(params.get("agent") || "product-owner")
  const [preferred, prefer] = useState("")
  const chooseAgent = (id: string) => {
    setChosen(id)
    const params = routeParams()
    params.set("page", "agents")
    params.set("agent", id)
    writeRouteParams(params, true)
  }
  const saveWorkflow = async (change: WorkflowChange) => {
    if (change.Version !== catalog.Version)
      throw new Error("The catalog changed. Reopen this editor.")
    if (__PREVIEW__) {
      const next = structuredClone(catalog)
      const w = change.Workflow
      if (w.ID) {
        const i = next.Workflows.findIndex((f) => f.ID === w.ID && f.Revision === w.Revision)
        if (i < 0) throw new Error("The workflow changed.")
        next.WorkflowHistory = [...(next.WorkflowHistory || []), next.Workflows[i]]
        next.Workflows[i] = { ...w, Revision: w.Revision + 1 }
      } else next.Workflows.push({ ...w, ID: crypto.randomUUID(), Revision: 1 })
      setCatalog({ ...next, Version: next.Version + 1 })
    } else {
      const updated = await request<AgentCatalog>("agents", change)
      setCatalog((old) => (updated.Version >= old.Version ? updated : old))
    }
  }
  const saveCatalog = async (change: Change) => {
    const result = __PREVIEW__
      ? changeDemo(catalog, list, change)
      : await request<AgentCatalog>("agents", change)
    setCatalog((old) => (result.Version >= old.Version ? result : old))
    return result
  }
  const [route, setRoute] = useState<Route>(readRoute)
  const navigationID = useRef(0)
  const { page } = route
  const integration = route.integration ?? "ai"
  const [creating, create] = useState(false)
  const [waiting, pending] = useState<{
    id: string
    version: number
    page: Page
    expected?: string
  } | null>(null)
  const [state, setState] = useState<Scenario>(__PREVIEW__ ? "full" : "loading")
  useEffect(() => {
    if (
      __PREVIEW__ ||
      route.section === "checks" ||
      route.section === "verification" ||
      route.section === "knowledge" ||
      route.section === "executions" ||
      route.section === "metrics" ||
      route.section === "history" ||
      !["setup", "tasks"].includes(page) ||
      state !== "full"
    )
      return
    let current = true
    request<Data>("integrations", { Op: "list" })
      .then((d) => {
        if (current) setConnections(d)
      })
      .catch(() => {
        if (current) setConnections(null)
      })
    return () => {
      current = false
    }
  }, [page, state, route.section])
  const [dark, toggle] = useState(
    params.get("mode") === "dark" ||
      (!params.has("mode") && matchMedia("(prefers-color-scheme: dark)").matches),
  )
  const [width, resize] = useState(innerWidth)
  const [pairing, pair] = useState(false),
    [downloads, setDownloads] = useState(__PREVIEW__),
    [revoke, setRevoke] = useState<Machine | null>(null),
    [revokeError, setRevokeError] = useState(""),
    [error, fail] = useState(""),
    [saving, setSaving] = useState(false)
  const busy = useRef(false),
    seen = useRef(false)
  const refresh = async () => {
    if (__PREVIEW__ || busy.current) return
    busy.current = true
    try {
      const result = await request<Workspace>("workspace")
      if (viewerID && viewerID !== result.Viewer?.ID) {
        location.reload()
        return
      }
      viewerID = result.Viewer?.ID || ""
      setViewer(result.Viewer)
      setOrganizations(result.Organizations)
      setActivity(result.Activity || [])
      setDownloads(!!result.Downloads)
      const data = result.Machines
      if (result.ToolDefaults)
        setDefaults((old) =>
          result.ToolDefaults!.Version >= old.Version ? result.ToolDefaults! : old,
        )
      setCatalog((old) => (result.Catalog.Version >= old.Version ? result.Catalog : old))
      data.sort((a, b) => a.State.Name.localeCompare(b.State.Name))
      setList(data)
      seen.current = true
      setState(data.length ? "full" : "empty")
    } catch (e) {
      if ((e as Error).message === "denied") {
        setDefaults({ Version: 1, Tools: [] })
        setList([])
        setCatalog(emptyCatalog())
        setConnections(null)
        pair(false)
        setRevoke(null)
        create(false)
        pending(null)
        fail("")
        key = ""
        sessionStorage.removeItem("cude.dashboard")
        viewerID = ""
        setActivity([])
        setViewer(undefined)
        setOrganizations(undefined)
        setState("denied")
      } else setState(seen.current ? "stale" : "error")
    } finally {
      busy.current = false
    }
  }
  useEffect(() => {
    const handle = () => resize(innerWidth)
    window.addEventListener("resize", handle)
    const poll = setInterval(refresh, 1250)
    refresh()
    return () => {
      window.removeEventListener("resize", handle)
      clearInterval(poll)
    }
  }, [])
  useLayoutEffect(() => {
    document.documentElement.classList.toggle("dark", dark)
  }, [dark])

  const blocked = ["stale", "error", "denied", "loading"].includes(state) || saving || !!waiting
  const rows = projectRows(list, catalog)
  const countsKnown = !list.some((m) => !m.Online && !m.State.Projects?.length)
  const events = activityRows(list, activity)
  const current = rows.find((r) => r.key === route.id)
  const direct = list.find((m) => m.State.ID === route.id)
  const owner = page === "machine" ? direct : current?.host || direct
  const m = owner!
  const s = owner ? attach(owner.State, catalog) : undefined!
  const stale = state === "stale" || !owner?.Online
  const readOnly = !!(current?.project.Archived || current?.project.Canceled)
  const locked = !!(blocked || owner?.Pending || s?.Busy || stale || (current?.active && readOnly))
  const selectDirectory = (archived: boolean) => {
    navigationID.current++
    pending(null)
    fail("")
    create(false)
    const next: Route = { page: "projects", id: "", archived }
    setRoute(next)
    remember(next)
  }
  const isAdmin = viewer?.Role === "Admin"
  const canRevoke =
    isAdmin && page === "machine" && !!direct && !blocked && !direct.State.Busy && !direct.Pending
  const selectPanel = (panel: MachinePanel) => {
    if (page !== "machine" || panel === (route.panel || "auth")) return
    const next = { ...route, panel }
    setRoute(next)
    remember(next)
  }
  const selectIntegration = (next: IntegrationPage) => {
    if (page !== "integrations" || next === integration) return
    const target = { ...route, integration: next }
    setRoute(target)
    remember(target)
  }
  const nav = (dest: Page, id = "", replace = false, integration?: IntegrationPage) => {
    navigationID.current++
    const next: Route = {
      page: dest,
      id,
      integration,
      settings: dest === "settings" && viewer?.Role === "Member" ? "mcp" : undefined,
    }
    pending(null)
    fail("")
    create(false)
    pair(false)
    setRevoke(null)
    setRoute(next)
    remember(next, replace)
  }
  const openMachine = (id: string) => nav("machine", id)
  const go = (dest: Page, role?: string, agentID?: string) => {
    if (dest === "agents") {
      prefer(role ? s?.ID || "" : "")
      const agent =
        agentID ||
        s?.Bindings?.[role || ""]?.Spec.ID ||
        (role && s ? defaultAgent(s, role) : undefined)
      nav("agents")
      if (agent) chooseAgent(agent)
      return
    }
    if (dest === "machine" || dest === "setup") {
      if (s) nav(dest, s.ID)
      return
    }
    if (dest === "tasks" || dest === "team") {
      if (s) nav(dest, s.Phase === "active" ? projectKey(s.ID, s.Current.ID) : s.ID)
      return
    }
    nav(dest)
  }
  useEffect(() => {
    const back = () => {
      navigationID.current++
      pending(null)
      fail("")
      create(false)
      pair(false)
      setRevoke(null)
      prefer("")
      setRoute(readRoute())
      const id = routeParams().get("agent")
      if (id) setChosen(id)
    }
    window.addEventListener("popstate", back)
    return () => window.removeEventListener("popstate", back)
  }, [])
  const waitingMachine = list.find((m) => m.State.ID === waiting?.id)
  const waitingVersion = waitingMachine?.State.Version
  const waitingBusy = !!(waitingMachine?.Pending || waitingMachine?.State.Busy)
  useEffect(() => {
    if (!waiting || waitingBusy || waitingVersion !== waiting.version) return
    const timeout = setTimeout(() => {
      pending(null)
      fail("The request was not confirmed. Check the latest state before retrying.")
    }, 12000)
    return () => clearTimeout(timeout)
  }, [waiting, waitingVersion, waitingBusy])
  useEffect(() => {
    if (!waiting) return
    const w = list.find((row) => row.State.ID === waiting.id)
    if (!w?.Online) {
      pending(null)
      fail("The execution machine disconnected. Reopen this project when it is back online.")
      return
    }
    if (w.State.Version === waiting.version || waitingBusy) return
    pending(null)
    if (w.State.Error) {
      fail(w.State.Error)
      return
    }
    if (waiting.expected && w.State.Current?.ID !== waiting.expected) {
      fail("The project changed. Open it again from Projects.")
      return
    }
    nav(
      waiting.page,
      waiting.page === "setup" ? w.State.ID : projectKey(w.State.ID, w.State.Current.ID),
    )
  }, [waiting, list])
  const saveTeam = async (change: TeamChange) => {
    if (__PREVIEW__) {
      const old = catalog.Teams || [],
        match = (t: (typeof old)[number]) =>
          t.Project === change.Project && t.Machine === change.Machine
      const saved = {
        Machine: change.Machine,
        Project: change.Project,
        Members: change.Members,
        Revision: (old.find(match)?.Revision || 0) + 1,
      }
      setCatalog({
        ...catalog,
        Version: catalog.Version + 1,
        Teams: [...old.filter((t) => !match(t)), saved],
      })
      return
    }
    const result = await request<AgentCatalog>("agents", change)
    setCatalog((old) => (result.Version >= old.Version ? result : old))
  }
  const disconnect = async () => {
    if (!revoke || __PREVIEW__ || !canRevoke || route.id !== revoke.State.ID) return
    setSaving(true)
    setRevokeError("")
    try {
      await request("revoke", { Machine: revoke.State.ID })
      setRevoke(null)
      nav("machines", "", true)
      await refresh()
    } catch (e) {
      setRevokeError((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const perform = async (host: Machine, a: Action, target?: Page) => {
    const revision = navigationID.current
    const before = host.State
    if (
      blocked ||
      !host.Online ||
      host.Pending ||
      (before.Busy && !["next", "cancel", "stopProjectJob", "stopChecks"].includes(a.Op))
    )
      return false
    fail("")
    if (__PREVIEW__) {
      const next = simulate(host, a, resourcesFor(connections), catalog)
      setList((old) => old.map((x) => (x.State.ID === before.ID ? next : x)))
      if (target)
        nav(target, target === "setup" ? before.ID : projectKey(before.ID, next.State.Current.ID))
      return true
    }
    setSaving(true)
    try {
      await request("action", {
        CatalogVersion: catalog.Version,
        PlanID: before.Plan?.ID,
        ...a,
        Machine: before.ID,
        Version: before.Version,
      })
      if (target && revision === navigationID.current)
        pending({
          id: before.ID,
          version: before.Version,
          page: target,
          expected: a.Op === "open" ? a.PlanID : undefined,
        })
      await refresh()
      return true
    } catch (e) {
      if (revision === navigationID.current)
        fail(
          (e as Error).message === "error"
            ? "Changes could not be saved. Check the latest status and try again."
            : (e as Error).message,
        )
      return false
    } finally {
      setSaving(false)
    }
  }
  const send = async (a: Action) => {
    if (!owner) return
    if (current && (!current.active || readOnly)) return
    const target = a.Op === "install" ? "tasks" : a.Op === "new" ? "setup" : undefined
    await perform(owner, a, target)
  }
  const openProject = (row: ProjectRow) => {
    if ((!row.host.Online || row.host.RecordProblem) && row.host.Records?.[row.project.ID]) {
      const target: Route = { page: "tasks", id: row.key, section: "history" }
      setRoute(target)
      remember(target)
      return
    }
    if (
      row.active ||
      !row.host.Online ||
      row.host.Pending ||
      row.host.State.Busy ||
      row.host.State.Phase === "plan" ||
      blocked
    ) {
      nav("tasks", row.key)
      return
    }
    void perform(row.host, { Op: "open", PlanID: row.project.ID }, "tasks")
  }
  const newProject = (machine: Machine) => {
    create(false)
    if (machine.State.Phase === "active") void perform(machine, { Op: "new" }, "setup")
    else nav("setup", machine.State.ID)
  }
  const choose = (scene: Scenario) => {
    if (__PREVIEW__) {
      if (page === "settings" && scene !== "new") {
        if (scene !== "stale") {
          access.current = sampleAccess(scene === "empty")
          setActivity([])
        }
        setState(scene)
        return
      }
      if (page === "projects" && scene === "stale" && list.length) {
        setState("stale")
        return
      }
      clearDemoBoards()
      setDefaults({ Version: 1, Tools: [] })
      setState(scene)
      setConnections(demoConnections(scene === "empty", scene === "stale"))
      const machines = demoMachines(),
        next = machines[0].State
      setCatalog(scene === "empty" ? emptyCatalog() : demoCatalog())
      setChosen("product-owner")
      prefer("")
      if (
        page === "tasks" &&
        (route.section === "features" ||
          route.section === "executions" ||
          route.section === "metrics" ||
          route.section === "knowledge" ||
          route.section === "approvals" ||
          route.section === "checks" ||
          route.section === "profiles" ||
          route.section === "verification" ||
          route.section === "history") &&
        route.id === "sample~demo-01" &&
        scene !== "new"
      ) {
        if (scene === "empty" && next.Plan && route.section !== "history") {
          next.Plan.Profiles = {}
          next.Plan.Verifications = []
          next.Quality = []
          next.Plan.Knowledge = []
          next.Plan.Features = []
          if (route.section === "verification" || route.section === "approvals") next.Tasks = []
          const target: Route = { page, id: route.id, section: route.section }
          setRoute(target)
          remember(target, true)
        }
        fail("")
        setList(machines)
        return
      }
      if (
        page === "tasks" &&
        (!route.section || route.section === "tasks") &&
        scene !== "new" &&
        route.id === "sample~demo-01"
      ) {
        if (scene === "working" || scene === "quota") {
          const sample = next.Tasks.find((t) => t.ID === "3")!
          sample.Results = sample.Results.slice(0, 1)
          sample.Status = scene === "working" ? "running" : "waiting"
          sample.Code = ""
          const params = routeParams()
          params.set("page", "tasks")
          params.set("project", route.id)
          params.delete("inspect")
          params.set("task", "3")
          writeRouteParams(params, true)
        }
        if (scene === "empty") {
          next.Tasks = []
          next.Ideas = []
          const q = routeParams()
          q.delete("inspect")
          q.delete("task")
          writeRouteParams(q, true)
          setCatalog(demoCatalog())
        }
        fail("")
        setList(machines)
        return
      }
      if (page === "projects" && scene === "working") {
        next.Busy = "Drafting code"
        next.BusyProjectID = next.Current.ID
        next.Tasks[2].Status = "running"
      }
      if (scene === "new") {
        next.Phase = "choose"
        next.Plan = undefined
        next.Current = { ID: "", Name: "", Goal: "" }
        next.Tasks = []
        next.Projects = []
        next.Events = []
        nav("setup", next.ID)
      } else if (page === "integrations" || page === "projects") {
        fail("")
      } else if (
        page === "machine" &&
        scene !== "empty" &&
        machines.some((item) => item.State.ID === route.id)
      ) {
        fail("")
        setRevoke(null)
      } else nav(sectionOf(page))
      setList(scene === "empty" ? [] : machines)
    }
  }
  const projectDetail = (page === "tasks" || page === "team") && !!current
  const panel = route.settings || (viewer?.Role === "Member" ? "mcp" : "sso")
  const title =
    page === "settings"
      ? pages.find((p) => p.id === panel)!.label
      : page === "integrations"
        ? integration === "ai"
          ? "AI"
          : integration === "subscriptions"
            ? "Subscriptions"
            : integration === "models"
              ? "Model access"
              : "Development"
        : page === "machine"
          ? s?.Name || "Machine"
          : page === "setup"
            ? "New project"
            : page === "team"
              ? current?.project.Name || "Setup team"
              : page === "tasks"
                ? current?.project.Name || "Project"
                : ""
  const props = { s, go, send, locked }
  const openDevelopment = () => nav("integrations", "", false, "development")
  const rootProps = {
    list,
    rows,
    events,
    go,
    locked: blocked,
    open: openProject,
    machine: openMachine,
  }
  const inaccessible = state === "denied" || state === "error"
  const unavailable =
    !owner ||
    (page === "setup" && s.Phase === "active") ||
    (page === "tasks" && !current) ||
    (page === "team" && !current && s.Phase === "active")
  const runtimeNotices = owner ? (
    <>
      {readOnly && current && (
        <div role="status" className={between + " mb-5 border-b pb-3"}>
          <Tag v="neutral">{current.project.Archived ? "Archived" : "Canceled"} · Read only</Tag>
          <Button
            variant="outline"
            size="sm"
            onClick={() => selectDirectory(!!current.project.Archived)}
          >
            {current.project.Archived ? "View archived projects" : "Back to projects"}
          </Button>
        </div>
      )}
      {stale && state !== "stale" && (
        <div className="mb-5">
          <Tag v="warning">Offline. Showing the last known state.</Tag>
        </div>
      )}
      {s.Error && !error && (
        <div role="alert" className="mb-5">
          <Tag v="destructive">{s.Error}</Tag>
        </div>
      )}
      {(s.Busy || saving || m.Pending) && (
        <div role="status" className={between + " mb-5 border-b pb-4"}>
          <Tag v="info">
            {s.Busy || "Processing"} {s.Using && !s.Busy.includes(s.Using) ? s.Using : ""}
          </Tag>
          {s.Busy && !stale && !readOnly && (
            <div className={line}>
              {s.Next && (
                <Button variant="outline" onClick={() => send({ Op: "next", Choice: s.Attempt })}>
                  <ArrowRightLeft />
                  Switch to {s.Next}
                </Button>
              )}
              <Button variant="outline" onClick={() => send({ Op: "cancel" })}>
                Stop job
              </Button>
            </div>
          )}
        </div>
      )}
    </>
  ) : null
  const notices = (
    <>
      {" "}
      {state === "stale" && (
        <div className="mb-5">
          <Tag v="warning">
            Showing the last available data. Changes are disabled until reconnection.
          </Tag>
        </div>
      )}
      {error && !inaccessible && (
        <div role="alert" className="mb-4">
          <Tag v="destructive">{error}</Tag>
        </div>
      )}
      {waiting && (
        <div role="status" className="mb-4">
          <Tag v="info">{waiting.page === "tasks" ? "Opening project" : "Preparing workspace"}</Tag>
        </div>
      )}
    </>
  )
  const recordsOpen =
    page === "tasks" &&
    !!current &&
    (route.section === "executions" || route.section === "history" || route.section === "metrics")
  const hasSidebar =
    !inaccessible &&
    state !== "loading" &&
    (page === "projects" ||
      page === "settings" ||
      page === "agents" ||
      page === "jobs" ||
      page === "workflows" ||
      page === "integrations" ||
      (!unavailable &&
        (page === "machine" ||
          (projectDetail && (current?.active || recordsOpen)) ||
          ((page === "team" || page === "setup") && !current))))
  const section = page === "team" ? "team" : page === "setup" ? "setup" : route.section || "tasks"
  useEffect(() => {
    window.scrollTo({ top: 0 })
  }, [
    route.repository,
    route.detail,
    route.run,
    route.before,
    route.feature,
    route.panel,
    route.settings,
    route.archived,
    route.section,
    route.flows,
    route.jobs,
    integration,
    chosen,
  ])
  const selectProjectSection = (next: ProjectSection | "setup") => {
    if (
      next === section &&
      !route.detail &&
      !route.feature &&
      !route.revision &&
      !route.run &&
      !route.before
    )
      return
    if (
      recordsOpen &&
      next !== "history" &&
      !current!.active &&
      owner?.Online &&
      !owner.RecordProblem &&
      next === "tasks"
    ) {
      openProject(current!)
      return
    }
    const target: Route = {
      page: next === "setup" || next === "team" ? next : "tasks",
      id: route.id,
      section: next === "setup" ? undefined : next,
    }
    setRoute(target)
    remember(target)
  }
  if ((!__PREVIEW__ && state === "denied") || loginScreen)
    return (
      <SignIn
        dark={dark}
        result={loginResult}
        onPreview={() => {
          showLogin(false)
          nav("projects")
        }}
      />
    )
  return (
    <WorkspaceShell
      organization={
        organizations ? (
          <OrganizationSwitcher
            narrow={width < 768}
            directory={organizations}
            change={changeOrganization}
          />
        ) : null
      }
      organizationName={organizations?.Choices.find((o) => o.ID === organizations.Current)?.Name}
      account={viewer ? <Account person={viewer} logout={logout} /> : null}
      {...{ state, go, choose, dark, toggle, width, page }}
      detail={title}
      routeKey={
        (hasSidebar ? sectionOf(page) : page) +
        "|" +
        route.id +
        (page === "settings" ? "|" + panel : "")
      }
    >
      <PageNotices.Provider value={notices}>
        <div
          className={hasSidebar ? "min-w-0" : pageBody}
          data-slot={hasSidebar ? "workspace-pages" : "page-body"}
        >
          {!hasSidebar && notices}
          {state === "loading" ? (
            <div className="grid gap-4" role="status">
              <h1>Loading workspace</h1>
              {[1, 2, 3].map((n) => (
                <div key={n} className="h-16 rounded-lg bg-muted" />
              ))}
            </div>
          ) : inaccessible ? (
            <div role="alert" className="space-y-4">
              <h1>{state === "denied" ? "Access denied" : "Connection failed"}</h1>
              <p>Open the latest private dashboard link from the terminal.</p>
              <Button variant="outline" onClick={() => (preview ? choose("full") : refresh())}>
                <RefreshCw />
                Try again
              </Button>
            </div>
          ) : page === "settings" && viewer ? (
            <Settings
              key={__PREVIEW__ && state === "empty" ? "empty" : "access"}
              person={viewer}
              panel={panel}
              update={update}
              request={request}
              state={state}
              locked={blocked}
              select={(settings) => {
                const target = { ...route, settings }
                setRoute(target)
                remember(target)
              }}
            />
          ) : page === "projects" ? (
            <FeatureLayout
              id="directory-content"
              label="Project lists"
              navigation={
                <SectionNavigation<"current" | "archived">
                  label="Project lists"
                  controls="directory-content"
                  current={route.archived ? "archived" : "current"}
                  select={(key) => selectDirectory(key === "archived")}
                  items={[
                    {
                      id: "current",
                      label: "Projects",
                      count: countsKnown
                        ? rows.filter((r) => !r.project.Archived).length
                        : undefined,
                    },
                    {
                      id: "archived",
                      label: "Archived",
                      count: countsKnown
                        ? rows.filter((r) => r.project.Archived).length
                        : undefined,
                    },
                  ]}
                />
              }
            >
              <ProjectDirectory
                key={(route.archived ? "archived" : "current") + (__PREVIEW__ ? state : "")}
                {...rootProps}
                archived={!!route.archived}
                select={selectDirectory}
                dispatch={perform}
                create={() => create(true)}
              />
            </FeatureLayout>
          ) : page === "machines" ? (
            <MachineDirectory
              {...rootProps}
              locked={blocked || !isAdmin}
              catalog={catalog}
              pair={() => pair(true)}
            />
          ) : page === "jobs" ? (
            <Jobs
              panel={route.jobs || "overview"}
              selected={route.detail}
              admin={viewer?.Role === "Admin"}
              request={request}
              machines={list}
              catalog={catalog}
              navigate={(jobs, detail) => {
                const target: Route = { page: "jobs", id: "", jobs, detail }
                setRoute(target)
                remember(target)
              }}
            />
          ) : page === "activities" ? (
            <Activities {...rootProps} />
          ) : page === "integrations" ? (
            <Integrations
              key={__PREVIEW__ ? state : "live"}
              page={integration}
              account={{
                admin: viewer?.Role === "Admin",
                viewer: viewer?.ID || "",
                request,
                run: perform,
              }}
              select={selectIntegration}
              subscriptions={{
                machines: list,
                admin: isAdmin,
                defaults,
                locked: blocked,
                openMachine,
                saveDefaults: async (p) => {
                  if (blocked) return
                  const updated = __PREVIEW__
                    ? { ...p, Version: p.Version + 1 }
                    : await request<ToolDefaults>("subscriptions", p)
                  setDefaults((old) => (updated.Version >= old.Version ? updated : old))
                },
                startLogins: async (key, targets) => {
                  if (blocked) return targets.map((m) => m.State.ID)
                  const ids = new Set(targets.map((m) => m.State.ID))
                  if (__PREVIEW__) {
                    setList((old) =>
                      old.map((m) =>
                        ids.has(m.State.ID) ? updateDemoTool(m, key, "connectCLI") : m,
                      ),
                    )
                    return []
                  }
                  const results = await Promise.allSettled(
                    targets.map((m) =>
                      request("action", {
                        Machine: m.State.ID,
                        Version: m.State.Version,
                        Op: "connectCLI",
                        Choice: key,
                      }),
                    ),
                  )
                  await refresh()
                  return targets
                    .filter((_, index) => results[index].status === "rejected")
                    .map((m) => m.State.ID)
                },
              }}
              data={connections}
              setData={setConnections}
              request={request}
              locked={blocked || !isAdmin}
            />
          ) : page === "workflows" ? (
            <Workflows
              catalog={catalog}
              panel={route.flows || "library"}
              locked={blocked || !isAdmin}
              save={saveWorkflow}
              select={(flows) => {
                if ((route.flows || "library") === flows) return
                const next = { ...route, flows }
                setRoute(next)
                remember(next)
              }}
            />
          ) : page === "agents" ? (
            <GlobalAgents
              catalog={catalog}
              list={list}
              chosen={chosen}
              selectAgent={chooseAgent}
              preferred={preferred}
              save={saveCatalog}
              openMachine={openMachine}
              locked={blocked || !isAdmin}
            />
          ) : unavailable ? (
            <div className="grid justify-items-start gap-4">
              <h1>{page === "machine" ? "Machine unavailable" : "Workspace unavailable"}</h1>
              <p>
                This record is no longer available. Return to the directory to see the latest state.
              </p>
              <Button variant="outline" onClick={() => go(sectionOf(page))}>
                <ArrowLeft />
                Back to {sectionOf(page)}
              </Button>
            </div>
          ) : projectDetail && !current?.active && !recordsOpen ? (
            <div className="grid justify-items-start gap-4">
              <h1>{current!.project.Name}</h1>
              <p>{current!.project.Goal}</p>
              {!m.Online ? (
                <Tag v="warning">
                  The execution machine is offline. Reconnect it to open this board.
                </Tag>
              ) : s.Phase === "plan" ? (
                <>
                  <p>Finish or discard the current setup proposal before reopening this project.</p>
                  <Button onClick={() => go("setup")}>Resume setup</Button>
                </>
              ) : (
                <>
                  <p>
                    {s.Busy || m.Pending
                      ? "The execution machine is busy. Wait for it to finish before opening this board."
                      : "This board is saved. Reopen it to continue working."}
                  </p>
                  <Button disabled={locked} onClick={() => openProject(current!)}>
                    Open project
                  </Button>
                </>
              )}
              <Button
                variant="outline"
                onClick={() => selectDirectory(!!current?.project.Archived)}
              >
                {current?.project.Archived ? "View archived projects" : "Back to projects"}
              </Button>
            </div>
          ) : (
            <div
              key={
                recordsOpen
                  ? route.id
                  : page === "machine"
                    ? s.ID
                    : s.ID + ":" + s.Phase + ":" + s.Current.ID
              }
            >
              {page === "machine" ? (
                <MachineDetails
                  key={s.ID + (__PREVIEW__ ? state : "")}
                  {...props}
                  notices={runtimeNotices}
                  online={m.Online}
                  outdated={state === "stale"}
                  panel={route.panel || "auth"}
                  select={selectPanel}
                  canRevoke={canRevoke}
                  admin={isAdmin}
                  onRevoke={() => {
                    if (!canRevoke) return
                    setRevoke(m)
                    setRevokeError("")
                  }}
                />
              ) : (
                <FeatureLayout
                  id="project-content"
                  label={projectDetail ? "Project pages" : "Setup pages"}
                  navigation={
                    <SectionNavigation<ProjectSection | "setup">
                      label={projectDetail ? "Project pages" : "Setup pages"}
                      controls="project-content"
                      current={section}
                      select={selectProjectSection}
                      items={
                        projectDetail
                          ? [
                              { id: "features", label: "Work Items" },
                              { id: "tasks", label: "Tasks" },
                              { id: "approvals", label: "Approvals" },
                              { id: "knowledge", label: "Knowledge" },
                              { id: "verification", label: "Verification" },
                              { id: "profiles", label: "Check profiles" },
                              { id: "checks", label: "Check runs" },
                              { id: "executions", label: "Executions" },
                              { id: "metrics", label: "Metrics" },
                              { id: "history", label: "History" },
                              { id: "pipeline", label: "Development pipeline" },
                              { id: "team", label: "Team" },
                              { id: "resources", label: "Resources" },
                            ]
                          : [{ id: "setup", label: "Project setup" }]
                      }
                    />
                  }
                >
                  {!recordsOpen && runtimeNotices}
                  {recordsOpen && route.section === "executions" ? (
                    <Executions
                      key={JSON.stringify([current!.key, route.run, route.before])}
                      row={current!}
                      request={request}
                      state={state}
                      run={route.run}
                      before={route.before}
                      select={(run, before) => {
                        const q = routeParams()
                        if (run) q.set("run", run)
                        else q.delete("run")
                        if (before) q.set("before", before)
                        else q.delete("before")
                        for (const key of [...q.keys()])
                          if (key.startsWith("list_attempts_")) q.delete(key)
                        setRoute({ ...route, run, before })
                        writeRouteParams(q)
                      }}
                    />
                  ) : recordsOpen && route.section === "metrics" ? (
                    <Metrics
                      key={current!.host.Records?.[current!.project.ID]?.ID || current!.key}
                      row={current!}
                      request={request}
                      state={state}
                    />
                  ) : recordsOpen ? (
                    <ProjectHistory
                      key={current!.host.Records?.[current!.project.ID]?.ID || current!.key}
                      row={current!}
                      revision={route.revision}
                      request={request}
                      state={state}
                      select={(revision) => {
                        const target = { ...route, revision }
                        setRoute(target)
                        const q = routeParams()
                        if (revision) q.set("revision", String(revision))
                        else q.delete("revision")
                        writeRouteParams(q)
                      }}
                    />
                  ) : page === "team" ? (
                    <TeamEditor {...props} version={catalog.Version} save={saveTeam} />
                  ) : page === "setup" ? (
                    <Setup
                      key={s.ID + (s.Plan?.ID || "choose")}
                      {...props}
                      catalog={catalog}
                      openDevelopment={openDevelopment}
                      resources={resourcesFor(connections)}
                    />
                  ) : page === "tasks" && s.Plan && route.section === "knowledge" ? (
                    <Knowledge
                      key={s.ID + "~" + s.Current.ID}
                      s={s}
                      stale={stale}
                      locked={locked || readOnly}
                      admin={viewer?.Role === "Admin"}
                      managed={!!owner?.Records?.[s.Current.ID]}
                      dispatch={(a) =>
                        owner && current?.active && !readOnly
                          ? perform(owner, a)
                          : Promise.resolve(false)
                      }
                    />
                  ) : page === "tasks" && s.Plan && route.section === "approvals" ? (
                    <Approvals
                      resources={resourcesFor(connections)}
                      key={s.ID + "~" + s.Current.ID}
                      s={s}
                      stale={stale}
                      locked={locked || readOnly}
                      admin={viewer?.Role === "Admin"}
                      managed={!!owner?.Records?.[s.Current.ID]}
                      dispatch={(a) =>
                        owner && current?.active && !readOnly
                          ? perform(owner, a)
                          : Promise.resolve(false)
                      }
                      open={(task, feature) => {
                        const target: Route = {
                          page: "tasks",
                          id: route.id,
                          section: task ? "tasks" : "features",
                          task,
                          feature,
                        }
                        remember(target)
                        setRoute(target)
                      }}
                    />
                  ) : page === "tasks" && s.Plan && route.section === "checks" ? (
                    <CheckRuns
                      key={[s.ID, s.Current.ID, route.run, route.detail].join("/")}
                      s={s}
                      locked={locked || readOnly}
                      stale={stale}
                      run={route.run}
                      detail={route.detail}
                      navigate={(detail, run) => {
                        const next = { ...route, detail, run }
                        remember(next)
                        setRoute(next)
                      }}
                      dispatch={async (a) =>
                        !!owner && !!current?.active && !readOnly && perform(owner, a)
                      }
                    />
                  ) : page === "tasks" && s.Plan && route.section === "profiles" ? (
                    <CheckProfiles
                      key={s.ID + "~" + s.Current.ID}
                      s={s}
                      stale={stale}
                      locked={locked || readOnly}
                      admin={viewer?.Role === "Admin"}
                      resources={resourcesFor(connections)}
                      repository={route.repository}
                      select={(repository) => {
                        const next = { ...route, repository }
                        remember(next)
                        setRoute(next)
                      }}
                      dispatch={async (a) =>
                        !!owner && !!current?.active && !readOnly && perform(owner, a)
                      }
                    />
                  ) : page === "tasks" && s.Plan && route.section === "verification" ? (
                    <Verification
                      key={s.ID + "~" + s.Current.ID}
                      s={s}
                      stale={stale}
                      locked={locked || readOnly}
                      admin={viewer?.Role === "Admin"}
                      save={async (Choice) =>
                        !!owner &&
                        !!current?.active &&
                        !readOnly &&
                        perform(owner, { Op: "verification", Choice })
                      }
                      open={(task, feature) => {
                        const target: Route = {
                          page: "tasks",
                          id: route.id,
                          section: task ? "tasks" : "features",
                          task,
                          feature,
                        }
                        remember(target)
                        setRoute(target)
                      }}
                    />
                  ) : page === "tasks" && s.Plan && route.section === "features" ? (
                    <Features
                      admin={viewer?.Role === "Admin"}
                      approvals={() => selectProjectSection("approvals")}
                      key={s.ID + "~" + s.Current.ID + "~" + (route.feature || "")}
                      s={s}
                      locked={locked || readOnly}
                      selected={route.feature}
                      resources={resourcesFor(connections)}
                      dispatch={(a) =>
                        owner && current?.active && !readOnly
                          ? perform(owner, a)
                          : Promise.resolve(false)
                      }
                      open={(feature, task) => {
                        const next: Route = {
                          page: "tasks",
                          id: route.id,
                          section: task ? "tasks" : "features",
                          feature,
                          task,
                        }
                        remember(next)
                        setRoute(next)
                      }}
                    />
                  ) : page === "tasks" &&
                    s.Plan &&
                    (!route.section || route.section === "tasks") ? (
                    <TaskWorkspace
                      requestError={error}
                      resources={resourcesFor(connections)}
                      key={s.ID + "~" + s.Current.ID}
                      {...props}
                      dispatch={(a) =>
                        owner && current?.active && !readOnly
                          ? perform(owner, a)
                          : Promise.resolve(false)
                      }
                    />
                  ) : page === "tasks" && s.Plan ? (
                    <Board
                      section={route.section === "pipeline" ? "pipeline" : "resources"}
                      key={s.ID + s.Current.ID + section}
                      {...props}
                      catalog={catalog}
                      openDevelopment={openDevelopment}
                      resources={resourcesFor(connections)}
                    />
                  ) : (
                    <p>No board is available.</p>
                  )}
                </FeatureLayout>
              )}
            </div>
          )}
        </div>
      </PageNotices.Provider>
      {creating && !inaccessible && (
        <NewProject list={list} accept={newProject} close={() => create(false)} locked={blocked} />
      )}
      {pairing && state !== "denied" && (
        <PairMachine
          defaults={defaults}
          downloads={downloads}
          close={() => pair(false)}
          generate={() => request<string>("code")}
        />
      )}
      {revoke && !inaccessible && route.id === revoke.State.ID && (
        <Modal
          title={"Revoke access for " + revoke.State.Name + "?"}
          desc="The machine will lose its connection. Its assignments will stay offline. Rejoining requires a new pairing code and creates a new machine identity."
          close={() => {
            if (!saving) setRevoke(null)
          }}
        >
          {__PREVIEW__ && (
            <p className="text-sm">Access changes are disabled in this offline preview.</p>
          )}
          {!canRevoke && !saving && (
            <p role="status">Wait for the machine status to refresh before continuing.</p>
          )}
          {revokeError && (
            <div role="alert">
              <Tag v="destructive">{revokeError}</Tag>
            </div>
          )}
          <div className={line + " justify-end"}>
            <Button disabled={saving} variant="outline" onClick={() => setRevoke(null)}>
              Cancel
            </Button>
            <Button
              disabled={preview || !canRevoke || saving}
              variant="destructive"
              onClick={disconnect}
            >
              Revoke access
            </Button>
          </div>
        </Modal>
      )}
    </WorkspaceShell>
  )
}
createRoot(document.getElementById("root")!).render(<App />)
