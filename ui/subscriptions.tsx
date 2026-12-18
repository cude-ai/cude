import { ProviderLogo } from "./provider-logo"
import { ListTable } from "./list-table"
import { useState } from "react"
import { ArrowRight, Terminal } from "lucide-react"
import { Button } from "./components/ui/button"
import { Checkbox } from "./components/ui/checkbox"
import { Tag, Modal, between, line, Status } from "./common"
import type { Machine, ToolDefaults } from "./types"

export const tools = [
  {
    id: "claude",
    provider: "Claude",
    cli: "Claude Code",
    method: "Claude.ai",
    tip: "Sign in with your Claude subscription in Claude Code.",
  },
  {
    id: "codex",
    provider: "OpenAI",
    cli: "Codex",
    method: "ChatGPT",
    tip: "Use the device code shown in your runner terminal. Device login must be enabled in ChatGPT.",
  },
  {
    id: "gemini",
    provider: "Gemini",
    cli: "Gemini CLI",
    method: "Google account",
    tip: "Sign in with the Google account linked to your plan. Use /quit to return to cude, then verify access.",
  },
  {
    id: "opencode",
    provider: "OpenCode",
    cli: "OpenCode",
    method: "ChatGPT via OpenAI",
    tip: "Choose ChatGPT in the OpenAI provider menu. OpenCode keeps a separate session from Codex.",
  },
] as const
export type SubscriptionProps = {
  admin: boolean
  machines: Machine[]
  defaults: ToolDefaults
  saveDefaults: (p: ToolDefaults) => Promise<void>
  startLogins: (key: string, targets: Machine[]) => Promise<string[]>
  openMachine: (id: string) => void
  locked: boolean
}
function installed(m: Machine, key: string) {
  return m.State.Engines?.some((e) => e.Key === key && e.Installed)
}
function canStart(m: Machine, key: string) {
  return (
    m.Online &&
    !m.Pending &&
    !m.State.Busy &&
    m.State.InteractiveLogin &&
    installed(m, key) &&
    m.State.Auth?.[key]?.Value !== "ok"
  )
}
export function Subscriptions({
  admin,
  machines,
  defaults,
  saveDefaults,
  startLogins,
  openMachine,
  locked,
}: SubscriptionProps) {
  const [key, select] = useState("")
  const [targets, pick] = useState<string[]>([])
  const [waiting, wait] = useState(false)
  const [error, fail] = useState("")
  const [note, announce] = useState("")
  const item = tools.find((t) => t.id === key)
  const preferred = defaults.Tools.includes(key)
  const machinesWithTool = machines.filter((m) => installed(m, key))
  const selected = machinesWithTool.filter((m) => targets.includes(m.State.ID) && canStart(m, key))
  const disabled = locked || waiting
  const change = async (action: "defaults" | "login") => {
    if (disabled) return
    wait(true)
    fail("")
    announce("")
    try {
      if (action === "defaults") {
        await saveDefaults({
          ...defaults,
          Tools: preferred ? defaults.Tools.filter((t) => t !== key) : [...defaults.Tools, key],
        })
        announce("Installation defaults updated.")
      } else {
        const failed = await startLogins(key, selected)
        pick(failed)
        if (failed.length)
          fail("Some runners could not start sign-in. Check their status and retry.")
        if (failed.length < selected.length)
          announce(
            __PREVIEW__
              ? "Sign-in simulated for selected machines."
              : "Sign-in requested. Complete each prompt in the selected runner terminals.",
          )
      }
    } catch (e) {
      fail(
        e instanceof Error && e.message !== "error"
          ? e.message
          : "Could not update CLI settings. Try again.",
      )
    } finally {
      wait(false)
    }
  }
  return (
    <section aria-labelledby="subscriptions-title" className="min-w-0">
      <h1 id="subscriptions-title">AI subscriptions</h1>
      <p className="mt-1 text-sm">
        Choose CLI defaults for new machines and start sign-in on existing runners. Each machine
        keeps its own session.
      </p>
      <ListTable
        className="mt-6"
        label="Subscriptions"
        scope="subscriptions"
        rows={tools.map((t) => {
          const detected = machines.filter((m) => installed(m, t.id))
          const online = detected.filter((m) => m.Online)
          const ready = online.filter((m) => m.State.Auth?.[t.id]?.Value === "ok").length
          const action = ready || defaults.Tools.includes(t.id) ? "Manage" : "Connect"
          return { t, ready, detected, online, action, preferred: defaults.Tools.includes(t.id) }
        })}
        rowKey={({ t }) => t.id}
        searchText={({ t }) => [t.provider, t.cli, t.method].join(" ")}
        filters={[
          {
            label: "Filter subscriptions",
            all: "All providers",
            value: (row) => (row.preferred ? "Install by default" : "Optional install"),
          },
        ]}
        columns={[
          {
            title: "Provider",
            cell: ({ t }) => (
              <div className="flex items-center gap-3">
                <ProviderLogo brand={t.id} />
                <div>
                  <h2 className="text-sm">{t.provider}</h2>
                  <p>
                    {t.cli} · {t.method}
                  </p>
                </div>
              </div>
            ),
          },
          {
            title: "New machines",
            cell: (row) =>
              row.preferred ? <Tag v="neutral">Install by default</Tag> : "Optional install",
          },
          {
            title: "Authentication",
            cell: ({ ready, detected, online }) =>
              locked ? (
                "Status unavailable"
              ) : !machines.length ? (
                "No machines"
              ) : !detected.length ? (
                "No reported installs"
              ) : !online.length ? (
                <Tag v="warning">Machines offline</Tag>
              ) : (
                <Tag v={ready === online.length ? "success" : "warning"}>
                  {ready} of {online.length} online verified
                </Tag>
              ),
          },
          {
            title: "Actions",
            cell: ({ action, t }) => (
              <Button
                variant="outline"
                aria-label={action + " " + t.provider}
                disabled={disabled}
                onClick={() => {
                  select(t.id)
                  pick([])
                  fail("")
                  announce("")
                }}
              >
                {action}
              </Button>
            ),
          },
        ]}
      />
      {item && (
        <Modal
          title={item.provider + " subscription"}
          icon={<ProviderLogo brand={item.id} />}
          desc={item.tip}
          close={() => {
            if (!waiting) select("")
          }}
        >
          <div className="grid gap-4 text-sm">
            <div className={between}>
              <div>
                <h3>New machines</h3>
                <p>
                  {preferred
                    ? "Included in the default CLI selection."
                    : "Available during runner setup."}
                </p>
              </div>
              <Button
                variant="outline"
                disabled={disabled || !admin}
                onClick={() => change("defaults")}
              >
                {preferred ? "Remove from defaults" : "Install by default"}
              </Button>
            </div>
            <div className="grid gap-1 border-t pt-4">
              <h3>Installed on {machinesWithTool.length} machines</h3>
              <p>
                Start sign-in where needed. Approve each login in its own terminal. Cude never
                copies session files.
              </p>
            </div>
            {!machinesWithTool.length ? (
              <p>Install {item.cli} from Machines to start sign-in.</p>
            ) : (
              <ListTable
                compact
                label="Installed machines"
                rows={machinesWithTool}
                rowKey={(m) => m.State.ID}
                searchText={(m) => m.State.Name}
                filters={[
                  {
                    label: "Filter availability",
                    all: "All machines",
                    value: (m) =>
                      !m.Online
                        ? "Offline"
                        : canStart(m, key)
                          ? "Ready to sign in"
                          : m.State.Auth?.[key]?.Value === "ok"
                            ? "Verified"
                            : "Unavailable",
                  },
                ]}
                columns={[
                  {
                    title: "Machine",
                    cell: (m) => {
                      const s = m.State
                      return (
                        <label className="flex min-w-0 items-center gap-2">
                          <Checkbox
                            disabled={disabled || !canStart(m, key)}
                            checked={!!canStart(m, key) && targets.includes(s.ID)}
                            aria-label={"Select " + s.Name}
                            onCheckedChange={(v) =>
                              pick((old) =>
                                v === true ? [...old, s.ID] : old.filter((id) => id !== s.ID),
                              )
                            }
                          />
                          <span className="break-all font-medium">{s.Name}</span>
                        </label>
                      )
                    },
                  },
                  {
                    title: "Status",
                    cell: (m) => {
                      const s = m.State
                      return (
                        <>
                          {!m.Online ? (
                            <Tag v="warning">Offline</Tag>
                          ) : m.Pending || s.Busy ? (
                            <Tag v="info">
                              {s.Busy?.includes("sign-in") ? "Awaiting approval" : "Busy"}
                            </Tag>
                          ) : (
                            <Status value={s.Auth?.[key]?.Value || "unknown"} />
                          )}
                          {m.Online && !s.InteractiveLogin && (
                            <span className="text-muted-foreground">Local sign-in only</span>
                          )}
                        </>
                      )
                    },
                  },
                  {
                    title: "Actions",
                    cell: ({ State: s }) => (
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={"Open " + s.Name}
                        onClick={() => {
                          select("")
                          openMachine(s.ID)
                        }}
                      >
                        CLI Auth <ArrowRight />
                      </Button>
                    ),
                  },
                ]}
              />
            )}
            {note && <p role="status">{note}</p>}
            {error && <p role="alert">{error}</p>}
            <div className={line + " justify-end"}>
              <Button variant="outline" disabled={waiting} onClick={() => select("")}>
                Close
              </Button>
              <Button disabled={disabled || !selected.length} onClick={() => change("login")}>
                <Terminal />
                {__PREVIEW__ ? "Simulate sign-in" : "Start sign-in"} ({selected.length})
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </section>
  )
}
