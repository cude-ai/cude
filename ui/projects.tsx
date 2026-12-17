import { WorkflowSteps } from "./workflows"
import type { AgentCatalog, Workflow } from "./types"
import { ListTable } from "./list-table"
import { ready, getStep, stepName, defaultAgent, availableModels, workflowRef } from "./agent-data"
import type { SharedResource } from "./connection-data"
import { Checkbox } from "./components/ui/checkbox"
import { Tag } from "./common"
import { useState } from "react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Textarea } from "./components/ui/textarea"
import { NativeSelect } from "./components/ui/native-select"
import { Settings2, ChevronRight } from "lucide-react"
import { line, between, stack, Status, statusLabel, type Props } from "./common"
type ProjectProps = Props & {
  catalog: AgentCatalog
  resources?: SharedResource[]
  openDevelopment: () => void
}
function choices(catalog: AgentCatalog) {
  return [...catalog.Workflows, ...(catalog.WorkflowHistory || []).slice().reverse()]
}
function FlowSelect({
  catalog,
  selected,
  change,
}: {
  catalog: AgentCatalog
  selected: string
  change: (id: string) => void
}) {
  return (
    <label className="grid gap-1 text-sm font-medium">
      Development workflow
      <NativeSelect
        aria-label="Development workflow"
        value={selected}
        onChange={(e) => change(e.target.value)}
      >
        <option value="">Select a workflow</option>
        {choices(catalog).map((w) => (
          <option key={workflowRef(w)} value={workflowRef(w)}>
            {w.Name} · v{w.Revision}
          </option>
        ))}
      </NativeSelect>
    </label>
  )
}
export function Setup({ catalog, s, locked, send, go, resources, openDevelopment }: ProjectProps) {
  const [kind, setKind] = useState("api")
  const p = s.Plan
  const [picked, setPicked] = useState<string[] | null>(null)
  const keys = (resources || []).filter((r) => !picked || picked.includes(r.key)).map((r) => r.key)
  const [selection, pick] = useState("")
  const [model, chooseModel] = useState("")
  const models = availableModels(s)
  const selected = selection || (p?.Workflow ? workflowRef(p.Workflow) : "")
  const flow = choices(catalog).find((w) => workflowRef(w) === selected)
  if (!s.SupportsWorkflows)
    return (
      <div className={stack}>
        <h1>Update Cude Runner</h1>
        <p>
          Reconnect this machine with the current runner to create a project with a versioned workflow.
        </p>
        <div>
          <Button onClick={() => go("machine")}>Machine details</Button>
        </div>
      </div>
    )
  if (!p || s.Phase === "choose")
    return (
      <div className="grid gap-6">
        <div className={between}>
          <div>
            <h1>Project setup</h1>
            <p className="mt-1 text-sm">Execution machine · {s.Name}</p>
          </div>
          <Button variant="outline" onClick={() => go("workflows")}>
            <Settings2 />
            Manage workflows
          </Button>
        </div>
        <section className={stack + " border-t pt-5"}>
          <h2>Connected resources</h2>
          <p>
            Select resources for this project. Cude Runner prepares the workspace using shared metadata.
          </p>
          <p className="text-sm">
            {!s.SupportsIntegrations
              ? "Update the runner to v0.5 or later."
              : resources === undefined
                ? "Resource inventory unavailable. Open Integrations to check access."
                : resources.length
                  ? keys.length + " of " + resources.length + " resources selected for this project."
                  : "Choose resources under Integrations first."}
          </p>
          {!!resources?.length && s.SupportsIntegrations && (
            <ListTable
              label="Connected resources"
              rows={resources}
              rowKey={(r) => r.key}
              searchText={(r) => r.label + " " + r.product}
              filters={[
                { label: "Filter connected products", all: "All products", value: (r) => r.product },
              ]}
              columns={[
                {
                  title: "Resource",
                  cell: (r) => (
                    <label className="flex min-h-10 cursor-pointer items-center gap-3">
                      <Checkbox
                        disabled={locked}
                        checked={keys.includes(r.key)}
                        onCheckedChange={(v) =>
                          setPicked(v ? [...keys, r.key] : keys.filter((k) => k !== r.key))
                        }
                      />
                      {r.label}
                    </label>
                  ),
                },
                { title: "Product", cell: (r) => r.product },
              ]}
            />
          )}
          <div className={line}>
            <Button
              disabled={locked || !keys.length || !s.SupportsIntegrations}
              onClick={() => send({ Op: "connected", ResourceKeys: keys })}
            >
              Use integrations
            </Button>
            <Button variant="outline" onClick={openDevelopment}>
              Manage development integrations
            </Button>
          </div>
        </section>
        <details className="group border-t pt-5">
          <summary className="flex min-h-11 items-center gap-2 text-lg font-semibold">
            <ChevronRight className="size-4 group-open:rotate-90" aria-hidden="true" />
            Explore locally
          </summary>
          <div className={stack + " pt-3"}>
            <p>Cude Runner checks only the read-only scope below. Local discovery uses no AI model.</p>
            <div className={between}>
              <div>
                <h3 className="text-sm">What Explore can inspect</h3>
                <p className="mt-1 text-sm">
                  {s.Scope?.trim().replaceAll("·", "/") ||
                    "Scope unavailable. Reconnect the machine to check its settings."}
                </p>
              </div>
            </div>
            <div>
              <Button
                variant="outline"
                disabled={locked || !s.Scope?.trim()}
                onClick={() => send({ Op: "explore" })}
              >
                Start Explore
              </Button>
            </div>
          </div>
        </details>
        <section className={stack + " border-t pt-5"}>
          <h2>Ready to Use</h2>
          <p>
            Cude Runner creates a separate workspace from the selected template and runs its starter
            tests. Requires Node.js 22+.
          </p>
          <NativeSelect
            aria-label="Starter template"
            value={kind}
            onChange={(e) => setKind(e.target.value)}
          >
            <option value="api">Node.js API</option>
            <option value="worker">Cloudflare Worker</option>
          </NativeSelect>
          <div>
            <Button
              variant="outline"
              disabled={locked}
              onClick={() => send({ Op: "ready", Choice: kind })}
            >
              View setup plan
            </Button>
          </div>
        </section>
      </div>
    )
  return (
    <div className={stack}>
      <div className={between}>
        <h1>{p.Title}</h1>
        <Button variant="outline" onClick={() => go("workflows")}>
          Manage workflows
        </Button>
      </div>
      <section className={stack}>
        <h2>{p.Engine ? "AI recommendation" : "Suggested workflow"}</h2>
        <p>{p.Reason}</p>
        {p.Workflow && (
          <p className="text-sm">
            {p.Workflow.Name} · v{p.Workflow.Revision}
            {p.Engine ? " · " + (s.Models.find((m) => m.ID === p.Engine)?.Label || p.Engine) : ""}
          </p>
        )}
        <details className="rounded-lg border p-4 text-sm">
          <summary className="font-medium">AI-assisted setup (optional)</summary>
          <div className={stack + " mt-3"}>
            <p>
              Ask a verified model to suggest a workflow template. Only project type, resource count and
              capability flags are sent. This uses subscription quota and never installs a project.
            </p>
            {models.length ? (
              <div className={line}>
                <div className="min-w-0 max-w-full">
                  <NativeSelect
                    aria-label="Recommendation model"
                    value={model}
                    onChange={(e) => chooseModel(e.target.value)}
                  >
                    <option value="">Select a model</option>
                    {models.map((m) => (
                      <option key={m.ID} value={m.ID}>
                        {m.Label}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
                <Button
                  type="button"
                  disabled={locked || !models.some((m) => m.ID === model)}
                  variant="outline"
                  onClick={() => {
                    pick("")
                    void send({ Op: "recommend", ModelID: model })
                  }}
                >
                  {__PREVIEW__ ? "Simulate recommendation" : "Recommend workflow"}
                </Button>
              </div>
            ) : (
              <div>
                <Button variant="outline" onClick={() => go("machine")}>
                  Verify a CLI
                </Button>
              </div>
            )}
          </div>
        </details>
        <FlowSelect catalog={catalog} selected={selected} change={pick} />
        {flow && (
          <>
            <WorkflowSteps workflow={flow} catalog={catalog} />
            <p className="text-sm">
              {new Set(flow.Steps.map((s) => s.AgentID)).size} distinct agents · {flow.Steps.length}{" "}
              steps. You can assign machines and models before running tasks.
            </p>
          </>
        )}
      </section>
      {p.Evidence && (
        <section>
          <h2>{p.Kind === "connected" ? "Shared resources" : "Read-only discovery results"}</h2>
          {p.Kind !== "connected" && <p>{p.Evidence.Tools?.join(", ") || "No tools found"}</p>}
          <ListTable
            label="Findings"
            rows={(p.Evidence.Findings || []).map((f, index) => ({ ...f, index }))}
            rowKey={(f) => f.index}
            searchText={(f) => f.Source + " " + f.Detail}
            filters={[
              { label: "Filter findings", all: "All statuses", value: (f) => statusLabel(f.Status) },
            ]}
            columns={[
              { title: "Source", cell: (f) => <strong>{f.Source}</strong> },
              { title: "Status", cell: (f) => <Status value={f.Status} /> },
              { title: "Detail", cell: (f) => f.Detail },
            ]}
          />
        </section>
      )}
      <form
        className={stack}
        onSubmit={(e) => {
          e.preventDefault()
          const f = new FormData(e.currentTarget)
          send({
            Op: "install",
            WorkflowID: flow?.ID,
            WorkflowRevision: flow?.Revision,
            Text: String(f.get("project")),
            Criteria: String(f.get("goal")),
          })
        }}
      >
        <label>
          Project name
          <Input name="project" required defaultValue={p.Title} maxLength={70} />
        </label>
        <label>
          Goal
          <Textarea name="goal" maxLength={350} />
        </label>
        <p className="text-sm">
          Setup creates projects/{p.ID} on this machine. Your source repository stays unchanged. Cude
          Runner installs the workspace without a model call.
        </p>
        <div className={line}>
          <Button type="submit" disabled={locked || __PREVIEW__ || !flow}>
            {__PREVIEW__ ? "Setup disabled in preview" : "Approve and install"}
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={locked}
            onClick={() => send({ Op: "back" })}
          >
            Back
          </Button>
        </div>
      </form>
    </div>
  )
}
export function Board({
  catalog,
  s,
  locked,
  go,
  send,
  resources,
  openDevelopment,
  section,
}: ProjectProps & { section: "pipeline" | "resources" }) {
  const tasks = s.Tasks || [],
    p = s.Plan!
  const [revision, pick] = useState("")
  const current = p.Workflow ? workflowRef(p.Workflow) : ""
  const replacement = choices(catalog).find((w) => workflowRef(w) === revision)
  const frozen = tasks.some((t) => ["review", "waiting", "running"].includes(t.Status))
  const stages = p.Roles.map((key, index) => {
    const step = getStep(p, key),
      binding = s.Bindings?.[key]
    const assignee =
      binding?.Spec.Name ||
      catalog.Agents.find((a) => a.ID === defaultAgent(s, key))?.Name ||
      "Unassigned"
    return {
      key,
      index,
      step: stepName(s, key),
      condition: step?.When === "always" ? "Always" : step?.When || "Always",
      assignee,
      status: ready(s, key) ? "Ready" : binding ? "Check model" : "Assign agent",
    }
  })
  const shared = resources?.filter((r) => !p.ResourceKeys || p.ResourceKeys.includes(r.key))
  return (
    <div className="grid gap-6">
      <div className={between}>
        <div>
          <h1>
            {section === "resources"
              ? "Project resources"
              : section === "pipeline"
                ? "Development pipeline"
                : "Tasks"}
          </h1>
          <p className="mt-1 text-sm">
            {s.Current.Name} · {s.Current.Goal || p.Title}
          </p>
        </div>
        {section === "pipeline" ? (
          <Button variant="outline" onClick={() => go("team")}>
            <Settings2 />
            Manage team
          </Button>
        ) : (
          <Button variant="outline" onClick={openDevelopment}>
            Manage development integrations
          </Button>
        )}
      </div>
      {section === "pipeline" ? (
        <div className={stack}>
          <div className={between}>
            <h2>{p.Workflow ? p.Workflow.Name + " · v" + p.Workflow.Revision : "Imported workflow"}</h2>
            <Button variant="outline" onClick={() => go("workflows")}>
              Manage workflows
            </Button>
          </div>
          <ListTable
            label="Pipeline steps"
            scope="pipeline"
            rows={stages}
            rowKey={(r) => r.key}
            searchText={(r) => [r.condition, r.assignee, r.step].join(" ")}
            filters={[{ label: "Filter steps", all: "All statuses", value: (r) => r.status }]}
            columns={[
              {
                title: "Step",
                cell: (r) => (
                  <strong>
                    {r.index + 1} / {r.step}
                  </strong>
                ),
              },
              { title: "Run when", cell: (r) => r.condition },
              { title: "Assigned to", cell: (r) => r.assignee },
              {
                title: "Status",
                cell: (r) => <Tag v={r.status === "Ready" ? "success" : "warning"}>{r.status}</Tag>,
              },
            ]}
          />
          <p className="text-sm">Human approval is required after the last applicable step.</p>
          <section className={stack + " border-t pt-5"}>
            <h2>Switch workflow</h2>
            <p className="text-sm">
              Future tasks use the selected version and its default assignments. Completed drafts and
              their results are preserved.
            </p>
            {frozen && (
              <div>
                <Tag v="warning">Finish active reviews and waiting tasks before switching.</Tag>
              </div>
            )}
            {s.SupportsWorkflows ? (
              <>
                <FlowSelect catalog={catalog} selected={revision || current} change={pick} />
                {replacement && revision !== current && (
                  <WorkflowSteps workflow={replacement} catalog={catalog} />
                )}
                <div>
                  <Button
                    disabled={locked || frozen || !replacement || revision === current}
                    onClick={() => {
                      void send({
                        Op: "setWorkflow",
                        WorkflowID: replacement?.ID,
                        WorkflowRevision: replacement?.Revision,
                      })
                      pick("")
                    }}
                  >
                    Apply workflow
                  </Button>
                </div>
              </>
            ) : (
              <p>Update Cude Runner to switch workflows.</p>
            )}
          </section>
        </div>
      ) : (
        <section className="grid min-w-0 gap-4">
          <h2>Workspace and shared resources</h2>
          <code className="my-3 block">{s.Path}</code>
          <p className="text-sm">
            Each task ends with a local draft for review. Approval saves a version on this machine.
          </p>
          {!s.SupportsIntegrations ? (
            <p>Update this runner for resource context.</p>
          ) : !resources ? (
            <p>Shared resources unavailable.</p>
          ) : (
            <>
              <ListTable
                label="Shared resources"
                scope="resources"
                rows={shared || []}
                rowKey={(r) => r.key}
                searchText={(r) => r.product + " " + r.label}
                filters={[{ label: "Filter products", all: "All products", value: (r) => r.product }]}
                columns={[
                  { title: "Resource", cell: (r) => r.label },
                  { title: "Product", cell: (r) => r.product },
                ]}
                empty="No resources are shared with this project."
              />
              {p.ResourceKeys?.some((k) => !resources.some((r) => r.key === k)) && (
                <Tag v="warning">Some project resources are no longer available.</Tag>
              )}
            </>
          )}
        </section>
      )}
    </div>
  )
}
