import type { BugReport, Feature, FeatureDraft, WorkSpec } from "./types"
import type { SharedResource } from "./connection-data"
import { ListTable } from "./list-table"
import { Tag, line } from "./common"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import { Checkbox } from "./components/ui/checkbox"
import { Textarea } from "./components/ui/textarea"
import { routeParams } from "./route-params"

export const kinds = [
  ["feature", "Feature", "Features"],
  ["bug", "Bug", "Bugs"],
  ["improvement", "Improvement", "Improvements"],
  ["technical-debt", "Technical debt", "Technical Debt"],
  ["research", "Research", "Research"],
]
export const workName = (f: FeatureDraft) =>
  kinds.find(([k]) => k === f.Work?.Kind)?.[1] || "Feature"
export const workViews = [
  { label: "All Work Items", match: (_f: Feature) => true },
  ...kinds.map(([key, , label]) => ({
    label,
    match: (f: Feature) => (f.Work?.Kind || "feature") === key,
  })),
]
export const newWork = (
  Kind = kinds.find(([, , name]) => name === routeParams().get("list_features_view"))?.[0] ||
    "feature",
): WorkSpec => ({
  Kind,
  Bug: Kind === "bug" ? { Severity: "major", Reproduction: "reported" } : undefined,
})
const severity = ["blocker", "critical", "major", "minor", "trivial"]
const reproduction: Record<string, string> = {
  reported: "Reported",
  "needs-info": "Needs information",
  reproduced: "Reproduced",
  evidence: "Alternative evidence",
}
const observation = [
  ["Steps", "Steps to reproduce"],
  ["Expected", "Expected behavior"],
  ["Actual", "Actual behavior"],
  ["Evidence", "Evidence or reason reproduction is unavailable"],
  ["Cause", "Root cause"],
  ["Fix", "Fix plan"],
] as const
const alternative = [
  ["Exception", "Why a comparable test is unavailable"],
  ["After", "Observed result after the fix"],
  ["Heads", "Full reviewed commit IDs, separated by spaces"],
] as const
const fields = [
  ["Environment", "Environment"],
  ["Version", "Affected version"],
  ["Reference", "Log, issue or screenshot reference"],
] as const
const label = "grid min-w-0 gap-1.5 font-medium"
const frame = "grid min-w-0 gap-3 rounded-lg border p-4 text-sm"
export function workStage(f: Feature, normal: string) {
  const b = f.Work?.Bug
  if (!b || f.Confirmed) return normal
  if (b.Reproduction === "reported" || b.Reproduction === "needs-info")
    return reproduction[b.Reproduction]
  if (!b.Actual || !b.Expected || !(b.Reproduction === "reproduced" ? b.Steps : b.Evidence))
    return "Needs evidence"
  if (!b.Cause) return "Root cause analysis"
  if (!b.Fix) return "Fix planning"
  if (!f.TaskIDs?.length) return "Ready to plan"
  if (f.TaskIDs.length && !f.Decision && normal === "Awaiting merge") return "Regression check"
  return normal
}

export function BugFields({
  bug,
  repos,
  set,
}: {
  bug: BugReport
  repos?: SharedResource[]
  set: (b: BugReport) => void
}) {
  const field = ([key, name]: readonly [keyof BugReport, string], long = true) => {
    const props = {
      value: bug[key] || "",
      maxLength: 1000,
      onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
        set({ ...bug, [key]: e.target.value }),
    }
    return (
      <label key={key} className={label}>
        {name}
        {long ? <Textarea {...props} /> : <Input {...props} />}
      </label>
    )
  }
  return (
    <div className={frame}>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className={label}>
          Severity
          <NativeSelect
            aria-label="Severity"
            value={bug.Severity}
            onChange={(e) => set({ ...bug, Severity: e.target.value })}
          >
            {severity.map((v) => (
              <option key={v} value={v}>
                {v[0].toUpperCase() + v.slice(1)}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className={label}>
          Reproduction
          <NativeSelect
            aria-label="Reproduction"
            value={bug.Reproduction}
            onChange={(e) => set({ ...bug, Reproduction: e.target.value })}
          >
            {Object.entries(reproduction).map(([v, name]) => (
              <option key={v} value={v}>
                {name}
              </option>
            ))}
          </NativeSelect>
        </label>
      </div>
      <p>
        Report with a title now. Before development, explain the failure, cause and proposed fix.
      </p>
      <details open={bug.Reproduction !== "reported" || undefined}>
        <summary className="cursor-pointer font-semibold">Triage and diagnosis</summary>
        <div className="mt-3 grid gap-3">
          <div className="grid gap-3 sm:grid-cols-2">
            {fields.map((pair) => field(pair, false))}
            <label className={label}>
              Repository
              <NativeSelect
                value={bug.Repository || ""}
                onChange={(e) => set({ ...bug, Repository: e.target.value })}
              >
                <option value="">Unassigned</option>
                {repos?.map((r) => (
                  <option key={r.key} value={r.key}>
                    {r.label}
                  </option>
                ))}
              </NativeSelect>
            </label>
          </div>
          {observation.map((pair) => field(pair))}
        </div>
      </details>
      <details>
        <summary className="cursor-pointer font-semibold">Regression verification</summary>
        <div className="mt-3 grid gap-3">
          {field(["Regression", "Exact test name in the check report"], false)}
          <p>
            Use a required test that failed on the baseline and passed on the reviewed fix. If
            comparison is unavailable, document a manual check below. Project checks still apply.
          </p>
          {alternative.map((pair) => field(pair))}
        </div>
      </details>
    </div>
  )
}

export function LinksEditor({
  rows,
  w,
  set,
}: {
  rows: Feature[]
  w: WorkSpec
  set: (w: WorkSpec) => void
}) {
  const target = rows.find((f) => f.ID === w.Related)
  const dependencies = w.DependsOn || []
  return (
    <details className={frame}>
      <summary className="cursor-pointer font-semibold">
        Relationships · {dependencies.length} prerequisites{target ? " · " + target.Title : ""}
      </summary>
      <div className="mt-3 grid min-w-0 gap-3">
        <label className={label}>
          Related work item
          <NativeSelect
            value={w.Related || ""}
            onChange={(e) => set({ ...w, Related: e.target.value, Blocking: false })}
          >
            <option value="">Standalone</option>
            {rows.map((f) => (
              <option key={f.ID} value={f.ID}>
                {f.Title}
                {f.Confirmed ? " (completed)" : ""}
              </option>
            ))}
          </NativeSelect>
        </label>
        {target &&
          (target.Confirmed || target.Decision ? (
            <p>This link preserves the original decision.</p>
          ) : (
            <label className={line}>
              <Checkbox
                checked={!!w.Blocking}
                onCheckedChange={(v) => set({ ...w, Blocking: !!v })}
              />
              Block its approval until this item is complete
            </label>
          ))}
        <ListTable
          compact
          label="Prerequisites"
          rows={rows}
          rowKey={(f) => f.ID}
          searchText={(f) => f.Title}
          filters={[{ label: "Prerequisite type", all: "All types", value: workName }]}
          columns={[
            {
              title: "Complete before starting",
              cell: (f) => (
                <label className={line}>
                  <Checkbox
                    checked={dependencies.includes(f.ID)}
                    onCheckedChange={(v) =>
                      set({
                        ...w,
                        DependsOn: v
                          ? [...dependencies, f.ID]
                          : dependencies.filter((id) => id !== f.ID),
                      })
                    }
                  />
                  {f.Title}
                </label>
              ),
            },
            { title: "Status", cell: (f) => (f.Confirmed ? "Completed" : "Open") },
          ]}
        />
      </div>
    </details>
  )
}

export function WorkDetails({
  f,
  rows,
  open,
  reason,
}: {
  f: Feature
  rows: Feature[]
  open: (id: string) => void
  reason?: string
}) {
  const w = f.Work,
    b = w?.Bug
  const links = rows.filter(
    (x) =>
      x.ID === w?.Related ||
      x.Work?.Related === f.ID ||
      w?.DependsOn?.includes(x.ID) ||
      x.Work?.DependsOn?.includes(f.ID),
  )
  const relation = (x: Feature) =>
    [
      x.ID === w?.Related ? (w.Blocking ? "Blocks" : "Related to") : "",
      x.Work?.Related === f.ID ? (x.Work.Blocking ? "Blocked by" : "Linked from") : "",
      w?.DependsOn?.includes(x.ID) ? "Requires" : "",
      x.Work?.DependsOn?.includes(f.ID) ? "Required by" : "",
    ]
      .filter(Boolean)
      .join(" · ")
  return (
    <>
      {reason && (
        <div role="status" className="rounded-md border p-3 text-sm">
          {reason}
        </div>
      )}
      {b && (
        <section className={frame}>
          <div className={line}>
            <h2 className="text-base">Bug report</h2>
            <Tag v={["critical", "blocker"].includes(b.Severity) ? "warning" : "neutral"}>
              {b.Severity}
            </Tag>
            <Tag v="info">{reproduction[b.Reproduction]}</Tag>
          </div>
          <p>
            {f.FindingID ? "Found in review by " : "Reported by "}
            {f.ReportedBy || "Project member"}
            {b.Repository ? " · " + b.Repository : ""}
          </p>
          <dl className="grid min-w-0 gap-3 sm:grid-cols-2">
            {[
              ...fields,
              ...observation,
              ["Regression", "Regression test"] as const,
              ...alternative,
            ].map(([key, name]) =>
              b[key] ? (
                <div key={key}>
                  <dt className="text-xs text-muted-foreground">{name}</dt>
                  <dd className="whitespace-pre-wrap wrap-anywhere">{b[key]}</dd>
                </div>
              ) : null,
            )}
          </dl>
          {!f.Confirmed && !b.Regression && !b.After && (
            <p>Record a regression test or manual verification in Edit scope before approval.</p>
          )}
        </section>
      )}
      {!!links.length && (
        <ListTable
          label="Linked work items"
          rows={links}
          compact
          rowKey={(x) => x.ID}
          searchText={(x) => x.Title}
          filters={[{ label: "Relationship", all: "All relationships", value: relation }]}
          columns={[
            { title: "Relationship", cell: relation },
            {
              title: "Work item",
              cell: (x) => (
                <Button variant="link" size="sm" onClick={() => open(x.ID)}>
                  {x.Title}
                </Button>
              ),
            },
            { title: "Status", cell: (x) => (x.Confirmed ? "Completed" : "Open") },
          ]}
        />
      )}
    </>
  )
}
