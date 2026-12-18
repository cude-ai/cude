// The path fixes the organization for the lifetime of this document.
export const organizationPath = __PREVIEW__
  ? ""
  : location.pathname.match(/^\/o\/[a-f0-9]{24}(?=\/)/)?.[0] || ""
// A file preview can change its fragment without changing the local document path.
const offlineFile = __PREVIEW__ && ["file:", "blob:"].includes(location.protocol)
export function routeParams() {
  if (offlineFile) {
    const fragment = new URLSearchParams(location.hash.slice(1))
    if (fragment.has("page")) return fragment
  }
  return new URLSearchParams(location.search)
}
export function writeRouteParams(params: URLSearchParams, replace = false) {
  if (offlineFile) {
    const hash = "#" + params.toString()
    if (replace) location.replace(hash)
    else location.hash = hash
    return
  }
  const url = new URL(location.href)
  url.search = params.toString()
  history[replace ? "replaceState" : "pushState"](null, "", url)
}
export function projectItemHref(project: string, item: "task" | "feature", id: string) {
  const params = new URLSearchParams({ page: "tasks", project, [item]: id })
  if (item === "feature") params.set("panel", "features")
  const mode = routeParams().get("mode")
  if (mode) params.set("mode", mode)
  return (offlineFile ? "#" : "?") + params.toString()
}
export function integrationHref(page: IntegrationPage) {
  const params = new URLSearchParams({ page: "integrations", panel: page })
  const mode = routeParams().get("mode")
  if (mode) params.set("mode", mode)
  return (offlineFile ? "#" : "?") + params.toString()
}
export type IntegrationPage = "ai" | "subscriptions" | "models" | "development"
export function integrationPage(params: URLSearchParams): IntegrationPage {
  // Earlier bookmarks and OAuth returns predate the section parameter.
  if (params.has("result") || params.has("provider")) return "development"
  const panel = params.get("panel")
  if (panel === "development" || panel === "ai" || panel === "subscriptions" || panel === "models")
    return panel
  return params.has("connections") || params.has("search") ? "development" : "ai"
}
