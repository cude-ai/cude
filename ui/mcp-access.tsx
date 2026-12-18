import { useEffect, useState } from "react"
import { Copy, KeyRound, Plus, RefreshCw } from "lucide-react"
import type { Actor } from "./access-data"
import type { Scenario } from "./types"
import { ListTable } from "./list-table"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import { Modal, Tag, line, between, fmt } from "./common"

type Scope = "read" | "work" | "manage"
type Key = {
  ID: string
  Name: string
  Owner: string
  Scope: Scope
  Created: string
  Expires: string
}
type View = { Keys: Key[]; Secret?: string }
export type MCPProps = {
  person: Actor
  state: Scenario
  locked: boolean
  request: <T>(path: string, data: unknown) => Promise<T>
}
const scopes = { read: "Read only", work: "Development", manage: "Management" }
const details = {
  read: "Inspect projects, code drafts, conversations, agents, activity and metrics.",
  work: "Read workspace data, change tasks, run agents, check merges and use model quota.",
  manage:
    "Includes development access, project setup, CLI installation, policies and shared agent configuration.",
}
const day = (n: number) => new Date(Date.now() + n * 86400000).toISOString()
const sample = (owner: string): Key[] => [
  {
    ID: "example-01",
    Name: "Desktop assistant",
    Owner: owner,
    Scope: "work",
    Created: day(-2),
    Expires: day(5),
  },
  {
    ID: "example-02",
    Name: "Weekly review",
    Owner: owner,
    Scope: "read",
    Created: day(-9),
    Expires: day(21),
  },
  {
    ID: "example-03",
    Name: "Local editor",
    Owner: owner,
    Scope: "read",
    Created: day(-8),
    Expires: day(-1),
  },
]
import { organizationPath } from "./route-params"
export function MCPAccess({ person, state, request, locked }: MCPProps) {
  const endpoint = __PREVIEW__
    ? "https://hub.example.com/mcp"
    : location.origin + organizationPath + "/mcp"
  const [rows, setRows] = useState<Key[]>()
  const [dialog, open] = useState<"new" | "issued" | Key>()
  const [rotating, rotate] = useState(false)
  const [name, rename] = useState("")
  const [scope, choose] = useState<Scope>("read")
  const [days, expire] = useState(7)
  const [secret, reveal] = useState("")
  const [error, fail] = useState("")
  const [notice, announce] = useState("")
  const [busy, wait] = useState(false)
  const [retry, refresh] = useState(0)
  const [now, tick] = useState(Date.now)
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 30000)
    return () => clearInterval(timer)
  }, [])
  useEffect(() => {
    let active = true
    if (__PREVIEW__) {
      setRows(state === "empty" ? [] : sample(person.ID))
      return
    }
    wait(true)
    fail("")
    request<View>("mcp-access", { Op: "list" })
      .then((v) => {
        if (active) setRows(v.Keys)
      })
      .catch(() => {
        if (active) fail("Could not load tokens. Check your access and retry.")
      })
      .finally(() => {
        if (active) wait(false)
      })
    return () => {
      active = false
    }
  }, [person.ID, __PREVIEW__ ? state : retry, request])
  const blocked = busy || locked || !rows
  const close = () => {
    if (busy) return
    reveal("")
    rotate(false)
    open(undefined)
    announce("")
    fail("")
  }
  const copy = async (value: string, label: string) => {
    try {
      await navigator.clipboard.writeText(value)
      announce(label + " copied.")
    } catch {
      announce("Select the text and copy it manually.")
    }
  }
  const save = async () => {
    if (blocked || !dialog || dialog === "issued") return
    wait(true)
    fail("")
    announce("")
    try {
      const data: View = __PREVIEW__
        ? dialog === "new"
          ? {
              Keys: [
                ...(rows || []),
                {
                  ID: Date.now().toString(36),
                  Name: name.trim(),
                  Owner: person.ID,
                  Scope: scope,
                  Created: day(0),
                  Expires: day(days),
                },
              ],
              Secret: "offline-example-no-access",
            }
          : rotating
            ? {
                Keys: (rows || []).map((row) =>
                  row.ID === dialog.ID
                    ? { ...row, ID: "example-rotated-" + Date.now(), Created: day(0) }
                    : row,
                ),
                Secret: "offline-example-no-access",
              }
            : { Keys: (rows || []).filter((row) => row.ID !== dialog.ID) }
        : await request<View>(
            "mcp-access",
            dialog === "new"
              ? { Op: "create", Name: name.trim(), Scope: scope, Days: days }
              : { Op: rotating ? "rotate" : "revoke", ID: dialog.ID },
          )
      setRows(data.Keys)
      if ((dialog === "new" || rotating) && data.Secret) {
        reveal(data.Secret)
        open("issued")
      } else {
        open(undefined)
        announce("Token revoked.")
      }
    } catch {
      fail("Could not confirm the change. Refresh the list before trying again.")
    } finally {
      wait(false)
    }
  }
  const active = (item: Key) => Date.parse(item.Expires) > now
  const feedback = (
    <>
      {error && <p role="alert">{error}</p>}
      {notice && <p role="status">{notice}</p>}
    </>
  )
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid gap-1">
          <h1>MCP server</h1>
          <p className="text-sm">Connect a trusted AI client to this workspace.</p>
        </div>
        <Button
          disabled={blocked}
          onClick={() => {
            rename("")
            choose("read")
            expire(7)
            announce("")
            fail("")
            rotate(false)
            open("new")
          }}
        >
          <Plus aria-hidden="true" />
          Create token
        </Button>
      </header>
      <div className="grid gap-2 min-w-0">
        <label htmlFor="mcp-endpoint" className="text-sm font-medium">
          Server URL
        </label>
        <div className="flex items-center gap-2">
          <Input
            id="mcp-endpoint"
            readOnly
            value={endpoint}
            onFocus={(e) => e.target.select()}
            className="font-mono text-sm"
          />
          <Button
            variant="outline"
            aria-label="Copy server URL"
            onClick={() => copy(endpoint, "Server URL")}
          >
            <Copy aria-hidden="true" />
          </Button>
        </div>
        <p className="text-sm text-muted-foreground">
          Select Streamable HTTP and send your token as an Authorization bearer token. Use HTTPS for
          remote connections.
        </p>
      </div>
      <div className={between}>
        <h2 className="text-base font-semibold">Access tokens</h2>
        <Button
          size="sm"
          variant="outline"
          disabled={busy || locked}
          onClick={() => {
            announce("")
            refresh((n) => n + 1)
          }}
        >
          <RefreshCw aria-hidden="true" />
          Refresh
        </Button>
      </div>
      {state === "stale" && <p role="status">Refresh the workspace before changing tokens.</p>}
      {busy && !dialog && <p role="status">Loading tokens…</p>}
      {!dialog && feedback}
      {rows && (
        <ListTable
          label="Access tokens"
          scope="mcp"
          rows={rows}
          rowKey={(k) => k.ID}
          searchText={(k) => [k.Name, k.ID, k.Owner, scopes[k.Scope]].join(" ")}
          filters={[
            { label: "Access level", all: "All access levels", value: (k) => scopes[k.Scope] },
            {
              label: "Token status",
              all: "All statuses",
              value: (k) => (active(k) ? "Active" : "Expired"),
            },
          ]}
          empty="No tokens yet. Create one for each trusted client."
          columns={[
            {
              title: "Client",
              cell: (k) => (
                <div className="flex items-start gap-2">
                  <KeyRound className="mt-1 size-4 shrink-0" aria-hidden="true" />
                  <div className="grid gap-1">
                    <strong>{k.Name}</strong>
                    <span className="text-xs text-muted-foreground">
                      {k.Owner === person.ID ? "You" : k.Owner} · {k.ID}
                    </span>
                  </div>
                </div>
              ),
            },
            { title: "Access", cell: (k) => scopes[k.Scope] },
            { title: "Expires", cell: (k) => fmt(k.Expires) },
            {
              title: "Status",
              cell: (k) =>
                active(k) ? <Tag v="success">Active</Tag> : <Tag v="neutral">Expired</Tag>,
            },
            {
              title: "Actions",
              cell: (k) => (
                <div className="flex flex-wrap justify-end gap-2">
                  {k.Owner === person.ID && active(k) && (
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={blocked}
                      aria-label={"Rotate " + k.Name}
                      onClick={() => {
                        fail("")
                        announce("")
                        rotate(true)
                        open(k)
                      }}
                    >
                      Rotate
                    </Button>
                  )}
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={blocked}
                    aria-label={"Revoke " + k.Name}
                    onClick={() => {
                      announce("")
                      fail("")
                      rotate(false)
                      open(k)
                    }}
                  >
                    Revoke
                  </Button>
                </div>
              ),
            },
          ]}
        />
      )}
      {dialog && (
        <Modal
          title={
            dialog === "new"
              ? "Create MCP token"
              : dialog === "issued"
                ? "Copy your token"
                : rotating
                  ? "Rotate token?"
                  : "Revoke token?"
          }
          desc={
            dialog === "new"
              ? "Use one token per client. Start with read-only access."
              : dialog === "issued"
                ? "Store this token in your client’s secret settings. You can only view it once."
                : rotating
                  ? "The current token will stop working immediately. Copy the replacement into your client. Access level and expiration stay the same. Unassigned jobs require a retry."
                  : "This client will lose access immediately. Running jobs will continue. Unassigned jobs require a retry."
          }
          close={close}
        >
          {dialog === "new" ? (
            <form
              className="grid gap-4"
              onSubmit={(e) => {
                e.preventDefault()
                if (name.trim()) void save()
              }}
            >
              <label className="grid gap-1 text-sm">
                Client name
                <Input
                  autoFocus
                  required
                  maxLength={60}
                  value={name}
                  onChange={(e) => rename(e.target.value)}
                  placeholder="Local editor"
                  disabled={blocked}
                />
              </label>
              <label className="grid gap-1 text-sm">
                Access
                <NativeSelect
                  aria-label="Token access"
                  value={scope}
                  onChange={(e) => choose(e.target.value as Scope)}
                  disabled={blocked}
                >
                  {(Object.keys(scopes) as Scope[])
                    .filter((s) => s !== "manage" || person.Role === "Admin")
                    .map((s) => (
                      <option key={s} value={s}>
                        {scopes[s]}
                      </option>
                    ))}
                </NativeSelect>
              </label>
              <p className="text-sm" role="status">
                {details[scope]} Access covers the organization. Approvals stay in Cude.
              </p>
              <label className="grid gap-1 text-sm">
                Expires in
                <NativeSelect
                  value={days}
                  onChange={(e) => expire(Number(e.target.value))}
                  disabled={blocked}
                >
                  {[1, 7, 30].map((n) => (
                    <option key={n} value={n}>
                      {n === 1 ? "1 day" : n + " days"}
                    </option>
                  ))}
                </NativeSelect>
              </label>
              {feedback}
              <div className={line}>
                <Button type="button" variant="outline" onClick={close} disabled={busy}>
                  Cancel
                </Button>
                <Button disabled={blocked || !name.trim()}>
                  {busy ? "Creating…" : "Generate token"}
                </Button>
              </div>
            </form>
          ) : dialog === "issued" ? (
            <>
              <Input
                readOnly
                aria-label="New MCP token"
                value={secret}
                onFocus={(e) => e.target.select()}
              />
              {feedback}
              <div className={line}>
                <Button variant="outline" onClick={() => copy(secret, "Token")}>
                  <Copy />
                  Copy token
                </Button>
                <Button onClick={close}>Done</Button>
              </div>
            </>
          ) : (
            <>
              <strong>{dialog.Name}</strong>
              <p className="text-sm">
                {scopes[dialog.Scope]} · {dialog.ID}
              </p>
              {feedback}
              <div className={line}>
                <Button variant="outline" onClick={close} disabled={busy}>
                  Cancel
                </Button>
                <Button
                  variant={rotating ? "default" : "destructive"}
                  onClick={save}
                  disabled={blocked}
                >
                  {rotating ? "Rotate token" : "Revoke token"}
                </Button>
              </div>
            </>
          )}
        </Modal>
      )}
    </section>
  )
}
