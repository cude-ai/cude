import { useState } from "react"
import { ChevronRight, Settings2, GitPullRequest, FileCheck2, LockKeyhole } from "lucide-react"
import { ListTable } from "./list-table"
import { Tag, Modal, between, line } from "./common"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import type { State, Action, Feature, Acceptance } from "./types"

type Props = {
  resources?: import("./connection-data").SharedResource[]
  s: State
  admin: boolean
  managed: boolean
  stale: boolean
  locked: boolean
  dispatch: (a: Action) => Promise<boolean>
  open: (task?: string, feature?: string) => void
}

type Item = {
  key: string
  title: string
  kind: string
  status: string
  note: string
  action: string
  task?: string
  feature?: Feature
}
const modes = { combined: "Accept item & merge", separate: "Separate acceptance" }

function inbox(s: State): Item[] {
  const tasks = s.Tasks || []
  const items: Item[] = tasks
    .filter((t) => t.Status === "review")
    .map((t) => ({
      key: "task-" + t.ID,
      title: t.Title,
      task: t.ID,
      kind: "Task draft",
      status: "Review needed",
      note:
        s.Quality?.find((g) => g.Task === t.ID)?.Reason || t.Check?.Label || "Check unavailable",
      action: "Open task",
    }))
  for (const f of s.Plan?.Features || []) {
    if (f.Confirmed || !f.TaskIDs?.length || !f.Changes?.length) continue
    if (!f.TaskIDs.every((id) => tasks.some((t) => t.ID === id && t.Status === "accepted")))
      continue
    const merged = f.Evidence?.filter(Boolean).length || 0
    const integrated = merged === f.Changes.length
    if (!f.Acceptance && !integrated) continue
    const authorized = !!f.Decision || !f.Acceptance
    const gate = s.Quality?.find((g) => g.Feature === f.ID)
    const ready =
      (!f.Review || !gate || ["passed", "warning"].includes(gate.Status)) &&
      f.TaskIDs.every((id) => tasks.some((t) => t.ID === id && t.DependencyReady))
    const block = s.Evaluation?.WorkBlocks?.[f.ID]
    const action =
      block && (!gate?.Runnable || !f.Review || ["passed", "warning"].includes(gate.Status))
        ? "Open work item"
        : authorized
          ? "Open work item"
          : !ready
            ? gate?.Runnable && f.Review && !["passed", "warning"].includes(gate.Status)
              ? "Run work item checks"
              : "View checks"
            : f.Review
              ? "Review revisions"
              : "Check revisions"
    items.push({
      key: "feature-" + f.ID,
      title: f.Title,
      feature: f,
      kind:
        authorized && !f.Decision?.AcceptedAt && integrated
          ? "Work item acceptance"
          : "Merge approval",
      status: authorized
        ? integrated
          ? f.Decision?.AcceptedAt
            ? "Verify merges"
            : "Review needed"
          : "Awaiting merge"
        : !ready
          ? "Checks missing"
          : f.Review
            ? "Review needed"
            : "Check revisions",
      note:
        block ||
        merged +
          " of " +
          f.Changes.length +
          " merges verified" +
          (gate ? " · Quality gate " + gate.Status : ""),
      action,
    })
  }
  return items
}

export function Approvals({ resources, s, admin, stale, locked, managed, dispatch, open }: Props) {
  const repository = (key: string) => resources?.find((item) => item.key === key)?.label || key
  const [edit, setEdit] = useState<{ version: number; mode: Acceptance }>()
  const [selected, select] = useState<{ version: number; feature: Feature }>()
  const [pending, busy] = useState(false)
  const policy = s.Plan?.Acceptance || "combined"
  const feature = selected?.feature
  const disabled = stale || locked || pending || !managed || !s.SupportsDecisions
  const act = async (a: Action) => {
    if (disabled || pending) return
    busy(true)
    try {
      if (await dispatch(a)) {
        select(undefined)
        setEdit(undefined)
      }
    } finally {
      busy(false)
    }
  }
  const choose = (row: Item) => {
    if (row.task) return open(row.task)
    const f = row.feature!
    if (row.action === "Run work item checks") return void act({ Op: "runChecks", FeatureID: f.ID })
    if (row.action === "Check revisions") return void act({ Op: "reviewHeads", FeatureID: f.ID })
    if (row.action === "Review revisions") return select({ version: s.Version, feature: f })
    open(undefined, f.ID)
  }
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid gap-1">
          <h1>Approvals</h1>
          <p className="text-sm">{s.Current.Name} · Review drafts and proposed merges.</p>
        </div>
        <Button
          variant="outline"
          disabled={!admin || disabled}
          onClick={() => setEdit({ version: s.Version, mode: policy })}
        >
          <Settings2 />
          {modes[policy]}
        </Button>
      </header>
      <div className={line + " rounded-lg border px-4 py-3 text-sm"}>
        <LockKeyhole aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        <p>
          {!managed || !s.SupportsDecisions
            ? "Use the PostgreSQL Hub and an updated Runner for merge decisions."
            : !admin
              ? "An administrator must authorize merges and accept work items."
              : "Git writes are disabled. After approval, merge each request in its repository."}
        </p>
      </div>
      {stale ? (
        <p role="status">Refresh the project before reviewing approvals.</p>
      ) : (
        <ListTable
          label="Approval inbox"
          scope="approvals"
          rows={inbox(s)}
          rowKey={(i) => i.key}
          searchText={(i) => [i.title, i.note, i.kind, i.status].join(" ")}
          filters={[
            { label: "Decision type", all: "All decisions", value: (i) => i.kind },
            { label: "Review status", all: "All statuses", value: (i) => i.status },
          ]}
          empty="No decisions are waiting for review."
          columns={[
            {
              title: "Work item",
              cell: (i) => (
                <div className="flex items-start gap-2">
                  {i.task ? (
                    <FileCheck2 aria-hidden="true" className="mt-1 size-4 shrink-0" />
                  ) : (
                    <GitPullRequest aria-hidden="true" className="mt-1 size-4 shrink-0" />
                  )}
                  <div className="grid gap-1">
                    <strong>{i.title}</strong>
                    <span className="text-xs text-muted-foreground">
                      {i.kind}
                      {i.feature ? " · Scope v" + i.feature.Revision : ""}
                    </span>
                  </div>
                </div>
              ),
            },
            { title: "Evidence", cell: (i) => i.note },
            {
              title: "Status",
              cell: (i) => (
                <Tag v={i.status === "Awaiting merge" ? "info" : "warning"}>{i.status}</Tag>
              ),
            },
            {
              title: "Action",
              cell: (i) => (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={
                    ["Run work item checks", "Check revisions"].includes(i.action) && disabled
                  }
                  onClick={() => choose(i)}
                >
                  {i.action}
                  <ChevronRight />
                </Button>
              ),
            },
          ]}
        />
      )}
      {edit && (
        <Modal
          title="Work item acceptance"
          desc="Choose when to accept new work item scopes. Existing scopes keep their policy."
          close={() => setEdit(undefined)}
        >
          <label className="grid gap-2 text-sm">
            Acceptance mode
            <NativeSelect
              value={edit.mode}
              onChange={(event) => setEdit({ ...edit, mode: event.target.value as Acceptance })}
            >
              <option value="combined">{modes.combined}</option>
              <option value="separate">{modes.separate}</option>
            </NativeSelect>
          </label>
          <p className="text-sm">
            {edit.mode === "combined"
              ? "Record work item acceptance and merge authorization together. Verify every merge before completion."
              : "Authorize the request revisions first. Accept the item after verifying every merge."}
          </p>
          {edit.version !== s.Version && (
            <Tag v="warning">Reopen this dialog to review the latest policy.</Tag>
          )}
          <div className={line + " justify-end"}>
            <Button variant="outline" onClick={() => setEdit(undefined)}>
              Cancel
            </Button>
            <Button
              disabled={!admin || disabled || edit.version !== s.Version || edit.mode === policy}
              onClick={() => act({ Op: "acceptance", Choice: edit.mode })}
            >
              Save policy
            </Button>
          </div>
        </Modal>
      )}
      {feature && selected && feature.Review && (
        <Modal
          wide
          title={feature.Title}
          desc={"Scope v" + feature.Revision + " · " + modes[feature.Acceptance!]}
          close={() => select(undefined)}
        >
          <div className="grid gap-1 text-sm">
            <strong>Acceptance criteria</strong>
            <p className="whitespace-pre-wrap">{feature.Criteria}</p>
            {feature.Work?.Bug && (
              <div className="grid gap-1 text-sm">
                <strong>Regression verification</strong>
                <p>Before · {feature.Work.Bug.Actual}</p>
                <p>Expected · {feature.Work.Bug.Expected}</p>
                <p>Root cause · {feature.Work.Bug.Cause}</p>
                {feature.Work.Bug.Regression && <p>Test · {feature.Work.Bug.Regression}</p>}
                {feature.Work.Bug.Exception && (
                  <p>
                    Manual check · {feature.Work.Bug.Exception} · {feature.Work.Bug.After}
                  </p>
                )}
              </div>
            )}
          </div>
          <ListTable
            label="Request revisions"
            rows={feature.Changes.map((ch, i) => ({
              ...ch,
              head: feature.Review!.Heads[i],
              merged: !!feature.Evidence[i],
            }))}
            rowKey={(i) => i.Repository + "/" + i.Number}
            searchText={(i) =>
              [repository(i.Repository), i.Repository, i.Number, i.Branch, i.head].join(" ")
            }
            filters={[
              {
                label: "Merge state",
                all: "All states",
                value: (i) => (i.merged ? "Verified" : "Pending"),
              },
            ]}
            columns={[
              {
                title: "Request",
                cell: (i) => (
                  <div className="grid gap-1">
                    <strong>
                      {repository(i.Repository)} #{i.Number}
                    </strong>
                    <span>Into {i.Branch}</span>
                  </div>
                ),
              },
              {
                title: "Reviewed commit",
                className: "md:w-1/2",
                cell: (i) => <code className="break-all text-xs">{i.head}</code>,
              },
              {
                title: "Merge",
                cell: (i) => (
                  <Tag v={i.merged ? "success" : "neutral"}>
                    {i.merged ? "Verified" : "Pending"}
                  </Tag>
                ),
              },
            ]}
            renderPane={(table, visible) => (
              <>
                {table}
                {visible.length !== feature.Changes.length && (
                  <p role="status">
                    Show all {feature.Changes.length} requests to authorize the full scope.
                  </p>
                )}
                <p className="text-sm">
                  {feature.Acceptance === "combined"
                    ? "This records work item acceptance and merge authorization for all listed commits."
                    : "This authorizes the listed commits. Work item acceptance follows merge verification."}{" "}
                  Cude will not merge any requests.
                </p>
                {(!admin || s.Version !== selected.version || stale) && (
                  <Tag v="warning">
                    {admin ? "The project changed. Review it again." : "Administrator required"}
                  </Tag>
                )}
                <div className={line + " justify-end"}>
                  <Button variant="outline" onClick={() => select(undefined)}>
                    Close
                  </Button>
                  <Button
                    disabled={
                      !admin ||
                      disabled ||
                      s.Version !== selected.version ||
                      !!s.Evaluation?.WorkBlocks?.[feature.ID] ||
                      visible.length !== feature.Changes.length
                    }
                    onClick={() =>
                      act({
                        Op: "authorizeMerge",
                        FeatureID: feature.ID,
                        Manifest: feature.Review!.Manifest,
                      })
                    }
                  >
                    {feature.Acceptance === "combined"
                      ? "Accept and authorize"
                      : "Authorize merges"}
                  </Button>
                </div>
              </>
            )}
          />
        </Modal>
      )}
    </section>
  )
}
