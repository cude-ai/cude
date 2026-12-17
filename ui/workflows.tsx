import { useState } from "react"
import { ArrowDown, ArrowUp, GripVertical, Plus, Trash2 } from "lucide-react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import { FeatureLayout, SectionNavigation } from "./feature-layout"
import { ListTable } from "./list-table"
import { Modal, Tag, between, line, stack } from "./common"
import { workflowRef } from "./agent-data"
import templates from "../packages/contracts/workflow-templates.json"
import type { AgentCatalog, Step, Workflow, WorkflowChange, WorkflowPage } from "./types"

const pages = [
  { id: "library", label: "Workflows" },
  { id: "templates", label: "Templates" },
  { id: "versions", label: "Versions" },
] as const
const kinds: Record<string, string> = { analysis: "Analysis", draft: "Code draft", review: "Review" }
type Props = {
  catalog: AgentCatalog
  panel: WorkflowPage
  select: (page: WorkflowPage) => void
  locked: boolean
  save: (change: WorkflowChange) => Promise<void>
}
function step(agent: string, first: boolean): Step {
  return {
    ID:
      "s" +
      Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) =>
        b.toString(16).padStart(2, "0"),
      ).join(""),
    Name: first ? "Implementation" : "",
    Kind: first ? "draft" : "review",
    AgentID: agent,
    When: "always",
  }
}
export function workflowIssue(w: Workflow, catalog: AgentCatalog) {
  if (!w.Name.trim()) return "Enter a workflow name."
  if (
    catalog.Workflows.some(
      (f) => f.ID !== w.ID && f.Name.trim().toLowerCase() === w.Name.trim().toLowerCase(),
    )
  )
    return "A workflow already has this name."
  let hasDraft = false
  for (const s of w.Steps) {
    if (!s.Name.trim() || !catalog.Agents.some((a) => a.ID === s.AgentID))
      return "Choose an agent and name every step."
    if (s.Kind === "review" && !hasDraft) return "An unconditional draft must precede the first review."
    if (s.Kind === "draft" && s.When === "always") hasDraft = true
  }
  return hasDraft ? "" : "Include at least one code draft that always runs."
}
export function WorkflowSteps({ workflow: w, catalog }: { workflow: Workflow; catalog: AgentCatalog }) {
  const rows = w.Steps.map((s, i) => ({
    ...s,
    order: i + 1,
    agent: catalog.Agents.find((a) => a.ID === s.AgentID)?.Name || "Unavailable",
  }))
  return (
    <div className={stack}>
      <ListTable
        label="Workflow steps"
        rows={rows}
        rowKey={(s) => s.ID}
        searchText={(s) => s.Name + " " + s.agent}
        filters={[{ label: "Filter step type", all: "All types", value: (s) => kinds[s.Kind] }]}
        columns={[
          {
            title: "Step",
            cell: (s) => (
              <strong>
                {s.order} / {s.Name}
              </strong>
            ),
          },
          { title: "Agent", cell: (s) => s.agent },
          { title: "Output", cell: (s) => kinds[s.Kind] },
          { title: "Run when", cell: (s) => (s.When === "always" ? "Always" : s.When + " only") },
        ]}
      />
      <p className="text-sm">The final draft requires human approval.</p>
    </div>
  )
}

export function Workflows({ catalog, panel, select, locked, save }: Props) {
  const [edit, setEdit] = useState<WorkflowChange | null>(null)
  const [error, fail] = useState(""),
    [note, announce] = useState(""),
    [saving, wait] = useState(false)
  const w = edit?.Workflow,
    stale = !!edit && edit.Version !== catalog.Version
  const list = catalog.Workflows || []
  const title = pages.find((p) => p.id === panel)!.label
  const rows =
    panel === "templates"
      ? templates
      : panel === "versions"
        ? [...list, ...(catalog.WorkflowHistory || []).slice().reverse()]
        : list
  const open = (source?: Workflow) => {
    fail("")
    announce("")
    const latest = list.find((f) => f.ID === source?.ID)
    const copy = source
      ? structuredClone(source)
      : {
          ID: "",
          Name: "",
          Steps: [
            step(
              catalog.Agents.find((a) => a.ID === "developer")?.ID || catalog.Agents[0]?.ID || "",
              true,
            ),
          ],
          Revision: 0,
        }
    if (panel === "templates" && source) {
      copy.ID = ""
      copy.Name += " copy"
      copy.Revision = 0
    } else if (latest) copy.Revision = latest.Revision
    setEdit({ Op: "workflow", Workflow: copy, Version: catalog.Version })
  }
  const update = (patch: Partial<Workflow>) => {
    if (edit && w) setEdit({ ...edit, Workflow: { ...w, ...patch } })
    fail("")
  }
  const setStep = (id: string, patch: Partial<Step>) =>
    update({ Steps: w!.Steps.map((s) => (s.ID === id ? { ...s, ...patch } : s)) })
  const move = (from: number, to: number) => {
    if (!w || from < 0 || to < 0 || from >= w.Steps.length || to >= w.Steps.length || from === to)
      return
    const steps = w.Steps.slice()
    const [item] = steps.splice(from, 1)
    steps.splice(to, 0, item)
    update({ Steps: steps })
    requestAnimationFrame(() => document.getElementById("step-" + item.ID)?.focus())
  }
  const disabled = locked || saving
  return (
    <FeatureLayout
      id="workflow-content"
      label="Workflow pages"
      navigation={
        <SectionNavigation
          label="Workflow pages"
          controls="workflow-content"
          items={pages}
          current={panel}
          select={(next) => {
            announce("")
            select(next)
          }}
        />
      }
    >
      <div className={between}>
        <div>
          <h1>{panel === "library" ? "Workflows" : "Workflow " + title.toLowerCase()}</h1>
          <p className="mt-1 text-sm">
            {panel === "library"
              ? "Define reusable development steps for your projects."
              : panel === "templates"
                ? "Start with a copy and choose the agents for each step."
                : "Review saved revisions. Restoring a version creates a new revision."}
          </p>
        </div>
        {panel === "library" && (
          <Button disabled={disabled} onClick={() => open()}>
            <Plus />
            New workflow
          </Button>
        )}
      </div>
      {note && (
        <div role="status">
          <Tag v="success">{note}</Tag>
        </div>
      )}
      <ListTable
        key={panel}
        label={panel === "library" ? "Workflows" : "Workflow " + title.toLowerCase()}
        scope={"flows_" + panel}
        rows={rows}
        rowKey={workflowRef}
        searchText={(row) =>
          [
            row.Name,
            ...row.Steps.map(
              (s) => s.Name + " " + catalog.Agents.find((a) => a.ID === s.AgentID)?.Name,
            ),
          ].join(" ")
        }
        filters={[
          {
            label: "Filter step count",
            all: "All sizes",
            value: (row) => (row.Steps.length === 1 ? "One step" : row.Steps.length + " steps"),
          },
        ]}
        columns={[
          {
            title: "Workflow",
            cell: (row) => (
              <>
                <h2 className="text-sm">{row.Name}</h2>
                <p>
                  {row.Steps.length} {row.Steps.length === 1 ? "step" : "steps"} · Human approval
                </p>
              </>
            ),
          },
          {
            title: "Sequence",
            className: "w-[42%]",
            cell: (row) => (
              <>
                {row.Steps.map((s) => s.Name + (s.When !== "always" ? " (" + s.When + ")" : "")).join(
                  " → ",
                )}
                <p className="text-xs">
                  {row.Steps.map(
                    (s) => catalog.Agents.find((a) => a.ID === s.AgentID)?.Name || "Unavailable",
                  ).join(" → ")}
                </p>
              </>
            ),
          },
          {
            title: "Version",
            cell: (row) =>
              panel === "templates" ? (
                "Template"
              ) : (
                <Tag v="neutral">
                  v{row.Revision}
                  {panel === "versions" && list.some((f) => workflowRef(f) === workflowRef(row))
                    ? " · Current"
                    : ""}
                </Tag>
              ),
          },
          {
            title: "Actions",
            cell: (row) => {
              const restore =
                panel === "versions" && list.some((f) => f.ID === row.ID && f.Revision !== row.Revision)
              return (
                <Button variant="outline" disabled={disabled} onClick={() => open(row)}>
                  {restore
                    ? "Review and restore"
                    : panel === "templates"
                      ? "Use template"
                      : "Edit workflow"}
                </Button>
              )
            },
          },
        ]}
      />
      {w && edit && (
        <Modal
          title={w.ID ? "Edit workflow" : "New workflow"}
          desc="Steps run in order. Drag the handle or use the arrows. Projects keep their selected revision until you switch it."
          close={() => {
            if (!saving) setEdit(null)
          }}
        >
          <form
            className={stack}
            onSubmit={async (e) => {
              e.preventDefault()
              if (disabled || stale) return
              const issue = workflowIssue(w, catalog)
              if (issue) {
                fail(issue)
                return
              }
              wait(true)
              try {
                await save({
                  ...edit,
                  Workflow: {
                    ...w,
                    Name: w.Name.trim(),
                    Steps: w.Steps.map((s) => ({ ...s, Name: s.Name.trim() })),
                  },
                })
                setEdit(null)
                announce(w.Name + " saved as v" + (w.Revision + 1) + ". Available in Projects.")
              } catch (e) {
                fail((e as Error).message)
              } finally {
                wait(false)
              }
            }}
          >
            <label className="grid gap-1 text-sm font-medium">
              Workflow name
              <Input
                required
                maxLength={80}
                aria-label="Workflow name"
                value={w.Name}
                onChange={(e) => update({ Name: e.target.value })}
              />
            </label>
            {w.Steps.map((s, i) => (
              <fieldset
                key={s.ID}
                className="grid min-w-0 gap-3 rounded-lg border p-3 text-sm"
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => {
                  e.preventDefault()
                  const key = e.dataTransfer.getData("application/x-cude-step")
                  move(
                    w.Steps.findIndex((r) => r.ID === key),
                    i,
                  )
                }}
              >
                <legend className="sr-only">Step {i + 1}</legend>
                <div className={between}>
                  <span
                    draggable
                    onDragStart={(e) => e.dataTransfer.setData("application/x-cude-step", s.ID)}
                    className="flex cursor-grab items-center gap-1.5 font-semibold"
                  >
                    <GripVertical className="size-4 text-muted-foreground" />
                    Step {i + 1}
                  </span>
                  <div className={line}>
                    <Button
                      type="button"
                      aria-label={"Move step " + (i + 1) + " up"}
                      disabled={!i}
                      variant="ghost"
                      size="icon"
                      onClick={() => move(i, i - 1)}
                    >
                      <ArrowUp />
                    </Button>
                    <Button
                      type="button"
                      aria-label={"Move step " + (i + 1) + " down"}
                      disabled={i === w.Steps.length - 1}
                      variant="ghost"
                      size="icon"
                      onClick={() => move(i, i + 1)}
                    >
                      <ArrowDown />
                    </Button>
                    <Button
                      type="button"
                      aria-label={"Remove step " + (i + 1)}
                      disabled={w.Steps.length === 1}
                      variant="ghost"
                      size="icon"
                      className="text-destructive"
                      onClick={() => update({ Steps: w.Steps.filter((x) => x.ID !== s.ID) })}
                    >
                      <Trash2 />
                    </Button>
                  </div>
                </div>
                <label>
                  Step name
                  <Input
                    required
                    aria-label={"Step " + (i + 1) + " name"}
                    id={"step-" + s.ID}
                    value={s.Name}
                    maxLength={80}
                    onChange={(e) => setStep(s.ID, { Name: e.target.value })}
                  />
                </label>
                <label>
                  Agent
                  <NativeSelect
                    required
                    aria-label={"Step " + (i + 1) + " agent"}
                    value={s.AgentID}
                    onChange={(e) => setStep(s.ID, { AgentID: e.target.value })}
                  >
                    {catalog.Agents.map((a) => (
                      <option key={a.ID} value={a.ID}>
                        {a.Name}
                      </option>
                    ))}
                  </NativeSelect>
                </label>
                <div className="grid gap-3 sm:grid-cols-2">
                  <label>
                    Output
                    <NativeSelect
                      aria-label={"Step " + (i + 1) + " output"}
                      value={s.Kind}
                      onChange={(e) => setStep(s.ID, { Kind: e.target.value })}
                    >
                      {Object.entries(kinds).map(([v, n]) => (
                        <option key={v} value={v}>
                          {n}
                        </option>
                      ))}
                    </NativeSelect>
                  </label>
                  <label>
                    Run when
                    <NativeSelect
                      aria-label={"Step " + (i + 1) + " condition"}
                      value={s.When}
                      onChange={(e) => setStep(s.ID, { When: e.target.value })}
                    >
                      <option value="always">Always</option>
                      {["P1", "P2", "P3"].map((v) => (
                        <option key={v} value={v}>
                          {v} only
                        </option>
                      ))}
                    </NativeSelect>
                  </label>
                </div>
              </fieldset>
            ))}
            <div>
              <Button
                variant="outline"
                type="button"
                disabled={w.Steps.length >= 16}
                onClick={() => update({ Steps: [...w.Steps, step(w.Steps.at(-1)!.AgentID, false)] })}
              >
                <Plus />
                Add step
              </Button>
            </div>
            <p className="text-sm">
              Human approval follows the last step. Each task needs a code draft.
            </p>
            {(error || stale) && (
              <div role="alert">
                <Tag v={stale ? "warning" : "destructive"}>
                  {stale ? "The catalog changed. Reopen this editor." : error}
                </Tag>
              </div>
            )}
            <div className={line + " justify-end"}>
              <Button type="button" variant="outline" disabled={saving} onClick={() => setEdit(null)}>
                Cancel
              </Button>
              <Button disabled={disabled || stale} type="submit">
                {saving ? "Saving…" : w.ID ? "Save new version" : "Create workflow"}
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </FeatureLayout>
  )
}
