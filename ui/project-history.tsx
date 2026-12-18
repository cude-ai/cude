import { useEffect, useRef, useState } from "react"
import { ArrowLeft, ChevronRight, History } from "lucide-react"
import { ListTable } from "./list-table"
import { Button } from "./components/ui/button"
import { between, line, statusLabel, Tag } from "./common"
import type { ProjectRow } from "./directory"
import type { Evaluation, Project, Scenario } from "./types"
import type { Entry } from "./access-data"
import { sampleEvaluation } from "./verification-samples"

type Revision = {
  Revision: number
  At: string
  Checksum: string
  Change: { Operation: string; Actor: Entry["Actor"]; TaskID: string; FeatureID: string }
  Project: Project
  Passed: number
  ReadyScopes: number
}
type Page = { Entries: Revision[]; Older: boolean }
type Detail = {
  Revision: number
  Project: Project
  Tasks: {
    ID: string
    Title: string
    Status: string
    Output: string
    Decision: string
    ApprovedRevision: string
  }[]
  Features: { ID: string; Title: string; Revision: number; Confirmed: boolean }[]
  Evaluation: Evaluation
}
type Props = {
  row: ProjectRow
  revision?: number
  select: (revision?: number) => void
  request: <T>(path: string, data: unknown) => Promise<T>
  state: Scenario
}
const labels: Record<string, string> = {
  import: "Project imported",
  install: "Project created",
  add: "Task added",
  edit: "Task updated",
  knowledge: "Project reference saved",
  acceptance: "Acceptance policy changed",
  authorizeMerge: "Merge authorization recorded",
  reviewHeads: "Request revisions checked",
  verification: "Verification policy changed",
  runChecks: "Quality gates evaluated",
  scanProfile: "Repository checks discovered",
  saveProfile: "Verification rules saved",
  accept: "Draft approved",
  reject: "Changes requested",
  task: "Agent run recorded",
  askTask: "Conversation updated",
  saveFeature: "Feature scope saved",
  checkMerge: "Merge verified",
  confirmFeature: "Feature accepted",
  setWorkflow: "Workflow changed",
  cancelProject: "Project canceled",
  reopenProject: "Project reopened",
  archiveProject: "Project archived",
  restoreProject: "Project restored",
  planTasks: "Planning result recorded",
  decidePlan: "Plan decision recorded",
  resolveBlock: "Task question answered",
  idea: "Suggestion accepted",
  dismiss: "Suggestion dismissed",
}
const formatTime = (time: string) =>
  new Date(time).toLocaleString("en-GB", {
    year: "numeric",
    day: "numeric",
    month: "short",
    hour: "2-digit",
    minute: "2-digit",
  })

function example(row: ProjectRow, revision: number | undefined, empty: boolean): Page | Detail {
  const s = row.host.State
  const operations = [
    "confirmFeature",
    "checkMerge",
    "accept",
    "saveFeature",
    "task",
    "add",
    "import",
  ]
  const revisionRows = sampleEvaluation(s)
  if (revision) {
    const shown = revisionRows.Rows.map((r, i) =>
      i === 0 && revision < 6
        ? {
            ...r,
            Current: "Approved locally",
            Result: "Waiting" as const,
            Merged: 0,
            Matched: 0,
            Reasons: ["Verify the linked merges in Features."],
          }
        : i === 0 && revision === 6
          ? { ...r, Current: "Approved locally" }
          : r,
    )
    return {
      Revision: revision,
      Project: row.project,
      Tasks: s.Tasks.map((t) => ({
        ...t,
        Decision: "",
        Output: t.Output || "",
        ApprovedRevision: "",
      })),
      Features: s.Plan?.Features || [],
      Evaluation: {
        ...revisionRows,
        Current: revision === 7 ? 1 : 0,
        Verified: revision >= 6 ? 1 : 0,
        Rows: shown,
      },
    }
  }
  return {
    Older: false,
    Entries: empty
      ? []
      : operations.map((operation, i) => {
          const actor = [
            "Maya Chen",
            "Jon Bell",
            "Nina Park",
            "Maya Chen",
            "Jon Bell",
            "Nina Park",
            "System",
          ][i]
          return {
            Revision: 7 - i,
            At: new Date(Date.UTC(2026, 11, 17, 14, 24 - i * 43)).toISOString(),
            Checksum: [
              "a7c91342",
              "891da721",
              "0eb19d9a",
              "204e13db",
              "7e7c927a",
              "eb1d1c57",
              "8d8a09f4",
            ][i].padEnd(64, "a"),
            Change: {
              Operation: operation,
              Actor: {
                Name: actor,
                ID: "user-" + i,
                Role: "Member",
                Email: "",
                Method: i === 6 ? "Local" : "OIDC",
              },
              TaskID: "",
              FeatureID: "",
            },
            Project: {
              ...row.project,
              Stats: {
                Total: 8,
                Approved: 2,
                FeatureCount: 5,
                Completed: i === 0 ? 1 : 0,
                Review: 1,
                Running: 0,
                Attention: 1,
                Roles: [],
                Updated: "",
              },
            },
            Passed: i < 2 ? 1 : 0,
            ReadyScopes: i < 2 ? 1 : 0,
          }
        }),
  }
}
export function ProjectHistory({ row, revision, select, request, state }: Props) {
  const ref = row.host.Records?.[row.project.ID]
  const [page, setPage] = useState<Page>()
  const [detail, setDetail] = useState<Detail>()
  const [problem, setProblem] = useState("")
  const [reload, retry] = useState(0)
  const [before, older] = useState(0)
  const [loading, busy] = useState(false)
  const heading = useRef<HTMLHeadingElement>(null)
  const selected = useRef<number | undefined>(undefined)
  const revisionKey = revision || 0
  useEffect(() => {
    let active = true
    setProblem("")
    if (!ref) return
    busy(true)
    const input = {
      ID: ref.ID,
      Machine: row.host.State.ID,
      Project: row.project.ID,
      Revision: revisionKey,
      Before: revisionKey ? 0 : before,
    }
    const result = __PREVIEW__
      ? Promise.resolve(example(row, revision, state === "empty"))
      : request<Page | Detail>("records", input)
    result
      .then((data) => {
        if (!active) return
        if ("Entries" in data) setPage(data)
        else setDetail(data)
      })
      .catch((e) => {
        if (active)
          setProblem(
            e.message === "denied"
              ? "Sign in again to view project history."
              : "Could not read the saved revision. Check the Hub connection.",
          )
      })
      .finally(() => {
        if (active) busy(false)
      })
    return () => {
      active = false
    }
  }, [ref?.ID, revisionKey, before, reload, __PREVIEW__ ? state : null])
  useEffect(() => {
    if (revision) {
      selected.current = revision
      heading.current?.focus()
    } else if (selected.current && page) {
      document.getElementById("revision-" + selected.current)?.focus()
      selected.current = undefined
    }
  }, [revision, page])
  const current = detail?.Revision === revision ? detail : undefined
  const latest = page?.Entries[0]?.Revision
  const list = () => {
    older(0)
    retry((n) => n + 1)
  }
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid gap-1">
          {revision && (
            <Button variant="ghost" className="w-fit" onClick={() => select()}>
              <ArrowLeft />
              All revisions
            </Button>
          )}
          <h1 ref={heading} tabIndex={-1}>
            {revision ? "Revision " + revision : "Project history"}
          </h1>
          <p className="text-sm">
            {row.project.Name} · {row.host.State.Name}
          </p>
        </div>
        <Tag v={row.host.Online ? "neutral" : "warning"}>
          {row.host.Online ? "Read only" : "Runner offline"}
        </Tag>
      </header>
      {row.host.RecordProblem && <p role="alert">{row.host.RecordProblem}</p>}
      {!ref ? (
        <p role="status">No Hub record yet. Connect an updated runner to import this project.</p>
      ) : (
        <>
          <div className={line + " gap-3 rounded-lg border px-4 py-3 text-sm"}>
            <History aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
            <p>
              {state === "stale"
                ? "The Hub connection is stale. Showing the last loaded data."
                : !row.host.Online
                  ? "Saved on the Hub. You can inspect past decisions while the runner is offline."
                  : "Saved on the Hub. Opening a revision keeps the current board unchanged."}
            </p>
            {!revision && !!latest && ref.Revision > latest && (
              <Button size="sm" variant="outline" onClick={list}>
                Show latest
              </Button>
            )}
          </div>
          {problem && (
            <div role="alert" className={between}>
              <span>{problem}</span>
              <Button variant="outline" onClick={() => retry((n) => n + 1)}>
                Retry
              </Button>
            </div>
          )}
          {loading && <p role="status">Loading project history…</p>}
          {revision
            ? current && (
                <>
                  <div className={line}>
                    <strong>
                      {current.Evaluation.Current} completed · {current.Evaluation.Verified} passed
                    </strong>
                    <span className="text-sm text-muted-foreground">
                      Recorded checks for this revision
                    </span>
                  </div>
                  <ListTable
                    label="Revision tasks"
                    rows={current.Evaluation.Rows}
                    rowKey={(r) => r.TaskID}
                    searchText={(r) =>
                      [
                        current.Tasks.find((t) => t.ID === r.TaskID)?.Title,
                        ...(r.Reasons || []),
                      ].join(" ")
                    }
                    filters={[{ label: "Result", all: "All results", value: (r) => r.Result }]}
                    empty="No tasks in this revision."
                    columns={[
                      {
                        title: "Task",
                        cell: (r) => (
                          <div className="grid gap-1">
                            <strong>
                              {current.Tasks.find((t) => t.ID === r.TaskID)?.Title || r.TaskID}
                            </strong>
                            <span className="text-xs text-muted-foreground">
                              {current.Features.find((f) => f.ID === r.FeatureID)?.Title ||
                                "Unassigned"}
                            </span>
                          </div>
                        ),
                      },
                      {
                        title: "Status",
                        cell: (r) =>
                          ["Completed", "Approved locally"].includes(r.Current)
                            ? r.Current
                            : statusLabel(r.Current),
                      },
                      {
                        title: "Evidence",
                        cell: (r) => (
                          <div className="grid gap-1">
                            {r.Check}
                            <span className="text-xs text-muted-foreground">
                              {r.Required
                                ? r.Merged + " of " + r.Required + " merged"
                                : "No linked changes"}
                            </span>
                          </div>
                        ),
                      },
                      {
                        title: "Result",
                        cell: (r) => (
                          <Tag
                            v={
                              r.Result === "Ready"
                                ? "success"
                                : r.Result === "Blocked"
                                  ? "destructive"
                                  : r.Result === "Unavailable"
                                    ? "warning"
                                    : "neutral"
                            }
                          >
                            {r.Result}
                          </Tag>
                        ),
                      },
                      {
                        title: "Review notes",
                        className: "md:w-[30%]",
                        cell: (r) => (
                          <span>
                            {[
                              current.Tasks.find((t) => t.ID === r.TaskID)?.Decision,
                              ...(r.Reasons || []),
                            ]
                              .filter(Boolean)
                              .join(" ") || "All recorded checks passed."}
                          </span>
                        ),
                      },
                    ]}
                  />
                </>
              )
            : page && (
                <>
                  <ListTable
                    label="Project revisions"
                    scope="revisions"
                    rows={page.Entries}
                    rowKey={(r) => r.Revision}
                    searchText={(r) =>
                      [
                        r.Revision,
                        labels[r.Change.Operation],
                        r.Change.Actor?.Name,
                        r.Change.Actor?.Email,
                        r.Checksum,
                      ].join(" ")
                    }
                    filters={[
                      {
                        label: "Change type",
                        all: "All changes",
                        value: (r) => labels[r.Change.Operation] || "Project updated",
                      },
                      {
                        label: "Recorded by",
                        all: "All users",
                        value: (r) => r.Change.Actor?.Name || "Unknown",
                      },
                    ]}
                    empty="No revisions have been saved yet."
                    columns={[
                      {
                        title: "Revision",
                        cell: (r) => (
                          <div className="grid justify-items-start gap-1">
                            <button
                              className="rounded-sm font-medium hover:underline focus-visible:outline-2 focus-visible:outline-ring"
                              id={"revision-" + r.Revision}
                              onClick={() => select(r.Revision)}
                            >
                              Revision {r.Revision}
                            </button>
                            <time className="text-xs text-muted-foreground" dateTime={r.At}>
                              {formatTime(r.At)}
                            </time>
                          </div>
                        ),
                      },
                      {
                        title: "Change",
                        cell: (r) => (
                          <span className="font-medium">
                            {labels[r.Change.Operation] || "Project updated"}
                          </span>
                        ),
                      },
                      {
                        title: "Recorded by",
                        cell: (r) => (
                          <div className="grid gap-1">
                            <span>{r.Change.Actor?.Name || "Unknown"}</span>
                            <span className="text-xs text-muted-foreground">
                              {r.Change.Actor?.Email ||
                                (r.Change.Actor?.Name === "System"
                                  ? "Import"
                                  : r.Change.Actor?.Method)}
                            </span>
                          </div>
                        ),
                      },
                      {
                        title: "Tasks complete",
                        cell: (r) =>
                          r.Project.Stats
                            ? r.Project.Stats.Completed + " of " + r.Project.Stats.Total
                            : "Unavailable",
                      },
                      {
                        title: "Checks passed",
                        cell: (r) => (
                          <div className={between}>
                            <span>
                              {r.Passed} of {r.Project.Stats?.Total ?? "unknown"}
                            </span>
                            <Button
                              variant="ghost"
                              size="icon"
                              aria-label={"Inspect revision " + r.Revision}
                              onClick={() => select(r.Revision)}
                            >
                              <ChevronRight />
                            </Button>
                          </div>
                        ),
                      },
                    ]}
                  />
                  {page.Older && (
                    <div className={line}>
                      <Button
                        variant="outline"
                        disabled={loading}
                        onClick={() => older(page.Entries.at(-1)!.Revision)}
                      >
                        Older revisions
                      </Button>
                      <p className="text-sm">Filters apply to the 30 revisions shown.</p>
                    </div>
                  )}
                </>
              )}
        </>
      )}
    </section>
  )
}
