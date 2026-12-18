import { useEffect, useState } from "react"
import { Copy, RefreshCw, ShieldCheck } from "lucide-react"
import { ListTable } from "./list-table"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { Modal, Tag, between, line, fmt } from "./common"
import type { Entry } from "./access-data"
import type { MCPProps } from "./mcp-access"

type Receipt = {
  Ready: boolean
  Limit: number
  Total?: number
  Head?: string
  Comparison: string
  Events: Entry[] | null
}
function sample(prior: string): Receipt {
  const Head = "ad64edad5c39666e57da39d0939a58f5f553b49b8dd37c22bb414664a9d01596"
  const Events = [
    ["Maya Chen", "Rotated MCP token · desktop assistant"],
    ["Theo Martin", "Signed in with Single Sign On"],
    ["Maya Chen", "Updated subscription defaults"],
    ["Maya Chen", "Changed role for Jordan Lee to Member"],
    ["Jordan Lee", "Requested feature planning · dev-node-01"],
    ["Theo Martin", "Signed out"],
    ["Maya Chen", "Authorized machine pairing · build-node-02"],
    ["Maya Chen", "Updated Single Sign On"],
  ].map(
    ([Name, Text], i): Entry => ({
      Actor: { ID: "sample", Name, Email: "", Role: "Admin", Method: "OIDC" },
      Text,
      At: new Date(Date.now() - (i * 13 + 2) * 60000).toISOString(),
    }),
  )
  return {
    Ready: true,
    Limit: 500,
    Total: Events.length,
    Head,
    Comparison: prior ? (Head === prior ? "current" : "unmatched") : "",
    Events,
  }
}
const help = "text-sm text-muted-foreground"
export function AuditIntegrity({ request, locked }: Pick<MCPProps, "request" | "locked">) {
  const [receipt, set] = useState<Receipt>(),
    [problem, fail] = useState(""),
    [notice, say] = useState("")
  const [compare, open] = useState(false),
    [prior, enter] = useState(""),
    [busy, wait] = useState(true)
  const [query, read] = useState({ checkpoint: "" })
  useEffect(() => {
    let live = true
    wait(true)
    fail("")
    say("")
    async function check() {
      try {
        const next = __PREVIEW__
          ? sample(query.checkpoint)
          : await request<Receipt>("audit", { Checkpoint: query.checkpoint })
        if (live) {
          set(next)
          open(false)
          enter("")
        }
      } catch (e) {
        if (live) {
          set(undefined)
          fail(e instanceof Error ? e.message : "Unable to verify audit history.")
        }
      } finally {
        if (live) wait(false)
      }
    }
    void check()
    return () => {
      live = false
    }
  }, [request, query])
  const blocked = busy || locked
  const entries = (receipt?.Events || []).map((event, i) => ({
    ...event,
    sequence: (receipt?.Total || receipt?.Events?.length || 0) - i,
  }))
  const head = receipt?.Head || ""
  return (
    <section className="grid min-w-0 gap-6" aria-labelledby="audit-title">
      <div className={between}>
        <div>
          <h1 id="audit-title">Audit integrity</h1>
          <p className={"mt-1 " + help}>
            Verify this organization’s Hub history and compare a saved checkpoint.
          </p>
        </div>
        <Button variant="outline" disabled={blocked} onClick={() => read({ checkpoint: "" })}>
          <RefreshCw />
          Verify again
        </Button>
      </div>
      {busy && !receipt && <p role="status">Verifying history…</p>}
      {problem && !compare && (
        <p role="alert" className="text-sm">
          {problem}
        </p>
      )}
      {receipt && (
        <>
          <div className="grid min-w-0 gap-4 rounded-lg border p-5">
            <div className={between}>
              <div className={line}>
                <ShieldCheck aria-hidden="true" className="size-5" />
                <h2>Hub event history</h2>
              </div>
              {receipt.Ready ? (
                <Tag v="success">Integrity verified</Tag>
              ) : (
                <Tag v="neutral">Awaiting first event</Tag>
              )}
            </div>
            <p className={help}>
              {receipt.Ready
                ? "Showing " + entries.length + " of " + receipt.Total + " events. "
                : "A checkpoint will be created on the next Hub event. "}
              The Hub keeps the latest {receipt.Limit} events. Runner activity is separate.
            </p>
            {head && (
              <>
                <div className="grid min-w-0 gap-2">
                  <h3 className="text-sm font-medium">Current checkpoint</h3>
                  <div className="flex min-w-0 items-center gap-2">
                    <code className="min-w-0 flex-1 select-all break-all rounded-md border bg-muted px-3 py-2 font-mono text-xs">
                      {head}
                    </code>
                    <Button
                      variant="outline"
                      size="icon"
                      aria-label="Copy checkpoint"
                      disabled={blocked}
                      onClick={async () => {
                        try {
                          await navigator.clipboard.writeText(head)
                          say("Checkpoint copied.")
                        } catch {
                          say("Select the checkpoint and copy it manually.")
                        }
                      }}
                    >
                      <Copy />
                    </Button>
                  </div>
                </div>
                <div className={between}>
                  <p className={help}>
                    Save a copy outside this Hub to help detect a restored or replaced history.
                  </p>
                  <Button
                    disabled={blocked}
                    onClick={() => {
                      fail("")
                      enter("")
                      open(true)
                    }}
                  >
                    Compare checkpoint
                  </Button>
                </div>
              </>
            )}
            {notice && <p role="status">{notice}</p>}
            {query.checkpoint && (
              <div role="status">
                {receipt.Comparison === "current" ? (
                  <Tag v="success">Matches current checkpoint</Tag>
                ) : receipt.Comparison === "earlier" ? (
                  <Tag v="success">Found in retained history</Tag>
                ) : (
                  <p className="text-sm">
                    No match in retained history. Check the organization, audit window and backup
                    before drawing conclusions.
                  </p>
                )}
              </div>
            )}
          </div>
          <div className="grid min-w-0 gap-3">
            <h2>Retained events</h2>
            <ListTable
              label="Hub events"
              scope="audit"
              rows={entries}
              rowKey={(e) => e.sequence}
              searchText={(e) => [e.sequence, e.Actor?.Name, e.Text, e.At].join(" ")}
              filters={[
                { label: "Actor", all: "All actors", value: (e) => e.Actor?.Name || "Unknown" },
                { label: "Method", all: "All methods", value: (e) => e.Actor?.Method || "Unknown" },
              ]}
              columns={[
                { title: "Event", cell: (e) => <span className={help}>#{e.sequence}</span> },
                { title: "Activity", cell: (e) => e.Text },
                {
                  title: "Initiated by",
                  cell: (e) => <span className="font-medium">{e.Actor?.Name || "Unknown"}</span>,
                },
                { title: "Method", cell: (e) => e.Actor?.Method || "Unknown" },
                { title: "Time", cell: (e) => fmt(e.At) },
              ]}
              empty="No recorded Hub events."
            />
          </div>
        </>
      )}
      {compare && (
        <Modal
          title="Compare checkpoint"
          desc="Enter a checkpoint previously saved for this organization. The comparison only covers the retained history."
          close={() => {
            if (!busy) {
              open(false)
              if (problem) read({ checkpoint: "" })
            }
          }}
        >
          <form
            className="grid min-w-0 gap-4"
            onSubmit={(e) => {
              e.preventDefault()
              if (!blocked && /^[a-f0-9]{64}$/.test(prior)) read({ checkpoint: prior })
            }}
          >
            <label className="grid gap-2 text-sm font-medium">
              Saved checkpoint
              <Input
                autoComplete="off"
                spellCheck={false}
                value={prior}
                onChange={(e) => enter(e.target.value.trim().toLowerCase())}
                placeholder="64 hexadecimal characters"
                maxLength={64}
                required
              />
            </label>
            {problem && <p role="alert">{problem}</p>}
            <div className={line}>
              <Button
                type="button"
                disabled={busy}
                variant="outline"
                onClick={() => {
                  open(false)
                  if (problem) read({ checkpoint: "" })
                }}
              >
                Cancel
              </Button>
              <Button disabled={blocked || !/^[a-f0-9]{64}$/.test(prior)}>Compare</Button>
            </div>
          </form>
        </Modal>
      )}
    </section>
  )
}
