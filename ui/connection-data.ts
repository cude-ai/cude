export const products = {
  github: {
    title: "GitHub",
    group: "Owner",
    single: "repository",
    plural: "repositories",
    method: "GitHub App · OAuth",
    detail:
      "Authorize your installed GitHub App. Only repositories accessible to both the app and your account appear. Use read-only Metadata for discovery, Pull requests for merge checks and Contents for repository files.",
    setup:
      "Register a GitHub App with read-only Metadata. Add read-only Pull requests for merge checks and Contents for task source files. Add the user authorization callback, disable webhooks and install it on selected repositories. Use the app client ID and secret.",
    url: "https://github.com/settings/apps",
  },
  gitlab: {
    title: "GitLab",
    group: "Group",
    single: "project",
    plural: "projects",
    method: "OAuth with PKCE",
    detail:
      "Sign in on GitLab.com. The read_api scope gives read-only access to the API. Select member projects by group or subgroup after sign-in.",
    setup:
      "Register a non-confidential application on GitLab.com. Enable read_api and use the application ID as the client ID.",
    url: "https://gitlab.com/-/user_settings/applications",
  },
  azure: {
    title: "Azure DevOps",
    group: "Organization",
    single: "project",
    plural: "projects",
    method: "Microsoft Entra ID",
    detail:
      "Choose a work account in your Entra tenant. The app requests its configured Azure DevOps delegated permissions and offline access. Only the project list is read.",
    setup:
      "Register an Entra web application. Use a dedicated identity with project read access. Configure Azure DevOps delegated permissions, a secret and the tenant ID.",
    url: "https://entra.microsoft.com/",
  },
  cloudflare: {
    title: "Cloudflare",
    group: "Account",
    single: "zone",
    plural: "zones",
    method: "OAuth client",
    detail:
      "Review the requested permissions on Cloudflare. cude lists zones by account. Agents receive zone names and account metadata. DNS changes and deployments are unavailable.",
    setup:
      "Create a server-side OAuth client with client_secret_post. Select Zone Read and set SCOPES to the matching scope ID from Cloudflare’s OAuth scope list.",
    url: "https://dash.cloudflare.com/",
  },
  figma: {
    title: "Figma",
    group: "Folder",
    single: "file",
    plural: "files",
    method: "OAuth with PKCE",
    detail:
      "Sign in to Figma, then paste a file link. Agents can see the file and folder names you share. Layers, comments and images stay in Figma.",
    setup:
      "Register a Figma OAuth app. Add the callback URL below and enable file_metadata:read. Use the app client ID and secret.",
    url: "https://www.figma.com/developers/apps",
  },
  infisical: {
    title: "Infisical",
    group: "Organization",
    single: "project",
    plural: "projects",
    method: "Universal Auth",
    detail:
      "The hub authenticates a machine identity with Universal Auth. It lists project metadata in the configured region. Secret values are never requested.",
    setup:
      "Enable Universal Auth on a machine identity, assign it to the relevant projects and configure its client ID, secret and region on the hub.",
    url: "https://infisical.com/docs/documentation/platform/identities/universal-auth",
  },
} as const
export type Provider = keyof typeof products
export type Resource = { ID: string; Name: string; Group: string }
export type Connection = {
  Provider: Provider
  Callback: string
  Scope: string
  Connected: boolean
  Stale: boolean
  Org: string
  Resources: Resource[] | null
  Selected: string[] | null
  Checked: string
  Missing: string[]
  Partial: boolean
}
export type Data = { Providers: Connection[]; Version: number; URL?: string }
export type Update = {
  Op: "connect" | "disconnect" | "refresh" | "grant" | "addFile" | "removeFile"
  FileKey?: string
  ResourceID?: string
  Provider: Provider
  Version: number
  Selected?: string[]
  Org?: string
}
export const selectedRows = (x: Connection) =>
  (x.Resources || []).filter((r) => x.Selected?.includes(r.ID))
export const usable = (x: Connection) => x.Connected && !x.Stale && !!x.Selected?.length
export const resourcesFor = (data: Data | null) =>
  data?.Providers.filter(usable).flatMap((x) =>
    selectedRows(x).map((row) => ({
      key: x.Provider + ":" + row.ID,
      product: products[x.Provider].title,
      provider: x.Provider,
      label: row.Group + "/" + row.Name,
    })),
  )
export type SharedResource = NonNullable<ReturnType<typeof resourcesFor>>[number]
export function demoConnections(empty = false, stale = false): Data {
  const fixtures = {
    github: ["northwind/catalog-api", "northwind/storefront", "northwind/design-system", "studio/docs"],
    gitlab: ["northwind/infra/edge", "northwind/infra/networks", "northwind/mobile"],
    azure: ["northwind/Commerce", "northwind/Analytics"],
    cloudflare: ["Northwind/shop.example", "Northwind/api.example", "Studio/studio.example"],
    figma: [] as string[],
    infisical: ["Northwind/Commerce", "Northwind/Platform"],
  }
  const Providers = (Object.keys(products) as Provider[]).map((Provider) => {
    const Connected = !empty && ["github", "gitlab", "cloudflare"].includes(Provider)
    const Resources = fixtures[Provider].map((slug, i) => ({
      ID: String(i + 1),
      Name: slug.slice(slug.lastIndexOf("/") + 1),
      Group: slug.slice(0, slug.lastIndexOf("/")),
    }))
    return {
      Provider,
      Resources,
      Connected,
      Missing: [],
      Org: "",
      Callback: Provider === "infisical" ? "" : "https://demo.example/oauth/" + Provider + "/callback",
      Scope: {
        github: "offline_access",
        gitlab: "read_api",
        azure: "Azure DevOps · .default, offline_access",
        cloudflare: "Zone Read",
        infisical: "Machine identity",
        figma: "file_metadata:read",
      }[Provider],
      Selected: Connected ? (Provider === "github" ? ["1", "2"] : ["1"]) : [],
      Stale: Connected && stale,
      Checked: "2026-12-16T09:10:00Z",
      Partial: false,
    }
  })
  return {
    Version: 1,
    Providers,
  }
}
// Drop node IDs, link parameters and the original URL before calling the hub.
export function figmaFileKey(value: string) {
  try {
    const url = new URL(value.trim())
    if (
      url.protocol !== "https:" ||
      !["www.figma.com", "figma.com"].includes(url.hostname) ||
      url.username ||
      url.password ||
      url.port
    )
      return ""
    return (
      /^\/(?:design|file|board|proto|slides|make|buzz|site)\/([a-zA-Z0-9_-]{1,128})(?:\/|$)/.exec(
        url.pathname,
      )?.[1] || ""
    )
  } catch {
    return ""
  }
}

export function simulateConnection(data: Data, q: Update): Data {
  const next = structuredClone(data)
  const x = next.Providers.find((v) => v.Provider === q.Provider)!
  next.Version++
  if (q.Op === "addFile" && q.FileKey) {
    const id = "sample-" + q.FileKey
    if (x.Resources?.some((row) => row.ID === id))
      throw new Error("This file is already listed. Select it below.")
    const first = q.FileKey === "SampleCheckout01"
    const file = {
      ID: id,
      Group: first ? "Storefront" : "Design system",
      Name: first ? "Mobile checkout" : "Component library",
    }
    x.Resources = [file, ...(x.Resources || [])]
  }
  if (q.Op === "removeFile") {
    x.Resources = (x.Resources || []).filter((r) => r.ID !== q.ResourceID)
    x.Selected = (x.Selected || []).filter((id) => id !== q.ResourceID)
    return next
  }
  if (q.Op === "grant") {
    x.Selected = q.Selected || []
  }
  if (q.Op === "disconnect" || q.Op === "connect") {
    x.Connected = q.Op === "connect"
    x.Selected = []
    x.Org = q.Org || ""
    if (x.Provider === "figma") x.Resources = []
    if (x.Provider === "azure") x.Resources?.forEach((r) => (r.Group = x.Org))
  }
  x.Stale = false
  x.Checked = new Date().toISOString()
  return next
}
