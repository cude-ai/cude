import {
  newWork,
  workViews,
  workName,
  workStage,
  kinds,
  WorkDetails,
  LinksEditor,
  BugFields,
} from "./work-items"
import { Planning } from "./feature-planning"
import { useCheckout } from "./repository-draft"
import type { Checkout, Task } from "./types"
import { useState, type FormEvent } from "react"
import {
  ArrowLeft,
  ChevronRight,
  GitMerge,
  GitPullRequest,
  Plus,
  Pencil,
  Check,
  X,
} from "lucide-react"
import { ListTable } from "./list-table"
import { Tag, Modal, Status, between, line, fmt } from "./common"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Checkbox } from "./components/ui/checkbox"
import { Textarea } from "./components/ui/textarea"
import { NativeSelect } from "./components/ui/native-select"
import type { State, Feature, FeatureDraft, Action, ChangeRef } from "./types"
import type { SharedResource } from "./connection-data"
import { progress } from "./feature-data"

type Props = {
  admin: boolean
  approvals: () => void
  s: State
  selected?: string
  locked: boolean
  resources?: SharedResource[]
  dispatch: (action: Action) => Promise<boolean>
  open: (feature?: string, task?: string) => void
}
type Editor = { version: number; draft: FeatureDraft; id?: string }

function FeatureStatus({ value }: { value: string }) {
  const variant =
    value === "Completed"
      ? "success"
      : value === "Planning"
        ? "neutral"
        : value.startsWith("Needs")
          ? "warning"
          : "info"
  return <Tag v={variant}>{value}</Tag>
}

export function Features({
  admin,
  approvals,
  s,
  selected,
  locked,
  resources,
  dispatch,
  open,
}: Props) {
  const rows = s.Plan?.Features || []
  const tasks = s.Tasks || []
  const current = rows.find((f) => f.ID === selected)
  const [files, scopeFiles] = useState<Record<string, Checkout>>({})
  const [scopeTask, setScopeTask] = useState<Task>()
  const [editor, edit] = useState<Editor>()
  const [accept, confirm] = useState<number>()
  const [sending, send] = useState(false)
  const [notice, report] = useState("")
  const readonly = locked || sending || !s.SupportsFeatures
  const repos = resources?.filter(
    (r) =>
      ["github", "gitlab"].includes(r.provider) &&
      (s.Plan?.Kind !== "connected" || s.Plan.ResourceKeys?.includes(r.key)),
  )
  const repo = (ch: ChangeRef) =>
    repos?.find((r) => r.key === ch.Repository)?.label || ch.Repository
  const begin = (f?: Feature) => {
    report("")
    edit({
      version: s.Version,
      id: f?.ID,
      draft: f
        ? {
            Work: f.Work,
            Title: f.Title,
            Criteria: f.Criteria,
            Priority: f.Priority,
            TaskIDs: f.TaskIDs || [],
            Changes: f.Changes || [],
            Links: f.Links,
            FinalChanges: f.FinalChanges,
          }
        : {
            Work: s.SupportsWorkItems ? newWork() : undefined,
            Title: "",
            Criteria: "",
            Priority: "P2",
            TaskIDs: [],
            Changes: [],
          },
    })
  }
  const submit = async (a: Action) => {
    if (readonly) return false
    send(true)
    report("")
    try {
      if (await dispatch(a)) {
        edit(undefined)
        confirm(undefined)
        report(
          __PREVIEW__
            ? "Updated in this offline preview only."
            : a.Op === "approvePlan"
              ? "Plan approved. Track eligible work and prerequisites in Jobs."
              : a.Op === "planTasks"
                ? "Planning requested. Track the job in Jobs and return here for the proposal."
                : a.Op === "decidePlan"
                  ? "Plan decision sent. Check the updated scope before starting work."
                  : "Request sent to the runner.",
        )
        return true
      } else report("Could not save this action. Check the latest project status.")
      return false
    } finally {
      send(false)
    }
  }
  const stats = (f: Feature) => {
    const result = progress(f, tasks)
    return { ...result, status: workStage(f, result.status) }
  }
  const details = current && stats(current)
  const checksOpen =
    !!current?.Acceptance &&
    !__PREVIEW__ &&
    !s.Evaluation?.Scopes.some((row) => row.FeatureID === current.ID && !row.Reasons?.length)
  const needed = current && tasks.filter((t) => current.TaskIDs?.includes(t.ID))
  const changes =
    current?.Changes?.map((change, index) => ({
      change,
      index,
      proof: current.Evidence?.[index],
    })) || []
  const title = "Work Items"
  return (
    <section className="grid min-w-0 gap-5">
      {selected ? (
        <div>
          <Button size="sm" variant="ghost" className="-ml-2" onClick={() => open()}>
            <ArrowLeft />
            All work items
          </Button>
        </div>
      ) : null}
      {!s.SupportsFeatures && (
        <div>
          <Tag v="warning">Update Cude Runner to manage work items.</Tag>
        </div>
      )}
      {selected && !current ? (
        <h1>Work item unavailable</h1>
      ) : current && details ? (
        <>
          <header className={between}>
            <div className="grid gap-1">
              <div className={line}>
                <h1>{current.Title}</h1>
                <FeatureStatus value={details.status} />
              </div>
              <p className="text-sm">
                {s.Current.Name} · {workName(current)} · {current.Priority} · Scope v
                {current.Revision}
              </p>
            </div>
            {s.Scheduled &&
              admin &&
              !current.Confirmed &&
              !current.Proposal &&
              needed?.some((t) => t.Status === "backlog") && (
                <Button
                  disabled={readonly}
                  onClick={() =>
                    submit({
                      Op: "approvePlan",
                      FeatureID: current.ID,
                      PlanRevision: current.Revision,
                      PlanFiles: Object.fromEntries(
                        Object.entries(files).filter(([id]) =>
                          needed.some((t) => t.ID === id && t.Status === "backlog"),
                        ),
                      ),
                    })
                  }
                >
                  Approve development plan
                </Button>
              )}
            {!current.Confirmed && (
              <Button
                variant="outline"
                disabled={readonly || !!current.Proposal}
                onClick={() => begin(current)}
              >
                <Pencil />
                Edit scope
              </Button>
            )}
          </header>
          <WorkDetails
            f={current}
            rows={rows}
            open={open}
            reason={s.Evaluation?.WorkBlocks?.[current.ID]}
          />
          {scopeTask && (
            <FileScope
              key={scopeTask.ID}
              s={s}
              task={scopeTask}
              resources={
                scopeTask.Brief?.Repository
                  ? resources?.filter((x) => x.key === scopeTask.Brief?.Repository)
                  : resources
              }
              close={() => setScopeTask(undefined)}
              choose={(c) => {
                const next = { ...files }
                if (c) next[scopeTask.ID] = c
                else delete next[scopeTask.ID]
                scopeFiles(next)
                setScopeTask(undefined)
              }}
            />
          )}
          <section className="grid min-w-0 gap-2 rounded-lg border p-4">
            <h2 className="text-base">Acceptance criteria</h2>
            <p className="whitespace-pre-wrap text-sm">{current.Criteria}</p>
            {s.Quality?.find((g) => g.Feature === current.ID) && (
              <p className="text-sm">
                Quality gate · {s.Quality.find((g) => g.Feature === current.ID)?.Status} · See Check
                runs for details.
              </p>
            )}
            {s.Evaluation?.Scopes.find((scope) => scope.FeatureID === current.ID)?.Reasons?.map(
              (reason) => (
                <p key={reason} className="text-sm">
                  {reason}
                </p>
              ),
            )}
            {s.SupportsEvaluation && (
              <p className="text-xs text-muted-foreground">
                Merge verification ·{" "}
                {current.Verification
                  ? current.Verification[0].toUpperCase() + current.Verification.slice(1)
                  : "Legacy scope"}
              </p>
            )}
          </section>
          {(s.Scheduled || __PREVIEW__) && s.SupportsPlanning && !current.Confirmed && (
            <Planning
              key={current.ID + (current.Proposal?.ID || "")}
              tasks={tasks}
              admin={admin}
              feature={current}
              locked={readonly}
              submit={submit}
            />
          )}
          <section className="grid min-w-0 gap-3">
            <div className={between}>
              <h2>Required tasks</h2>
              <p className="text-sm">
                {details.approved} of {needed?.length} approved locally
              </p>
            </div>
            <ListTable
              label="Required tasks"
              rows={needed || []}
              rowKey={(t) => t.ID}
              searchText={(t) => t.Title}
              filters={[{ label: "Task status", all: "All statuses", value: (t) => t.Status }]}
              empty="Edit the scope to link tasks from this project."
              columns={[
                {
                  title: "Task",
                  cell: (t) => (
                    <button
                      type="button"
                      className="text-left font-medium underline-offset-4 after:absolute after:inset-0 hover:underline"
                      onClick={() => open(undefined, t.ID)}
                    >
                      {t.Title}
                      {t.Brief?.Repository && (
                        <span className="block text-xs text-muted-foreground">
                          {t.Brief.Repository}
                        </span>
                      )}
                    </button>
                  ),
                },
                { title: "Priority", cell: (t) => t.Priority },
                ...(s.Scheduled && admin && !current.Confirmed
                  ? [
                      {
                        title: "Plan source",
                        cell: (t: Task) =>
                          t.Status === "backlog" && !t.Output ? (
                            <Button
                              className="relative z-10"
                              variant="outline"
                              size="sm"
                              onClick={() => setScopeTask(t)}
                            >
                              {files[t.ID] ? files[t.ID].Paths.length + " files" : "Select files"}
                            </Button>
                          ) : (
                            "—"
                          ),
                      },
                    ]
                  : []),
                {
                  title: "Local review",
                  cell: (t) =>
                    t.Status === "accepted" ? (
                      <Tag v="success">Approved locally</Tag>
                    ) : (
                      <Status value={t.Status} />
                    ),
                },
                {
                  title: "",
                  cell: () => <ChevronRight className="size-4 text-muted-foreground" aria-hidden />,
                },
              ]}
            />
          </section>
          <section className="grid min-w-0 gap-3">
            <div className={between}>
              <h2>Required merges</h2>
              <p className="text-sm">
                {details.merged} of {changes.length} verified
              </p>
            </div>
            <ListTable
              label="Changes"
              rows={changes}
              rowKey={(r) => r.index}
              searchText={(r) =>
                [repo(r.change), r.change.Branch, r.change.Number, r.proof?.Commit].join(" ")
              }
              filters={[
                {
                  label: "Merge verification",
                  all: "All states",
                  value: (r) => (r.proof ? "Verified" : "Unverified"),
                },
              ]}
              empty="Edit the scope to add a pull request or merge request."
              columns={[
                {
                  title: "Repository",
                  cell: ({ change, index }) => (
                    <div>
                      <strong>{repo(change)}</strong>
                      {current.Review?.Heads[index] && (
                        <details className="text-xs">
                          <summary>Reviewed commit</summary>
                          <code className="block max-w-48 wrap-anywhere">
                            {current.Review.Heads[index]}
                          </code>
                        </details>
                      )}
                      <p className="text-xs">
                        {change.Repository.startsWith("github:") ? "GitHub PR #" : "GitLab MR !"}
                        {change.Number}
                      </p>
                      {s.SupportsEvaluation && (
                        <p className="mt-1 text-xs">
                          {current.FinalChanges?.includes(
                            change.Repository + "/" + change.Number,
                          ) && "Final change · "}
                          {current.Links?.[change.Repository + "/" + change.Number]
                            ?.map((id) => tasks.find((t) => t.ID === id)?.Title)
                            .join(", ") || "No linked tasks"}
                        </p>
                      )}
                    </div>
                  ),
                },
                {
                  title: "Target branch",
                  cell: (r) => <code className="text-xs">{r.change.Branch}</code>,
                },
                {
                  title: "Merge",
                  cell: ({ proof }) =>
                    proof ? (
                      <>
                        <Tag v="success">Verified</Tag>
                        <p className="mt-1 text-xs">{fmt(proof.MergedAt)}</p>
                      </>
                    ) : (
                      <Tag v="neutral">Unverified</Tag>
                    ),
                },
                {
                  title: "Actions",
                  cell: ({ index, proof }) =>
                    proof ? (
                      <div className="grid justify-items-end gap-1">
                        <details className="text-xs">
                          <summary className="font-mono">{proof.Commit.slice(0, 7)}</summary>
                          <div className="max-w-40 text-left">
                            Source {proof.Head}
                            <br />
                            Merged {proof.Commit}
                          </div>
                        </details>
                        {s.SupportsEvaluation &&
                          !current.Confirmed &&
                          current.Links?.[
                            changes[index].change.Repository + "/" + changes[index].change.Number
                          ]?.length && (
                            <Button
                              variant="outline"
                              size="sm"
                              disabled={readonly}
                              aria-label={"Recheck merge " + changes[index].change.Number}
                              onClick={() =>
                                submit({
                                  Op: "checkMerge",
                                  FeatureID: current.ID,
                                  ChangeIndex: index,
                                })
                              }
                            >
                              Recheck
                            </Button>
                          )}
                      </div>
                    ) : (
                      <Button
                        variant="outline"
                        size="sm"
                        aria-label={"Verify merge " + changes[index].change.Number}
                        disabled={readonly}
                        onClick={() =>
                          submit({ Op: "checkMerge", FeatureID: current.ID, ChangeIndex: index })
                        }
                      >
                        <GitPullRequest />
                        {__PREVIEW__ ? "Simulate check" : "Verify merge"}
                      </Button>
                    ),
                },
              ]}
            />
          </section>
          <footer className={between + " border-t pt-4"}>
            <p className="max-w-xl text-sm">
              {current.Confirmed
                ? "All required tasks, merges and acceptance criteria are confirmed."
                : current.Acceptance && !current.Decision
                  ? "Review the request revisions in Approvals before confirming the work item."
                  : details.ready
                    ? checksOpen
                      ? "Resolve outstanding requirements in Verification first."
                      : current.Decision?.AcceptedAt
                        ? "Acceptance recorded. Verify the merged revisions to finish."
                        : "Review the merged revisions against the acceptance criteria."
                    : "Approve all required tasks and verify every merge before confirming acceptance."}
            </p>
            {!current.Confirmed && current.Acceptance && !current.Decision ? (
              <Button variant="outline" onClick={approvals}>
                Open approvals
              </Button>
            ) : (
              !current.Confirmed && (
                <Button
                  disabled={!admin || readonly || checksOpen || !details.ready}
                  onClick={() => confirm(s.Version)}
                >
                  <Check />
                  {current.Decision?.AcceptedAt ? "Verify and complete" : "Confirm acceptance"}
                </Button>
              )
            )}
          </footer>
        </>
      ) : (
        <>
          <header className={between}>
            <div className="grid gap-1">
              <h1>{title}</h1>
              <p className="text-sm">Track required tasks and merges for {s.Current.Name}.</p>
            </div>
            <Button id="add-feature" disabled={readonly} onClick={() => begin()}>
              <Plus />
              New work item
            </Button>
          </header>
          <ListTable
            label="Work items"
            segments={workViews}
            scope="features"
            rows={rows}
            rowKey={(f) => f.ID}
            searchText={(f) =>
              [
                f.Title,
                f.Criteria,
                workName(f),
                f.ReportedBy,
                ...Object.values(f.Work?.Bug || {}),
              ].join(" ")
            }
            filters={[
              {
                label: "Severity",
                all: "All severities",
                value: (f) => f.Work?.Bug?.Severity || "Unspecified",
              },
              { label: "Work item status", all: "All statuses", value: (f) => stats(f).status },
              { label: "Work item priority", all: "All priorities", value: (f) => f.Priority },
            ]}
            empty="Create a work item to group tasks and track the changes that must merge."
            columns={[
              {
                title: "Work item",
                className: "w-[34%]",
                cell: (f) => (
                  <div>
                    <button
                      type="button"
                      className="text-left font-semibold underline-offset-4 after:absolute after:inset-0 hover:underline"
                      aria-label={"Open " + f.Title}
                      onClick={() => open(f.ID)}
                    >
                      {f.Title}
                    </button>
                    <p className="mt-1 text-xs">
                      {workName(f)}
                      {f.Work?.Bug ? " · " + f.Work.Bug.Severity : ""}
                      {f.FindingID ? " · Review" : ""}
                    </p>
                  </div>
                ),
              },
              { title: "Priority", cell: (f) => f.Priority },
              {
                title: "Tasks approved",
                cell: (f) =>
                  f.TaskIDs?.length ? (
                    <span className="tabular-nums">
                      {stats(f).approved} / {f.TaskIDs.length}
                    </span>
                  ) : (
                    <p>None linked</p>
                  ),
              },
              {
                title: "Merges verified",
                cell: (f) =>
                  f.Changes?.length ? (
                    <span className={line + " tabular-nums"}>
                      <GitMerge className="size-3.5 text-muted-foreground" />
                      {stats(f).merged} / {f.Changes.length}
                    </span>
                  ) : (
                    <p>None linked</p>
                  ),
              },
              { title: "Status", cell: (f) => <FeatureStatus value={stats(f).status} /> },
              {
                title: "",
                cell: () => (
                  <ChevronRight aria-hidden className="ml-auto size-4 text-muted-foreground" />
                ),
              },
            ]}
          />
        </>
      )}
      {notice && !editor && (
        <p role="status" className="text-sm">
          {notice}
        </p>
      )}
      {editor && (
        <FeatureForm
          state={s}
          editor={editor}
          close={() => edit(undefined)}
          repos={repos}
          locked={readonly}
          notice={notice}
          save={(draft) => submit({ Op: "saveFeature", Draft: draft, FeatureID: editor.id })}
        />
      )}
      {accept !== undefined && current && (
        <Modal
          title={current.Decision?.AcceptedAt ? "Verify all merges?" : "Confirm acceptance?"}
          desc="Check that the listed revisions satisfy every acceptance criterion. This locks the work item scope."
          close={() => confirm(undefined)}
        >
          <p className="whitespace-pre-wrap text-sm">{current.Criteria}</p>
          {s.Version !== accept && <Tag v="warning">The project changed. Review it again.</Tag>}
          <div className={line + " justify-end"}>
            <Button variant="outline" onClick={() => confirm(undefined)}>
              Cancel
            </Button>
            <Button
              disabled={!admin || readonly || s.Version !== accept}
              onClick={() => submit({ Op: "confirmFeature", FeatureID: current.ID })}
            >
              Complete {workName(current).toLowerCase()}
            </Button>
          </div>
        </Modal>
      )}
    </section>
  )
}

function FeatureForm({
  state,
  editor,
  close,
  repos,
  locked,
  notice,
  save,
}: {
  state: State
  editor: Editor
  close: () => void
  repos?: SharedResource[]
  locked: boolean
  notice: string
  save: (d: FeatureDraft) => void
}) {
  const [draft, set] = useState(editor.draft)
  const [error, warn] = useState("")
  const patch = (delta: Partial<FeatureDraft>) => {
    warn("")
    set({ ...draft, ...delta })
  }
  const [final, setFinal] = useState(() =>
    editor.draft.Changes.map(
      (c) => !!editor.draft.FinalChanges?.includes(c.Repository + "/" + c.Number),
    ),
  )
  const [mappings, mapTasks] = useState(() =>
    editor.draft.Changes.map((c) => editor.draft.Links?.[c.Repository + "/" + c.Number] || []),
  )
  const update = (idx: number, change: Partial<ChangeRef>) => {
    patch({ Changes: draft.Changes.map((item, i) => (i === idx ? { ...item, ...change } : item)) })
  }
  const available = (state.Tasks || []).filter(
    (t) => !state.Plan?.Features?.some((f) => f.ID !== editor.id && f.TaskIDs?.includes(t.ID)),
  )
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const Title = draft.Title.trim(),
      Criteria = draft.Criteria.trim()
    if (!Title || (!Criteria && !draft.Work?.Bug))
      return warn("Enter a title and acceptance criteria.")
    if (
      state.Plan?.Features?.some(
        (f) => f.ID !== editor.id && f.Title.toLowerCase() === Title.toLowerCase(),
      )
    )
      return warn("A work item already has this title.")
    const keys = new Set<string>()
    for (const item of draft.Changes) {
      const key = item.Repository + "/" + item.Number
      if (
        !item.Branch.trim() ||
        /\s/.test(item.Branch) ||
        item.Number < 1 ||
        keys.has(key) ||
        !repos?.some((r) => r.key === item.Repository)
      )
        return warn("Choose a shared repository, a target branch and a unique request number.")
      keys.add(key)
    }
    const Links: Record<string, string[]> = {}
    draft.Changes.forEach((c, i) => {
      const ids = (mappings[i] || []).filter(
        (id) => draft.TaskIDs.includes(id) && available.some((t) => t.ID === id && !t.Output),
      )
      if (ids.length) Links[c.Repository + "/" + c.Number] = ids
    })
    const FinalChanges = draft.Changes.filter((_, i) => final[i]).map(
      (c) => c.Repository + "/" + c.Number,
    )
    save({
      ...draft,
      Title,
      Criteria: Criteria || draft.Work?.Bug?.Expected?.trim() || "Resolve and verify: " + Title,
      FinalChanges: FinalChanges.length ? FinalChanges : undefined,
      Links: Object.keys(Links).length ? Links : undefined,
    })
  }
  const stale = state.Version !== editor.version
  return (
    <Modal
      title={editor.id ? "Edit scope" : "New work item"}
      desc={
        editor.id
          ? "Saving a new scope resets merge checks."
          : "Define the outcome first. You can link tasks and changes later."
      }
      close={close}
      wide
    >
      <form onSubmit={submit} className="grid min-w-0 gap-4 text-sm">
        <div className="flex flex-wrap gap-3">
          {state.SupportsWorkItems && !editor.id && (
            <label className="grid gap-1.5 font-medium">
              Type
              <NativeSelect
                aria-label="Work item type"
                value={draft.Work?.Kind || "feature"}
                onChange={(e) =>
                  patch({
                    Work: { ...draft.Work, ...newWork(e.target.value) },
                    Priority: draft.Priority === "P0" ? "P1" : draft.Priority,
                  })
                }
              >
                {kinds.map(([key, name]) => (
                  <option key={key} value={key}>
                    {name}
                  </option>
                ))}
              </NativeSelect>
            </label>
          )}
          <label className="grid min-w-0 flex-1 basis-52 gap-1.5 font-medium">
            {workName(draft)} title
            <Input
              autoFocus
              required
              maxLength={120}
              value={draft.Title}
              onChange={(e) => patch({ Title: e.target.value })}
            />
          </label>
          <label className="grid gap-1.5 font-medium">
            Priority
            <NativeSelect
              value={draft.Priority}
              onChange={(e) => patch({ Priority: e.target.value })}
            >
              {(draft.Work?.Bug ? ["P0", "P1", "P2", "P3"] : ["P1", "P2", "P3"]).map((x) => (
                <option key={x}>{x}</option>
              ))}
            </NativeSelect>
          </label>
        </div>
        <label className="grid min-w-0 gap-1.5 font-medium">
          Acceptance criteria {draft.Work?.Bug && "(optional at intake)"}
          <Textarea
            className="max-h-44 min-h-20"
            required={!draft.Work?.Bug}
            maxLength={1600}
            placeholder="What should happen when this work is complete?"
            value={draft.Criteria}
            onChange={(e) => patch({ Criteria: e.target.value })}
          />
        </label>
        {draft.Work?.Bug && (
          <BugFields
            bug={draft.Work.Bug}
            repos={repos}
            set={(Bug) => patch({ Work: { ...draft.Work!, Bug } })}
          />
        )}
        {state.SupportsWorkItems && (
          <LinksEditor
            rows={(state.Plan?.Features || []).filter((f) => f.ID !== editor.id)}
            w={draft.Work || newWork("feature")}
            set={(Work) => patch({ Work })}
          />
        )}
        <div className={between}>
          <h3>Required tasks</h3>
          <p>{draft.TaskIDs.length} selected</p>
        </div>
        {available.length ? (
          <ListTable
            label="Available tasks"
            compact
            rows={available}
            rowKey={(t) => t.ID}
            searchText={(t) => t.Title}
            filters={[
              { label: "Available task priority", all: "All priorities", value: (t) => t.Priority },
            ]}
            columns={[
              {
                title: "Task",
                cell: (t) => (
                  <label className="flex cursor-pointer items-center gap-2">
                    <Checkbox
                      checked={draft.TaskIDs.includes(t.ID)}
                      onCheckedChange={(v) =>
                        patch({
                          TaskIDs: v
                            ? [...draft.TaskIDs, t.ID]
                            : draft.TaskIDs.filter((id) => id !== t.ID),
                        })
                      }
                    />
                    {t.Title}
                  </label>
                ),
              },
              { title: "Status", cell: (t) => <Status value={t.Status} /> },
            ]}
          />
        ) : (
          <p>No unassigned tasks. Add one on the Tasks page and edit this scope later.</p>
        )}
        <div className={between}>
          <h3>Required merges</h3>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={!repos?.length || draft.Changes.length >= 20}
            onClick={() =>
              patch({
                Changes: [
                  ...draft.Changes,
                  { Repository: repos![0].key, Branch: "main", Number: 0 },
                ],
              })
            }
          >
            <Plus />
            Add change
          </Button>
        </div>
        {!repos?.length && (
          <p>
            {!repos
              ? "Repository access unavailable. Refresh before linking changes."
              : "Share a GitHub or GitLab repository in Development integrations and include it in the project."}
          </p>
        )}
        {state.SupportsEvaluation && draft.Changes.length > 0 && (
          <p className="text-xs text-muted-foreground">
            Saving pins the {state.Plan?.Verification || "hybrid"} policy. Mark requests into the
            final target. Link each planned code task to a final request containing its work. When
            you verify a merge, Cude compares the approved files at the merge commit.
          </p>
        )}
        {draft.Changes.map((ch, i) => (
          <fieldset
            key={i}
            className="grid min-w-0 gap-2 rounded-md border p-3 sm:grid-cols-[minmax(0,1.8fr)_minmax(0,1fr)_6rem_auto] sm:items-end"
          >
            <legend className="px-1 text-xs text-muted-foreground">Change {i + 1}</legend>
            <label className="grid min-w-0 gap-1 [&>div]:w-full [&>div]:min-w-0">
              Repository
              <NativeSelect
                value={ch.Repository}
                onChange={(e) => update(i, { Repository: e.target.value })}
              >
                {!repos?.some((r) => r.key === ch.Repository) && (
                  <option value={ch.Repository}>Unavailable</option>
                )}
                {repos?.map((r) => (
                  <option key={r.key} value={r.key}>
                    {r.label}
                  </option>
                ))}
              </NativeSelect>
            </label>
            <label className="grid min-w-0 gap-1">
              Target branch
              <Input
                required
                maxLength={240}
                value={ch.Branch}
                onChange={(e) => update(i, { Branch: e.target.value })}
              />
            </label>
            <label className="grid min-w-0 gap-1">
              {ch.Repository.startsWith("github:") ? "PR" : "MR"} number
              <Input
                type="number"
                min={1}
                max={2147483647}
                required
                value={ch.Number || ""}
                onChange={(e) => update(i, { Number: Number(e.target.value) })}
              />
            </label>
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={"Remove change " + (i + 1)}
              onClick={() => {
                setFinal(final.filter((_, k) => k !== i))
                mapTasks(draft.Changes.map((_, k) => mappings[k] || []).filter((_, k) => k !== i))
                patch({ Changes: draft.Changes.filter((_, k) => k !== i) })
              }}
            >
              <X />
            </Button>
            {state.SupportsEvaluation && (
              <label className="flex items-center gap-2 sm:col-span-full">
                <Checkbox
                  checked={!!final[i]}
                  onCheckedChange={(v) =>
                    setFinal(draft.Changes.map((_, k) => (k === i ? v === true : !!final[k])))
                  }
                />
                Final change for this work item
              </label>
            )}
            {state.SupportsEvaluation && draft.TaskIDs.length > 0 && (
              <div className="grid min-w-0 gap-2 sm:col-span-full">
                <p className="text-sm font-medium">Which tasks does this change cover?</p>
                <ListTable
                  compact
                  label={"Tasks for change " + (i + 1)}
                  rows={available.filter((t) => draft.TaskIDs.includes(t.ID) && !t.Output)}
                  rowKey={(t) => t.ID}
                  searchText={(t) => t.Title}
                  empty="Only code tasks need a change."
                  filters={[
                    { label: "Task priority", all: "All priorities", value: (t) => t.Priority },
                  ]}
                  columns={[
                    {
                      title: "Linked task",
                      cell: (t) => (
                        <label className="flex items-center gap-2">
                          <Checkbox
                            checked={!!mappings[i]?.includes(t.ID)}
                            onCheckedChange={(v) =>
                              mapTasks((prev) =>
                                draft.Changes.map((_, k) => {
                                  const ids = prev[k] || []
                                  return i !== k
                                    ? ids
                                    : v
                                      ? [...ids, t.ID]
                                      : ids.filter((id) => id !== t.ID)
                                }),
                              )
                            }
                          />
                          {t.Title}
                        </label>
                      ),
                    },
                  ]}
                />
              </div>
            )}
          </fieldset>
        ))}
        {stale ? (
          <div role="alert">
            <Tag v="warning">Project updated. Reopen this form to review the latest scope.</Tag>
          </div>
        ) : error || notice ? (
          <p role="alert" className="text-destructive">
            {error || notice}
          </p>
        ) : null}
        <div className={line + " justify-end border-t pt-4"}>
          <Button type="button" variant="outline" onClick={close}>
            Cancel
          </Button>
          <Button disabled={locked || stale} type="submit">
            {editor.id ? "Save scope" : "Create " + workName(draft).toLowerCase()}
          </Button>
        </div>
      </form>
    </Modal>
  )
}

function FileScope({
  s,
  task,
  resources,
  close,
  choose,
}: {
  s: State
  task: Task
  resources?: SharedResource[]
  close: () => void
  choose: (checkout?: Checkout) => void
}) {
  const source = useCheckout(s, task, resources)
  return (
    <Modal title="Plan source" desc={task.Title} close={close}>
      {source.fields}
      <p className="text-sm text-muted-foreground">
        The Hub resolves the selected files when you approve this plan. Connected code tasks without
        files stay on hold.
      </p>
      <Button disabled={source.blocked} onClick={() => choose(source.checkout)}>
        {source.checkout ? "Use selected files" : "Clear selection"}
      </Button>
    </Modal>
  )
}
