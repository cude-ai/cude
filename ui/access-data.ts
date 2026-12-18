export type Panel = "sso" | "users" | "invitations" | "mcp" | "audit" | "operations"
export const pages = [
  { id: "sso", label: "Single Sign On" },
  { id: "users", label: "Users" },
  { id: "invitations", label: "Invitations" },
  { id: "mcp", label: "MCP" },
  { id: "audit", label: "Audit integrity" },
  { id: "operations", label: "Operations" },
] as const
export type Role = "Admin" | "Member"
export type Actor = {
  ID: string
  Name: string
  Email: string
  Role: Role
  Method: "Local" | "OIDC"
}
export type SystemActor = { ID: "system"; Name: "System"; Email: ""; Role: ""; Method: "System" }
export type Entry = { At: string; Text: string; ProjectID?: string; Actor?: Actor | SystemActor }
export type User = Actor & { LastLogin: string; Disabled: boolean }
export type Invite = {
  ID: string
  Email: string
  Role: Role
  Status: "Pending" | "Accepted" | "Revoked" | "Expired"
  Expires: string
  Created: string
}
export type Access = {
  Version: number
  Enabled: boolean
  Issuer?: string
  ClientID?: string
  Callback?: string
  LoginURL: string
  HasSecret?: boolean
  Users?: User[]
  Invitations?: Invite[]
}
export type ChangeAccess = {
  Op: "list" | "save" | "invite" | "revoke" | "renew" | "disable" | "enable" | "role" | "signOutAll"
  Panel: Panel
  Version?: number
  ID?: string
  Email?: string
  Role?: Role
  Issuer?: string
  ClientID?: string
  Secret?: string
  Enabled?: boolean
}
export type UpdateAccess = (req: ChangeAccess) => Promise<Access>
export const sampleAdmin: Actor = {
  ID: "a",
  Name: "Maya Chen",
  Email: "maya@northwind.example",
  Role: "Admin",
  Method: "OIDC",
}
export const sampleMember: Actor = {
  ID: "b",
  Name: "Theo Martin",
  Email: "theo@northwind.example",
  Role: "Member",
  Method: "OIDC",
}
const hours = (n: number) => new Date(Date.now() + n * 3600000).toISOString()
export function sampleAccess(empty = false): Access {
  return {
    Version: 1,
    Enabled: !empty,
    Issuer: empty ? "" : "https://id.northwind.example",
    ClientID: empty ? "" : "cude-workspace",
    Callback: "https://app.cude.example/auth/oidc/callback",
    LoginURL: "https://app.cude.example/auth/oidc/login",
    HasSecret: !empty,
    Users: empty
      ? []
      : [
          { ...sampleAdmin, LastLogin: hours(-1), Disabled: false },
          { ...sampleMember, LastLogin: hours(-3), Disabled: false },
          {
            ...sampleMember,
            ID: "c",
            Name: "Sam Rivera",
            Email: "sam@northwind.example",
            LastLogin: hours(-28),
            Disabled: false,
          },
          {
            ...sampleMember,
            ID: "d",
            Name: "Liv Bauer",
            Email: "liv@northwind.example",
            LastLogin: hours(-215),
            Disabled: true,
          },
        ],
    Invitations: empty
      ? []
      : [
          {
            ID: "1",
            Email: "alex@northwind.example",
            Role: "Member",
            Status: "Pending",
            Created: hours(-5),
            Expires: hours(163),
          },
          {
            ID: "2",
            Email: "nina@northwind.example",
            Role: "Admin",
            Status: "Pending",
            Created: hours(-49),
            Expires: hours(119),
          },
          {
            ID: "3",
            Email: sampleMember.Email,
            Role: "Member",
            Status: "Accepted",
            Created: hours(-78),
            Expires: hours(90),
          },
          {
            ID: "4",
            Email: "max@northwind.example",
            Role: "Member",
            Status: "Expired",
            Created: hours(-202),
            Expires: hours(-34),
          },
        ],
  }
}
export function changeAccess(prev: Access, q: ChangeAccess): Access {
  const d = structuredClone(prev)
  if (q.Op === "list") return d
  if (d.Version !== q.Version)
    throw Error("Access settings changed. Refresh this page before trying again.")
  d.Version++
  if (q.Op === "save") {
    if (!q.Issuer?.startsWith("https://") || !q.ClientID?.trim())
      throw Error("Enter an HTTPS issuer URL and client ID.")
    if (!q.Secret && (!d.HasSecret || d.ClientID !== q.ClientID || d.Issuer !== q.Issuer))
      throw Error("Enter a new client secret for these credentials.")
    if (d.Users?.length && q.Issuer !== d.Issuer)
      throw Error("This issuer is linked to existing users.")
    d.Issuer = q.Issuer
    d.ClientID = q.ClientID
    d.Enabled = !!q.Enabled
    d.HasSecret = true
  } else if (q.Op === "invite") {
    const Email = q.Email!.trim().toLowerCase()
    if (
      d.Users?.some((u) => u.Email === Email) ||
      d.Invitations?.some((i) => i.Status === "Pending" && i.Email === Email)
    )
      throw Error("A user or pending invitation already exists for this address.")
    d.Invitations!.unshift({
      Email,
      Role: q.Role!,
      ID: "inv-" + d.Version,
      Status: "Pending",
      Created: hours(0),
      Expires: hours(168),
    })
  } else if (q.Op === "renew" || q.Op === "revoke") {
    const v = d.Invitations!.find((i) => i.ID === q.ID)!
    if (q.Op === "renew") {
      v.Status = "Pending"
      v.Expires = hours(168)
    } else v.Status = "Revoked"
  } else {
    const user = d.Users!.find((u) => u.ID === q.ID)!
    if (q.Op === "role") user.Role = q.Role!
    else if (q.Op !== "signOutAll") user.Disabled = q.Op === "disable"
  }
  return d
}
