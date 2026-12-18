import { routeParams } from "./route-params"
import { useEffect, useRef, useState, type ReactNode } from "react"
import {
  Activity,
  ListChecks,
  ArrowRight,
  Bot,
  ChevronRight,
  FolderKanban,
  Menu,
  Moon,
  PanelLeft,
  Plug,
  Server,
  Sun,
  Workflow,
  Building2,
  ExternalLink,
  Settings,
} from "lucide-react"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  SheetTrigger,
} from "./components/ui/sheet"
import { Tag } from "./common"
import { CudeLogo } from "./cude-logo"
import { cn } from "./lib/utils"
import type { Page, Scenario } from "./types"

const menu = [
  ["projects", "Projects", FolderKanban],
  ["agents", "Agents", Bot],
  ["workflows", "Workflows", Workflow],
  ["machines", "Machines", Server],
  ["jobs", "Jobs", ListChecks],
  ["activities", "Activities", Activity],
  ["integrations", "Integrations", Plug],
  ["settings", "Settings", Settings],
] as const
const scenes = {
  full: "Full",
  new: "New project",
  empty: "Empty",
  loading: "Loading",
  stale: "Stale",
  denied: "Access denied",
  error: "Error",
}
export function sectionOf(page: Page) {
  switch (page) {
    case "setup":
    case "tasks":
    case "team":
      return "projects"
    case "machine":
      return "machines"
    case "history":
      return "activities"
    default:
      return page
  }
}
type Props = {
  page: Page
  go: (p: Page) => void
  state: Scenario
  choose: (s: Scenario) => void
  dark: boolean
  toggle: (v: boolean) => void
  width: number
  detail: string
  children: ReactNode
  routeKey: string
  account: ReactNode
  organization?: ReactNode
  organizationName?: string
}
export function WorkspaceShell({
  page,
  go,
  state,
  choose,
  dark,
  toggle,
  width,
  detail,
  children,
  routeKey,
  account,
  organization,
  organizationName,
}: Props) {
  const [slim, collapse] = useState(page === "tasks" && routeParams().get("panel") !== "features"),
    [drawer, open] = useState(false)
  const active = sectionOf(page),
    label = menu.find((row) => row[0] === active)![1]
  const org = organizationName || "Organization"
  const main = useRef<HTMLElement>(null),
    prev = useRef(routeKey)
  const moved = useRef(false)
  useEffect(() => {
    if (width >= 1024) open(false)
  }, [width])
  useEffect(() => {
    document.title =
      (active === "integrations" && detail ? detail + " · " + label : detail || label) + " · cude"
    if (prev.current === routeKey) return
    prev.current = routeKey
    main.current?.focus({ preventScroll: true })
    window.scrollTo({ top: 0 })
  }, [routeKey, detail, label, active])
  const navigate = (p: Page) => {
    moved.current = true
    open(false)
    go(p)
  }
  const brand = (compact = false) => (
    <button
      type="button"
      className={cn(
        "flex h-[var(--header-height)] shrink-0 items-center",
        compact ? "justify-center" : "px-5",
      )}
      aria-label="cude projects"
      onClick={() => navigate("projects")}
    >
      <CudeLogo dark={dark} compact={compact} alt="" className={compact ? "size-7" : "w-30"} />
    </button>
  )
  const navigation = (compact = false) => (
    <nav aria-label="Organization" className="flex flex-col gap-1 px-2.5 py-3">
      {menu.map(([key, title, Icon]) => (
        <Button
          variant="ghost"
          key={key}
          type="button"
          aria-label={title}
          aria-current={key === active ? "page" : undefined}
          title={compact ? title : undefined}
          className={cn(
            "min-h-11 w-full gap-3 rounded-md text-sm font-medium hover:bg-muted",
            compact ? "justify-center px-0" : "justify-start px-3",
            active === key
              ? "bg-muted text-foreground"
              : "text-muted-foreground hover:text-foreground",
          )}
          onClick={() => navigate(key)}
        >
          <Icon className="size-[18px]" aria-hidden="true" />
          {!compact && title}
        </Button>
      ))}
    </nav>
  )
  const details = __PREVIEW__ ? (
    <div className="grid gap-2 border-t px-5 py-5 text-xs text-muted-foreground">
      <div>
        <Tag v="neutral">Design review</Tag>
      </div>
      <span>DR-24 / v1.0 · {width} px</span>
      <span>Offline preview · cude.ai</span>
    </div>
  ) : (
    <div className="border-t p-3">
      <a
        className="flex min-h-11 items-center gap-2 rounded-md px-3 text-sm text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
        href="https://cude.ai"
        rel="noopener noreferrer"
        target="_blank"
        aria-label="cude.ai (opens in a new tab)"
      >
        cude.ai
        <ExternalLink aria-hidden="true" className="size-3.5" />
      </a>
    </div>
  )
  return (
    <div
      className={cn(
        "min-h-dvh min-w-0 [--header-height:3.5rem] lg:grid",
        slim ? "lg:grid-cols-[4rem_minmax(0,1fr)]" : "lg:grid-cols-[13.25rem_minmax(0,1fr)]",
      )}
    >
      <a
        href="#main"
        onClick={(event) => {
          event.preventDefault()
          main.current?.focus()
        }}
        className="sr-only z-50 bg-background p-3 focus:not-sr-only focus:fixed focus:top-1 focus:left-1"
      >
        Skip to content
      </a>
      <aside className="sticky top-0 hidden h-dvh flex-col overflow-y-auto border-r bg-muted/40 lg:flex">
        {brand(slim)}
        {navigation(slim)}
        <div className="mt-auto">{!slim && details}</div>
      </aside>
      <div className="min-w-0">
        <header className="sticky top-0 z-30 flex h-[var(--header-height)] min-w-0 items-center justify-between gap-2 border-b bg-background px-3 sm:px-5">
          <div className="flex min-w-0 items-center gap-2.5 text-sm">
            <div className="lg:hidden">
              <Sheet
                open={drawer}
                onOpenChange={(v) => {
                  moved.current = false
                  open(v)
                }}
              >
                <SheetTrigger asChild>
                  <Button
                    className="min-w-11"
                    size="icon"
                    variant="ghost"
                    aria-label="Open navigation"
                  >
                    <Menu className="size-5" />
                  </Button>
                </SheetTrigger>
                <SheetContent
                  side="left"
                  className="w-[min(18rem,88vw)] gap-0 overflow-y-auto"
                  onCloseAutoFocus={(e) => {
                    if (moved.current) {
                      e.preventDefault()
                      main.current?.focus({ preventScroll: true })
                    }
                  }}
                >
                  <SheetTitle className="sr-only">Organization navigation</SheetTitle>
                  <SheetDescription className="sr-only">Select an area in {org}.</SheetDescription>
                  {brand()}
                  <div className="flex min-w-0 items-center gap-2 px-4 text-sm text-muted-foreground">
                    {__PREVIEW__ ? organization || org : org}
                  </div>
                  {navigation()}
                  <div className="mt-auto">{details}</div>
                </SheetContent>
              </Sheet>
            </div>
            <Button
              variant="ghost"
              size="icon"
              className="hidden lg:inline-flex"
              aria-label={slim ? "Expand sidebar" : "Collapse sidebar"}
              aria-expanded={!slim}
              onClick={() => collapse(!slim)}
            >
              <PanelLeft className="size-[18px]" />
            </Button>
            <span className="mr-1 hidden h-5 border-l lg:block" />
            <span
              className={cn(
                "min-w-0 items-center gap-2",
                __PREVIEW__ || !organization ? "hidden sm:flex" : "flex",
              )}
            >
              {organization || (
                <>
                  <Building2 className="size-4" />
                  {org}
                </>
              )}
              <ChevronRight aria-hidden="true" className="hidden size-3.5 sm:block" />
            </span>
            {(__PREVIEW__ || !organization) && (
              <span className="grid min-w-0 gap-0.5 sm:hidden">
                {page === "tasks" ? (
                  <span className="truncate font-semibold">{detail}</span>
                ) : (
                  <CudeLogo
                    dark={dark}
                    compact={width < 360}
                    className={width < 360 ? "size-6" : "w-24"}
                  />
                )}
                {__PREVIEW__ &&
                  (page === "tasks" ||
                    page === "projects" ||
                    page === "settings" ||
                    page === "activities") && (
                    <span className="truncate text-[11px] text-muted-foreground">
                      {width >= 390 && "DR-24 v1.0 / "}
                      {width}px
                    </span>
                  )}
              </span>
            )}
            {detail ? (
              <>
                <button
                  type="button"
                  className="hidden shrink-0 font-medium whitespace-nowrap text-muted-foreground hover:text-foreground sm:inline"
                  onClick={() => navigate(active)}
                >
                  {label}
                </button>
                <ChevronRight aria-hidden="true" className="hidden size-3.5 sm:block" />
                <span className="hidden truncate font-medium sm:block">{detail}</span>
              </>
            ) : (
              <span className="hidden font-medium sm:inline">{label}</span>
            )}
          </div>
          <div className="flex shrink-0 items-center gap-2 sm:gap-4">
            {__PREVIEW__ && (
              <>
                {slim && (
                  <span className="hidden text-xs text-muted-foreground lg:block">
                    DR-24 / v1.0 · {width} px / Offline review
                  </span>
                )}
                <span className="hidden text-sm text-muted-foreground xl:block">Preview state</span>
                <div className="w-[6.6rem] sm:w-36">
                  <NativeSelect
                    aria-label="Preview state"
                    size="sm"
                    value={state}
                    onChange={(e) => choose(e.target.value as Scenario)}
                  >
                    {Object.entries(
                      page === "tasks" &&
                        detail === "Catalog API" &&
                        (!routeParams().get("panel") || routeParams().get("panel") === "tasks")
                        ? { ...scenes, working: "Running", quota: "Quota limit" }
                        : page === "projects"
                          ? { ...scenes, working: "Running" }
                          : scenes,
                    ).map(([v, name]) => (
                      <option key={v} value={v}>
                        {name}
                      </option>
                    ))}
                  </NativeSelect>
                </div>
              </>
            )}
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={dark ? "Switch to light mode" : "Switch to dark mode"}
              onClick={() => toggle(!dark)}
            >
              {dark ? <Sun className="size-[18px]" /> : <Moon className="size-[18px]" />}
            </Button>
            {account}
          </div>
        </header>
        <main id="main" ref={main} tabIndex={-1} className="min-w-0 focus:outline-none">
          {detail && active !== "integrations" && active !== "settings" && page !== "tasks" && (
            <Button
              variant="link"
              className="ml-4 mt-2 px-0 sm:hidden"
              onClick={() => navigate(active)}
            >
              <ArrowRight className="rotate-180" />
              {label}
            </Button>
          )}
          {children}
        </main>
        {__PREVIEW__ && (
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-4 text-xs text-muted-foreground lg:hidden">
            <span>DR-24 / v1.0 · {width} px</span>
            <span>Offline design review · cude.ai</span>
          </footer>
        )}
      </div>
    </div>
  )
}
