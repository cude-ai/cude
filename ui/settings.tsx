import { organizationPath } from "./route-params"
import { Operations } from "./operations"
import { AuditIntegrity } from "./audit-integrity"
import { MCPAccess, type MCPProps } from "./mcp-access"
import { useState, useEffect, type ReactNode } from "react"
import {
  Check,
  Copy,
  KeyRound,
  UserPlus,
  Link2,
  ArrowRight,
  ShieldCheck,
  RefreshCw,
  LogOut,
  LoaderCircle,
} from "lucide-react"
import { Button } from "./components/ui/button"
import { CudeLogo } from "./cude-logo"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import { Checkbox } from "./components/ui/checkbox"
import { FeatureLayout, SectionNavigation } from "./feature-layout"
import { ListTable } from "./list-table"
import { Modal, Tag, line, between, fmt } from "./common"
import {
  pages,
  type Access,
  type Actor,
  type Panel,
  type UpdateAccess,
  type User,
  type Invite,
  type ChangeAccess,
  type Role,
} from "./access-data"

export function SignIn({
  dark,
  result,
  onPreview,
}: {
  dark: boolean
  result: string | null
  onPreview: () => void
}) {
  const [enabled, set] = useState<boolean | undefined>(__PREVIEW__ ? true : undefined)
  const [failed, fail] = useState(false)
  useEffect(() => {
    if (__PREVIEW__) return
    const controller = new AbortController()
    fetch(organizationPath + "/auth/status", { signal: controller.signal })
      .then((r) => r.json())
      .then((data) => set(data.Enabled === true))
      .catch(() => {
        if (!controller.signal.aborted) fail(true)
      })
    return () => controller.abort()
  }, [])
  return (
    <main className="grid min-h-dvh place-items-center px-5 py-12">
      <section className="grid w-full max-w-sm gap-6">
        <CudeLogo dark={dark} className="w-36" />
        <div className="grid gap-2">
          <h1>Sign in to cude</h1>
          <p className="text-sm">
            {enabled
              ? "Use the account your organization invited."
              : enabled === false
                ? "Open the private dashboard link from your hub terminal."
                : "Checking sign-in options…"}
          </p>
        </div>
        {result === "failed" && (
          <p role="alert" className="text-sm">
            <Tag v="destructive">Sign-in failed</Tag> Check your invitation and verified email, then
            try again.
          </p>
        )}
        {(failed || result === "unavailable") && (
          <p role="alert">
            The sign-in service is unavailable. Try again or contact your administrator.
          </p>
        )}
        {enabled && (
          <Button
            className="min-h-11"
            onClick={() =>
              __PREVIEW__ ? onPreview() : location.assign(organizationPath + "/auth/oidc/login")
            }
          >
            <KeyRound />
            Continue with SSO
            <ArrowRight className="ml-auto" />
          </Button>
        )}
        {((!enabled && enabled !== undefined) || failed) && (
          <Button variant="outline" onClick={() => location.reload()}>
            <RefreshCw />
            Try again
          </Button>
        )}
        {__PREVIEW__ && <p className="text-xs">DR-24 v1.0 / {innerWidth}px / Offline preview</p>}
      </section>
    </main>
  )
}
export function Account({ person, logout }: { person: Actor; logout: () => Promise<void> }) {
  const [open, show] = useState(false),
    [error, fail] = useState(false),
    [waiting, wait] = useState(false)
  const initials = person.Name.trim()
    .split(/\s+/)
    .slice(0, 2)
    .map((word) => Array.from(word)[0])
    .join("")
    .toUpperCase()
  return (
    <>
      <Button
        size="icon"
        variant="ghost"
        className="rounded-full bg-muted text-xs font-semibold"
        aria-label={initials + " · Account for " + person.Name}
        title={person.Name}
        onClick={() => show(true)}
      >
        {initials}
      </Button>
      {open && (
        <Modal
          title="Your account"
          desc={
            person.Method === "Local"
              ? "Signed in with the private dashboard link."
              : "Signed in with Single Sign On."
          }
          close={() => show(false)}
        >
          <div className="grid gap-1 [overflow-wrap:anywhere]">
            <strong>{person.Name}</strong>
            {person.Email && <p>{person.Email}</p>}
            <div>
              <Tag v="neutral">{person.Method === "Local" ? "Hub owner" : person.Role}</Tag>
            </div>
          </div>
          {error && <p role="alert">Could not confirm sign-out. Try again.</p>}
          <div className="flex justify-end">
            <Button
              variant="outline"
              disabled={waiting}
              onClick={async () => {
                wait(true)
                try {
                  await logout()
                } catch {
                  fail(true)
                  wait(false)
                }
              }}
            >
              <LogOut />
              Sign out
            </Button>
          </div>
        </Modal>
      )}
    </>
  )
}
function CopyValue({
  value,
  label,
  iconOnly = false,
}: {
  value: string
  label: string
  iconOnly?: boolean
}) {
  const [copied, set] = useState(false),
    [manual, show] = useState(false)
  useEffect(() => {
    if (copied) {
      const id = setTimeout(() => set(false), 2300)
      return () => clearTimeout(id)
    }
  }, [copied])
  return (
    <>
      <Button
        variant="outline"
        type="button"
        className={iconOnly ? "px-3" : ""}
        aria-label={copied ? "Copied" : label}
        title={label}
        onClick={async () => {
          try {
            await navigator.clipboard.writeText(value)
            set(true)
          } catch {
            show(true)
          }
        }}
      >
        {copied ? <Check /> : iconOnly ? <Copy /> : <Link2 />}
        {!iconOnly && (copied ? "Copied" : label)}
      </Button>
      {manual && (
        <Modal
          title={label}
          desc="Select the address and copy it manually."
          close={() => show(false)}
        >
          <Input readOnly value={value} aria-label="Address" onFocus={(e) => e.target.select()} />
        </Modal>
      )}
    </>
  )
}
const field = "grid min-w-0 content-start gap-2 text-sm font-medium"
const help = "text-sm font-normal text-muted-foreground"
const title = (name: string, description: string, action?: ReactNode) => (
  <div className={between}>
    <div className="grid gap-1">
      <h1>{name}</h1>
      <p className={help}>{description}</p>
    </div>
    {action}
  </div>
)
type Save = (change: Omit<ChangeAccess, "Panel">, notice: string) => Promise<boolean>
type Props = {
  data: Access
  locked: boolean
  busy: boolean
  save: Save
  person: Actor
  error: string
}
function Provider({ data, locked, save, busy, person }: Props) {
  const [issuer, setIssuer] = useState(data.Issuer || ""),
    [client, setClient] = useState(data.ClientID || ""),
    [secret, setSecret] = useState(""),
    [enabled, enable] = useState(data.Enabled)
  const needsSecret = !data.HasSecret || issuer !== data.Issuer || client !== data.ClientID
  const dirty = needsSecret || !!secret || enabled !== data.Enabled
  return (
    <>
      {title(
        "Single Sign On",
        "Connect your organization’s identity provider with OpenID Connect.",
        <Tag v={data.Enabled ? "success" : "neutral"}>{data.Enabled ? "Enabled" : "Disabled"}</Tag>,
      )}
      <form
        className="min-w-0 rounded-lg border"
        onSubmit={async (e) => {
          e.preventDefault()
          if (
            !locked &&
            dirty &&
            (await save(
              {
                Op: "save",
                Issuer: issuer.trim(),
                ClientID: client.trim(),
                Secret: secret,
                Enabled: enabled,
              },
              enabled ? "Single Sign On settings saved." : "Settings saved. SSO is disabled.",
            ))
          )
            setSecret("")
        }}
      >
        <fieldset disabled={locked} className="grid min-w-0 gap-5 p-4 @lg:p-6">
          <div className="flex items-center gap-2">
            <KeyRound className="size-4 text-muted-foreground" />
            <h2>Identity provider</h2>
          </div>
          <label className={field}>
            Issuer URL
            <Input
              required
              type="url"
              pattern="https://.*"
              title="Enter an HTTPS issuer URL."
              placeholder="https://id.example.com/realms/team"
              autoComplete="off"
              maxLength={2048}
              value={issuer}
              onChange={(e) => setIssuer(e.target.value)}
            />
            <span className={help}>
              Cude discovers the sign-in and token endpoints from this URL.
            </span>
          </label>
          <div className="grid min-w-0 gap-5 @2xl:grid-cols-2">
            <label className={field}>
              Client ID
              <Input
                required
                autoComplete="off"
                value={client}
                maxLength={512}
                placeholder="Application client ID"
                onChange={(e) => setClient(e.target.value)}
              />
            </label>
            <label className={field}>
              Client secret
              <Input
                type="password"
                autoComplete="new-password"
                value={secret}
                required={needsSecret}
                maxLength={4096}
                placeholder={needsSecret ? "Enter client secret" : "Saved • Leave blank to keep"}
                onChange={(e) => setSecret(e.target.value)}
              />
            </label>
          </div>
          <div className="grid min-w-0 gap-2">
            <label htmlFor="oidc-callback" className="text-sm font-medium">
              Redirect URI
            </label>
            <div className="flex min-w-0 items-center gap-2">
              <output
                id="oidc-callback"
                className="min-w-0 flex-1 select-all rounded-md border bg-muted/50 px-3 py-2 font-mono text-xs leading-5 [overflow-wrap:anywhere]"
              >
                {data.Callback}
              </output>
              <CopyValue value={data.Callback!} label="Copy redirect URI" iconOnly />
            </div>
            <p className={help}>
              Register this exact address in your provider’s application settings.
            </p>
          </div>
        </fieldset>
        <div className="flex items-start gap-3 border-t p-4 @lg:px-6 @lg:py-5">
          <Checkbox
            disabled={locked}
            checked={enabled}
            onCheckedChange={(v) => enable(v === true)}
            className="mt-0.5"
            id="enable-sso"
          />
          <label htmlFor="enable-sso" className="grid min-w-0 gap-1 text-sm font-medium">
            Enable Single Sign On
            <span className={help}>Only invited users with a verified email can join.</span>
            {dirty && data.Enabled && (
              <span className={help}>
                Saving changes ends all SSO sessions
                {person.Method === "OIDC" ? ", including yours" : ""}.
              </span>
            )}
          </label>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-b-lg border-t bg-muted/30 px-4 py-3 @lg:px-6">
          <span className="flex items-center gap-2 text-xs text-muted-foreground">
            <ShieldCheck className="size-4" />
            Client secrets are encrypted on the hub.
          </span>
          <Button disabled={locked || !dirty} type="submit">
            {busy && <LoaderCircle className="motion-safe:animate-spin" />}Save changes
          </Button>
        </div>
      </form>
    </>
  )
}
function Roles({ role, set }: { role: Role; set: (r: Role) => void }) {
  return (
    <label className={field}>
      Role
      <NativeSelect value={role} onChange={(e) => set(e.target.value as Role)}>
        <option>Member</option>
        <option>Admin</option>
      </NativeSelect>
      <span className={help}>
        Both roles can run projects and manage development resources. Admins also manage sign-in,
        users and invitations.
      </span>
    </label>
  )
}
function Users({ data, locked, save, error, person }: Props) {
  const [ending, endSessions] = useState(false)
  const [target, select] = useState<User>(),
    [role, setRole] = useState<Role>("Member")
  const status = (u: User) => (u.Disabled ? "Suspended" : "Active")
  return (
    <>
      {title("Users", "Manage access for people who have signed in with SSO.")}
      <ListTable
        label="Users"
        scope="users"
        rows={data.Users || []}
        rowKey={(u) => u.ID}
        searchText={(u) => u.Name + " " + u.Email}
        filters={[
          { label: "Filter users by role", all: "All roles", value: (u) => u.Role },
          { label: "Filter users by status", all: "All statuses", value: status },
        ]}
        columns={[
          {
            title: "User",
            cell: (u) => (
              <div className="grid gap-0.5 [overflow-wrap:anywhere]">
                <strong>
                  {u.Name}
                  {u.ID === person.ID ? " (you)" : ""}
                </strong>
                <p className="text-xs">{u.Email}</p>
              </div>
            ),
          },
          { title: "Role", cell: (u) => u.Role },
          {
            title: "Status",
            cell: (u) => <Tag v={u.Disabled ? "warning" : "success"}>{status(u)}</Tag>,
          },
          { title: "Last sign-in", cell: (u) => fmt(u.LastLogin) },
          {
            title: "Access",
            cell: (u) =>
              u.ID === person.ID ? (
                <span className={help}>Current user</span>
              ) : (
                <Button
                  disabled={locked}
                  size="sm"
                  variant="outline"
                  aria-label={"Manage " + u.Name}
                  onClick={() => {
                    endSessions(false)
                    select(u)
                    setRole(u.Role)
                  }}
                >
                  Manage
                </Button>
              ),
          },
        ]}
        empty="Accepted invitations will appear here after the first sign-in."
      />
      {target && (
        <Modal
          title={ending ? "Revoke all access sessions?" : "Manage access"}
          desc={target.Name + " (" + target.Email + ")"}
          close={() => select(undefined)}
        >
          {ending ? (
            <div className="grid gap-4">
              <p className="text-sm">
                This signs the user out of this organization on every device and revokes their MCP
                tokens. Pending commands will be dropped. Active scheduled results will no longer be
                accepted. The user can sign in again.
              </p>
              {error && <p role="alert">{error}</p>}
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" disabled={locked} onClick={() => endSessions(false)}>
                  Back
                </Button>
                <Button
                  variant="destructive"
                  disabled={locked}
                  onClick={async () => {
                    if (
                      await save(
                        { Op: "signOutAll", ID: target.ID },
                        "Sessions and MCP tokens revoked.",
                      )
                    )
                      select(undefined)
                  }}
                >
                  Revoke sessions and tokens
                </Button>
              </div>
            </div>
          ) : (
            <>
              <Roles role={role} set={setRole} />
              <p className={help}>
                {target.Disabled
                  ? "Restoring access lets this user sign in again."
                  : "Suspending this user or changing their role ends their sessions and revokes their MCP tokens."}
              </p>
              {error && <p role="alert">{error}</p>}
              <div className="flex flex-wrap justify-between gap-2">
                <Button
                  disabled={locked}
                  variant={target.Disabled ? "outline" : "destructive"}
                  onClick={async () => {
                    if (
                      await save(
                        { Op: target.Disabled ? "enable" : "disable", ID: target.ID },
                        target.Disabled ? "Access restored." : "Access suspended.",
                      )
                    )
                      select(undefined)
                  }}
                >
                  {target.Disabled ? "Restore access" : "Suspend user"}
                </Button>
                <Button
                  disabled={locked || target.Role === role}
                  onClick={async () => {
                    if (await save({ Op: "role", ID: target.ID, Role: role }, "Role updated."))
                      select(undefined)
                  }}
                >
                  Save role
                </Button>
              </div>
              {!target.Disabled && (
                <Button disabled={locked} variant="outline" onClick={() => endSessions(true)}>
                  Sign out on all devices
                </Button>
              )}
            </>
          )}
        </Modal>
      )}
    </>
  )
}
function Invitations({ data, locked, save, error }: Props) {
  const [open, show] = useState(false),
    [email, setEmail] = useState(""),
    [role, setRole] = useState<Role>("Member"),
    [target, select] = useState<Invite>()
  return (
    <>
      {title(
        "Invitations",
        "Invite people by verified email. Invitations expire after seven days.",
        <Button
          disabled={locked}
          onClick={() => {
            setEmail("")
            setRole("Member")
            show(true)
          }}
        >
          <UserPlus />
          Invite user
        </Button>,
      )}
      <div className={between + " rounded-lg border p-4"}>
        <div className="grid min-w-0 gap-1">
          <strong className="text-sm">SSO sign-in link</strong>
          <p className={help}>
            {data.Enabled
              ? "Share this link after creating an invitation. Cude does not send email."
              : "Enable Single Sign On before sharing the link."}
          </p>
        </div>
        {data.Enabled && <CopyValue value={data.LoginURL} label="Copy link" />}
      </div>
      <ListTable
        label="Invitations"
        scope="invitations"
        rows={data.Invitations || []}
        rowKey={(i) => i.ID}
        searchText={(i) => i.Email}
        filters={[
          { label: "Filter invitations by role", all: "All roles", value: (i) => i.Role },
          { label: "Filter invitations by status", all: "All statuses", value: (i) => i.Status },
        ]}
        columns={[
          {
            title: "Email",
            cell: (i) => <span className="font-medium [overflow-wrap:anywhere]">{i.Email}</span>,
          },
          { title: "Role", cell: (i) => i.Role },
          {
            title: "Status",
            cell: (i) => (
              <Tag
                v={
                  i.Status === "Accepted"
                    ? "success"
                    : i.Status === "Pending"
                      ? "info"
                      : i.Status === "Expired"
                        ? "warning"
                        : "neutral"
                }
              >
                {i.Status}
              </Tag>
            ),
          },
          {
            title: "Expires",
            cell: (i) => (i.Status === "Accepted" || i.Status === "Revoked" ? "—" : fmt(i.Expires)),
          },
          {
            title: "Actions",
            cell: (i) =>
              i.Status === "Pending" ? (
                <Button
                  disabled={locked}
                  variant="outline"
                  size="sm"
                  onClick={() => select(i)}
                  aria-label={"Revoke " + i.Email}
                >
                  Revoke
                </Button>
              ) : i.Status === "Expired" ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={locked}
                  onClick={() =>
                    save({ Op: "renew", ID: i.ID }, "Invitation renewed for seven days.")
                  }
                >
                  Renew
                </Button>
              ) : (
                <span className="text-muted-foreground">—</span>
              ),
          },
        ]}
        empty="No invitations yet. Choose Invite user to add someone."
      />
      {open && (
        <Modal
          title="Invite user"
          desc="The invitation applies to the first SSO sign-in with this verified email address."
          close={() => show(false)}
        >
          <form
            className="grid min-w-0 gap-5"
            onSubmit={async (e) => {
              e.preventDefault()
              if (
                await save(
                  { Op: "invite", Email: email, Role: role },
                  data.Enabled
                    ? "Invitation created. Copy the sign-in link to share it."
                    : "Invitation created. Enable SSO before sharing the sign-in link.",
                )
              )
                show(false)
            }}
          >
            <label className={field}>
              Email address
              <Input
                type="email"
                autoComplete="off"
                maxLength={254}
                required
                placeholder="name@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </label>
            <Roles role={role} set={setRole} />
            {error && <p role="alert">{error}</p>}
            <div className="flex flex-wrap justify-end gap-2">
              <Button type="button" variant="outline" onClick={() => show(false)}>
                Cancel
              </Button>
              <Button disabled={locked} type="submit">
                Create invitation
              </Button>
            </div>
          </form>
        </Modal>
      )}
      {target && (
        <Modal
          title="Revoke invitation?"
          desc={target.Email + " will no longer be able to join using this invitation."}
          close={() => select(undefined)}
        >
          {error && <p role="alert">{error}</p>}
          <div className={line + " justify-end"}>
            <Button variant="outline" onClick={() => select(undefined)}>
              Keep invitation
            </Button>
            <Button
              disabled={locked}
              variant="destructive"
              onClick={async () => {
                if (await save({ Op: "revoke", ID: target.ID }, "Invitation revoked."))
                  select(undefined)
              }}
            >
              Revoke invitation
            </Button>
          </div>
        </Modal>
      )}
    </>
  )
}
function SettingsPage({
  panel,
  person,
  update,
  locked,
}: {
  panel: Panel
  person: Actor
  update: UpdateAccess
  locked: boolean
}) {
  const [data, set] = useState<Access>(),
    [error, fail] = useState(""),
    [notice, report] = useState(""),
    [busy, wait] = useState(false),
    [attempt, refresh] = useState(0)
  useEffect(() => {
    let current = true
    fail("")
    report("")
    set(undefined)
    update({ Op: "list", Panel: panel })
      .then((d) => {
        if (current) set(d)
      })
      .catch(() => {
        if (current) fail("Could not load access settings.")
      })
    return () => {
      current = false
    }
  }, [panel, attempt])
  const save: Save = async (change, message) => {
    if (!data || locked || busy) return false
    fail("")
    report("")
    wait(true)
    try {
      const next = await update({ ...change, Version: data.Version, Panel: panel })
      set(next)
      report(message)
      return true
    } catch (e) {
      fail((e as Error).message)
      return false
    } finally {
      wait(false)
    }
  }
  const Page = panel === "sso" ? Provider : panel === "users" ? Users : Invitations
  return (
    <>
      {error && (
        <div role="alert" className={between}>
          <p className="text-sm">
            <Tag v="destructive">Error</Tag> {error}
          </p>
          <Button variant="outline" onClick={() => refresh((v) => v + 1)}>
            <RefreshCw />
            Refresh
          </Button>
        </div>
      )}
      {notice && (
        <div role="status">
          <Tag v="success">{notice}</Tag>
        </div>
      )}
      {data ? (
        <Page {...{ data, busy, person, save, error }} locked={busy || locked} />
      ) : !error ? (
        <div role="status" className="grid gap-4">
          Loading settings
          <div className="h-48 rounded-lg bg-muted" />
        </div>
      ) : null}
    </>
  )
}
export function Settings({
  request,
  state,
  panel,
  select,
  person,
  update,
  locked,
}: {
  panel: Panel
  request: MCPProps["request"]
  state: MCPProps["state"]
  select: (p: Panel) => void
  person: Actor
  update: UpdateAccess
  locked: boolean
}) {
  return (
    <FeatureLayout
      id="settings-content"
      label="Settings pages"
      navigation={
        <SectionNavigation<Panel>
          label="Settings pages"
          controls="settings-content"
          items={person.Role === "Admin" ? pages : pages.filter((p) => p.id === "mcp")}
          current={panel}
          select={select}
        />
      }
    >
      {panel === "operations" && person.Role === "Admin" ? (
        <Operations request={request} locked={locked} />
      ) : panel === "audit" && person.Role === "Admin" ? (
        <AuditIntegrity request={request} locked={locked} />
      ) : panel === "mcp" ? (
        <MCPAccess key={person.ID + person.Role} {...{ request, state, person, locked }} />
      ) : person.Role !== "Admin" ? (
        <div className="grid gap-2">
          <h1>Settings</h1>
          <p role="alert">Only administrators can manage organization access.</p>
        </div>
      ) : (
        <SettingsPage key={panel} {...{ panel, person, update, locked }} />
      )}
    </FeatureLayout>
  )
}
