import { sampleGates, sampleRun } from "./check-samples"
import { routeParams } from "./route-params"
import { sampleAdmin, sampleMember } from "./access-data"
import { sampleTasks, simulateTask } from "./task-samples"
import templates from "../packages/contracts/workflow-templates.json"
import { summarize } from "./directory"
import { emptyCatalog, stepKeys } from "./agent-data"
import type { AgentCatalog, Change } from "./types"
import type { Machine, Model, Task, Action, State, Project, Feature } from "./types"
const ago = (minutes: number) => new Date(Date.now() - minutes * 60000).toISOString()
type LocalBoard = Pick<State, "Plan" | "Tasks" | "Ideas" | "Path">
const exampleProof = {
  Head: "2be904a".padEnd(40, "1"),
  Commit: "e87af31".padEnd(40, "0"),
  MergedAt: ago(40),
}
const exampleProfile = (): import("./types").CheckProfile => ({
  Revision: 3,
  Branch: "main",
  Commit: exampleProof.Commit,
  Fingerprint: "f".repeat(64),
  Tools: ["Node.js", "TypeScript", "Vitest", "pnpm"],
  Tests: 24,
  Suggested: ["lint", "typecheck", "test:unit", "build", "test:integration"].map((Name) => ({
    Name,
    Directory: ".",
    Command: "pnpm",
    Args: ["run", Name],
    Required: Name !== "test:integration",
  })),
  Advice: {
    Agent: "qa-agent",
    Model: "gpt55-high",
    SpecRevision: 1,
    Strategy:
      "Test pagination with an empty result set and a repeated cursor. Run the integration suite against a disposable database.",
    Additional: [],
  },
})
const featureSamples: Feature[] = [
  {
    ID: "normalization",
    Acceptance: "combined",
    Review: { Manifest: "sample-scope", Heads: [exampleProof.Head, "c9e76bf".padEnd(40, "9")] },
    Title: "Consistent product names",
    Criteria:
      "Apply the same capitalization and whitespace rules in the catalog API and storefront. Preserve the original display name.",
    Priority: "P1",
    TaskIDs: ["2"],
    Links: { "github:1/142": ["2"] },
    FinalChanges: ["github:2/87"],
    Verification: "hybrid",
    Changes: [
      { Repository: "github:1", Branch: "main", Number: 142 },
      { Repository: "github:2", Branch: "main", Number: 87 },
    ],
    Evidence: [exampleProof, null],
    Revision: 2,
    Confirmed: false,
  },
  {
    ID: "search",
    Title: "Search results",
    Criteria: "Reject empty queries and return each product once.",
    Priority: "P1",
    TaskIDs: ["3", "4"],
    Links: { "github:1/146": ["3", "4"] },
    FinalChanges: ["github:1/146"],
    Verification: "hybrid",
    Changes: [{ Repository: "github:1", Branch: "main", Number: 146 }],
    Evidence: [null],
    Revision: 1,
    Confirmed: false,
  },
  {
    ID: "filters",
    Title: "Category filters",
    Criteria: "Allow shoppers to filter by category and sort by relevance.",
    Priority: "P2",
    TaskIDs: ["5", "6", "7"],
    Changes: [],
    Evidence: [],
    Revision: 1,
    Confirmed: false,
  },
  {
    ID: "errors",
    Title: "Error reference",
    Criteria: "Document each validation error with a working example.",
    Priority: "P3",
    TaskIDs: [],
    Changes: [],
    Evidence: [],
    Revision: 1,
    Confirmed: false,
  },
  {
    ID: "health",
    Title: "API health check",
    Criteria: "Return a successful response without accessing the search index.",
    Priority: "P2",
    TaskIDs: ["1"],
    Links: { "github:1/128": ["1"] },
    FinalChanges: ["github:1/128"],
    Verification: "hybrid",
    Changes: [{ Repository: "github:1", Branch: "main", Number: 128 }],
    Evidence: [exampleProof],
    Revision: 1,
    Confirmed: true,
  },
]
const saved = new Map<string, LocalBoard>()
function sampleBoard(p: Project): LocalBoard {
  const base = fixture().State
  const flow = templates[p.ID === "demo-03" ? 2 : 1]
  const tasks =
    p.ID === "demo-02"
      ? [
          "Update product filters",
          "Test keyboard navigation",
          "Refine empty results",
          "Add sorting options",
          "Display stock status",
        ]
      : p.ID === "demo-03"
        ? ["Validate cache keys", "Review origin policy", "Handle missing routes"]
        : [
            "Parse source rows",
            "Report duplicate records",
            "Validate required fields",
            "Write import summary",
          ]
  return {
    Path: "Sample workspace / " + p.Name,
    Ideas: [],
    Plan: {
      ...base.Plan!,
      Profiles: {},
      Features:
        p.ID === "demo-04" || p.ID === "demo-05"
          ? [
              {
                ...featureSamples[4],
                Title: "Import validation",
                Criteria: p.Goal,
                TaskIDs: tasks.map((_, i) => String(i + 1)),
              },
            ]
          : [],
      ResourceKeys: ["github:1", "github:2"],
      Kind: "connected",
      Title: p.Name,
      ID: p.ID,
      Workflow: flow,
      Roles: stepKeys(flow),
    },
    Tasks: tasks.map((title, i) => ({
      ...base.Tasks[0],
      Conversation: [],
      Results: [],
      Code: "",
      Decision: "",
      File: "",
      Engine: "",
      ID: String(i + 1),
      Title: title,
      Criteria: p.Goal,
      Status:
        p.ID === "demo-04" || p.ID === "demo-05" || i < (p.ID === "demo-02" ? 3 : 1)
          ? "accepted"
          : p.ID === "demo-03" && i === 1
            ? "blocked"
            : "backlog",
    })),
  }
}
export function clearDemoBoards() {
  saved.clear()
}
export function fixture(): Machine {
  const model = (ID: string, Engine: string, Name: string, Label: string, Effort = ""): Model => ({
    ID,
    Engine,
    Name,
    Label,
    Effort,
  })
  const stamp = (Value: string) => ({ Value, At: new Date().toISOString() })
  const task = (ID: string, Title: string, Status: string, Priority: string): Task => ({
    ID,
    Title,
    Status,
    Priority,
    Criteria: "Return HTTP 200 for a valid request. Return an empty list when no items match.",
    Results: [],
    Code: "",
    Engine: "",
    File: "",
    Decision: "",
  })
  const project = { ID: "demo-01", Name: "Catalog API", Goal: "Search and filter products by name" }
  return {
    Online: true,
    Pending: false,
    State: {
      ID: "sample",
      Name: "dev-node-01",
      Platform: "linux / amd64",
      Scope: "Sample repository / catalog",
      Version: 1,
      Path: "Sample workspace",
      Phase: "active",
      Current: project,
      Projects: [project, { ID: "demo-02", Name: "Storefront", Goal: "Improve the web catalog" }],
      Plan: {
        Profiles: { "github:1": exampleProfile() },
        Verifications: sampleGates.map(sampleRun),
        Knowledge: [
          {
            ID: "catalog",
            Kind: "Contract",
            Title: "Search pagination",
            Body: "Return up to 10 results per page.",
            Revision: 1,
            TaskIDs: ["5"],
          },
          {
            ID: "catalog",
            Kind: "Contract",
            Title: "Search pagination",
            Body: "Return up to 20 products per page. Use an opaque cursor for the next page. Omit the cursor on the last page.",
            Revision: 2,
            TaskIDs: ["5"],
          },
          {
            ID: "taxonomy",
            Kind: "Decision",
            Title: "Category identifiers",
            Body: "Match by category ID. Display names may change with locale.",
            Revision: 1,
            TaskIDs: ["6"],
          },
          {
            ID: "relevance",
            Kind: "Specification",
            Title: "Ranking and tie breaks",
            Body: "Rank exact matches first. Use the product ID as the final tie breaker.",
            Revision: 1,
            TaskIDs: ["7"],
          },
          {
            ID: "style",
            Kind: "Reference",
            Title: "API naming conventions",
            Body: "Use camelCase for public response fields.",
            Revision: 1,
            TaskIDs: [],
          },
        ],
        Features: structuredClone(featureSamples),
        Title: "Cloudflare Worker",
        ID: project.ID,
        Kind: "worker",
        Engine: "",
        Reason: "Separate steps cover code, infrastructure and functional review.",
        Workflow: templates[2],
        Roles: stepKeys(templates[2]),
      },
      Engines: [
        {
          Key: "claude",
          Label: "Claude Code",
          Login: "claude auth login",
          Release: "2.1.348",
          Installed: true,
        },
        {
          Key: "codex",
          Label: "Codex",
          Login: "codex login --device-auth",
          Release: "0.178.0",
          Installed: true,
        },
        { Key: "gemini", Label: "Gemini CLI", Login: "gemini", Release: "0.74.0", Installed: true },
        {
          Key: "opencode",
          Label: "OpenCode",
          Login: "opencode auth login --provider openai",
          Installed: true,
          Release: "1.19.6",
          ManagedVersion: "1.19.6",
        },
      ],
      Models: [
        model("opencode", "opencode", "openai/gpt-5.5", "OpenCode · GPT-5.5"),
        model("claude", "claude", "", "Claude default"),
        model("fable52-high", "claude", "claude-fable-5-2", "Claude Fable 5.2", "high"),
        model("opus55-high", "claude", "claude-opus-5-5", "Claude Opus 5.5", "high"),
        model("codex", "codex", "", "Codex default"),
        model("gpt55-high", "codex", "gpt-5.5", "GPT-5.5", "high"),
        model("gemini", "gemini", "", "Gemini default"),
        model("gemini35-flash", "gemini", "gemini-3.5-flash", "Gemini 3.5 Flash"),
      ],
      ShareExecutions: routeParams().get("runner") !== "private",
      SupportsConversation: true,
      SupportsProjectStatus: true,
      SupportsFeatures: true,
      SupportsWorkItems: true,
      SupportsWorkspaces: true,
      SupportsProfiles: true,
      SupportsChecks: true,
      SupportsPlanning: true,
      SupportsModelChecks: true,
      Quality: structuredClone(sampleGates),
      SupportsKnowledge: true,
      SupportsDecisions: true,
      SupportsDependencies: true,
      SupportsEvaluation: true,
      SupportsWorkflows: true,
      SupportsAgents: true,
      SupportsTools: true,
      InteractiveLogin: true,
      SupportsIntegrations: true,
      Auth: { claude: stamp("ok"), codex: stamp("ok"), gemini: stamp("ok"), opencode: stamp("ok") },
      Checked: { "fable52-high": stamp("ok"), "gpt55-high": stamp("ok") },
      Tasks: sampleTasks(task),
      Events: [
        {
          Actor: sampleAdmin,
          At: ago(3),
          ProjectID: project.ID,
          Text: "Code draft ready for human review",
        },
        {
          Actor: sampleMember,
          At: ago(26),
          ProjectID: "demo-02",
          Text: "Task added to the board · Update product filters",
        },
        { Actor: sampleMember, At: ago(45), ProjectID: project.ID, Text: "Reviewer · GPT-5.5" },
        { At: ago(65), Text: "Machine connected" },
      ],
      Error: "",
      Busy: "",
      Ideas: [],
      Using: "",
      Attempt: "",
      Next: "",
    },
  }
}
export function updateDemoTool(machine: Machine, key: string, operation: string) {
  const next = structuredClone(machine)
  const s = next.State
  const tool = s.Engines.find((e) => e.Key === key)
  if (!tool || !next.Online || next.Pending || s.Busy) return machine
  const At = new Date().toISOString()
  if (operation === "installCLI" && !tool.Installed) {
    tool.Installed = true
    tool.ManagedVersion = tool.Release
    s.Auth[key] = { Value: "login", At }
    s.Models.push(
      ...fixture().State.Models.filter(
        (m) => m.Engine === key && !s.Models.some((existing) => existing.ID === m.ID),
      ),
    )
  } else if (operation === "connectCLI" && tool.Installed) {
    s.Auth[key] = { Value: key === "gemini" ? "unknown" : "ok", At }
  }
  if (operation === "removeCLI" && tool.ManagedVersion) {
    tool.Installed = false
    tool.ManagedVersion = undefined
    s.Auth[key] = { Value: "missing", At }
    s.Models = s.Models.filter((m) => m.Engine !== key)
  }
  if (operation === "updateCLI" && tool.ManagedVersion) tool.ManagedVersion = tool.Release
  return next
}
export function simulate(
  machine: Machine,
  a: Action,
  resources?: import("./connection-data").SharedResource[],
  catalog: AgentCatalog = emptyCatalog(),
): Machine {
  if (a.Op.endsWith("CLI")) return updateDemoTool(machine, a.Choice || "", a.Op)
  const m = structuredClone(machine),
    s = m.State
  if (
    [
      "archiveProject",
      "restoreProject",
      "cancelProject",
      "reopenProject",
      "stopProjectJob",
    ].includes(a.Op)
  ) {
    const p = s.Projects.find((p) => p.ID === a.PlanID)
    if (!p) return machine
    if (a.Op === "stopProjectJob") {
      if (!s.Busy || s.BusyProjectID !== a.PlanID) return machine
      s.Busy = ""
      s.BusyProjectID = undefined
      for (const t of s.Tasks) if (t.Status === "running") t.Status = "error"
    }
    if (a.Op === "archiveProject" || a.Op === "restoreProject")
      p.Archived = a.Op === "archiveProject"
    if (a.Op === "cancelProject" || a.Op === "reopenProject") p.Canceled = a.Op === "cancelProject"
    const labels: Record<string, string> = {
      archiveProject: "Project archived",
      restoreProject: "Project restored",
      cancelProject: "Project canceled",
      reopenProject: "Project reopened",
      stopProjectJob: "Job stopped",
    }
    const At = ago(0)
    s.Events.unshift({
      Actor: sampleAdmin,
      At,
      ProjectID: p.ID,
      Text: labels[a.Op] + " · " + p.Name,
    })
    if (p.Stats) p.Stats.Updated = At
    s.Version++
    return m
  }
  if (["new", "open"].includes(a.Op) && s.Phase === "active") {
    const old = s.Projects.find((p) => p.ID === s.Current.ID)
    if (old) {
      old.Stats = summarize(s)
      saved.set(
        s.ID + "/" + old.ID,
        structuredClone({ Tasks: s.Tasks, Ideas: s.Ideas, Plan: s.Plan, Path: s.Path }),
      )
    }
  }
  if (s.Plan && a.Op === "knowledge" && a.Note) {
    const items = (s.Plan.Knowledge ||= [])
    const n = a.Note
    const previous = items.filter((item) => item.ID === n.ID).at(-1)
    const affected = new Set([...(n.TaskIDs || []), ...(previous?.TaskIDs || [])])
    affected.forEach((id) =>
      s.Tasks?.forEach((t) => {
        if (t.DependsOn?.includes(id)) affected.add(t.ID)
      }),
    )
    items.push({ ...n, ID: n.ID || "ref-" + items.length, Revision: n.Revision + 1 })
    for (const t of s.Tasks || [])
      if (affected.has(t.ID))
        Object.assign(t, {
          Status: "backlog",
          Code: "",
          Inputs: undefined,
          Results: [],
          Check: undefined,
          File: "",
          ApprovedRevision: "",
          Decision: "Project context changed. Run this task again.",
        })
    for (const f of s.Plan.Features || [])
      if (f.TaskIDs.some((id) => affected.has(id)))
        Object.assign(f, { Decision: undefined, Review: undefined })
    s.Version++
    return m
  }
  if (s.Plan && a.Op === "acceptance") {
    s.Plan.Acceptance = a.Choice as import("./types").Acceptance
    s.Version++
    return m
  }
  if (s.Plan && (a.Op === "authorizeMerge" || a.Op === "reviewHeads")) {
    const feature = s.Plan.Features?.find((f) => f.ID === a.FeatureID)
    if (feature && a.Op === "reviewHeads")
      feature.Review = {
        Manifest: "sample-scope",
        Heads: feature.Changes.map((_, i) => feature.Evidence[i]?.Head || exampleProof.Head),
      }
    if (
      feature &&
      a.Op === "authorizeMerge" &&
      feature.Review?.Manifest === a.Manifest &&
      a.Manifest
    )
      feature.Decision = {
        Manifest: a.Manifest,
        MergeAuthorizedAt: ago(0),
        AcceptedAt: feature.Acceptance === "combined" ? ago(0) : null,
      }
    s.Version++
    return m
  }
  if (s.Plan && a.Op === "runChecks") {
    const g = s.Quality?.find(
      (item) => item.Task === (a.TaskID || "") && item.Feature === (a.FeatureID || ""),
    )
    if (g) {
      g.Run = "check-" + (44 + s.Version)
      g.Status = "passed"
      g.Reason = "Sample checks passed."
      ;(s.Plan.Verifications ||= []).unshift(sampleRun(g))
      s.Version++
    }
    return m
  }
  if (s.Plan && a.Profile && (a.Op === "saveProfile" || a.Op === "scanProfile")) {
    const profiles = (s.Plan.Profiles ||= {})
    const { Repository, Branch, Revision, Policy, WithQA } = a.Profile
    const old = profiles[Repository]
    const profile = a.Op === "scanProfile" ? exampleProfile() : old
    if (a.Op === "scanProfile" && !WithQA) delete profile.Advice
    profiles[Repository] = {
      ...profile,
      Branch,
      Revision: Revision + 1,
      Policy: Policy || old?.Policy,
    }
    s.Version++
    return m
  }
  if (s.Plan && a.Op === "verification") {
    s.Plan.Verification = a.Choice as import("./types").VerificationMode
    s.Version++
    return m
  }
  if (s.Plan && a.FeatureID && ["planTasks", "decidePlan"].includes(a.Op)) {
    const f = s.Plan.Features?.find((x) => x.ID === a.FeatureID)
    if (!f) return machine
    if (a.Op === "planTasks") {
      f.Proposal = {
        ID: "demo-proposal-" + s.Version,
        Owner: "product-owner",
        Architect: "architect",
        Rounds: 1,
        Outcome:
          "Readers can identify each validation error and use a working request to resolve it.",
        Design:
          "Keep examples next to the API contract. Verify the published samples against the validation rules.",
        Question: "",
        Items: [
          {
            Title: "Describe validation errors",
            Criteria: "Each error has a cause and a fix.",
            Priority: "P1",
            Approach: "Map each error code to the field that triggered it.",
            Output: "document",
            Repository: "",
            After: [],
          },
          {
            Title: "Check request examples",
            Criteria: "Every example produces its documented result.",
            Priority: "P2",
            Approach: "Record results for valid and invalid requests.",
            Output: "report",
            Repository: "",
            After: [1],
          },
        ],
      }
    } else if (f.Proposal && f.Proposal.ID === a.Manifest) {
      if (a.Choice === "adopt") {
        const ids: string[] = []
        const p = f.Proposal
        for (const item of p.Items || []) {
          const id = "planned-" + (s.Tasks.length + 1)
          s.Tasks.push({
            ID: id,
            Brief: {
              Plan: p.ID,
              Feature: f.ID,
              Outcome: p.Outcome,
              Design: p.Design,
              Approach: item.Approach,
              Repository: item.Repository,
            },
            Title: item.Title,
            Priority: item.Priority,
            Criteria: item.Criteria,
            Output: item.Output,
            DependsOn: item.After?.map((n) => ids[n - 1]),
            Status: "backlog",
            Results: [],
            Decision: "",
            Code: "",
            File: "",
            Engine: "",
          })
          ids.push(id)
        }
        f.TaskIDs = [...(f.TaskIDs || []), ...ids]
        f.Revision++
      }
      delete f.Proposal
    }
    s.Version++
    return m
  }
  if (s.Plan && ["saveFeature", "checkMerge", "confirmFeature"].includes(a.Op)) {
    const features = (s.Plan.Features ||= [])
    const current = features.find((f) => f.ID === a.FeatureID)
    if (a.Op === "saveFeature" && a.Draft) {
      const updated = {
        ...a.Draft,
        ReportedBy: current?.ReportedBy || "Project admin",
        Acceptance: s.Plan.Acceptance || ("combined" as const),
        Review: undefined,
        Decision: undefined,
        Verification: s.Plan.Verification || ("hybrid" as const),
        ID: current?.ID || "local-" + (features.length + 1),
        Revision: (current?.Revision || 0) + 1,
        Confirmed: false,
        Evidence: a.Draft.Changes.map(() => null),
      }
      if (current) Object.assign(current, updated)
      else features.unshift(updated)
    } else if (current && a.Op === "checkMerge")
      current.Evidence[a.ChangeIndex || 0] = {
        ...exampleProof,
        Head: current.Review?.Heads[a.ChangeIndex || 0] || exampleProof.Head,
        Commit: "45c180f".padEnd(40, "9"),
      }
    else if (current && a.Op === "confirmFeature") current.Confirmed = true
    s.Version++
    s.Events.unshift({
      Actor: sampleAdmin,
      At: ago(0),
      ProjectID: s.Current.ID,
      Text: "Feature updated · " + (a.Draft?.Title || current?.Title),
    })
    return m
  }
  if (a.Op === "preview-run" && !a.Checkout)
    s.Quality = s.Quality?.filter((g) => g.Task !== a.TaskID)
  if (a.Op === "preview-run") {
    const g = s.Quality?.find((item) => item.Task === a.TaskID)
    if (g) {
      g.Status = "stale"
      g.Reason = "The draft changed. Run checks again."
    }
  }
  if (a.Op === "askTask" || a.Op.startsWith("preview-"))
    return simulateTask(m, a, catalog, resources)
  const choice = a.Choice || ""
  switch (a.Op) {
    case "new":
    case "back":
      s.Phase = "choose"
      s.Plan = undefined
      s.Current = { ID: "", Name: "", Goal: "" }
      s.Tasks = []
      s.Ideas = []
      s.Path = ""

      break
    case "connected": {
      const rows = (resources || []).filter((r) => a.ResourceKeys?.includes(r.key))
      const development = rows.filter((r) =>
        ["github", "gitlab", "azure"].includes(r.provider),
      ).length
      const cloud = rows.some((r) => r.provider === "cloudflare" || r.provider === "infisical")
      const flow = templates[development > 1 || cloud ? 2 : 1]
      s.Phase = "plan"
      s.Plan = {
        ID: "demo-connected",
        Title: "Connected project",
        Kind: "connected",
        Reason:
          "Review the selected project metadata with the proposed team. No CLI inventory is needed.",
        Workflow: flow,
        Roles: stepKeys(flow),
        Engine: "",
        ResourceKeys: a.ResourceKeys,
        Evidence: {
          Tools: [],
          Findings: rows.map((r) => ({ Source: r.product, Status: "read", Detail: r.label })),
        },
      }
      break
    }
    case "ready":
    case "explore": {
      const explore = a.Op === "explore",
        worker = choice === "worker"
      s.Phase = "plan"
      s.Plan = {
        Kind: explore ? "explore" : choice,
        Title: explore ? "Existing project" : worker ? "Cloudflare Worker" : "Node.js API",
        Workflow: templates[worker || explore ? 2 : 1],
        Roles: stepKeys(templates[worker || explore ? 2 : 1]),
        ID: "demo",
        Engine: "",
        Reason:
          worker || explore
            ? "Plan the change before implementation and review."
            : "For a single service, use one developer and an independent reviewer.",
      }
      if (explore) {
        s.Plan.Evidence = {
          Tools: ["git", "gh", "wrangler", "terraform"],
          Findings: [
            { Source: "Cloudflare", Status: "marker", Detail: "wrangler.toml" },
            { Source: "GitHub", Status: "unknown", Detail: "No repository selected." },
          ],
        }
        s.Events.unshift({
          Actor: sampleAdmin,
          At: new Date().toISOString(),
          Text: "Cude Runner completed read-only discovery",
        })
      }
      break
    }
    case "setWorkflow":
    case "recommend": {
      const w =
        a.Op === "recommend"
          ? templates[2]
          : [...catalog.Workflows, ...(catalog.WorkflowHistory || [])].find(
              (w) => w.ID === a.WorkflowID && w.Revision === a.WorkflowRevision,
            )
      if (w && s.Plan) {
        s.Plan.Workflow = w
        s.Plan.Roles = stepKeys(w)
        if (a.Op === "recommend") {
          s.Plan.Engine = a.ModelID || ""
          s.Plan.Reason =
            "Simulated recommendation. Use a design step to agree on interfaces before implementation and review."
        }
      }
      break
    }
    case "open": {
      const project = s.Projects.find((p) => p.ID === a.PlanID)!
      const board = saved.get(s.ID + "/" + project.ID) || sampleBoard(project)
      return { ...m, State: { ...s, ...structuredClone(board), Current: project, Phase: "active" } }
    }
    case "verify":
    case "refresh":
      for (const e of s.Engines)
        if (
          e.Installed &&
          s.Auth[e.Key]?.Value !== "login" &&
          ((!choice && e.Key !== "gemini") || choice === e.Key)
        )
          s.Auth[e.Key] = { Value: "ok", At: new Date().toISOString() }
      break
    case "planTasks":
      s.Ideas = [
        {
          Title: "Sort search results",
          Criteria: "Sort items with the same score by name.",
          Priority: "P2",
        },
      ]
      break
    case "dismiss":
      s.Ideas = []
      break
    case "add":
    case "idea": {
      const t = s.Tasks[0] || fixture().State.Tasks[0]
      s.Tasks.push({
        ...t,
        Conversation: [],
        EarlierTurns: false,
        Results: [],
        Code: "",
        Decision: "",
        File: "",
        Engine: "",
        ID: String(s.Tasks.length + 1),
        Title: a.Text || s.Ideas[0]?.Title || "New task",
        Output: a.Output,
        DependsOn: a.DependsOn,
        DependencyReady: false,
        Workspace: undefined,
        Check: undefined,
        Criteria: a.Criteria || s.Ideas[0]?.Criteria || "",
        Priority: a.Priority || "P2",
        Status: "backlog",
      })
      if (a.Op === "idea") s.Ideas = []
      break
    }
    case "edit": {
      const t = s.Tasks.find((t) => t.ID === a.TaskID)
      if (t) {
        Object.assign(t, {
          Output: a.Output,
          DependsOn: a.DependsOn,
          DependencyReady: false,
          Workspace: undefined,
          Code: "",
          Check: undefined,
          Title: a.Text,
          Priority: a.Priority,
          Criteria: a.Criteria,
        })
        if (t.Status === "waiting") Object.assign(t, { Status: "backlog", Code: "", Results: [] })
      }
      break
    }
  }
  return m
}
export function demoMachines() {
  const first = fixture(),
    second = fixture(),
    third = fixture()
  first.Records = { "demo-01": { ID: "history-sample", Revision: 7 } }
  if (routeParams().get("runner") === "offline") first.Online = false
  const s = second.State
  s.ID = "build"
  s.Name = "build-node-02"
  s.Platform = "linux / arm64"
  s.Engines = s.Engines.map((e) => ({ ...e, Installed: e.Key !== "claude" }))
  s.Models = s.Models.filter((m) => m.Engine !== "claude")
  s.Auth.claude.Value = "missing"
  s.Auth.gemini.Value = "unknown"
  s.Auth.opencode.Value = "login"
  s.Checked = { "gpt55-high": s.Checked["gpt55-high"] }
  const t = third.State
  t.ID = "edge"
  t.Name = "edge-node-03"
  t.Platform = "darwin / arm64"
  t.Engines = t.Engines.map((e) => ({ ...e, Installed: e.Key !== "codex" }))
  t.Models = t.Models.filter((m) => m.Engine !== "codex")
  t.Auth.codex.Value = "missing"
  t.Auth.opencode.Value = "login"
  t.Checked = { "fable52-high": t.Checked["fable52-high"] }
  for (const target of [s, t]) {
    target.Phase = "choose"
    target.Projects = []
    target.Tasks = []
    target.Events = []
    target.Current = { ID: "", Name: "", Goal: "" }
    target.Plan = undefined
    target.Path = ""
    target.Scope = "CLI inventory"
  }
  const store = first.State.Projects[1]
  store.Stats = summarize({ ...first.State, ...sampleBoard(store), Current: store })
  const gateway = {
    ID: "demo-03",
    Name: "Edge Gateway",
    Goal: "Cache public requests and validate origin rules",
  }
  const importer = {
    ID: "demo-04",
    Name: "Inventory Import",
    Goal: "Import stock levels from supplier files",
  }
  Object.assign(t, sampleBoard(gateway), {
    Current: gateway,
    Projects: [gateway],
    Phase: "active",
    Events: [
      { Actor: sampleMember, At: ago(14), ProjectID: gateway.ID, Text: "The task needs changes" },
      { At: ago(46), Text: "Machine connected" },
    ],
  })
  Object.assign(s, sampleBoard(importer), {
    Current: importer,
    Projects: [importer],
    Phase: "active",
    Events: [
      { Actor: sampleAdmin, At: ago(127), ProjectID: importer.ID, Text: "Approved version saved" },
      {
        Actor: sampleAdmin,
        At: ago(132),
        ProjectID: importer.ID,
        Text: "Code draft ready for human review",
      },
    ],
  })
  const example: Project = {
    ID: "demo-05",
    Name: "Supplier Import",
    Goal: "Validate product feeds before import",
    Archived: true,
  }
  example.Stats = summarize({ ...s, ...sampleBoard(example), Current: example })
  example.Stats.Updated = ago(2880)
  s.Projects.push(example)
  return [first, second, third]
}
export function demoCatalog() {
  const c = emptyCatalog(),
    [first, second, third] = demoMachines()
  const add = (m: Machine, AgentID: string, ...ids: string[]) =>
    c.Assignments.push({
      AgentID,
      Machine: m.State.ID,
      MachineName: m.State.Name,
      Profiles: ids.map((id) => m.State.Models.find((p) => p.ID === id)!),
    })
  add(first, "product-owner", "fable52-high", "gpt55-high", "gemini35-flash")
  add(second, "product-owner", "gpt55-high")
  const dev = c.Agents.find((a) => a.ID === "developer")!
  c.Agents = [
    ...c.Agents,
    {
      ...dev,
      ID: "frontend",
      Name: "Frontend Developer",
      Purpose: "Build accessible storefront interactions.",
      Instructions: "Focus on browser behavior, usability and accessibility.",
    },
    {
      ...dev,
      ID: "backend",
      Name: "Backend Developer",
      Purpose: "Implement API contracts and validation.",
      Instructions: "Validate inputs and cover the API error cases.",
      Revision: 2,
    },
  ]
  c.History = [
    { ...dev, ID: "backend", Name: "Backend Developer", Purpose: "Implement API contracts." },
  ]
  c.Teams = ["demo-01", "demo-02"].map((Project, i) => ({
    Machine: first.State.ID,
    Project,
    Revision: 1,
    Members: {
      "Product Owner": "product-owner",
      [i ? "standard.1.draft" : "planned.1.draft"]: i ? "frontend" : "backend",
    },
  }))
  add(first, "qa-agent", "gpt55-high")
  add(first, "frontend", "fable52-high", "gpt55-high")
  add(first, "backend", "gpt55-high", "opus55-high")
  add(first, "developer", "gpt55-high", "opus55-high")
  add(first, "reviewer", "opus55-high", "gpt55-high")
  add(first, "architect", "gemini35-flash")

  add(second, "developer", "gpt55-high")
  add(second, "reviewer", "gemini35-flash")
  add(third, "developer", "opus55-high")
  add(third, "architect", "gemini35-flash")
  add(third, "reviewer", "fable52-high")
  return c
}
export function changeDemo(c: AgentCatalog, list: Machine[], a: Change): AgentCatalog {
  if (a.Version !== c.Version) throw new Error("The catalog changed. Reopen this editor.")
  const next = structuredClone(c)
  if (a.Op === "create" || a.Op === "update") {
    const spec = { ...a.Spec! }
    if (
      next.Agents.some(
        (item) => item.Name.toLowerCase() === spec.Name.toLowerCase() && item.ID !== a.AgentID,
      )
    )
      throw new Error("This agent name is already in use.")
    spec.Revision++
    if (a.Op === "create") {
      spec.ID = "demo-" + (c.Version + 1)
      next.Agents.push(spec)
    } else {
      next.History = [...(next.History || []), next.Agents.find((item) => item.ID === spec.ID)!]
      next.Agents = next.Agents.map((item) => (item.ID === spec.ID ? spec : item))
    }
  } else if (a.Op === "assign") {
    const machine = list.find((m) => m.State.ID === a.Machine)!
    next.Assignments.push({
      Machine: machine.State.ID,
      MachineName: machine.State.Name,
      AgentID: a.AgentID,
      Profiles: [],
    })
  } else {
    const current = next.Assignments.find(
      (b) => b.Machine === a.Machine && b.AgentID === a.AgentID,
    )!
    if (a.Op === "configure") current.Profiles = a.Profiles!
    else next.Assignments = next.Assignments.filter((b) => b !== current)
  }
  next.Version++
  return next
}
