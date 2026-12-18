import { ListTable } from "./list-table"
import { assignmentStatus } from "./agent-data"
import { useState, type ReactNode } from "react"
import { ChevronRight, ListChecks, RefreshCw, Terminal, Unplug } from "lucide-react"
import { Button } from "./components/ui/button"
import { statusLabel, Status, Tag, fmt, type Props, between, line, label } from "./common"
import { AgentStatus } from "./catalog"
import { FeatureLayout, SectionNavigation } from "./feature-layout"
import { ToolActions } from "./tool-actions"
import type { MachinePanel } from "./types"

const panels = [
  { id: "auth", label: "CLI Auth" },
  { id: "agents", label: "Agents" },
  { id: "access", label: "Access" },
] as const

type MachineProps = Props & {
  online: boolean
  outdated: boolean
  notices?: ReactNode
  panel: MachinePanel
  select: (next: MachinePanel) => void
  admin: boolean
  canRevoke: boolean
  onRevoke: () => void
}

export function MachineDetails(props: MachineProps) {
  const { s, online, outdated, panel, select, go } = props
  const assigned = s.Assigned || []
  const active = s.Phase === "active" && !!s.Current?.ID
  const status = outdated ? "Last known state" : online ? "Online" : "Offline"
  return (
    <FeatureLayout
      id="machine-content"
      label="Machine settings"
      navigation={
        <SectionNavigation<MachinePanel>
          label="Machine settings"
          controls="machine-panel"
          current={panel}
          select={select}
          items={panels.map((item) => ({
            ...item,
            count: item.id === "agents" ? assigned.length : undefined,
          }))}
        />
      }
    >
      <div className={between}>
        <div className="min-w-0">
          <div className={line}>
            <h1>{s.Name}</h1>
            <Tag v={outdated || !online ? "warning" : "success"}>{status}</Tag>
          </div>
          <p className="mt-1 text-sm">Cude Runner · {s.Platform || "Platform unavailable"}</p>
        </div>
        {(active || (online && !!s.Phase)) && (
          <Button variant="outline" type="button" onClick={() => go(active ? "tasks" : "setup")}>
            <ListChecks />
            {active ? "Task board" : "Go to setup"}
          </Button>
        )}
      </div>
      <div className="min-w-0">
        {props.notices}
        <section
          id="machine-panel"
          aria-labelledby="machine-panel-heading"
          className="@container min-w-0"
        >
          {panel === "auth" ? (
            <Authentication {...props} />
          ) : panel === "agents" ? (
            <Assignments {...props} />
          ) : (
            <Access {...props} />
          )}
        </section>
      </div>
    </FeatureLayout>
  )
}

function Authentication({ s, send, locked, online, outdated, admin }: MachineProps) {
  const [notice, setNotice] = useState("")
  const engines = s.Engines || []
  const verified = engines.filter((e) => e.Installed && s.Auth?.[e.Key]?.Value === "ok").length
  const check = (key?: string) => {
    if (locked) return
    if (__PREVIEW__) setNotice(key ? "Simulated check completed." : "Simulated refresh completed.")
    void send(key ? { Op: "verify", Choice: key } : { Op: "refresh" })
  }
  return (
    <>
      <div className={between}>
        <h2 id="machine-panel-heading" className="text-xl">
          CLI authentication
        </h2>
        <Button type="button" variant="outline" disabled={locked} onClick={() => check()}>
          <RefreshCw /> Refresh status
        </Button>
      </div>
      {!engines.length ? (
        <p className="mt-4 text-sm">
          {!online
            ? "Waiting for this machine to reconnect."
            : "CLI status is unavailable. Refresh to try again."}
        </p>
      ) : (
        <>
          <p className="mt-2 text-sm">
            {verified} of {engines.length} tools verified at the last check. Each CLI uses its own
            subscription sign-in. Plan eligibility is managed by the provider.
          </p>
          <ListTable
            className="mt-5"
            label="CLI tools"
            scope="cli"
            rows={engines.map((engine) => {
              const auth = s.Auth?.[engine.Key]
              const value = engine.Installed ? auth?.Value || "unknown" : "missing"
              const gemini = engine.Key === "gemini"
              const request = gemini ? "Verify with request" : "Check status"
              return { engine, auth, value, gemini, request }
            })}
            rowKey={({ engine }) => engine.Key}
            searchText={({ engine }) => [engine.Label, engine.Key, engine.ManagedVersion].join(" ")}
            filters={[
              {
                label: "Filter CLI status",
                all: "All statuses",
                value: ({ value }) => statusLabel(value),
              },
            ]}
            columns={[
              {
                title: "CLI tool",
                className: "w-[40%]",
                cell: ({ engine, auth, value, gemini }) => (
                  <div className="grid gap-1">
                    <h3 className="text-sm">{engine.Label}</h3>
                    <p className="tabular-nums">
                      {engine.ManagedVersion
                        ? "Managed by cude · " + engine.ManagedVersion
                        : engine.Installed && "Installed"}
                      {engine.Installed && <span aria-hidden="true"> / </span>}
                      {!auth?.At || (value === "unknown" && gemini) ? (
                        "No verification recorded"
                      ) : (
                        <>
                          Last checked <time dateTime={auth.At}>{fmt(auth.At)}</time>
                        </>
                      )}
                    </p>
                    {s.ToolErrors?.[engine.Key] && <p role="alert">{s.ToolErrors[engine.Key]}</p>}
                    {!s.SupportsTools && !engine.Installed && (
                      <p>Update the runner to install this CLI from cude.</p>
                    )}
                    {engine.Installed && value !== "ok" && !s.InteractiveLogin && (
                      <div className="flex flex-wrap items-center gap-2 text-muted-foreground">
                        <Terminal className="size-4" aria-hidden="true" />
                        <span>Run on this machine as the runner user</span>
                        <code className="rounded bg-muted px-2 py-1 text-foreground">
                          {s.SupportsTools
                            ? "cude auth " + engine.Key
                            : engine.Key === "codex"
                              ? "codex login --device-auth"
                              : engine.Login}
                        </code>
                      </div>
                    )}
                    {gemini && engine.Installed && (
                      <p className="text-sm" id="gemini-cost">
                        Verifying Gemini sends a small model request and may use quota.
                      </p>
                    )}
                  </div>
                ),
              },
              { title: "Authentication", cell: ({ value }) => <Status value={value} /> },
              {
                title: "Actions",
                cell: ({ engine, request, gemini }) => (
                  <div className="flex flex-wrap gap-2 @2xl/list:justify-end">
                    {engine.Installed && (
                      <Button
                        type="button"
                        variant="outline"
                        disabled={locked}
                        aria-label={request + " for " + engine.Label}
                        aria-describedby={gemini ? "gemini-cost" : undefined}
                        onClick={() => check(engine.Key)}
                      >
                        {request}
                      </Button>
                    )}
                    <ToolActions admin={admin} s={s} engine={engine} locked={locked} send={send} />
                  </div>
                ),
              },
            ]}
          />
        </>
      )}
      <div role="status" className="mt-3 text-sm text-muted-foreground">
        {!outdated && online && notice}
      </div>
    </>
  )
}

function Assignments({ s, online, outdated, go }: MachineProps) {
  const assigned = s.Assigned || []
  return (
    <>
      <div className={between}>
        <h2 className="text-xl" id="machine-panel-heading">
          Assigned agents
        </h2>
        <Button type="button" variant="outline" onClick={() => go("agents")}>
          Global agents <ChevronRight />
        </Button>
      </div>
      <p className="mt-2 text-sm">Models are listed in priority order for this machine.</p>
      {online && !outdated && !s.SupportsAgents && (
        <p className="mt-3 text-sm">Update the runner CLI to configure agents.</p>
      )}
      {!assigned.length ? (
        <div className="mt-5 grid justify-items-start gap-2 rounded-lg border p-5">
          <h3>No agents assigned</h3>
          <p className="text-sm">Select a global agent and assign it to {s.Name}.</p>
        </div>
      ) : (
        <ListTable
          label="Assigned agents"
          scope="assigned"
          className="mt-5"
          rows={assigned}
          rowKey={(b) => b.AgentID}
          searchText={(b) => [b.Spec.Name, b.Spec.Purpose, ...b.Profiles.map(label)].join(" ")}
          filters={[
            {
              label: "Filter agent status",
              all: "All statuses",
              value: (b) =>
                outdated
                  ? "Last known state"
                  : assignmentStatus(b, { State: s, Online: online, Pending: false }),
            },
          ]}
          columns={[
            {
              title: "Agent",
              cell: (b) => (
                <>
                  <h3 className="text-sm">{b.Spec.Name}</h3>
                  <p>Spec v{b.Spec.Revision}</p>
                </>
              ),
            },
            {
              title: "Status",
              cell: (b) =>
                outdated ? (
                  <Tag v="warning">Last known state</Tag>
                ) : (
                  <AgentStatus
                    assignment={b}
                    machine={{ State: s, Online: online, Pending: false }}
                  />
                ),
            },
            {
              title: "Model priority",
              cell: (b) => b.Profiles.map(label).join(" → ") || "No models selected",
            },
            {
              title: "Actions",
              cell: (b) => (
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  className="justify-self-start"
                  aria-label={"Manage " + b.Spec.Name}
                  onClick={() => go("agents", undefined, b.AgentID)}
                >
                  Manage <ChevronRight />
                </Button>
              ),
            },
          ]}
        />
      )}
    </>
  )
}

function Access({ s, canRevoke, onRevoke }: MachineProps) {
  return (
    <>
      <h2 id="machine-panel-heading" className="text-xl">
        Machine access
      </h2>
      <p className="mt-2 text-sm">
        This connection lets the organization send agent work to {s.Name}.
      </p>
      <div className="mt-6 grid justify-items-start gap-3 border-t pt-5">
        <h3>Revoke access</h3>
        <p className="text-sm">
          This disconnects the machine and leaves its assigned agents offline. Local files and CLI
          sign-ins stay on the machine.
        </p>
        <p className="text-sm">
          Connecting again requires a new pairing code and creates a new machine identity.
        </p>
        <Button
          type="button"
          variant="outline"
          className="mt-1 text-destructive"
          onClick={onRevoke}
          disabled={!canRevoke}
        >
          <Unplug /> Revoke access
        </Button>
      </div>
    </>
  )
}
