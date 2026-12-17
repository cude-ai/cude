import templates from "../packages/contracts/agent-defaults.json"
import { ListTable } from "./list-table"
import { useEffect, useRef, useState, type FormEvent } from "react"
import {
  Server,
  Settings2,
  Plus,
  FilePenLine,
  Unlink,
  ArrowUp,
  ArrowDown,
  FlaskConical,
  ChevronRight,
  Globe,
  ChevronDown,
} from "lucide-react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Textarea } from "./components/ui/textarea"
import { NativeSelect } from "./components/ui/native-select"
import { Tag, Modal, Status, between, line, stack, label } from "./common"
import { assignmentStatus, availableModels, blankSpec, eligible } from "./agent-data"
import type { AgentSpec, AgentCatalog, Assignment, Change, Machine, Model, CatalogSave } from "./types"
import { cn } from "./lib/utils"
import { FeatureLayout } from "./feature-layout"
import { detailItem, detailRail } from "./detail-navigation"
type CatalogProps = {
  catalog: AgentCatalog
  list: Machine[]
  chosen: string
  selectAgent: (id: string) => void
  save: CatalogSave
  openMachine: (id: string) => void
  locked: boolean
  preferred: string
}
type Editor = {
  kind: Change["Op"]
  spec: AgentSpec
  version: number
  machine: string
  profiles: Model[]
}
export function AgentStatus({ assignment, machine }: { assignment: Assignment; machine?: Machine }) {
  const value = assignmentStatus(assignment, machine)
  return (
    <Tag v={value === "Configured" ? "success" : value === "Offline" ? "neutral" : "warning"}>
      {value}
    </Tag>
  )
}
function agentCount(n: number) {
  return n === 1 ? "1 machine" : n + " machines"
}
function ModelLabel({ profile: p }: { profile: Model }) {
  const base = p.Label.replace(/^Codex · /, "")
  const name = p.Effort ? base.replace(" · " + p.Effort, "") : base
  return (
    <span className="inline-flex min-w-0 flex-wrap items-center gap-1.5">
      <span className="font-medium">{name}</span>
      {p.Effort && <span className="rounded border px-1.5 py-0.5 text-xs">{p.Effort}</span>}
    </span>
  )
}
export function GlobalAgents({
  catalog,
  list,
  chosen,
  selectAgent,
  save,
  openMachine,
  locked,
  preferred,
}: CatalogProps) {
  const [edit, setEdit] = useState<Editor | null>(null)
  const [filter, search] = useState(""),
    [note, setNote] = useState(""),
    [saving, setSaving] = useState(false),
    [error, setError] = useState("")
  const [simulation, simulate] = useState<{ key: string; index: number } | null>(null)
  const agent = catalog.Agents.find((a) => a.ID === chosen) || catalog.Agents[0]
  const connections = catalog.Assignments.filter((a) => a.AgentID === agent.ID)
  const matches = catalog.Agents.filter((a) =>
    (a.Name + " " + a.Purpose).toLowerCase().includes(filter.trim().toLowerCase()),
  )
  const candidates = list.filter(
    (m) =>
      m.Online &&
      m.State.SupportsAgents &&
      !m.State.Busy &&
      !m.Pending &&
      !connections.some((item) => item.Machine === m.State.ID),
  )
  const machine = list.find((m) => m.State.ID === edit?.machine)
  const profiles = edit?.profiles || []
  const models = machine ? availableModels(machine.State) : []
  const disabled = locked || saving
  const editable =
    machine?.Online && machine.State.SupportsAgents && !machine.State.Busy && !machine.Pending
  const unique = new Set(profiles.map((p) => p.ID)).size === profiles.length
  const invalid = !!profiles.length && (!machine || profiles.some((p) => !eligible(machine.State, p)))
  const stale = edit && edit.version !== catalog.Version
  const changed = useRef(false)
  const configureButton = useRef<HTMLButtonElement>(null)
  const choose = (id: string) => {
    selectAgent(id)
    setNote("")
    simulate(null)
  }
  const open = (kind: Change["Op"], item?: Assignment) => {
    setError("")
    setNote("")
    const target =
      item?.Machine ||
      candidates.find((m) => m.State.ID === preferred)?.State.ID ||
      candidates[0]?.State.ID ||
      ""
    setEdit({
      kind,
      spec: kind === "create" ? blankSpec() : agent,
      version: catalog.Version,
      machine: target,
      profiles: item?.Profiles || [],
    })
  }
  function move(i: number, j: number) {
    const result = profiles.slice()
    const old = result[i]
    result[i] = result[j]
    result[j] = old
    setEdit({ ...edit!, profiles: result })
  }
  function setModel(i: number, id: string) {
    const result = profiles.slice()
    if (id) result[i] = models.find((p) => p.ID === id)!
    else result.splice(i, 1)
    setEdit({ ...edit!, profiles: result })
  }
  const submit = async (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!edit || saving || locked || stale) return
    const { spec, kind, version } = edit
    const change: Change = { Version: version, Op: kind, AgentID: spec.ID }
    if (kind === "create" || kind === "update") {
      const trimmed = {
        ...spec,
        Name: spec.Name.trim(),
        Purpose: spec.Purpose.trim(),
        Instructions: spec.Instructions.trim(),
        Output: spec.Output.trim(),
      }
      if (!trimmed.Name || !trimmed.Instructions || !trimmed.Purpose || !trimmed.Output) {
        setError("Complete all spec fields.")
        return
      }
      change.Spec = trimmed
    } else {
      change.Machine = edit.machine
      if (kind === "configure") change.Profiles = profiles
    }
    setSaving(true)
    setError("")
    try {
      const result = await save(change)
      simulate(null)
      if (kind === "create") {
        search("")
        choose(result.Agents[result.Agents.length - 1].ID)
      }
      if (kind === "assign") {
        setEdit({
          kind: "configure",
          spec,
          version: result.Version,
          machine: edit.machine,
          profiles: [],
        })
        changed.current = true
        return
      }
      setEdit(null)
      setNote(
        {
          create: "Agent created. Assign it to a machine to choose models.",
          update: "Spec updated for future runs on all assigned machines.",
          configure: "Model order saved for " + machine?.State.Name + ".",
          unassign: "Assignment removed. The global agent is unchanged.",
        }[kind],
      )
    } catch (err) {
      setError((err as Error).message)
    } finally {
      setSaving(false)
    }
  }
  useEffect(() => {
    if (changed.current && edit?.kind === "configure") {
      changed.current = false
      const primary = document.getElementById("model-0")
      if (primary instanceof HTMLSelectElement && !primary.disabled) primary.focus()
      else configureButton.current?.focus()
    }
  }, [edit?.kind])
  const dialogTitle = {
    create: "New agent",
    update: "Edit spec",
    assign: "Assign machine",
    configure: "Configure models",
    unassign: "Unassign agent",
  }
  const dialogDesc = {
    create: "Create a global spec. You can assign machines and models next.",
    update:
      "Changes apply to future runs on " +
      agentCount(connections.length) +
      ". Active runs keep their current spec.",
    assign: "Assign " + agent.Name + " first. You can then choose models available on that machine.",
    configure: agent.Name + " / " + (machine?.State.Name || "Offline machine"),
    unassign:
      "Remove " +
      agent.Name +
      " from " +
      (machine?.State.Name || connections.find((a) => a.Machine === edit?.machine)?.MachineName) +
      "? This removes its model order here. Teams using this agent may need a new selection.",
  }
  const title = agent.Name
  return (
    <>
      <FeatureLayout
        id="agent-content"
        label="Agent directory"
        navigation={
          <>
            <aside aria-label="Agent directory" className={detailRail}>
              <Input
                type="search"
                aria-label="Search agents"
                placeholder="Search agents"
                value={filter}
                onChange={(e) => search(e.target.value)}
              />
              <div className="mt-3 grid gap-1">
                {matches.map((item) => {
                  const count = catalog.Assignments.filter((a) => a.AgentID === item.ID).length
                  return (
                    <Button
                      key={item.ID}
                      variant="ghost"
                      aria-current={agent.ID === item.ID ? "page" : undefined}
                      aria-controls="agent-content"
                      className={detailItem}
                      onClick={() => choose(item.ID)}
                    >
                      <span className="min-w-0 flex-1">{item.Name}</span>{" "}
                      <span className="font-normal tabular-nums text-muted-foreground">
                        {count}
                        <span className="sr-only">{count === 1 ? " machine" : " machines"}</span>
                      </span>
                    </Button>
                  )
                })}
                {!matches.length && <p className="text-sm">No matching agents.</p>}
              </div>
            </aside>
          </>
        }
      >
        <div className={between}>
          <div>
            <h1>Global agents</h1>
            <p className="mt-1 text-sm">
              Share one spec across machines and choose models for each assignment.
            </p>
          </div>
          <Button disabled={disabled} onClick={() => open("create")}>
            <Plus />
            New agent
          </Button>
        </div>
        <div className="min-w-0">
          <section aria-label="Global specification">
            <div className={between}>
              <div className={line}>
                <h2 className="text-xl">{title}</h2>
                <span className="flex items-center gap-1.5 text-sm text-muted-foreground">
                  <Globe aria-hidden="true" className="size-4" />
                  Spec v{agent.Revision}
                </span>
              </div>
              <Button variant="outline" disabled={disabled} onClick={() => open("update")}>
                <FilePenLine />
                Edit spec
              </Button>
            </div>
            <p className="mt-2 whitespace-pre-wrap text-sm">{agent.Purpose}</p>
            <details key={agent.ID} className="group mt-3 text-sm">
              <summary className="inline-flex min-h-9 items-center gap-2 font-medium">
                Instructions and output
                <ChevronDown className="size-4 group-open:rotate-180" />
              </summary>
              <div className="mt-2 grid gap-3 rounded-md bg-muted p-4">
                <div>
                  <strong>Instructions</strong>
                  <p className="whitespace-pre-wrap">{agent.Instructions}</p>
                </div>
                <div>
                  <strong>Expected output</strong>
                  <p className="whitespace-pre-wrap">{agent.Output}</p>
                  {(["Skills", "Tools", "Knowledge"] as const).map(
                    (name) =>
                      agent[name] && (
                        <div key={name} className="mt-3">
                          <strong>{name}</strong>
                          <p className="whitespace-pre-wrap">{agent[name]}</p>
                        </div>
                      ),
                  )}
                </div>
              </div>
            </details>
            {catalog.History?.some((h) => h.ID === agent.ID) && (
              <details className="mt-2 text-sm" key={"history-" + agent.ID}>
                <summary className="inline-flex min-h-9 items-center gap-2 font-medium">
                  Version history <ChevronDown className="size-4" />
                </summary>
                <ListTable
                  label="Spec versions"
                  rows={catalog.History.filter((h) => h.ID === agent.ID).reverse()}
                  rowKey={(h) => h.Revision}
                  searchText={(h) =>
                    [h.Name, h.Purpose, h.Instructions, h.Output, "v" + h.Revision].join(" ")
                  }
                  filters={[
                    { label: "Filter version", all: "All versions", value: (h) => "v" + h.Revision },
                  ]}
                  columns={[
                    {
                      title: "Version",
                      cell: (h) => (
                        <strong>
                          {h.Name} / Spec v{h.Revision}
                        </strong>
                      ),
                    },
                    {
                      title: "Specification",
                      cell: (h) => (
                        <>
                          <p>{h.Purpose}</p>
                          <p className="whitespace-pre-wrap">{h.Instructions}</p>
                          <p>{h.Output}</p>
                        </>
                      ),
                    },
                    {
                      title: "Actions",
                      cell: (h) => (
                        <Button
                          variant="outline"
                          disabled={disabled}
                          onClick={() => {
                            setError("")
                            setNote("")
                            setEdit({
                              kind: "update",
                              version: catalog.Version,
                              spec: { ...h, Revision: agent.Revision },
                              machine: "",
                              profiles: [],
                            })
                          }}
                        >
                          Review and restore v{h.Revision}
                        </Button>
                      ),
                    },
                  ]}
                />
              </details>
            )}
          </section>
          <div role="status">
            {note && (
              <div className="mt-4">
                <Tag v="success">{note}</Tag>
              </div>
            )}
          </div>
          <section className="mt-6 border-t pt-5">
            <div className={between}>
              <h2>
                Machine assignments{" "}
                <span className="ml-1 text-base font-normal text-muted-foreground">
                  {connections.length}
                </span>
              </h2>
              <Button
                id="assign-machine"
                disabled={disabled || !candidates.length}
                variant="outline"
                onClick={() => open("assign")}
              >
                <Plus />
                Assign machine
              </Button>
            </div>
            {!candidates.length && (
              <p className="mt-2 text-sm">
                {!list.length
                  ? "Connect a machine before assigning agents."
                  : "This agent is already assigned to all available machines."}
              </p>
            )}
            {!connections.length && (
              <div className="mt-5 border-y py-8">
                <h3>No machine assigned</h3>
                <p className="mt-1 text-sm">
                  Assign a machine to see its authenticated CLI tools and models.
                </p>
              </div>
            )}
            {!!connections.length && (
              <ListTable
                key={agent.ID}
                label="Machine assignments"
                className="mt-4"
                rows={connections.map((item) => {
                  const host = list.find((m) => m.State.ID === item.Machine)
                  const name = host?.State.Name || item.MachineName
                  const busy = !!(host?.Pending || host?.State.Busy)
                  const key = agent.ID + "-" + item.Machine + "-" + catalog.Version
                  const index = simulation?.key === key ? simulation.index : 0
                  const tool = (p: Model) =>
                    host?.State.Engines.find((e) => e.Key === p.Engine)?.Label || p.Engine
                  return { item, host, name, busy, index, key, tool }
                })}
                rowKey={(r) => r.item.Machine}
                searchText={(r) => [r.name, ...r.item.Profiles.map(label)].join(" ")}
                filters={[
                  {
                    label: "Filter assignment status",
                    all: "All statuses",
                    value: ({ item, host }) => assignmentStatus(item, host),
                  },
                ]}
                columns={[
                  {
                    title: "Machine",
                    cell: ({ item, host, name }) => (
                      <button
                        type="button"
                        className="inline-flex items-center gap-2 font-semibold hover:underline"
                        disabled={!host}
                        onClick={() => openMachine(item.Machine)}
                      >
                        <Server aria-hidden="true" className="size-4" />
                        {name}
                        <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
                      </button>
                    ),
                  },
                  {
                    title: "Status",
                    cell: ({ item, host }) => <AgentStatus assignment={item} machine={host} />,
                  },
                  {
                    title: "Model priority",
                    className: "w-[42%]",
                    cell: ({ item, host, key, tool, index }) => (
                      <>
                        {!item.Profiles.length ? (
                          <p className="text-sm">Choose a primary model to enable this agent.</p>
                        ) : (
                          <ol className="divide-y">
                            {item.Profiles.map((profile, i) => {
                              const compatible = host?.Online && eligible(host.State, profile)
                              const check = host?.State.Checked?.[profile.ID]?.Value
                              return (
                                <li
                                  key={profile.ID}
                                  className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2 text-sm"
                                >
                                  <span className="text-muted-foreground">
                                    {i === 0 ? "Primary" : "Fallback " + i}
                                  </span>
                                  <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
                                    <ModelLabel profile={profile} />
                                    <span className="text-muted-foreground">{tool(profile)}</span>
                                  </div>
                                  <div>
                                    {!host?.Online ? (
                                      <Tag v="neutral">Unavailable</Tag>
                                    ) : !compatible ? (
                                      <Tag v="warning">Check access</Tag>
                                    ) : i < index ? (
                                      <Status value="quota" />
                                    ) : index > 0 && i === index ? (
                                      <Tag v="info">Took over</Tag>
                                    ) : (
                                      <Status value={check || "unknown"} />
                                    )}
                                  </div>
                                </li>
                              )
                            })}
                          </ol>
                        )}
                        {__PREVIEW__ && item.Profiles.length > 1 && (
                          <div className={line + " mt-2"}>
                            <Button
                              variant="ghost"
                              size="sm"
                              id={"simulate-" + item.Machine}
                              disabled={disabled || !host?.Online}
                              onClick={() =>
                                simulate({
                                  key,
                                  index: index + 1 === item.Profiles.length ? 0 : index + 1,
                                })
                              }
                            >
                              <FlaskConical />
                              {index + 1 === item.Profiles.length
                                ? "Reset simulation"
                                : "Simulate quota limit"}
                            </Button>
                            {index > 0 && (
                              <span className="text-sm text-muted-foreground" role="status">
                                {tool(item.Profiles[index])} took over the current step.
                              </span>
                            )}
                          </div>
                        )}
                      </>
                    ),
                  },
                  {
                    title: "Actions",
                    cell: ({ item, host, busy, name }) => (
                      <div className="flex flex-wrap items-center gap-1 @2xl/list:justify-end">
                        <Button
                          variant="ghost"
                          size="sm"
                          id={"configure-" + item.Machine}
                          disabled={disabled || !host?.Online || busy || !host.State.SupportsAgents}
                          onClick={() => open("configure", item)}
                        >
                          <Settings2 />
                          {item.Profiles.length ? "Edit models" : "Configure models"}
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={"Unassign from " + name}
                          title="Unassign"
                          disabled={disabled || busy}
                          onClick={() => open("unassign", item)}
                        >
                          <Unlink />
                        </Button>
                      </div>
                    ),
                  },
                ]}
              />
            )}
          </section>
        </div>
      </FeatureLayout>
      {edit && (
        <Modal
          close={() => {
            if (!saving) setEdit(null)
          }}
          restoreFocusId={
            edit.kind === "configure"
              ? "configure-" + edit.machine
              : edit.kind === "unassign"
                ? "assign-machine"
                : undefined
          }
          title={dialogTitle[edit.kind]}
          desc={dialogDesc[edit.kind]}
        >
          <form className={stack + " text-sm"} onSubmit={submit}>
            {(edit.kind === "create" || edit.kind === "update") && (
              <>
                {edit.kind === "create" && (
                  <label className="grid gap-1">
                    Agent template
                    <NativeSelect
                      aria-label="Agent template"
                      defaultValue=""
                      onChange={(event) => {
                        const template = templates.find((t) => t.ID === event.target.value)
                        setEdit({
                          ...edit,
                          spec: template
                            ? { ...template, ID: "", Name: template.Name + " copy", Revision: 0 }
                            : blankSpec(),
                        })
                      }}
                    >
                      <option value="">Start from scratch</option>
                      {templates.map((t) => (
                        <option key={t.ID} value={t.ID}>
                          {t.Name}
                        </option>
                      ))}
                    </NativeSelect>
                  </label>
                )}
                <label className="grid gap-1">
                  Name
                  <Input
                    required
                    maxLength={64}
                    value={edit.spec.Name}
                    onChange={(e) => setEdit({ ...edit, spec: { ...edit.spec, Name: e.target.value } })}
                  />
                </label>
                <label className="grid gap-1">
                  Purpose
                  <Textarea
                    required
                    rows={2}
                    maxLength={240}
                    value={edit.spec.Purpose}
                    onChange={(e) =>
                      setEdit({ ...edit, spec: { ...edit.spec, Purpose: e.target.value } })
                    }
                  />
                </label>
                <label className="grid gap-1">
                  Instructions
                  <Textarea
                    className="min-h-28"
                    required
                    maxLength={4000}
                    value={edit.spec.Instructions}
                    onChange={(e) =>
                      setEdit({ ...edit, spec: { ...edit.spec, Instructions: e.target.value } })
                    }
                  />
                </label>
                <label className="grid gap-1">
                  Expected output
                  <Textarea
                    required
                    maxLength={600}
                    value={edit.spec.Output}
                    onChange={(e) =>
                      setEdit({ ...edit, spec: { ...edit.spec, Output: e.target.value } })
                    }
                  />
                </label>
                {(["Skills", "Tools", "Knowledge"] as const).map((field) => (
                  <label key={field} className="grid gap-1">
                    {field}
                    {field === "Tools" ? " (guidance only)" : ""}
                    <Textarea
                      maxLength={2000}
                      value={edit.spec[field] || ""}
                      onChange={(e) =>
                        setEdit({ ...edit, spec: { ...edit.spec, [field]: e.target.value } })
                      }
                    />
                  </label>
                ))}
                <p>These fields provide context. They do not grant tool access or add integrations.</p>
                <p>
                  Assigned providers receive this spec during a run. Keep credentials out of these
                  fields. The workflow controls permissions and output format.
                </p>
              </>
            )}
            {edit.kind === "assign" && (
              <>
                <label className="grid gap-1">
                  Machine
                  <NativeSelect
                    required
                    value={edit.machine}
                    onChange={(e) => setEdit({ ...edit, machine: e.target.value })}
                  >
                    {!candidates.some((m) => m.State.ID === edit.machine) && (
                      <option value="">Select a machine</option>
                    )}
                    {candidates.map((m) => (
                      <option key={m.State.ID} value={m.State.ID}>
                        {m.State.Name} / {m.State.Platform}
                      </option>
                    ))}
                  </NativeSelect>
                </label>
                {machine && (
                  <p>
                    {machine.State.Engines.filter(
                      (e) => e.Installed && machine.State.Auth?.[e.Key]?.Value === "ok",
                    )
                      .map((e) => e.Label)
                      .join(", ") || "No verified CLI sessions"}
                  </p>
                )}
                <p>Only connected, idle machines without this agent are listed.</p>
              </>
            )}
            {edit.kind === "configure" && (
              <>
                <div className={line}>
                  <Tag v="neutral">Assigned</Tag>
                  <span className="text-muted-foreground">Spec v{edit.spec.Revision}</span>
                </div>
                {!editable && <Tag v="warning">Wait for this machine to be online and idle.</Tag>}
                {machine && (
                  <>
                    <div>
                      <h3>CLI authentication</h3>
                      <div className="mt-2 grid gap-2">
                        {machine.State.Engines.map((e) => (
                          <div key={e.Key} className={between}>
                            <span>{e.Label}</span>
                            <Status
                              value={e.Installed ? machine.State.Auth?.[e.Key]?.Value : "missing"}
                            />
                          </div>
                        ))}
                      </div>
                    </div>
                    <div className="border-t pt-3">
                      <h3>Model order</h3>
                      <p className="mt-1">
                        Only models from verified CLI sessions on this machine are selectable. A
                        successful call confirms profile access.
                      </p>
                    </div>
                    {!models.length && <p>Verify a CLI in Machine details to enable configuration.</p>}
                    {[0, 1, 2]
                      .filter((i) => i <= profiles.length)
                      .map((i) => {
                        const current = profiles[i],
                          name = i ? "Fallback " + i : "Primary model"
                        return (
                          <div key={i} className="grid min-w-0 gap-1">
                            <label htmlFor={"model-" + i}>{name}</label>
                            <div className="flex min-w-0 items-center gap-1">
                              <NativeSelect
                                id={"model-" + i}
                                disabled={!editable || !models.length}
                                required={i === 0}
                                value={current && eligible(machine.State, current) ? current.ID : ""}
                                onChange={(e) => setModel(i, e.target.value)}
                              >
                                <option value="" disabled={i === 0}>
                                  {current && !eligible(machine.State, current)
                                    ? "Unavailable / " + label(current)
                                    : i
                                      ? current
                                        ? "Remove fallback"
                                        : "Add fallback"
                                      : "Select a model"}
                                </option>
                                {machine.State.Engines.map((engine) => {
                                  const group = models.filter((p) => p.Engine === engine.Key)
                                  return group.length ? (
                                    <optgroup key={engine.Key} label={engine.Label}>
                                      {group.map((p) => (
                                        <option
                                          key={p.ID}
                                          value={p.ID}
                                          disabled={profiles.some((x, j) => j !== i && x.ID === p.ID)}
                                        >
                                          {label(p)}
                                          {machine.State.Checked?.[p.ID]?.Value === "quota"
                                            ? " (quota reached)"
                                            : ""}
                                        </option>
                                      ))}
                                    </optgroup>
                                  ) : null
                                })}
                              </NativeSelect>
                              {current && (
                                <>
                                  <Button
                                    type="button"
                                    size="icon"
                                    aria-label={"Move " + name + " up"}
                                    variant="ghost"
                                    disabled={i === 0}
                                    onClick={() => move(i, i - 1)}
                                  >
                                    <ArrowUp />
                                  </Button>
                                  <Button
                                    type="button"
                                    size="icon"
                                    aria-label={"Move " + name + " down"}
                                    variant="ghost"
                                    disabled={i === profiles.length - 1}
                                    onClick={() => move(i, i + 1)}
                                  >
                                    <ArrowDown />
                                  </Button>
                                  {i > 0 && (
                                    <Button
                                      type="button"
                                      size="icon"
                                      variant="ghost"
                                      aria-label={"Remove " + name}
                                      onClick={() => setModel(i, "")}
                                    >
                                      <Unlink />
                                    </Button>
                                  )}
                                </>
                              )}
                            </div>
                            {current && (
                              <div className={line}>
                                <Status
                                  value={
                                    eligible(machine.State, current)
                                      ? machine.State.Checked?.[current.ID]?.Value
                                      : "unknown"
                                  }
                                />
                                <span className="text-xs text-muted-foreground">
                                  {current.Engine} / {current.Name || "CLI default"}
                                </span>
                              </div>
                            )}
                          </div>
                        )
                      })}
                    {(!unique || invalid) && (
                      <Tag v="warning">Replace or remove unavailable and duplicate profiles.</Tag>
                    )}
                    <p>
                      On a quota limit the next provider receives this step’s input. Authentication
                      failures stop the run.
                    </p>
                  </>
                )}
              </>
            )}
            {(error || stale) && (
              <div role="alert">
                <Tag v="destructive">
                  {stale ? "This catalog changed. Reopen the editor before saving." : error}
                </Tag>
              </div>
            )}
            <div className={line + " justify-end border-t pt-4"}>
              {edit.kind === "configure" && machine && (
                <Button
                  ref={configureButton}
                  type="button"
                  variant="ghost"
                  className="mr-auto"
                  onClick={() => openMachine(edit.machine)}
                >
                  Machine details
                </Button>
              )}
              <Button type="button" variant="outline" disabled={saving} onClick={() => setEdit(null)}>
                {edit.kind === "configure" && !edit.profiles.length ? "Finish later" : "Cancel"}
              </Button>
              <Button
                type="submit"
                variant={edit.kind === "unassign" ? "destructive" : "default"}
                disabled={
                  disabled ||
                  !!stale ||
                  (edit.kind === "configure" &&
                    (!unique || !profiles.length || invalid || !editable)) ||
                  (edit.kind === "assign" && !candidates.some((m) => m.State.ID === edit.machine))
                }
              >
                {saving
                  ? "Saving…"
                  : {
                      create: "Create agent",
                      update: "Save spec",
                      assign: "Assign and configure",
                      configure: "Save models",
                      unassign: "Unassign",
                    }[edit.kind]}
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </>
  )
}
