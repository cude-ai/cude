import { scopeDone } from "./feature-data"
import { useEffect, useState } from "react"
import { Archive, ArchiveRestore, CircleSlash, RotateCcw, Square, LoaderCircle } from "lucide-react"
import type { Machine, Action } from "./types"
import type { ProjectRow } from "./directory"
import { Button } from "./components/ui/button"
import { Modal, Tag } from "./common"

const changes = {
  archiveProject: {
    label: "Archive",
    past: "archived",
    icon: Archive,
    body: "Move this project to Archived. You can still read its tasks and conversations. All files stay on the runner.",
  },
  restoreProject: {
    label: "Restore",
    past: "restored",
    icon: ArchiveRestore,
    body: "Return this project to Projects. Its tasks and history stay intact. No agent will start.",
  },
  cancelProject: {
    label: "Cancel",
    past: "canceled",
    icon: CircleSlash,
    body: "Make this project read only. Keep all tasks, drafts, conversations and files. Reopen it later to continue work.",
  },
  reopenProject: {
    label: "Reopen",
    past: "reopened",
    icon: RotateCcw,
    body: "Allow work on this project again. Tasks keep their previous status. No agent will start automatically.",
  },
}
type Op = keyof typeof changes
type Intent = { key: string; op: Op; version: number }
export type ProjectDispatch = (host: Machine, a: Action) => Promise<boolean>
function options(row: ProjectRow): Op[] {
  if (row.project.Archived) return ["restoreProject"]
  if (row.project.Canceled) return ["reopenProject", "archiveProject"]
  if (row.stats && scopeDone(row.stats)) return ["archiveProject"]
  return ["cancelProject"]
}
const stopping = (row: ProjectRow) =>
  row.active && !!row.host.State.Busy && row.host.State.BusyProjectID === row.project.ID
function blocked(row: ProjectRow, op: Op) {
  const { host, stats } = row
  if (!host.Online) return "Machine offline"
  if (
    !host.State.SupportsProjectStatus ||
    (op === "archiveProject" && !host.State.SupportsFeatures)
  )
    return "Update Cude Runner"
  if (!stats) return "Data unavailable"
  if (host.Pending) return "Waiting for runner"
  if ((host.State.Busy || stats.Running) && !(op === "cancelProject" && stopping(row)))
    return "Runner busy"
  return ""
}
export function useProjectActions(rows: ProjectRow[], locked: boolean, dispatch: ProjectDispatch) {
  const [intent, select] = useState<Intent>()
  const [request, track] = useState<Intent & { stop: boolean }>()
  const [feedback, report] = useState<{ error?: boolean; text: string }>()
  const target = rows.find((r) => r.key === intent?.key)
  useEffect(() => {
    if (intent && !target) select(undefined)
  }, [intent, target])
  const change = intent && changes[intent.op]
  const Icon = change?.icon
  const stop = target && intent?.op === "cancelProject" && stopping(target)
  const stale =
    target &&
    intent &&
    (!options(target).includes(intent.op) || target.host.State.Version !== intent.version)
  const reason = target && intent && blocked(target, intent.op)
  const busy = !!request || locked
  useEffect(() => {
    if (!request) return
    const timeout = setTimeout(() => {
      track(undefined)
      select(undefined)
      report({
        error: true,
        text: "No confirmation yet. Check the latest project status before retrying.",
      })
    }, 30000)
    return () => clearTimeout(timeout)
  }, [request])
  useEffect(() => {
    if (!request) return
    const row = rows.find((r) => r.key === request.key)
    const host = row?.host
    if (host?.Online && (host.Pending || host.State.Busy || host.State.Version === request.version))
      return
    track(undefined)
    if (request.stop && row && host?.Online && options(row).includes("cancelProject")) {
      select((old) => (old?.key === row.key ? { ...old, version: host.State.Version } : old))
      report({ text: "The job is no longer running. The project is still open." })
      return
    }
    select(undefined)
    const success =
      row &&
      (request.op === "archiveProject"
        ? row.project.Archived
        : request.op === "restoreProject"
          ? !row.project.Archived
          : request.op === "cancelProject"
            ? row.project.Canceled
            : !row.project.Canceled)
    if (row && success && host?.Online) {
      report({
        text:
          row.project.Name +
          " " +
          changes[request.op].past +
          "." +
          (request.op === "restoreProject" && row.project.Canceled ? " It remains canceled." : ""),
      })
    } else
      report({
        error: true,
        text: host?.State.Error || "Project change not confirmed. Check the runner and try again.",
      })
  }, [rows, request])
  async function apply() {
    if (!target || !intent || stale || busy || reason) return
    track({ ...intent, stop: !!stop })
    report(undefined)
    const ok = await dispatch(target.host, {
      Op: stop ? "stopProjectJob" : intent.op,
      PlanID: target.project.ID,
    })
    if (!ok) {
      track(undefined)
      select(undefined)
      report({
        error: true,
        text: "The runner did not confirm the request. Check the project before retrying.",
      })
    }
  }
  function control(row: ProjectRow, name: string) {
    const ops = options(row)
    const unavailable = blocked(row, ops[0])
    if (unavailable) return <span className="text-xs text-muted-foreground">{unavailable}</span>
    return (
      <div className="relative flex flex-wrap items-center gap-1.5 @2xl/list:justify-end">
        {ops.map((op) => {
          const { label, icon: Mark } = changes[op]
          return (
            <Button
              key={op}
              type="button"
              variant={ops.length > 1 && op === "reopenProject" ? "ghost" : "outline"}
              size="sm"
              disabled={busy}
              aria-label={label + " " + name}
              onClick={() => {
                report(undefined)
                select({ key: row.key, op, version: row.host.State.Version })
              }}
            >
              <Mark />
              {label}
            </Button>
          )
        })}
      </div>
    )
  }
  const notice = request ? (
    <div className="flex items-center gap-2 text-sm" role="status">
      <LoaderCircle className="size-4 motion-safe:animate-spin" />
      Waiting for the runner
    </div>
  ) : feedback ? (
    <div role={feedback.error ? "alert" : "status"}>
      <Tag v={feedback.error ? "destructive" : "success"}>{feedback.text}</Tag>
    </div>
  ) : null
  const dialog =
    target && intent && change && Icon ? (
      <Modal
        title={stop ? "Stop the current job?" : change.label + " project?"}
        icon={stop ? <Square className="size-5" /> : <Icon className="size-5" />}
        desc={
          stop
            ? "Stop this project’s running job first. Confirm project cancellation once it stops. Unsaved job output may be lost."
            : change.body +
              (intent.op === "restoreProject" && target.project.Canceled
                ? " This project will remain canceled."
                : "")
        }
        close={() => select(undefined)}
        restoreFocusId={
          request?.op === "archiveProject" || request?.op === "restoreProject"
            ? "projects-heading"
            : "project-" + target.key
        }
      >
        <div className="grid gap-1 rounded-lg border p-4 text-sm [overflow-wrap:anywhere]">
          <strong>{target.project.Name}</strong>
          <span className="text-muted-foreground">
            {target.host.State.Name} ·{" "}
            {target.stats
              ? (target.stats.Approved ?? target.stats.Completed) +
                " of " +
                target.stats.Total +
                " tasks approved locally"
              : "Task count unavailable"}
          </span>
        </div>
        {request ? (
          <div role="status">Waiting for the runner…</div>
        ) : stale || reason ? (
          <div role="alert">
            <Tag v="warning">
              {stale
                ? "This project changed. Close this dialog and check the latest status."
                : reason}
            </Tag>
          </div>
        ) : null}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => select(undefined)}>
            {request || stale
              ? "Close"
              : stop
                ? "Keep running"
                : intent.op === "cancelProject"
                  ? "Keep project"
                  : "Go back"}
          </Button>
          <Button
            type="button"
            disabled={busy || !!stale || !!reason}
            variant={intent.op === "cancelProject" ? "destructive" : "default"}
            onClick={apply}
          >
            {stop ? "Stop job" : change.label + " project"}
          </Button>
        </div>
      </Modal>
    ) : null
  return { control, notice, dialog }
}
