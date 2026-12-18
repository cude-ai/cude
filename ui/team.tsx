import { ListTable } from "./list-table"
import { useState } from "react"
import { ArrowRight, Check, UserRoundCheck, Settings2, Undo2 } from "lucide-react"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { label, Tag, between, line, type Props } from "./common"
import { defaultAgent, stepName, teamProject, teamRoles, eligible } from "./agent-data"
import type { TeamChange } from "./types"

type TeamProps = Pick<Props, "s" | "locked" | "go"> & {
  version: number
  save: (a: TeamChange) => Promise<void>
}

export function TeamEditor({ s, locked, go, version, save }: TeamProps) {
  const [draft, setDraft] = useState<TeamChange | null>(null)
  const [error, setError] = useState(""),
    [note, setNote] = useState(""),
    [busy, setBusy] = useState(false)
  const roles = teamRoles(s),
    project = teamProject(s),
    assigned = s.Assigned || []
  const stale = draft !== null && draft.Version !== version
  const disabled = locked || busy || stale || !s.SupportsAgents
  const members: Record<string, string> = Object.fromEntries(
    Object.entries(draft?.Members ?? s.Team?.Members ?? {}).filter(([key]) => roles.includes(key)),
  )
  const rows = roles.map((role) => {
    const choices = assigned
    const id = members[role]
    const current = choices.find((b) => b.AgentID === (id || defaultAgent(s, role)))
    const usable = !!current?.Profiles.length && current.Profiles.every((m) => eligible(s, m))
    const status = !current
      ? id
        ? "Assignment removed"
        : choices.length
          ? "Choose agent"
          : "Unassigned"
      : !current.Profiles.length
        ? "Needs models"
        : !usable
          ? "Check access"
          : "Ready"
    return { role, id, choices, current, status, usable }
  })
  const update = (role: string, id: string) => {
    const updated = { ...members }
    if (id) updated[role] = id
    else delete updated[role]
    setDraft({ Op: "team", Project: project, Machine: s.ID, Version: version, Members: updated })
    setError("")
    setNote("")
  }
  const discard = () => {
    setDraft(null)
    setError("")
    setNote("")
  }
  const commit = async () => {
    if (!draft || disabled) return
    setBusy(true)
    setError("")
    try {
      await save(draft)
      setNote("Team saved. New runs will use these agents.")
      setDraft(null)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }
  const invalid = rows.some(
    (r) => r.id && (!r.current || (!r.usable && s.Team?.Members[r.role] !== r.id)),
  )
  const readyCount = rows.filter((r) => r.usable).length
  return (
    <div className="grid min-w-0 gap-7">
      <div className={between}>
        <div className="min-w-0">
          <h1>{"Project team"}</h1>
          <p className="mt-1 text-sm">
            {project ? s.Current.Name + " / " + s.Name : s.Name + " / Before project creation"}
            {s.Team ? " / Team v" + s.Team.Revision : ""}
          </p>
        </div>
        <div className={line}>
          {draft && (
            <Button variant="outline" disabled={busy} onClick={discard}>
              <Undo2 />
              Discard changes
            </Button>
          )}
          <Button disabled={!draft || disabled || invalid} onClick={commit}>
            <Check />
            {busy ? "Saving…" : "Save team"}
          </Button>
        </div>
      </div>
      <div className="grid min-w-0 gap-3">
        <div className={between}>
          <h2>{project ? "Development pipeline" : "Machine onboarding"}</h2>
          <Tag
            v={
              locked
                ? "neutral"
                : rows.every(
                      (r) =>
                        r.usable ||
                        r.role === "Product Owner" ||
                        r.role === "Feature Architect" ||
                        r.role === "QA Agent" ||
                        r.role === "Independent Reviewer",
                    )
                  ? "success"
                  : "warning"
            }
          >
            {locked ? "Read only" : readyCount + " of " + roles.length + " ready"}
          </Tag>
        </div>
        <p className="text-sm">
          Select any assigned agent for each step. Defaults come from the project workflow. Changes
          apply to this project only.
        </p>
        {stale && (
          <div role="alert">
            <Tag v="warning">The catalog changed. Discard this draft to load the latest team.</Tag>
          </div>
        )}
        {error && (
          <div role="alert">
            <Tag v="destructive">{error}</Tag>
          </div>
        )}
        <div role="status">
          {note && <Tag v="success">{note}</Tag>}
          {draft && !stale && <Tag v="info">Unsaved changes</Tag>}
        </div>
        <div>
          <ListTable
            label="Team steps"
            scope="team"
            rows={rows}
            rowKey={(r) => r.role}
            searchText={(r) =>
              [
                stepName(s, r.role),
                r.current?.Spec.Name,
                ...(r.current?.Profiles || []).map(label),
              ].join(" ")
            }
            filters={[
              {
                label: "Filter team status",
                all: "All statuses",
                value: (row) => (locked ? "Unavailable" : row.status),
              },
            ]}
            columns={[
              {
                title: "Step",
                cell: ({ role }) => (
                  <div className="flex items-center gap-3">
                    <span
                      aria-hidden="true"
                      className="grid size-7 shrink-0 place-items-center rounded-full bg-muted text-sm font-medium tabular-nums"
                    >
                      {roles.indexOf(role) + 1}
                    </span>
                    <div>
                      <h3 className="text-sm">{stepName(s, role)}</h3>
                      <p className="mt-0.5 text-xs">
                        {role === "Product Owner" ||
                        role === "Feature Architect" ||
                        role === "QA Agent" ||
                        role === "Independent Reviewer"
                          ? "Optional"
                          : "Task execution"}
                      </p>
                    </div>
                  </div>
                ),
              },
              {
                title: "Assigned agent",
                className: "w-[27%]",
                cell: ({ role, id, choices, current }) => (
                  <div className="min-w-0">
                    <NativeSelect
                      aria-label={stepName(s, role) + " agent"}
                      disabled={disabled || (!choices.length && !id)}
                      value={id || ""}
                      onChange={(e) => update(role, e.target.value)}
                    >
                      <option value="">
                        {"Default / " +
                          (choices.find((b) => b.AgentID === defaultAgent(s, role))?.Spec.Name ||
                            "Not assigned")}
                      </option>
                      {id && !current && (
                        <option value={id} disabled>
                          Assignment removed
                        </option>
                      )}
                      {choices.map((b) => (
                        <option key={b.AgentID} value={b.AgentID}>
                          {b.Spec.Name}
                        </option>
                      ))}
                    </NativeSelect>
                    {current && (
                      <div className="mt-1 text-xs text-muted-foreground">
                        Spec v{current.Spec.Revision} · {choices.length}{" "}
                        {choices.length === 1 ? "candidate" : "candidates"}
                      </div>
                    )}
                  </div>
                ),
              },
              {
                title: "Model order",
                cell: ({ current, choices }) => (
                  <div className="min-w-0 text-sm">
                    {current?.Profiles.length ? (
                      <>
                        <strong className="font-medium">{label(current.Profiles[0])}</strong>
                        <p className="mt-1 text-xs">
                          {current.Profiles.length > 1
                            ? "Fallback / " + current.Profiles.slice(1).map(label).join(" → ")
                            : "No fallback"}
                        </p>
                      </>
                    ) : (
                      <p>
                        {current
                          ? "Configure models in Agents."
                          : choices.length
                            ? "Select an agent to see models."
                            : "Assign an agent to this machine."}
                      </p>
                    )}
                  </div>
                ),
              },
              {
                title: "Status",
                cell: ({ role, current, status, usable }) => (
                  <div className={between}>
                    <Tag v={locked ? "neutral" : usable ? "success" : "warning"}>
                      {locked ? "Unavailable" : status}
                    </Tag>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={"Manage " + stepName(s, role)}
                      title={"Manage " + stepName(s, role)}
                      disabled={!!draft || busy}
                      onClick={() => go("agents", role, current?.AgentID)}
                    >
                      <Settings2 />
                    </Button>
                  </div>
                ),
              },
            ]}
          />
          {project && (
            <div className="flex items-center gap-3 bg-muted/40 px-4 py-4 lg:px-5">
              <UserRoundCheck className="mx-1 size-5" />
              <div>
                <h3 className="text-sm">Human approval</h3>
                <p className="text-sm">Review the draft before saving an accepted version.</p>
              </div>
            </div>
          )}
        </div>
      </div>
      <div className={between}>
        <p className="text-sm">
          {project
            ? "Team changes apply only to " + s.Current.Name + "."
            : "These selections apply before a project is created."}
        </p>
        <Button
          variant="outline"
          disabled={!!draft}
          onClick={() => go(project ? "tasks" : "setup")}
        >
          {project ? "Open task board" : "Go to setup"}
          <ArrowRight />
        </Button>
      </div>
    </div>
  )
}
