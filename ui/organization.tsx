import { useProjectActions, type ProjectDispatch } from "./project-actions"
import { ListTable } from "./list-table"
import { useState } from "react"
import { ArrowRight, ChevronRight, Folder, History, Plus, Server } from "lucide-react"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { Progress } from "./components/ui/progress"
import { Tag, Modal, fmt, between, line, stack } from "./common"
import { projectKey, relativeTime, type ActivityRow, type ProjectRow } from "./directory"
import type { Machine, AgentCatalog, Page } from "./types"
function projectName(row: ProjectRow, rows: ProjectRow[]) {
  return (
    row.project.Name +
    (rows.some((x) => x.key !== row.key && x.project.Name === row.project.Name)
      ? " / " + row.host.State.Name
      : "")
  )
}
function ProjectStatus({ value }: { value: string }) {
  const tone =
    value === "Complete"
      ? "success"
      : ["Offline", "Needs attention", "Unavailable"].includes(value)
        ? "warning"
        : ["In review", "In progress", "Awaiting merge"].includes(value)
          ? "info"
          : "neutral"
  return <Tag v={tone}>{value}</Tag>
}
type DirectoryProps = {
  list: Machine[]
  rows: ProjectRow[]
  events: ActivityRow[]
  locked: boolean
  go: (p: Page) => void
  open: (row: ProjectRow) => void
  machine: (id: string) => void
}
export function ProjectDirectory({
  list,
  rows: all,
  events,
  go,
  locked,
  open,
  create,
  archived,
  dispatch,
  select,
}: DirectoryProps & {
  create: () => void
  archived: boolean
  dispatch: ProjectDispatch
  select: (archived: boolean) => void
}) {
  const rows = all.filter((row) => !!row.project.Archived === archived)
  const actions = useProjectActions(all, locked, dispatch)
  const missing = list.some((m) => !m.Online && !m.State.Projects?.length)
  const action = (
    <Button disabled={locked} onClick={create}>
      <Plus />
      New project
    </Button>
  )
  return (
    <div className="grid min-w-0 gap-6">
      <div className={between}>
        <div className={line + " gap-3"}>
          <h1 tabIndex={-1} id="projects-heading">
            {archived ? "Archived projects" : "Projects"}
          </h1>
          {!!rows.length && (
            <span className="rounded-md bg-muted px-2 py-0.5 text-sm font-medium tabular-nums">
              {rows.length}
            </span>
          )}
        </div>
        {!!list.length && !archived && action}
      </div>
      {actions.dialog}
      {actions.notice}
      {list
        .filter((m) => m.RecordProblem)
        .map((m) => (
          <p key={m.State.ID} role="alert">
            {m.State.Name} · {m.RecordProblem}
          </p>
        ))}
      {missing && (
        <div>
          <Tag v="warning">Some offline machines have not reported their projects yet.</Tag>
        </div>
      )}
      {archived && !rows.length ? (
        <div className="grid justify-items-start gap-3 rounded-lg border p-6">
          <h2>{missing ? "Waiting for project data" : "No archived projects"}</h2>
          <p>Archive a completed or canceled project to keep its history here.</p>
          <Button variant="outline" onClick={() => select(false)}>
            View projects
          </Button>
        </div>
      ) : !list.length ? (
        <div className="grid justify-items-start gap-3 rounded-lg border p-6">
          <h2>Connect your first machine</h2>
          <p>
            Projects need a place to run agents. You can set up shared agents and integrations now.
          </p>
          <Button disabled={locked} onClick={() => go("machines")}>
            <Server />
            View machines
          </Button>
        </div>
      ) : !rows.length ? (
        <div className="grid justify-items-start gap-2 rounded-lg border p-6">
          <h2>
            {missing
              ? "Waiting for project data"
              : all.length
                ? "All projects are archived"
                : "Create your first project"}
          </h2>
          {all.length ? (
            <Button onClick={() => select(true)} variant="outline">
              View archived projects
            </Button>
          ) : (
            <p>Choose shared resources, explore a local workspace or start from a template.</p>
          )}
        </div>
      ) : (
        <ListTable
          label={archived ? "Archived projects" : "Projects"}
          scope={archived ? "archive" : "projects"}
          searchParam="projectSearch"
          rows={rows}
          rowKey={(row) => row.key}
          searchText={(row) => [row.project.Name, row.project.Goal, row.host.State.Name].join(" ")}
          filters={[
            {
              label: "Filter project status",
              all: "All statuses",
              param: "status",
              value: (row) => row.status,
            },
          ]}
          columns={[
            {
              title: "Project",
              className: "w-[31%]",
              cell: (row) => (
                <div className="flex items-start gap-3">
                  <Folder aria-hidden="true" className="mt-0.5 size-4 text-muted-foreground" />
                  <div>
                    <button
                      type="button"
                      className="text-left font-semibold after:absolute after:inset-0 focus-visible:underline"
                      id={"project-" + row.key}
                      aria-label={"Open " + projectName(row, all)}
                      onClick={() => open(row)}
                    >
                      {projectName(row, all)}
                    </button>
                    <p>{row.project.Goal || "No goal set"}</p>
                    {(!row.host.Online || row.host.RecordProblem) &&
                      row.host.Records?.[row.project.ID] && (
                        <span className="text-xs text-muted-foreground">View saved history</span>
                      )}
                  </div>
                </div>
              ),
            },
            { title: "Status", cell: (row) => <ProjectStatus value={row.status} /> },
            {
              title: "Tasks complete",
              cell: ({ stats, project }) =>
                stats ? (
                  !stats.VerifiedScope ? (
                    "Unverified"
                  ) : stats.Total ? (
                    <div className="flex items-center gap-2 tabular-nums">
                      <Progress
                        className="h-1.5 min-w-8 max-w-24 bg-border"
                        value={Math.round((100 * stats.Completed) / stats.Total)}
                        aria-label={project.Name + " completed tasks"}
                      />
                      <span className="shrink-0">
                        {stats.Completed} / {stats.Total}
                      </span>
                    </div>
                  ) : (
                    "No tasks"
                  )
                ) : (
                  "Unavailable"
                ),
            },
            { title: "Agents", cell: (row) => row.agents ?? "Unavailable" },
            {
              title: "Updated",
              cell: ({ stats }) => (
                <div className={between}>
                  <time
                    className="text-muted-foreground"
                    dateTime={stats?.Updated || undefined}
                    title={fmt(stats?.Updated)}
                  >
                    {relativeTime(stats?.Updated)}
                  </time>
                </div>
              ),
            },
            { title: "Actions", cell: (row) => actions.control(row, projectName(row, all)) },
          ]}
        />
      )}
      {!archived && !!events.length && (
        <section className="mt-2 grid min-w-0 gap-1">
          <div className={between}>
            <h2>Recent activity</h2>
            <Button variant="ghost" onClick={() => go("activities")}>
              View all
              <ArrowRight />
            </Button>
          </div>
          <Feed rows={events.slice(0, 3)} compact />
        </section>
      )}
    </div>
  )
}

function Feed({
  rows,
  compact = false,
  projects = [],
  machines = [],
}: {
  rows: ActivityRow[]
  compact?: boolean
  projects?: ProjectRow[]
  machines?: Machine[]
}) {
  return (
    <ListTable
      label={compact ? "Recent activity" : "Activities"}
      scope={compact ? "recent" : "activities"}
      searchParam={compact ? undefined : "activitySearch"}
      rows={rows}
      rowKey={(event) => event.key}
      searchText={(event) =>
        [
          event.text,
          event.project?.Name,
          event.host?.State.Name || "Organization",
          event.actor?.Name,
          event.actor?.Email,
          event.actor?.Method,
        ].join(" ")
      }
      filters={
        compact
          ? [
              {
                label: "Filter activity source",
                all: "All sources",
                value: (row) => (row.project ? "Project" : row.host ? "Machine" : "Organization"),
              },
            ]
          : [
              {
                label: "Filter by project",
                all: "All projects",
                param: "forProject",
                value: (row) =>
                  row.project && row.host ? projectKey(row.host.State.ID, row.project.ID) : "",
                options: projects.map((row) => [row.key, projectName(row, projects)]),
              },
              {
                label: "Filter by actor",
                all: "All actors",
                value: (row) => row.actor?.ID || "unknown",
                options: Array.from(
                  new Map(
                    rows.map((row) => [
                      row.actor?.ID || "unknown",
                      row.actor?.Email || row.actor?.Name || "Unknown",
                    ]),
                  ).entries(),
                ),
              },
              {
                label: "Filter by machine",
                all: "All machines",
                param: "source",
                value: (row) => row.host?.State.ID || "",
                options: machines.map((m) => [m.State.ID, m.State.Name]),
              },
            ]
      }
      empty="No activity reported yet."
      columns={[
        {
          title: "Activity",
          className: "w-[34%]",
          cell: (row) => (
            <div className="flex items-center gap-3">
              {row.project ? (
                <History aria-hidden="true" className="size-4 text-muted-foreground" />
              ) : (
                <Server className="size-4 text-muted-foreground" aria-hidden="true" />
              )}
              <span>{row.text}</span>
            </div>
          ),
        },
        {
          title: "Source",
          cell: (row) => (
            <>
              {row.project?.Name || row.host?.State.Name || "Organization"}
              {row.project && <p className="text-xs">{row.host?.State.Name}</p>}
            </>
          ),
        },
        {
          title: "Initiated by",
          className: "w-[26%]",
          cell: ({ actor }) =>
            actor ? (
              <div className="grid gap-0.5 [overflow-wrap:anywhere]">
                <span className="font-medium">{actor.Name}</span>
                {actor.Email && actor.Email !== actor.Name && (
                  <p className="text-xs">{actor.Email}</p>
                )}
              </div>
            ) : (
              <span className="text-muted-foreground">Unknown</span>
            ),
        },
        {
          title: "Time",
          cell: ({ at }) => (
            <time dateTime={at} title={fmt(at)} className="text-muted-foreground">
              {compact ? relativeTime(at) : fmt(at)}
            </time>
          ),
        },
      ]}
    />
  )
}

export function Activities({
  events,
  list,
  rows,
}: Pick<DirectoryProps, "events" | "list" | "rows">) {
  return (
    <div className="grid min-w-0 gap-6">
      <div>
        <h1>Activities</h1>
        <p className="mt-1 text-sm">Recent events from the organization, projects and machines.</p>
      </div>
      {list.some((m) => !m.Online) && (
        <div>
          <Tag v="warning">Events from offline machines may be incomplete.</Tag>
        </div>
      )}
      <Feed rows={events} projects={rows} machines={list} />
    </div>
  )
}

export function MachineDirectory({
  list,
  locked,
  machine,
  pair,
  catalog,
}: Pick<DirectoryProps, "list" | "locked" | "machine"> & {
  pair: () => void
  catalog: AgentCatalog
}) {
  const machines = list.map(({ State: s, Online, Pending }) => ({
    s,
    status: !Online ? "Offline" : s.Busy || Pending ? "Working" : "Online",
    profiles:
      s.Engines?.filter((e) => e.Installed && s.Auth?.[e.Key]?.Value === "ok").map(
        (e) => e.Label,
      ) || [],
    count: catalog.Assignments.filter((a) => a.Machine === s.ID).length,
  }))
  return (
    <div className="grid min-w-0 gap-6">
      <div className={between}>
        <div>
          <h1>Machines</h1>
          <p className="mt-1 text-sm">Manage execution environments and model sign-ins.</p>
        </div>
        <Button disabled={locked} onClick={pair}>
          <Plus />
          Connect machine
        </Button>
      </div>
      <ListTable
        label="Machines"
        rows={machines}
        scope="machines"
        searchParam="machineSearch"
        rowKey={({ s }) => s.ID}
        empty={
          <>
            <h2>No machines connected</h2>
            <p>Install the cude CLI on a machine to run your agents there.</p>
          </>
        }
        searchText={({ s, profiles }) => [s.Name, s.Platform, ...profiles].join(" ")}
        filters={[
          { label: "Filter machine status", all: "All statuses", value: (row) => row.status },
        ]}
        columns={[
          {
            title: "Machine",
            cell: ({ s }) => (
              <div className="flex items-center gap-3">
                <Server className="size-4 text-muted-foreground" />
                <div>
                  <button
                    type="button"
                    className="text-left font-semibold after:absolute after:inset-0 focus-visible:underline"
                    aria-label={"Open " + s.Name}
                    onClick={() => machine(s.ID)}
                  >
                    {s.Name}
                  </button>
                  <p>{s.Platform}</p>
                </div>
              </div>
            ),
          },
          {
            title: "Status",
            cell: ({ status }) => (
              <Tag v={status === "Online" ? "success" : status === "Offline" ? "warning" : "info"}>
                {status}
              </Tag>
            ),
          },
          {
            title: "Verified CLIs",
            cell: ({ s, profiles }) =>
              !s.Engines?.length ? "Unavailable" : profiles.join(", ") || "None verified",
          },
          {
            title: "Agents",
            cell: ({ count }) => (
              <div className={between}>
                <span>{count}</span>
                <ChevronRight aria-hidden="true" className="size-4 text-muted-foreground" />
              </div>
            ),
          },
        ]}
      />
    </div>
  )
}

export function NewProject({
  list,
  accept,
  close,
  locked,
}: {
  list: Machine[]
  accept: (m: Machine) => void
  close: () => void
  locked: boolean
}) {
  const [choice, choose] = useState("")
  const usable = (m: Machine) => m.Online && !m.Pending && !m.State.Busy
  const available = list.filter(usable)
  const selected = list.find((m) => m.State.ID === choice)
  return (
    <Modal
      title="New project"
      desc="Choose where this project’s agents will work. Other projects keep their own setup."
      close={close}
    >
      <div className={stack}>
        <label>
          Execution machine
          <NativeSelect
            aria-label="Execution machine"
            value={choice}
            onChange={(e) => choose(e.target.value)}
          >
            <option value="">Select an available machine</option>
            {list.map((m) => (
              <option key={m.State.ID} value={m.State.ID} disabled={!usable(m)}>
                {m.State.Name}
                {!m.Online
                  ? " · Offline"
                  : !usable(m)
                    ? " · Busy"
                    : m.State.Phase === "plan"
                      ? " · Setup in progress"
                      : ""}
              </option>
            ))}
          </NativeSelect>
        </label>
        {!available.length && (
          <div>
            <Tag v="warning">No idle machines available</Tag>
          </div>
        )}
        {selected && (
          <p className="text-sm">
            {selected.State.Phase === "plan"
              ? "This machine already has a proposal. Continue reviewing it or go back to choose another setup."
              : selected.State.Phase === "active"
                ? "The current board is saved. You can reopen it from Projects."
                : "Choose a setup method in the next step."}
          </p>
        )}
        <div className={between}>
          <Button variant="outline" onClick={close}>
            Cancel
          </Button>
          <Button
            disabled={locked || !selected || !usable(selected)}
            onClick={() => {
              if (selected) accept(selected)
            }}
          >
            {selected?.State.Phase === "plan" ? "Resume setup" : "Continue"}
            <ArrowRight />
          </Button>
        </div>
      </div>
    </Modal>
  )
}
