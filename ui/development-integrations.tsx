import { organizationPath } from "./route-params"
import { ProviderLogo } from "./provider-logo"
import { FigmaFileInput } from "./figma-file"
import { ListTable } from "./list-table"
import { useEffect, useRef, useState } from "react"
import {
  ArrowUpRight,
  Check,
  ChevronRight,
  RefreshCw,
  ShieldCheck,
  Trash2,
  Unplug,
} from "lucide-react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Checkbox } from "./components/ui/checkbox"
import { Tag, Modal, fmt, stack, between, line } from "./common"
import {
  products,
  usable,
  simulateConnection,
  type Data,
  type Connection,
  type Provider,
  type Update,
} from "./connection-data"

import { routeParams, writeRouteParams } from "./route-params"
export type DevelopmentProps = {
  data: Data | null
  setData: (d: Data) => void
  locked: boolean
  request: (op: string, q: unknown) => Promise<Data>
}
const timeLabel = (x: Connection) => (x.Connected ? "Checked " + fmt(x.Checked) : "")
function countLabel(x: Connection) {
  const n = x.Selected?.length || 0,
    p = products[x.Provider]
  return n + " " + (n === 1 ? p.single : p.plural)
}
type Stage = "connect" | "select" | "review" | "disconnect" | "removeFile"
type Sheet = { removeID?: string; stage: Stage; item: Connection; version: number }
function storeFilter(field: string, value: string) {
  const params = routeParams()
  params.set("page", "integrations")
  params.set("panel", "development")
  if (value) params.set(field, value)
  else params.delete(field)
  writeRouteParams(params, true)
}
export function DevelopmentIntegrations({ data, setData, locked, request }: DevelopmentProps) {
  const [sheet, show] = useState<Sheet | null>(null)
  const [busy, wait] = useState(false),
    [error, fail] = useState(""),
    [note, announce] = useState("")
  const [fileStatus, fileMessage] = useState("")
  const [selected, select] = useState<string[]>([]),
    [org, organization] = useState("")
  const mounted = useRef(false)
  const inFlight = useRef(false)
  const open = (x: Connection, stage: Stage, version = data!.Version) => {
    show({ stage, item: x, version })
    fail("")
    announce("")
    fileMessage("")
    select(x.Selected || [])
    organization(x.Org)
  }
  const close = () => {
    if (!inFlight.current) {
      show(null)
      fail("")
    }
  }
  const load = async () => {
    if (__PREVIEW__ || inFlight.current) return
    inFlight.current = true
    wait(true)
    fail("")
    try {
      const next = await request("integrations", { Op: "list" })
      if (!mounted.current) return
      setData(next)
      const params = routeParams(),
        result = params.get("result")
      if (result) {
        const x = next.Providers.find((v) => v.Provider === params.get("provider"))
        storeFilter("result", "")
        storeFilter("provider", "")
        if (result === "choose" && x?.Connected) open(x, "select", next.Version)
        else
          fail(
            result === "denied"
              ? "Sign-in was canceled. Existing permissions are unchanged."
              : "Connection failed. Check the client, callback and provider permissions.",
          )
      }
    } catch {
      fail("Connections are unavailable. Reload to check access.")
    } finally {
      wait(false)
      inFlight.current = false
    }
  }
  useEffect(() => {
    mounted.current = true
    void load()
    return () => {
      mounted.current = false
    }
  }, [])
  const apply = async (q: Update) => {
    if (!data || inFlight.current || locked) return
    wait(true)
    inFlight.current = true
    fileMessage("")
    fail("")
    announce("")
    try {
      const next = __PREVIEW__ ? simulateConnection(data, q) : await request("integrations", q)
      if (!mounted.current) return
      if (!__PREVIEW__ && next.URL) {
        location.assign(next.URL)
        return
      }
      setData(next)
      const item = next.Providers.find((v) => v.Provider === q.Provider)!
      if (q.Op === "addFile" || q.Op === "removeFile") {
        const retained = selected.filter((id) => item.Resources?.some((row) => row.ID === id))
        const added =
          q.Op === "addFile" &&
          item.Resources?.find((row) => !x?.Resources?.some((prev) => prev.ID === row.ID))
        select(added ? [added.ID, ...retained] : retained)
        show({ stage: "select", item, version: next.Version })
        fileMessage(
          added ? added.Name + " added. Review access before sharing." : "File removed from cude.",
        )
        return true
      }
      if (q.Op === "refresh") {
        const retained = selected.filter((id) =>
          item.Resources?.some(
            (row) =>
              row.ID === id &&
              x?.Resources?.some(
                (prev) => prev.ID === id && prev.Group === row.Group && prev.Name === row.Name,
              ),
          ),
        )
        select(retained)
        show({ stage: "select", item, version: next.Version })
        return
      }
      if (q.Op === "connect") {
        open(item, "select", next.Version)
        return
      }
      show(null)
      announce(
        {
          disconnect: "Connection removed from cude.",
          grant: "Organization access saved.",
        }[q.Op],
      )
    } catch (e) {
      fail((e as Error).message)
      if (!__PREVIEW__)
        try {
          const latest = await request("integrations", { Op: "list" })
          if (mounted.current) setData(latest)
        } catch {}
    } finally {
      wait(false)
      inFlight.current = false
    }
  }
  const disabled = busy || locked
  const pool = data?.Providers || []
  const active = pool.filter((x) => x.Connected)
  const x = sheet?.item,
    p = x && products[x.Provider]
  const stage = sheet?.stage
  const qbase = { Provider: x?.Provider || ("github" as Provider), Version: sheet?.version || 0 }
  const changed = !!sheet && sheet.version !== data?.Version
  const lockedForm = disabled || changed
  return (
    <div className="grid min-w-0 gap-6">
      <div className={between}>
        <div className="grid gap-1">
          <h1>Development resources</h1>
          <p className="text-sm">
            Choose which repositories, projects, design files and infrastructure to share with
            agents.
          </p>
        </div>
        <Button variant="ghost" size="sm" onClick={load} disabled={disabled || __PREVIEW__}>
          <RefreshCw />
          Reload
        </Button>
      </div>
      {!sheet && error && (
        <div role="alert">
          <Tag v="destructive">{error}</Tag>
        </div>
      )}
      {note && (
        <div role="status">
          <Tag v="success">{note}</Tag>
        </div>
      )}
      {!data && !error && (
        <div className={stack} role="status">
          Loading connections
          {[1, 2, 3].map((i) => (
            <div key={i} className="h-16 rounded-lg bg-muted" />
          ))}
        </div>
      )}
      {data && (
        <div className={stack}>
          <ListTable
            label="Integrations"
            scope="development"
            searchParam="search"
            rows={pool}
            rowKey={(item) => item.Provider}
            searchText={(item) =>
              products[item.Provider].title + " " + products[item.Provider].method
            }
            summary={active.length + " of " + pool.length + " connected"}
            filters={[
              {
                label: "Filter connections",
                all: "All products",
                param: "connections",
                options: [
                  ["connected", "Connected only"],
                  ["disconnected", "Not connected"],
                ],
                value: (item) => (item.Connected ? "connected" : "disconnected"),
              },
            ]}
            columns={[
              {
                title: "Product",
                cell: (item) => {
                  const def = products[item.Provider]
                  return (
                    <div className="flex items-center gap-3">
                      <ProviderLogo brand={item.Provider} />
                      <div>
                        <h2 className="text-sm">{def.title}</h2>
                        <p>{def.method}</p>
                      </div>
                    </div>
                  )
                },
              },
              {
                title: "Agent access",
                cell: (item) => (
                  <>
                    {item.Stale ? (
                      "Paused until refreshed"
                    ) : !item.Connected ? (
                      "No access"
                    ) : item.Selected?.length ? (
                      <>
                        <span className="font-medium">{countLabel(item)}</span>
                        <p>
                          {["github", "gitlab"].includes(item.Provider)
                            ? "Metadata and selected files"
                            : "Read metadata"}
                        </p>
                      </>
                    ) : (
                      "No resources shared"
                    )}
                  </>
                ),
              },
              {
                title: "Status",
                cell: (item) => (
                  <>
                    <Tag
                      v={
                        item.Stale
                          ? "warning"
                          : item.Connected
                            ? usable(item)
                              ? "success"
                              : "warning"
                            : "neutral"
                      }
                    >
                      {item.Stale
                        ? "Needs refresh"
                        : item.Connected
                          ? usable(item)
                            ? "Connected"
                            : "Choose resources"
                          : "Not connected"}
                    </Tag>
                    {item.Connected && <p className="mt-1 text-xs">{timeLabel(item)}</p>}
                  </>
                ),
              },
              {
                title: "Actions",
                cell: (item) => (
                  <Button
                    variant="outline"
                    aria-label={
                      (item.Connected ? "Manage " : "Connect ") + products[item.Provider].title
                    }
                    id={"provider-" + item.Provider}
                    disabled={disabled}
                    onClick={() => open(item, item.Connected ? "select" : "connect")}
                  >
                    {item.Connected ? "Manage" : "Connect"}
                  </Button>
                ),
              },
            ]}
          />
          <div className="flex items-start gap-2 text-sm">
            <ShieldCheck aria-hidden="true" className="mt-0.5 size-4" />
            <p>
              Agents use shared metadata and any repository files selected for a task. Integration
              credentials stay on the hub.
            </p>
          </div>
        </div>
      )}
      {sheet && x && p && (
        <Modal
          restoreFocusId={"provider-" + x.Provider}
          icon={<ProviderLogo brand={x.Provider} />}
          wide={stage === "select" || stage === "review"}
          title={
            {
              connect: "Connect ",
              select: "Manage ",
              review: "Review access to ",
              disconnect: "Disconnect ",
              removeFile: "Remove file from ",
            }[sheet.stage] + (stage === "removeFile" ? "cude" : p.title)
          }
          desc={
            stage === "removeFile"
              ? "The original file stays in Figma. Agents will lose access to its metadata."
              : stage === "disconnect"
                ? "This removes local credentials and access for all agents. Revoke the grant separately at the provider."
                : stage === "connect"
                  ? p.method
                  : stage === "review"
                    ? "Review the resources shared across all machines in this organization."
                    : x.Provider === "figma"
                      ? "Add files by link, then review what agents can access."
                      : "Choose resources for every project in this organization."
          }
          close={close}
        >
          {error && (
            <div role="alert">
              <Tag v="destructive">{error}</Tag>
            </div>
          )}
          {changed && (
            <div role="alert">
              <Tag v="warning">
                Connection changed. Close this dialog and reopen the latest version.
              </Tag>
            </div>
          )}
          {busy && (
            <div role="status">
              <Tag v="info">Contacting provider</Tag>
            </div>
          )}
          {stage === "connect" && (
            <>
              <p>{p.detail}</p>
              {x.Connected && (
                <Tag v="warning">
                  {x.Provider === "figma"
                    ? "Reconnecting removes all listed files and grants on success."
                    : "Reconnecting clears the previous selection on success."}
                </Tag>
              )}
              {x.Provider === "azure" && (
                <label>
                  Azure DevOps organization
                  <Input
                    placeholder="Organization name"
                    autoComplete="off"
                    value={org}
                    onChange={(e) => organization(e.target.value)}
                  />
                  <span className="text-sm text-muted-foreground">
                    Use the name after dev.azure.com/
                  </span>
                </label>
              )}
              {x.Scope && (
                <div className="text-sm">
                  Provider access <code>{x.Scope}</code>
                </div>
              )}
              {x.Missing.length > 0 && (
                <div className={stack + " rounded-lg border p-4"}>
                  <div>
                    <Tag v="warning">Hub configuration required</Tag>
                  </div>
                  <p>{p.setup}</p>
                  <p className="text-sm">
                    {organizationPath ? (
                      <>
                        Set these variables under{" "}
                        <code className="break-all">{organizationPath.slice(3)}</code> in{" "}
                        <code>CUDE_ORGANIZATION_PROVIDERS</code> and restart the Hub.
                      </>
                    ) : (
                      "Set these variables in the private Hub environment file and restart the Hub."
                    )}
                  </p>
                  <code>{x.Missing.join("\n")}</code>
                  {!__PREVIEW__ && (
                    <a
                      href={p.url}
                      className="inline-flex items-center gap-1 text-sm font-medium underline"
                      target="_blank"
                      rel="noopener noreferrer"
                    >
                      Open {p.title} settings <ArrowUpRight className="size-4" />
                    </a>
                  )}
                </div>
              )}
              {x.Callback && (
                <div className="text-sm">
                  Callback URL
                  <code className="mt-1 block rounded-md bg-muted p-3">{x.Callback}</code>
                </div>
              )}
              <p className="text-sm">
                {x.Provider === "figma" ? (
                  "You can add up to 10 file links after sign-in. Agents start with no access."
                ) : (
                  <>
                    After authentication, choose the {p.plural} to share. Agents start with no
                    access.
                  </>
                )}
              </p>
              <div className={between}>
                <Button variant="outline" onClick={close}>
                  Cancel
                </Button>
                <Button
                  disabled={
                    lockedForm ||
                    !!x.Missing.length ||
                    (x.Provider === "azure" && !/^[a-zA-Z0-9][a-zA-Z0-9-]{0,62}$/.test(org))
                  }
                  onClick={() =>
                    apply({ ...qbase, Op: "connect", Org: x.Provider === "azure" ? org : "" })
                  }
                >
                  {__PREVIEW__
                    ? "Simulate connection"
                    : x.Provider === "infisical"
                      ? "Verify machine identity"
                      : "Continue to " + (x.Provider === "azure" ? "Microsoft" : p.title)}
                  <ChevronRight />
                </Button>
              </div>
            </>
          )}
          {stage === "select" && (
            <>
              <div className={between}>
                <span className="text-sm text-muted-foreground">{timeLabel(x)}</span>
                <div className={line}>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={lockedForm}
                    onClick={() => apply({ ...qbase, Op: "refresh" })}
                  >
                    <RefreshCw />
                    Refresh
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={lockedForm}
                    onClick={() => open(x, "connect")}
                  >
                    Reconnect
                  </Button>
                </div>
              </div>
              {x.Stale && (
                <Tag v="warning">
                  Access paused. Refresh or reconnect to verify available resources.
                </Tag>
              )}
              {x.Partial && (
                <Tag v="warning">
                  Only the first ten pages are available. Missing resources cannot be shared.
                </Tag>
              )}
              {x.Provider === "figma" && (
                <>
                  <FigmaFileInput
                    rows={x.Resources || []}
                    disabled={lockedForm || x.Stale}
                    add={async (FileKey) => !!(await apply({ ...qbase, Op: "addFile", FileKey }))}
                  />
                  {fileStatus && (
                    <div role="status">
                      <Tag v="success">{fileStatus}</Tag>
                    </div>
                  )}
                </>
              )}
              {(x.Provider !== "figma" || !!x.Resources?.length) && (
                <ListTable
                  compact
                  key={x.Provider === "figma" ? x.Resources?.length : x.Provider}
                  label={p.plural}
                  rows={x.Resources || []}
                  rowKey={(r) => r.ID}
                  searchText={(r) => r.Group + " " + r.Name}
                  filters={[
                    {
                      label: p.group,
                      all: "All " + p.group.toLowerCase() + "s",
                      value: (r) => r.Group,
                    },
                  ]}
                  empty="No resources available. Check access with your provider, then refresh."
                  toolbar={(scope) => (
                    <label className="flex min-h-11 cursor-pointer items-center gap-3 px-3 font-medium">
                      <Checkbox
                        checked={scope.every((r) => selected.includes(r.ID))}
                        disabled={lockedForm || x.Stale}
                        onCheckedChange={(v) =>
                          select(
                            v
                              ? [...new Set([...selected, ...scope.map((r) => r.ID)])]
                              : selected.filter((id) => !scope.some((r) => r.ID === id)),
                          )
                        }
                      />
                      Select visible ({scope.length})
                    </label>
                  )}
                  columns={[
                    {
                      title: "Resource",
                      cell: (r) => (
                        <label className="flex min-h-10 cursor-pointer items-center gap-3">
                          <Checkbox
                            checked={selected.includes(r.ID)}
                            disabled={lockedForm || x.Stale}
                            onCheckedChange={(v) =>
                              select(v ? [...selected, r.ID] : selected.filter((id) => id !== r.ID))
                            }
                          />
                          {r.Name}
                        </label>
                      ),
                    },
                    { title: p.group, cell: (r) => r.Group },
                    ...(x.Provider === "figma"
                      ? [
                          {
                            title: "Actions",
                            cell: (row: NonNullable<Connection["Resources"]>[number]) => (
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                aria-label={"Remove " + row.Name + " from cude"}
                                disabled={lockedForm}
                                onClick={() => {
                                  fail("")
                                  show({ ...sheet, stage: "removeFile", removeID: row.ID })
                                }}
                              >
                                <Trash2 />
                                Remove
                              </Button>
                            ),
                          },
                        ]
                      : []),
                  ]}
                />
              )}
              <div className={between}>
                <span className="text-sm font-medium">
                  {selected.length} selected ·{" "}
                  {["github", "gitlab"].includes(x.Provider) ? "Read access" : "Read metadata"}
                </span>
              </div>
              {x.Provider !== "figma" && (
                <p className="text-sm">
                  {x.Provider === "infisical"
                    ? "Secret values stay in Infisical."
                    : ["github", "gitlab"].includes(x.Provider)
                      ? "Agents receive metadata. A task can also share selected source files with its runner and models."
                      : "Only names and group metadata are shared with development agents."}
                </p>
              )}
              {selected.length > 100 && (
                <Tag v="warning">Select up to 100 resources per provider.</Tag>
              )}
              <div className={between}>
                <Button
                  variant="ghost"
                  disabled={lockedForm}
                  onClick={() => show({ ...sheet, stage: "disconnect" })}
                >
                  <Unplug />
                  Disconnect
                </Button>
                <Button
                  disabled={
                    lockedForm ||
                    x.Stale ||
                    selected.length > 100 ||
                    (!selected.length && !x.Selected?.length)
                  }
                  onClick={() => show({ ...sheet, stage: "review" })}
                >
                  Review access
                  <ChevronRight />
                </Button>
              </div>
            </>
          )}
          {stage === "review" && (
            <>
              <p>
                {selected.length
                  ? x.Provider === "figma"
                    ? "Agents can read these file and folder names. Design content stays in Figma."
                    : ["github", "gitlab"].includes(x.Provider)
                      ? "Agents receive metadata. A task can also share selected source files with its runner and models."
                      : "Agents can read metadata only."
                  : "All agent access to this product will be removed."}
              </p>
              {!!selected.length && (
                <ListTable
                  compact
                  label="Selected resources"
                  rows={x.Resources?.filter((r) => selected.includes(r.ID)) || []}
                  rowKey={(r) => r.ID}
                  searchText={(r) => r.Group + " " + r.Name}
                  filters={[
                    {
                      label: p.group,
                      all: "All " + p.group.toLowerCase() + "s",
                      value: (r) => r.Group,
                    },
                  ]}
                  columns={[
                    { title: "Resource", cell: (r) => r.Name },
                    { title: p.group, cell: (r) => r.Group },
                  ]}
                />
              )}
              <p className="text-sm">
                cude enforces this selection locally. The provider grant can be broader. Resource
                names can reach your configured AI models. Future resources are excluded.
              </p>
              <div className={between}>
                <Button variant="outline" onClick={() => show({ ...sheet, stage: "select" })}>
                  Back
                </Button>
                <Button
                  disabled={lockedForm}
                  variant={selected.length ? "default" : "destructive"}
                  onClick={() => apply({ ...qbase, Op: "grant", Selected: selected })}
                >
                  <Check />
                  {selected.length ? "Save access" : "Remove access"}
                </Button>
              </div>
            </>
          )}
          {stage === "removeFile" && (
            <>
              <p className="font-medium">
                {x.Resources?.find((row) => row.ID === sheet.removeID)?.Name}
              </p>
              <p className="text-sm">
                Adding this file again requires a new access review. Existing drafts and results are
                kept.
              </p>
              <div className={between}>
                <Button variant="outline" onClick={() => show({ ...sheet, stage: "select" })}>
                  Cancel
                </Button>
                <Button
                  variant="destructive"
                  disabled={lockedForm}
                  onClick={() => apply({ ...qbase, Op: "removeFile", ResourceID: sheet.removeID })}
                >
                  Remove file
                </Button>
              </div>
            </>
          )}
          {stage === "disconnect" && (
            <>
              <p>
                New tasks will lose access to this resource. Existing drafts and prior results will
                remain.
              </p>
              <div className={between}>
                <Button variant="outline" onClick={close}>
                  Cancel
                </Button>
                <Button
                  variant="destructive"
                  disabled={lockedForm}
                  onClick={() => apply({ ...qbase, Op: "disconnect" })}
                >
                  Disconnect {p.title}
                </Button>
              </div>
            </>
          )}
        </Modal>
      )}
    </div>
  )
}
