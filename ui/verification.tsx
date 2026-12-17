import { useState, type MouseEvent } from "react"
import { projectItemHref } from "./route-params"
import { Settings2, GitMerge } from "lucide-react"
import { Tag, Modal, between, line, statusLabel } from "./common"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { ListTable } from "./list-table"
import type { State, VerificationMode } from "./types"
import { sampleEvaluation } from "./verification-samples"

const names = { hybrid: "Hybrid", strict: "Strict", autonomous: "Autonomous" }
const descriptions = {
  hybrid: "A reviewer agent checks differences. A person resolves remaining uncertainty.",
  strict: "Require an automatic match for the approved files.",
  autonomous: "Require evidence from a reviewer agent when the files differ.",
}
type Props = {
  s: State
  stale: boolean
  locked: boolean
  admin: boolean
  save: (policy: VerificationMode) => Promise<boolean>
  open: (task?: string, feature?: string) => void
}

export function Verification({ s, stale, locked, admin, save, open }: Props) {
  function link(item: "task" | "feature", id: string) {
    return {
      href: projectItemHref(s.ID + "~" + s.Current.ID, item, id),
      onClick: (event: MouseEvent<HTMLAnchorElement>) => {
        if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)
          return
        event.preventDefault()
        if (item === "task") open(id)
        else open(undefined, id)
      },
    }
  }
  const policy = s.Plan?.Verification || "hybrid"
  const [editor, edit] = useState<{ mode: VerificationMode; version: number }>()
  const result = __PREVIEW__ ? sampleEvaluation(s) : s.Evaluation
  const rows = (result?.Rows || []).map((r) => ({
    ...r,
    task: s.Tasks.find((t) => t.ID === r.TaskID),
    feature: s.Plan?.Features?.find((f) => f.ID === r.FeatureID),
  }))
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid gap-1">
          <h1>Verification</h1>
          <p className="text-sm">{s.Current.Name} · Compare task status with recorded checks.</p>
        </div>
        {s.SupportsEvaluation && (
          <Button
            variant="outline"
            disabled={locked || !admin || stale}
            onClick={() => edit({ mode: policy, version: s.Version })}
          >
            <Settings2 />
            {names[policy]} policy
          </Button>
        )}
      </header>
      {!s.SupportsEvaluation ? (
        <p role="status">Update Cude Runner to compare task evidence.</p>
      ) : stale || !result ? (
        <p role="status">Verification unavailable. Reconnect the runner to refresh this project.</p>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-lg border p-4 text-sm">
            <div className={line}>
              <Tag v="info">Read-only comparison</Tag>
              <span className="font-medium tabular-nums">
                {result.Current} completed · {result.Verified} passed
              </span>
            </div>
            <span className="text-sm tabular-nums">
              {result.ReadyScopes} of {result.Scopes.length} features passed
            </span>
            <p>Task status stays unchanged. Project tests are not included.</p>
            {!admin && <p>Only an administrator can change the project policy.</p>}
          </div>
          <ListTable
            label="Task verification"
            scope="verification"
            rows={rows}
            rowKey={(r) => r.TaskID}
            searchText={(r) =>
              [r.task?.Title, r.feature?.Title, r.Check, ...(r.Reasons || [])].join(" ")
            }
            empty="Add a task to start comparing evidence."
            filters={[
              { label: "Verification result", all: "All results", value: (r) => r.Result },
              {
                label: "Feature",
                all: "All features",
                value: (r) => r.feature?.Title || "Unassigned",
              },
            ]}
            columns={[
              {
                title: "Task",
                className: "md:w-[25%]",
                cell: (r) => (
                  <div className="grid min-w-0 justify-items-start gap-1">
                    <a
                      className="text-left rounded-sm focus-visible:outline-2 focus-visible:outline-ring font-medium hover:underline"
                      {...link("task", r.TaskID)}
                    >
                      {r.task?.Title || r.TaskID}
                    </a>
                    {r.feature && (
                      <a
                        className="text-left rounded-sm focus-visible:outline-2 focus-visible:outline-ring text-xs text-muted-foreground hover:underline"
                        {...link("feature", r.FeatureID)}
                      >
                        {r.feature.Title}
                      </a>
                    )}
                  </div>
                ),
              },
              {
                title: "Current status",
                cell: (r) => (
                  <span>
                    {["Completed", "Approved locally"].includes(r.Current)
                      ? r.Current
                      : statusLabel(r.Current)}
                  </span>
                ),
              },
              {
                title: "Evidence",
                cell: (r) => (
                  <div className="grid gap-1">
                    <span>{r.Check}</span>
                    <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                      {!r.task?.Output && <GitMerge className="size-3.5" aria-hidden="true" />}
                      {r.task?.Output
                        ? r.task.Output === "report"
                          ? "Report"
                          : "Document"
                        : r.Required
                          ? r.Merged + " of " + r.Required + " merged"
                          : "No link"}
                    </span>
                    {r.Merged > 0 && (
                      <span className="text-xs text-muted-foreground">
                        {r.Matched} of {r.Required} matched
                      </span>
                    )}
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
                title: "Next step",
                className: "md:w-[30%]",
                cell: (r) => (
                  <div className="grid gap-1 text-[13px]">
                    {r.Reasons?.length ? (
                      <>
                        <span>{r.Reasons[0]}</span>
                        {r.Reasons.length > 1 && (
                          <details>
                            <summary className="cursor-pointer rounded-sm text-xs font-medium underline underline-offset-2 focus-visible:outline-2 focus-visible:outline-ring">
                              {r.Reasons.length - 1} more
                            </summary>
                            {r.Reasons.slice(1).map((text) => (
                              <p key={text} className="mt-1">
                                {text}
                              </p>
                            ))}
                          </details>
                        )}
                      </>
                    ) : (
                      <span>All recorded checks passed.</span>
                    )}
                    {r.Policy !== policy && (
                      <span className="text-xs text-muted-foreground">
                        {names[r.Policy]} · Scope v{r.feature?.Revision}
                      </span>
                    )}
                  </div>
                ),
              },
            ]}
          />
        </>
      )}
      {editor && (
        <Modal
          title="Merge verification"
          desc="Choose how to handle differences in newly saved feature scopes. Existing scopes keep their policy."
          close={() => edit(undefined)}
        >
          <label className="grid gap-2 text-sm">
            Project default
            <NativeSelect
              value={editor.mode}
              onChange={(e) => edit({ ...editor, mode: e.target.value as VerificationMode })}
            >
              {(["hybrid", "strict", "autonomous"] as const).map((v) => (
                <option key={v} value={v}>
                  {names[v]}
                </option>
              ))}
            </NativeSelect>
          </label>
          <p className="text-sm">{descriptions[editor.mode]}</p>
          <p className="text-sm">
            This preview compares file contents and shows who should review a difference. It does
            not start agents or change merge permissions.
          </p>
          {s.Version !== editor.version && (
            <p role="alert">The project changed. Close this dialog and review the new settings.</p>
          )}
          <div className={line + " justify-end"}>
            <Button variant="outline" onClick={() => edit(undefined)}>
              Cancel
            </Button>
            <Button
              disabled={!admin || locked || editor.mode === policy || s.Version !== editor.version}
              onClick={async () => {
                if (await save(editor.mode)) edit(undefined)
              }}
            >
              Save policy
            </Button>
          </div>
        </Modal>
      )}
    </section>
  )
}
