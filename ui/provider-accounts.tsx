import { useEffect, useState } from "react"
import { Plus } from "lucide-react"
import { ProviderLogo } from "./provider-logo"
import { tools } from "./subscriptions"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Checkbox } from "./components/ui/checkbox"
import { NativeSelect } from "./components/ui/native-select"
import { Modal, Tag, line, between, stack } from "./common"
import { ListTable } from "./list-table"
import type { Machine, Action, Model } from "./types"
import type { Connection, Policy } from "./scheduling-settings"

export type AccountProps = {
  admin: boolean
  viewer: string
  request: <T>(path: string, data: unknown, signal?: AbortSignal) => Promise<T>
  run: (host: Machine, a: Action) => Promise<boolean>
}
type Event = {
  At: string
  Runner: string
  Provider: string
  Model: string
  Group: string
  Result: string
  Until?: string
  Reported?: boolean
}
type Summary = {
  ID: string
  Provider: string
  OwnerName: string
  Group: string
  Runners: string[]
  Active: number
  Limit: number
  Disabled: boolean
  Allowed: boolean
  Personal: boolean
  Cooldown: string
  LastSuccess?: Event
  LastFailure?: Event
}
type View = {
  Policy?: Policy
  Owners?: { ID: string; Name: string }[]
  Connections: Summary[]
  Denied?: string[]
  Events: Record<string, Event>
}
type Draft = { key: string; name: string; policy: Policy; pool: Connection; unlink?: boolean }
type Props = AccountProps & {
  page: "subscriptions" | "models"
  machines: Machine[]
  locked: boolean
}

function example(viewer: string, policy?: Policy): View {
  const Owners = [
    { ID: viewer, Name: "Maya Chen" },
    { ID: "b", Name: "Jordan Lee" },
  ]
  const Policy =
    policy ||
    ({
      Version: 1,
      Paused: false,
      Projects: {},
      Runners: {},
      Agents: {},
      Days: {},
      Minutes: {},
      Connections: {
        "ChatGPT Pro": { Owner: viewer, Provider: "codex", Runners: ["sample", "build"], Limit: 2 },
        "Claude Design": {
          Owner: viewer,
          Provider: "claude",
          Runners: ["sample", "edge"],
          Limit: 3,
        },
        "Gemini Studio": { Owner: "b", Provider: "gemini", Runners: ["sample", "build"], Limit: 1 },
        "OpenCode Lab": {
          Owner: viewer,
          Provider: "opencode",
          Runners: ["sample"],
          SharedWith: "ChatGPT Pro",
        },
      },
    } as Policy)
  const Connections = Object.entries(Policy.Connections).map(([ID, c]) => {
    const Group = c.SharedWith || ID,
      root = Policy.Connections[Group] || c
    const delayed = Group === "Gemini Studio"
    const ev = {
      Group,
      Runner: "sample",
      Model: "",
      Provider: c.Provider!,
      At: new Date(Date.now() - 240000).toISOString(),
    }
    return {
      ID,
      Provider: c.Provider!,
      OwnerName: Owners.find((x) => x.ID === c.Owner)?.Name || "Organization",
      Group,
      Runners: c.Runners || [],
      Active: Group === "ChatGPT Pro" ? 1 : 0,
      Limit: root.Limit || 0,
      Disabled: !!(c.Disabled || root.Disabled),
      Personal: !!c.Owner,
      Allowed: !c.Owner || c.Owner === viewer,
      Cooldown: delayed ? new Date(Date.now() + 1040000).toISOString() : "",
      LastFailure: delayed ? { ...ev, Result: "quota", Reported: true } : undefined,
      LastSuccess: !delayed ? { ...ev, Result: "ok" } : undefined,
    }
  })
  return {
    Policy,
    Owners,
    Connections,
    Events: {},
    Denied: Connections.filter((c) => !c.Allowed || c.Disabled).flatMap((c) =>
      c.Runners.map((id) => id + "/" + c.Provider),
    ),
  }
}
const format = (at: string) =>
  new Date(at).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  })
const cli = (provider: string) => tools.find((t) => t.id === provider)?.cli || provider
const caption = "text-sm text-muted-foreground"
const field = "grid gap-1.5 text-sm font-medium min-w-0"
function brand(id: string, title: string, hint: string) {
  return (
    <div className="flex items-center gap-3">
      <ProviderLogo brand={tools.find((t) => t.id === id)?.id || "codex"} />
      <div className="min-w-0">
        <span className="break-words font-medium">{title}</span>
        <p className={caption}>{hint}</p>
      </div>
    </div>
  )
}
function state(c: Summary) {
  return c.Disabled
    ? "Paused"
    : Date.parse(c.Cooldown) > Date.now()
      ? "Cooling down"
      : c.Limit && c.Active >= c.Limit
        ? "At capacity"
        : "Available"
}
function status(text: string) {
  return (
    <Tag
      v={
        ["Available", "Verified", "Signed in"].includes(text)
          ? "success"
          : text === "Paused" || text === "Unchecked" || text === "Offline"
            ? "neutral"
            : text === "Restricted"
              ? "info"
              : "warning"
      }
    >
      {text}
    </Tag>
  )
}
export function ProviderAccounts({ page, admin, viewer, machines, locked, request, run }: Props) {
  const [view, setView] = useState<View | undefined>(() =>
    __PREVIEW__ ? example(viewer) : undefined,
  )
  const [revision, refresh] = useState(0)
  const [draft, edit] = useState<Draft>()
  const [check, confirm] = useState<{ runner: string; profile: Model }>()
  const [error, fail] = useState(""),
    [problem, warn] = useState(""),
    [notice, notify] = useState("")
  const [saving, save] = useState(false)
  useEffect(() => {
    if (__PREVIEW__ || saving) return
    const ctrl = new AbortController()
    let timer: number
    async function read() {
      try {
        const next = await request<View>("jobs", { Op: "providers" }, ctrl.signal)
        if (!ctrl.signal.aborted) {
          setView(next)
          fail("")
        }
      } catch (e) {
        if (!ctrl.signal.aborted)
          fail(e instanceof Error ? e.message : "Unable to load subscription status.")
      }
      if (!ctrl.signal.aborted) timer = window.setTimeout(read, 5000)
    }
    void read()
    return () => {
      ctrl.abort()
      clearTimeout(timer)
    }
  }, [request, revision, saving])
  const disabled = locked || saving || !!error
  const host = (id: string) => machines.find((x) => x.State.ID === id)
  function open(key = "") {
    const policy = view?.Policy
    if (!policy) return
    warn("")
    notify("")
    edit({
      key,
      name: key,
      policy,
      pool: policy.Connections[key] || { Owner: viewer, Provider: "codex", Limit: 1, Runners: [] },
    })
  }
  async function submit(d: Draft) {
    const name = d.name.trim()
    const next = structuredClone(d.policy)
    if (
      !name ||
      (!d.key && Object.hasOwn(next.Connections, name)) ||
      ["constructor", "__proto__", "prototype", "new"].includes(name)
    )
      return warn("Choose a unique subscription name.")
    if (!d.unlink && !d.pool.Runners?.length) return warn("Select at least one Runner.")
    if (d.unlink) delete next.Connections[name]
    else next.Connections[name] = d.pool
    for (const [key, c] of Object.entries(next.Connections)) {
      if (
        c.SharedWith &&
        (!next.Connections[c.SharedWith] ||
          next.Connections[c.SharedWith].Provider !== "codex" ||
          next.Connections[c.SharedWith].Owner !== c.Owner)
      )
        return warn("Update the shared capacity for " + key + " first.")
      if (
        !d.unlink &&
        key !== name &&
        c.Provider === d.pool.Provider &&
        c.Runners?.some((id) => d.pool.Runners?.includes(id))
      )
        return warn("This Runner session is assigned to " + key + ". Unlink it there first.")
    }
    save(true)
    try {
      if (__PREVIEW__) setView(example(viewer, { ...next, Version: next.Version + 1 }))
      else await request("jobs", { Op: "policy", Policy: next, Version: next.Version })
      refresh((v) => v + 1)
      notify(
        d.unlink
          ? "Subscription unlinked. Runner credentials are unchanged."
          : "Subscription saved.",
      )
      edit(undefined)
    } catch (e) {
      warn(
        e instanceof Error ? e.message : "Unable to save. Reopen this subscription and try again.",
      )
    } finally {
      save(false)
    }
  }
  async function start(m: Machine, a: Action) {
    notify("")
    if (__PREVIEW__) {
      notify("Preview only. No CLI request was sent.")
      return
    }
    if (await run(m, a))
      notify("Request sent to " + m.State.Name + ". Check the Runner for progress.")
  }
  const target = check && host(check.runner)
  const stale =
    !target ||
    !check ||
    !target.Online ||
    target.Pending ||
    !!target.State.Busy ||
    !target.State.SupportsModelChecks ||
    !target.State.Models.some(
      (m) =>
        m.ID === check.profile.ID &&
        m.Engine === check.profile.Engine &&
        m.Name === check.profile.Name &&
        m.Effort === check.profile.Effort,
    ) ||
    view?.Denied?.includes(check.runner + "/" + check.profile.Engine)
  const accounts = page === "subscriptions"
  return (
    <section className="min-w-0" aria-labelledby="accounts-title">
      <div className={between}>
        <h1 id="accounts-title">{accounts ? "Subscriptions" : "Model access"}</h1>
        {accounts && admin && view?.Policy && (
          <Button disabled={disabled} onClick={() => open()}>
            <Plus />
            Add subscription
          </Button>
        )}
      </div>
      <p className={"mt-1 " + caption}>
        {accounts
          ? "Assign Runner sessions to owners and share capacity across CLIs. Credentials stay on each Runner."
          : "Check the exact model and effort on a Runner. Signing in alone does not confirm model access."}
      </p>
      {error && <p role="alert">{error}</p>}
      {notice && (
        <p role="status" className="mt-4">
          {notice}
        </p>
      )}
      {!view && !error && <p role="status">Loading subscriptions…</p>}
      {view &&
        (accounts ? (
          <ListTable
            key="subscriptions"
            className="mt-6"
            label="AI subscriptions"
            scope="accounts"
            rows={view.Connections}
            rowKey={(c) => c.ID}
            searchText={(c) =>
              [
                c.ID,
                cli(c.Provider),
                c.OwnerName,
                c.Group,
                ...c.Runners.map((id) => host(id)?.State.Name || id),
              ].join(" ")
            }
            filters={[
              { label: "Provider", all: "All providers", value: (c) => cli(c.Provider) },
              { label: "Status", all: "All statuses", value: state },
            ]}
            columns={[
              { title: "Subscription", cell: (c) => brand(c.Provider, c.ID, cli(c.Provider)) },
              {
                title: "Owner",
                className: "min-w-28",
                cell: (c) => (
                  <>
                    {c.OwnerName}
                    {!c.Allowed && <p className={caption}>Restricted</p>}
                  </>
                ),
              },
              {
                title: "Runners",
                className: "min-w-36",
                cell: (c) => (
                  <div className="text-sm text-muted-foreground">
                    {c.Runners.map((id) => (
                      <p key={id}>{host(id)?.State.Name || id}</p>
                    ))}
                  </div>
                ),
              },
              {
                title: "Capacity",
                cell: (c) => (
                  <>
                    {c.Active}
                    {c.Limit ? " / " + c.Limit : ""} active
                    {(c.Group !== c.ID || !c.Limit) && (
                      <p className={caption}>
                        {c.Group !== c.ID ? "Shared with " + c.Group : "No local cap"}
                      </p>
                    )}
                  </>
                ),
              },
              {
                title: "Status",
                cell: (c) => (
                  <>
                    {status(state(c))}
                    {Date.parse(c.Cooldown) > Date.now() && (
                      <p className={caption}>
                        Until {format(c.Cooldown)} ·{" "}
                        {c.LastFailure?.Reported ? "provider" : "estimated"}
                      </p>
                    )}
                  </>
                ),
              },
              {
                title: "Last activity",
                cell: (c) => (
                  <>
                    {!c.LastSuccess && !c.LastFailure ? "No runs yet" : null}
                    {c.LastSuccess && (
                      <>
                        Success<p className={caption}>{format(c.LastSuccess.At)}</p>
                      </>
                    )}
                    {c.LastFailure && (
                      <p className={caption}>
                        {c.LastFailure.Result === "quota" ? "Quota limit" : c.LastFailure.Result}
                        <br />
                        {format(c.LastFailure.At)}
                      </p>
                    )}
                  </>
                ),
              },
              ...(admin
                ? [
                    {
                      title: "Actions",
                      className: "min-w-24",
                      cell: (c: Summary) => (
                        <Button
                          variant="outline"
                          aria-label={"Edit " + c.ID}
                          disabled={disabled}
                          onClick={() => open(c.ID)}
                        >
                          Edit
                        </Button>
                      ),
                    },
                  ]
                : []),
            ]}
            empty="No subscriptions. Add one to manage capacity and ownership."
          />
        ) : (
          <ListTable
            key="models"
            className="mt-6"
            label="Model access"
            scope="modelAccess"
            rows={machines.flatMap((m) =>
              m.State.Engines.flatMap((e) => {
                const s = m.State,
                  k = e.Key,
                  profiles = s.Models.filter((x) => x.Engine === k)
                return (profiles.length ? profiles : [undefined]).map((model) => {
                  const event = model && view.Events[s.ID + "/" + model.ID],
                    result = model && s.Checked?.[model.ID]
                  const recent = event && (!result || Date.parse(event.At) > Date.parse(result.At))
                  const value = recent ? event.Result : result?.Value,
                    at = recent ? event.At : result?.At
                  const denied = view.Denied?.includes(s.ID + "/" + k)
                  const session = !m.Online
                    ? "Offline"
                    : denied
                      ? "Restricted"
                      : !e.Installed
                        ? "Missing CLI"
                        : s.Auth?.[k]?.Value === "ok"
                          ? "Signed in"
                          : s.Auth?.[k]?.Value === "login"
                            ? "Sign in"
                            : "Unchecked"
                  return {
                    m,
                    e,
                    k,
                    model,
                    session,
                    at,
                    access:
                      value === "ok" ? "Verified" : value?.replaceAll("-", " ") || "Unchecked",
                    denied,
                  }
                })
              }),
            )}
            rowKey={(r) => [r.m.State.ID, r.k, r.model?.ID].join("/")}
            searchText={(r) =>
              [r.m.State.Name, cli(r.k), r.model?.Label, r.model?.Name, r.model?.Effort].join(" ")
            }
            filters={[
              { label: "Provider", all: "All providers", value: (r) => cli(r.k) },
              { label: "Runner", all: "All runners", value: (r) => r.m.State.Name },
              { label: "Access", all: "All results", value: (r) => r.access },
            ]}
            columns={[
              {
                title: "Model",
                cell: (r) =>
                  brand(
                    r.k,
                    r.model?.Label || "No profile",
                    cli(r.k) + (r.model?.Effort ? " · " + r.model.Effort : ""),
                  ),
              },
              {
                title: "Runner",
                cell: (r) => (
                  <>
                    {r.m.State.Name}
                    <p className={caption}>
                      {r.e.Installed
                        ? r.e.ManagedVersion || "External CLI"
                        : r.e.Release
                          ? "Available · " + r.e.Release
                          : ""}
                    </p>
                  </>
                ),
              },
              { title: "Session", cell: (r) => status(r.session) },
              {
                title: "Last result",
                cell: (r) => (
                  <>
                    {status(r.access)}
                    {r.at && <p className={caption}>{format(r.at)}</p>}
                  </>
                ),
              },
              {
                title: "Actions",
                cell: ({ m, e, k, model, denied, session }) => {
                  const busy = disabled || m.Pending || !!m.State.Busy || !m.Online
                  if (denied) return "Unavailable"
                  if (!e.Installed)
                    return (
                      <Button
                        variant="outline"
                        disabled={busy || !admin || !m.State.SupportsTools}
                        onClick={() => void start(m, { Op: "installCLI", Choice: k })}
                      >
                        Install
                      </Button>
                    )
                  if (session === "Sign in")
                    return (
                      <Button
                        variant="outline"
                        disabled={busy || !m.State.InteractiveLogin || !m.State.SupportsTools}
                        onClick={() => void start(m, { Op: "connectCLI", Choice: k })}
                      >
                        Sign in
                      </Button>
                    )
                  if (!model) return "No profile"
                  if (!m.State.SupportsModelChecks) return "Update Runner"
                  if (
                    !admin &&
                    !view.Connections.some(
                      (c) =>
                        c.Provider === k &&
                        c.Personal &&
                        c.Allowed &&
                        c.Runners.includes(m.State.ID),
                    )
                  )
                    return "Admin required"
                  return (
                    <Button
                      variant="outline"
                      disabled={busy}
                      onClick={() => confirm({ runner: m.State.ID, profile: model })}
                    >
                      Verify access
                    </Button>
                  )
                },
              },
            ]}
            empty="No matching Runner profiles."
          />
        ))}
      {check && (
        <Modal
          title="Verify model access"
          desc="This sends a small test request using the selected subscription and may consume quota. No project files are sent."
          close={() => confirm(undefined)}
        >
          <div className={stack}>
            {brand(
              check.profile.Engine,
              check.profile.Label,
              (target?.State.Name || check.runner) + " · " + cli(check.profile.Engine),
            )}
            {stale && (
              <p role="alert">Runner or profile changed. Close this dialog and try again.</p>
            )}
            <div className={line}>
              <Button variant="outline" onClick={() => confirm(undefined)}>
                Cancel
              </Button>
              <Button
                disabled={disabled || stale}
                onClick={() => {
                  if (!stale && target) {
                    void start(target, {
                      Op: "verify",
                      Choice: check.profile.Engine,
                      ModelID: check.profile.ID,
                    })
                    confirm(undefined)
                  }
                }}
              >
                Send test
              </Button>
            </div>
          </div>
        </Modal>
      )}
      {draft && (
        <Modal
          wide
          title={draft.key ? "Edit subscription" : "Add subscription"}
          desc="Link native CLI sessions in this organization. Use an organization plan only when the provider permits shared access."
          close={() => {
            if (!saving) edit(undefined)
          }}
        >
          <form
            className={stack}
            onSubmit={(e) => {
              e.preventDefault()
              if (!disabled) void submit(draft)
            }}
          >
            <fieldset className={stack} disabled={saving}>
              <div className="grid gap-4 sm:grid-cols-2">
                <label className={field}>
                  Subscription name
                  <Input
                    required
                    maxLength={80}
                    disabled={!!draft.key}
                    placeholder="e.g. Team ChatGPT"
                    value={draft.name}
                    onChange={(e) => edit({ ...draft, name: e.target.value })}
                  />
                </label>
                <label className={field}>
                  Provider
                  <NativeSelect
                    value={draft.pool.Provider}
                    onChange={(e) =>
                      edit({
                        ...draft,
                        pool: { ...draft.pool, Provider: e.target.value, SharedWith: "" },
                      })
                    }
                  >
                    {tools.map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.cli}
                      </option>
                    ))}
                  </NativeSelect>
                </label>
                <label className={field}>
                  Owner
                  <NativeSelect
                    value={draft.pool.Owner || ""}
                    onChange={(e) =>
                      edit({
                        ...draft,
                        pool: { ...draft.pool, Owner: e.target.value, SharedWith: "" },
                      })
                    }
                  >
                    <option value="">Organization · permitted plans only</option>
                    {draft.pool.Owner && !view?.Owners?.some((o) => o.ID === draft.pool.Owner) && (
                      <option disabled value={draft.pool.Owner}>
                        Inactive owner
                      </option>
                    )}
                    {view?.Owners?.map((o) => (
                      <option key={o.ID} value={o.ID}>
                        {o.Name}
                      </option>
                    ))}
                  </NativeSelect>
                </label>
                <label className={field}>
                  Concurrent jobs (0 for unlimited)
                  <Input
                    type="number"
                    min={0}
                    max={10000}
                    required
                    disabled={!!draft.pool.SharedWith}
                    value={draft.pool.Limit || 0}
                    onChange={(e) =>
                      edit({ ...draft, pool: { ...draft.pool, Limit: Number(e.target.value) } })
                    }
                  />
                </label>
                {draft.pool.Provider === "opencode" && (
                  <label className={field}>
                    Share ChatGPT capacity
                    <NativeSelect
                      value={draft.pool.SharedWith || ""}
                      onChange={(e) =>
                        edit({
                          ...draft,
                          pool: { ...draft.pool, Limit: 0, SharedWith: e.target.value },
                        })
                      }
                    >
                      <option value="">Separate capacity</option>
                      {Object.entries(draft.policy.Connections)
                        .filter(
                          ([id, c]) =>
                            c.Provider === "codex" &&
                            id !== draft.key &&
                            (c.Owner || "") === (draft.pool.Owner || ""),
                        )
                        .map(([id]) => (
                          <option key={id}>{id}</option>
                        ))}
                    </NativeSelect>
                  </label>
                )}
              </div>
              <div>
                <h2 className="mb-2">Runners · {draft.pool.Runners?.length || 0} selected</h2>
                <ListTable
                  compact
                  label="Subscription runners"
                  rows={machines}
                  rowKey={(m) => m.State.ID}
                  searchText={(m) => m.State.Name}
                  filters={[
                    {
                      label: "Connection",
                      all: "All runners",
                      value: (m) => (m.Online ? "Online" : "Offline"),
                    },
                  ]}
                  columns={[
                    {
                      title: "Runner",
                      cell: (m) => (
                        <label className={line}>
                          <Checkbox
                            aria-label={"Select " + m.State.Name}
                            checked={draft.pool.Runners?.includes(m.State.ID) || false}
                            onCheckedChange={(v) => {
                              const before = draft.pool.Runners || []
                              edit({
                                ...draft,
                                pool: {
                                  ...draft.pool,
                                  Runners:
                                    v === true
                                      ? [...before, m.State.ID]
                                      : before.filter((id) => id !== m.State.ID),
                                },
                              })
                            }}
                          />
                          {m.State.Name}
                        </label>
                      ),
                    },
                    {
                      title: "Session",
                      cell: (m) =>
                        status(
                          !m.Online
                            ? "Offline"
                            : !m.State.Engines.find((e) => e.Key === draft.pool.Provider)?.Installed
                              ? "Missing CLI"
                              : m.State.Auth?.[draft.pool.Provider!]?.Value === "ok"
                                ? "Signed in"
                                : "Unchecked",
                        ),
                    },
                  ]}
                  empty="No matching runners."
                />
              </div>
              <label className={line}>
                <Checkbox
                  checked={!!draft.pool.Disabled}
                  onCheckedChange={(v) =>
                    edit({ ...draft, pool: { ...draft.pool, Disabled: v === true } })
                  }
                />
                Pause subscription
              </label>
              {draft.key && (
                <label className={line}>
                  <Checkbox
                    checked={!!draft.unlink}
                    onCheckedChange={(v) => edit({ ...draft, unlink: v === true })}
                  />
                  Unlink on save and block these sessions until reassigned
                </label>
              )}
            </fieldset>
            {problem && <p role="alert">{problem}</p>}
            <div className={line}>
              <Button
                type="button"
                disabled={saving}
                variant="outline"
                onClick={() => edit(undefined)}
              >
                Cancel
              </Button>
              <Button disabled={disabled} type="submit">
                {saving ? "Saving…" : draft.unlink ? "Unlink subscription" : "Save subscription"}
              </Button>
            </div>
          </form>
        </Modal>
      )}
    </section>
  )
}
