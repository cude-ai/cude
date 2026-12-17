import { useState } from "react"
import { Plus, BookOpen, TriangleAlert } from "lucide-react"
import { ListTable } from "./list-table"
import { Modal, between, line, Tag } from "./common"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Textarea } from "./components/ui/textarea"
import { Checkbox } from "./components/ui/checkbox"
import { NativeSelect } from "./components/ui/native-select"
import type { State, Action, Note } from "./types"

type Props = {
  s: State
  admin: boolean
  managed: boolean
  stale: boolean
  locked: boolean
  dispatch: (a: Action) => Promise<boolean>
}
const blank: Note = { ID: "", Revision: 0, Kind: "Decision", Title: "", Body: "", TaskIDs: [] }
const kinds = ["Contract", "Decision", "Reference", "Specification"]
export function Knowledge({ s, admin, managed, stale, locked, dispatch }: Props) {
  const notes = s.Plan?.Knowledge || []
  const tasks = s.Tasks || []
  const latest = new Map(notes.map((n) => [n.ID, n]))
  const [edit, setEdit] = useState<{ note: Note; version: number }>()
  const [saving, pending] = useState(false)
  const note = edit?.note
  const prior = latest.get(note?.ID || "")
  const history = notes.filter((n) => n.ID === note?.ID).reverse()
  const historical = !!note && !!prior && note.Revision !== prior.Revision
  const changed = !!edit && edit.version !== s.Version
  const unavailable = !admin || !managed || !s.SupportsKnowledge || stale || locked || saving
  const disabled = unavailable || historical || changed || notes.length >= 80
  const selected = note?.TaskIDs || []
  const affected = new Set([...selected, ...(prior?.TaskIDs || [])])
  affected.forEach((id) =>
    tasks.forEach((t) => {
      if (t.DependsOn?.includes(id)) affected.add(t.ID)
    }),
  )
  const completed = s.Plan?.Features?.some(
    (f) => f.Confirmed && f.TaskIDs.some((id) => affected.has(id)),
  )
  const reset = tasks.filter((t) => affected.has(t.ID) && t.Status !== "backlog")
  const patch = (data: Partial<Note>) => {
    if (edit && !disabled) setEdit({ ...edit, note: { ...edit.note, ...data } })
  }
  const begin = (n: Note) => setEdit({ note: n, version: s.Version })
  const save = async () => {
    if (!edit || disabled || completed || !note) return
    pending(true)
    try {
      if (await dispatch({ Op: "knowledge", Note: note })) setEdit(undefined)
    } finally {
      pending(false)
    }
  }
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid gap-1">
          <h1>Knowledge</h1>
          <p className="text-sm">
            {s.Current.Name} · Choose the references agents use for each task.
          </p>
        </div>
        <Button disabled={unavailable || notes.length >= 80} onClick={() => begin(blank)}>
          <Plus aria-hidden="true" />
          Add reference
        </Button>
      </header>
      {stale ? (
        <p role="status">Refresh the project to load the latest references.</p>
      ) : !managed || !s.SupportsKnowledge ? (
        <p role="status">
          Connect an updated Runner and enable Hub records to use project knowledge.
        </p>
      ) : (
        <>
          {!admin && <p>Only admins can save references.</p>}
          {notes.length >= 80 && (
            <p role="status">This project has reached its limit of 80 revisions.</p>
          )}
          <ListTable
            label="Project knowledge"
            scope="knowledge"
            rows={[...latest.values()]}
            rowKey={(n) => n.ID}
            searchText={(n) =>
              [
                n.Title,
                n.Body,
                n.ID,
                n.Kind,
                ...tasks.filter((t) => n.TaskIDs?.includes(t.ID)).map((t) => t.Title),
              ].join(" ")
            }
            filters={[
              { label: "Reference type", all: "All types", value: (n) => n.Kind },
              {
                label: "Assignment",
                all: "All assignments",
                value: (n) => (n.TaskIDs?.length ? "Assigned" : "Unassigned"),
              },
            ]}
            empty="No references yet. Add a decision, specification, contract or reference."
            columns={[
              {
                title: "Reference",
                cell: (n) => (
                  <div className="flex items-center gap-2">
                    <BookOpen className="size-4 shrink-0" aria-hidden="true" />
                    <strong>{n.Title}</strong>
                  </div>
                ),
              },
              { title: "Type", cell: (n) => n.Kind },
              { title: "Version", cell: (n) => <Tag v="neutral">v{n.Revision}</Tag> },
              {
                title: "Assigned tasks",
                cell: (n) =>
                  tasks
                    .filter((t) => n.TaskIDs?.includes(t.ID))
                    .map((t) => t.Title)
                    .join(", ") || "Unassigned",
              },
              {
                title: "Action",
                cell: (n) => (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => begin(n)}
                    aria-label={"Open " + n.Title}
                  >
                    Open
                  </Button>
                ),
              },
            ]}
          />
        </>
      )}
      {note && edit && (
        <Modal
          wide
          title={note.ID ? "Reference details" : "Add reference"}
          desc={
            note.ID
              ? note.ID + " · Saved versions are immutable."
              : "Select the tasks that need this context."
          }
          close={() => {
            if (!saving) setEdit(undefined)
          }}
        >
          {changed && (
            <p role="alert">The project changed. Reopen this reference before editing.</p>
          )}
          <div className="grid min-w-0 gap-3 sm:grid-cols-2">
            <label className="grid gap-1 text-sm">
              Type
              <NativeSelect
                value={note.Kind}
                disabled={disabled}
                onChange={(e) => patch({ Kind: e.target.value as Note["Kind"] })}
              >
                {kinds.map((k) => (
                  <option key={k}>{k}</option>
                ))}
              </NativeSelect>
            </label>
            {prior && (
              <label className="grid gap-1 text-sm">
                Saved version
                <NativeSelect
                  aria-label="Saved version"
                  disabled={changed || saving}
                  value={note.Revision}
                  onChange={(e) =>
                    setEdit({
                      ...edit,
                      note: history.find((n) => n.Revision === Number(e.target.value))!,
                    })
                  }
                >
                  {history.map((n) => (
                    <option key={n.Revision} value={n.Revision}>
                      v{n.Revision}
                      {n === prior ? " (latest)" : ""}
                    </option>
                  ))}
                </NativeSelect>
              </label>
            )}
          </div>
          <label className="grid gap-1 text-sm">
            Title
            <Input
              disabled={disabled}
              value={note.Title}
              maxLength={100}
              onChange={(e) => patch({ Title: e.target.value })}
            />
          </label>
          <label className="grid gap-1 text-sm">
            Content
            <Textarea
              className="min-h-24"
              disabled={disabled}
              value={note.Body}
              maxLength={3000}
              onChange={(e) => patch({ Body: e.target.value })}
            />
          </label>
          <p className="text-sm">
            Selected tasks share this content with their model providers, including fallbacks. Keep
            secrets out of references.
          </p>
          <ListTable
            label="Assigned tasks"
            scope="referenceTasks"
            rows={tasks}
            rowKey={(t) => t.ID}
            searchText={(t) => t.Title}
            filters={[
              {
                label: "Selection",
                all: "All tasks",
                value: (t) => (selected.includes(t.ID) ? "Selected" : "Unselected"),
              },
            ]}
            empty="No tasks available."
            columns={[
              {
                title: "Task",
                cell: (t) => (
                  <label className="flex items-center gap-2">
                    <Checkbox
                      aria-label={t.Title}
                      disabled={disabled}
                      checked={selected.includes(t.ID)}
                      onCheckedChange={(checked) =>
                        patch({
                          TaskIDs: checked
                            ? [...selected, t.ID]
                            : selected.filter((id) => id !== t.ID),
                        })
                      }
                    />
                    {t.Title}
                  </label>
                ),
              },
              { title: "Status", cell: (t) => t.Status },
            ]}
          />
          {!historical && completed ? (
            <p role="alert">
              A completed feature uses one of these tasks. Create a separate reference for future
              work.
            </p>
          ) : !historical && reset.length > 0 ? (
            <div role="status" className="grid gap-1 text-sm">
              <Tag v="warning">
                <TriangleAlert aria-hidden="true" />
                Review affected work
              </Tag>
              <p>
                Saving clears approvals for affected features and returns these tasks to the
                backlog.
              </p>
              <strong>{reset.map((t) => t.Title).join(", ")}</strong>
            </div>
          ) : null}
          <div className={line}>
            <Button variant="outline" disabled={saving} onClick={() => setEdit(undefined)}>
              Close
            </Button>
            {!historical && admin && (
              <Button
                disabled={
                  disabled ||
                  completed ||
                  !note.Title.trim() ||
                  !note.Body.trim() ||
                  JSON.stringify(prior) === JSON.stringify(note)
                }
                onClick={save}
              >
                {saving ? "Saving…" : note.ID ? "Save new version" : "Save reference"}
              </Button>
            )}
          </div>
        </Modal>
      )}
    </section>
  )
}
