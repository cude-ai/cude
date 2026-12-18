import { useState } from "react"
import { ArrowRight, Building2, ChevronsUpDown, Pencil, Plus } from "lucide-react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { ListTable } from "./list-table"
import { Modal, Tag, between, line, stack } from "./common"

export type Membership = { ID: string; Name: string; Role: string }
export type Organizations = { Current: string; Owner: boolean; Choices: Membership[] }
export type OrganizationAction = (
  op: "create" | "switch" | "rename",
  value: string,
) => Promise<void>

export function OrganizationSwitcher({
  directory,
  narrow,
  change,
}: {
  narrow: boolean
  directory: Organizations
  change: OrganizationAction
}) {
  const current = directory.Choices.find((x) => x.ID === directory.Current)
  const [panel, show] = useState<"list" | "create" | "rename">()
  const [name, setName] = useState("")
  const [busy, wait] = useState(false)
  const [error, fail] = useState("")
  if (!current) return null
  const multiple = directory.Choices.length > 1
  const enabled = multiple || directory.Owner
  const creating = panel === "create"
  const back = () => {
    show("list")
    fail("")
  }
  const close = () => {
    if (!busy) {
      show(undefined)
      fail("")
    }
  }
  const submit = async (op: "create" | "rename" | "switch", value: string) => {
    if (busy) return
    wait(true)
    fail("")
    try {
      await change(op, value)
      show(undefined)
    } catch (e) {
      fail(
        e instanceof Error && !["denied", "error", "offline"].includes(e.message)
          ? e.message
          : "Could not change organizations. Refresh and check your access.",
      )
    } finally {
      wait(false)
    }
  }
  const identity = (o: Membership) => (
    <span className="flex min-w-0 items-center gap-2.5 font-medium">
      <span
        className="grid size-8 shrink-0 place-items-center rounded-lg border bg-muted text-xs text-muted-foreground max-[360px]:hidden"
        aria-hidden="true"
      >
        {Array.from(o.Name)[0].toUpperCase()}
      </span>
      <span className="grid gap-1 wrap-anywhere">
        {o.Name}
        {narrow && <span className="text-xs font-normal text-muted-foreground">{o.Role}</span>}
      </span>
    </span>
  )
  const action = (o: Membership) =>
    o.ID === current.ID ? (
      <Tag v="success">Current</Tag>
    ) : (
      <Button
        type="button"
        size="sm"
        variant="outline"
        aria-label={"Switch to " + o.Name}
        disabled={busy}
        onClick={() => submit("switch", o.ID)}
      >
        Switch <ArrowRight />
      </Button>
    )
  return (
    <>
      <Button
        type="button"
        className="h-9 min-w-0 max-w-48 gap-1.5 px-1.5 text-sm font-medium sm:max-w-52"
        variant="ghost"
        aria-haspopup="dialog"
        aria-label={enabled ? "Switch organization, " + current.Name : current.Name}
        disabled={!enabled}
        onClick={back}
        title={current.Name}
      >
        <Building2 aria-hidden="true" className="hidden sm:block" />
        <span className="min-w-0 truncate">{current.Name}</span>
        {enabled && (
          <ChevronsUpDown aria-hidden="true" className="size-3.5 text-muted-foreground" />
        )}
      </Button>
      {panel && (
        <Modal
          wide={panel === "list"}
          close={close}
          icon={<Building2 className="size-5" />}
          title={
            panel === "list"
              ? "Organizations"
              : creating
                ? "New organization"
                : "Rename organization"
          }
          desc={
            panel === "list"
              ? "Each organization has its own projects, Runners, agents and integrations."
              : creating
                ? "Start with a separate workspace. Set up Runners, agents, integrations and access for this organization."
                : "The organization URL and existing connections will stay the same."
          }
        >
          <div className={stack}>
            {panel === "list" ? (
              <>
                <ListTable
                  label="Organizations"
                  rows={[current, ...directory.Choices.filter((o) => o.ID !== current.ID)]}
                  compact
                  rowKey={(o) => o.ID}
                  searchText={(o) => o.Name + " " + o.Role}
                  filters={[
                    { label: "Filter by membership role", all: "All roles", value: (o) => o.Role },
                  ]}
                  columns={
                    narrow
                      ? [
                          {
                            title: "Organization and role",
                            cell: (o) => (
                              <div className="flex items-center justify-between gap-2">
                                {identity(o)}
                                {action(o)}
                              </div>
                            ),
                          },
                        ]
                      : [
                          { title: "Organization", cell: identity },
                          { title: "Role", cell: (o) => o.Role },
                          { title: "Workspace", cell: action },
                        ]
                  }
                />
                {directory.Owner && (
                  <>
                    <div className={between}>
                      <Button
                        type="button"
                        variant="outline"
                        disabled={busy}
                        onClick={() => {
                          fail("")
                          setName(current.Name)
                          show("rename")
                        }}
                      >
                        <Pencil />
                        {narrow ? "Rename" : "Rename current"}
                      </Button>
                      <Button
                        type="button"
                        disabled={busy}
                        onClick={() => {
                          fail("")
                          setName("")
                          show("create")
                        }}
                      >
                        <Plus />
                        New organization
                      </Button>
                    </div>
                    <p className="text-xs text-muted-foreground">
                      Current organization ID <code className="break-all">{current.ID}</code>
                    </p>
                  </>
                )}
              </>
            ) : (
              <form
                className={stack}
                key={panel}
                onSubmit={(e) => {
                  e.preventDefault()
                  if (name.trim()) void submit(panel, name.trim())
                }}
              >
                <label className="grid gap-2 text-sm font-medium">
                  Organization name
                  <Input
                    autoFocus
                    autoComplete="off"
                    disabled={busy}
                    required
                    maxLength={80}
                    value={name}
                    onChange={(e) => {
                      setName(e.target.value)
                      fail("")
                    }}
                    placeholder="Enter a name"
                  />
                </label>
                {creating && (
                  <div className="grid gap-1.5 rounded-lg border bg-muted/40 p-4 text-sm">
                    <strong>You’ll be the first admin</strong>
                    <p className="text-muted-foreground">
                      Invite members in Settings after creating the organization. Existing members
                      won’t be added automatically.
                    </p>
                  </div>
                )}
                <div className={line + " justify-end"}>
                  <Button type="button" variant="outline" disabled={busy} onClick={back}>
                    Back
                  </Button>
                  <Button
                    type="submit"
                    disabled={busy || !name.trim() || (!creating && name.trim() === current.Name)}
                  >
                    {busy ? "Saving…" : creating ? "Create organization" : "Save name"}
                  </Button>
                </div>
              </form>
            )}
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
          </div>
        </Modal>
      )}
    </>
  )
}
