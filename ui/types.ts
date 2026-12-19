export type Model = { ID: string; Engine: string; Name: string; Effort: string; Label: string }
export type Health = { Value: string; At: string }
export type ToolDefaults = { Version: number; Tools: string[] }
export type Engine = {
  Key: string
  Label: string
  Login: string
  Installed: boolean
  ManagedVersion?: string
  Release?: string
}
export type ChangeRef = { Repository: string; Branch: string; Number: number }
export type Evidence = { Head: string; Commit: string; MergedAt: string }
export type VerificationMode = "strict" | "hybrid" | "autonomous"
export type TaskEvaluation = {
  TaskID: string
  FeatureID: string
  Policy: VerificationMode
  Current: string
  Result: "Ready" | "Waiting" | "Blocked" | "Unavailable"
  Check: string
  Required: number
  Merged: number
  Matched: number
  Reasons: string[] | null
}
export type Evaluation = {
  WorkBlocks?: Record<string, string>
  Scopes: { FeatureID: string; Reasons: string[] | null }[]
  ReadyScopes: number
  Rows: TaskEvaluation[]
  Current: number
  Verified: number
}
export type BugReport = {
  Severity: string
  Reproduction: string
  Version?: string
  Environment?: string
  Repository?: string
  Reference?: string
  Steps?: string
  Expected?: string
  Actual?: string
  Evidence?: string
  Cause?: string
  Fix?: string
  Regression?: string
  Exception?: string
  Heads?: string
  After?: string
}
export type WorkSpec = {
  Kind: string
  Related?: string
  Blocking?: boolean
  DependsOn?: string[]
  Bug?: BugReport
}
export type FeatureDraft = {
  Work?: WorkSpec
  FinalChanges?: string[]
  Links?: Record<string, string[]>
  Title: string
  Criteria: string
  Priority: string
  TaskIDs: string[]
  Changes: ChangeRef[]
}
export type Acceptance = "combined" | "separate"
export type Feature = FeatureDraft & {
  FindingID?: string
  ReportedBy?: string
  Proposal?: {
    Cause?: string
    Fix?: string
    ID: string
    Owner: string
    Architect: string
    Rounds: number
    Outcome: string
    Design: string
    Question: string
    Items:
      | (Idea & {
          Output: OutputKind
          Approach: string
          Repository: string
          After: number[] | null
        })[]
      | null
  }
  Acceptance?: Acceptance
  Review?: { Heads: string[]; Manifest: string }
  Decision?: { Manifest: string; MergeAuthorizedAt: string; AcceptedAt?: string | null }
  Verification?: VerificationMode
  ID: string
  Revision: number
  Confirmed: boolean
  Evidence: (Evidence | null)[]
}
export type ProjectStats = {
  VerifiedScope?: boolean
  Approved?: number
  FeatureCount?: number
  CompletedFeatures?: number
  Workflow?: Workflow
  Total: number
  Completed: number
  Review: number
  Attention: number
  Running: number
  Roles: string[]
  Updated: string
}
export type Project = {
  ID: string
  Name: string
  Goal: string
  Canceled?: boolean
  Archived?: boolean
  Stats?: ProjectStats
}
export type Idea = { Title: string; Criteria: string; Priority: string }
export type TaskTurn = {
  ID: string
  At: string
  Question: string
  Answer: string
  AgentID: string
  AgentName: string
  SpecRevision: number
  Engine: string
  Model: string
}
export type Checkout = { Repository: string; Branch: string; Paths: string[] }
export type OutputKind = "" | "document" | "report"
export type Task = Idea & {
  Brief?: {
    Plan: string
    Feature: string
    Outcome: string
    Design: string
    Approach: string
    Repository: string
  }
  Escalated?: boolean
  Inputs?: { ID: string; Revision: number; Checksum: string }[]
  DependsOn?: string[]
  DependencyReady?: boolean
  Output?: OutputKind
  DraftRevision?: string
  Check?: { Revision: string; Status: string; Label: string }
  Workspace?: Checkout & { Label: string; Commit: string; Revision: string; Changed: string[] }
  Conversation?: TaskTurn[]
  EarlierTurns?: boolean
  ID: string
  Status: string
  Engine: string
  Results: {
    AgentID?: string
    Role: string
    Text: string
    Model: string
    AgentName?: string
    SpecRevision?: number
  }[]
  Code: string
  File: string
  Decision: string
}
export type WorkflowPage = "library" | "templates" | "versions"
export type Step = { ID: string; Name: string; Kind: string; AgentID: string; When: string }
export type Workflow = { ID: string; Name: string; Revision: number; Steps: Step[] }
export type WorkflowChange = { Op: "workflow"; Version: number; Workflow: Workflow }
export type Note = {
  ID: string
  Title: string
  Kind: "Decision" | "Contract" | "Reference" | "Specification"
  Body: string
  TaskIDs: string[] | null
  Revision: number
}
export type Plan = {
  Verifications?: import("./check-runs").CheckRun[]
  Profiles?: Record<string, CheckProfile>
  Knowledge?: Note[]
  Acceptance?: Acceptance
  Verification?: VerificationMode
  Features?: Feature[]
  Workflow?: Workflow
  ResourceKeys?: string[]
  Title: string
  ID: string
  Engine: string
  Reason: string
  Roles: string[]
  Kind: string
  Evidence?: { Tools: string[]; Findings: { Source: string; Detail: string; Status: string }[] }
}
export type Machine = {
  Records?: Record<string, { ID: string; Revision: number }>
  RecordProblem?: string
  Online: boolean
  Pending: boolean
  State: State
}
export type State = {
  Scheduled?: boolean
  Slots?: number
  Capabilities?: string[]
  SupportsProfiles?: boolean
  SupportsModelChecks?: boolean
  SupportsPlanning?: boolean
  SupportsChecks?: boolean
  Checking?: boolean
  Quality?: import("./check-runs").Gate[]
  ShareExecutions?: boolean
  SupportsKnowledge?: boolean
  SupportsDecisions?: boolean
  SupportsDependencies?: boolean
  SupportsEvaluation?: boolean
  Evaluation?: Evaluation
  ID: string
  Name: string
  Platform: string
  Scope: string
  Phase: string
  Path: string
  Plan?: Plan
  Version: number
  Next: string
  Using: string
  Attempt: string
  Projects: Project[]
  Current: Project
  Engines: Engine[]
  Models: Model[]
  Auth: Record<string, Health>
  Checked: Record<string, Health>
  SupportsTools?: boolean
  InteractiveLogin?: boolean
  ToolErrors?: Record<string, string>
  SupportsIntegrations?: boolean
  SupportsConversation?: boolean
  SupportsFeatures?: boolean
  SupportsWorkItems?: boolean
  SupportsWorkspaces?: boolean
  SupportsProjectStatus?: boolean
  BusyProjectID?: string
  SupportsWorkflows?: boolean
  SupportsAgents: boolean
  Bindings?: Record<string, Binding>
  Assigned?: Binding[]
  Team?: ProjectTeam
  Events: import("./access-data").Entry[]
  Ideas: Idea[]
  Tasks: Task[]
  Error: string
  Busy: string
}
export type Action = {
  PlanRevision?: number
  PlanFiles?: Record<string, Checkout>
  Profile?: {
    Repository: string
    Branch: string
    Revision: number
    WithQA: boolean
    Policy?: CheckPolicy
  }
  Note?: Note
  Manifest?: string
  DependsOn?: string[]
  Output?: OutputKind
  Checkout?: Checkout
  DraftRevision?: string
  Draft?: FeatureDraft
  FeatureID?: string
  ChangeIndex?: number
  ResourceKeys?: string[]
  WorkflowID?: string
  WorkflowRevision?: number
  ModelID?: string
  Op: string
  Choice?: string
  Text?: string
  Recipient?: string
  MessageID?: string
  TaskID?: string
  Criteria?: string
  Priority?: string
  PlanID?: string
}
export type Send = (action: Action) => Promise<void>
export type MachinePanel = "auth" | "agents" | "access"
export type Page =
  | "projects"
  | "workflows"
  | "machines"
  | "activities"
  | "jobs"
  | "integrations"
  | "settings"
  | "machine"
  | "agents"
  | "team"
  | "tasks"
  | "setup"
  | "history"
export type Scenario =
  | "full"
  | "empty"
  | "loading"
  | "error"
  | "stale"
  | "denied"
  | "new"
  | "working"
  | "quota"
declare global {
  const __PREVIEW__: boolean
}
export type AgentSpec = {
  ID: string
  Name: string
  Role?: string
  Skills?: string
  Tools?: string
  Knowledge?: string
  Purpose: string
  Instructions: string
  Output: string
  Revision: number
}
export type Assignment = {
  AgentID: string
  Machine: string
  MachineName: string
  Profiles: Model[]
}
export type ProjectTeam = {
  Machine: string
  Project: string
  Members: Record<string, string>
  Revision: number
}
export type AgentCatalog = {
  Workflows: Workflow[]
  WorkflowHistory?: Workflow[]
  Teams?: ProjectTeam[]
  History?: AgentSpec[]
  Version: number
  Agents: AgentSpec[]
  Assignments: Assignment[]
}
export type Workspace = {
  Organizations?: import("./organization-switcher").Organizations
  Viewer?: import("./access-data").Actor
  Activity?: import("./access-data").Entry[]
  ToolDefaults?: ToolDefaults
  Downloads?: boolean
  Machines: Machine[]
  Catalog: AgentCatalog
}
export type Change = {
  Op: "create" | "update" | "assign" | "configure" | "unassign"
  AgentID: string
  Machine?: string
  Profiles?: Model[]
  Spec?: AgentSpec
  Version: number
}
export type TeamChange = {
  Op: "team"
  Version: number
  Machine: string
  Project: string
  Members: Record<string, string>
}
export type Binding = Assignment & { Spec: AgentSpec }
export type CatalogSave = (change: Change) => Promise<AgentCatalog>
export type CheckStep = {
  Name: string
  Directory: string
  Command: string
  Args: string[] | null
  Required: boolean
}
export type CheckPolicy = {
  MaximumDrop?: number
  RequireQA?: boolean
  RequireReview?: boolean
  Regression: "all-pass" | "no-new-regressions"
  MinimumCoverage: number
  Steps: CheckStep[]
}
export type CheckProfile = {
  Revision: number
  Branch: string
  Commit: string
  Fingerprint: string
  Tools: string[]
  Tests: number
  Suggested: CheckStep[]
  Advice?: {
    Agent: string
    Model: string
    SpecRevision: number
    Strategy: string
    Additional: CheckStep[]
  }
  Policy?: CheckPolicy
}
