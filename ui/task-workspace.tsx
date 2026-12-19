import { TaskConversation, useTaskConversation, type Dispatch } from "./task-conversation"
import { useState, useEffect, useRef } from "react"
import {
  AlertCircle,
  ArrowLeft,
  ArrowRight,
  Check,
  ChevronRight,
  ChevronDown,
  ChevronUp,
  Circle,
  CircleCheck,
  CircleDashed,
  Clock3,
  Code2,
  FileCode2,
  LayoutList,
  ListChecks,
  MessageSquare,
  PanelRight,
  Pencil,
  Play,
  Plus,
  Server,
  SignalHigh,
  SignalLow,
  SignalMedium,
  UserRound,
} from "lucide-react"
import { Checkbox } from "./components/ui/checkbox"
import { Button } from "./components/ui/button"
import { Badge } from "./components/ui/badge"
import { Input } from "./components/ui/input"
import { Textarea } from "./components/ui/textarea"
import { NativeSelect } from "./components/ui/native-select"
import { Modal, Tag, line, between, stack, type Props } from "./common"
import { ListTable } from "./list-table"
import { pendingSteps, ready, stepName } from "./agent-data"
import { ProviderLogo } from "./provider-logo"
import { routeParams, writeRouteParams } from "./route-params"
import { cn } from "./lib/utils"
import type { Task, State, Checkout } from "./types"
import type { SharedResource } from "./connection-data"
import { useCheckout, RepositoryDraft } from "./repository-draft"

const states = {
  review: ["Your review", "warning", UserRound],
  blocked: ["Blocked", "warning", AlertCircle],
  backlog: ["Backlog", "neutral", CircleDashed],
  waiting: ["Quota limit", "warning", Clock3],
  accepted: ["Approved locally", "success", CircleCheck],
  rejected: ["Changes requested", "warning", MessageSquare],
  running: ["Running", "info", Play],
  error: ["Error", "destructive", AlertCircle],
} as const
const statusOf = (s: string) =>
  states[s as keyof typeof states] || (["Unknown", "neutral", Circle] as const)
const needs = (t: Task) => ["review", "blocked", "rejected", "waiting", "error"].includes(t.Status)
const order = (t: Task) =>
  t.Status === "review"
    ? 0
    : t.Status === "waiting" || t.Status === "running"
      ? 1
      : needs(t)
        ? 2
        : t.Status === "accepted"
          ? 4
          : 3
const priorityName = (p: string) => (p === "P1" ? "High" : p === "P2" ? "Normal" : "Low")
type Row = Task & { number: number }
type Panel = "edit" | "new" | "suggest" | "ideas" | "approve" | "feedback" | "run" | ""
function StatusPill({ task }: { task: Task }) {
  const [text, variant, Icon] = statusOf(task.Status)
  return (
    <Badge variant={variant}>
      <Icon aria-hidden="true" />
      {text}
    </Badge>
  )
}
function Priority({ p, full = false }: { p: string; full?: boolean }) {
  const Icon = p === "P1" ? SignalHigh : p === "P2" ? SignalMedium : SignalLow
  return (
    <span
      className="inline-flex items-center gap-1 tabular-nums"
      title={priorityName(p) + " priority"}
    >
      <Icon aria-hidden="true" className="size-4" strokeWidth={2.5} />
      {p}
      {full && " " + priorityName(p)}
    </span>
  )
}

function ModelMark({ model }: { model?: string }) {
  const brand = model?.startsWith("Gemini")
    ? "gemini"
    : model?.startsWith("Claude")
      ? "claude"
      : model?.startsWith("GPT")
        ? "codex"
        : model?.startsWith("OpenCode")
          ? "opencode"
          : null
  return (
    <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
      {brand && (
        <span className="grid size-4 place-content-center">
          <span className="scale-[0.62]">
            <ProviderLogo brand={brand} />
          </span>
        </span>
      )}
      {model || "No model"}
    </span>
  )
}
function Timeline({ task, s }: { task: Task; s: State }) {
  const results = task.Results || []
  const keys = pendingSteps(s.Plan!, { ...task, Status: "backlog" })
  const upcoming = ["backlog", "running", "waiting"].includes(task.Status)
  const length = upcoming ? Math.max(keys.length, results.length) : results.length
  const blocked = ["blocked", "error"].includes(task.Status)
  return (
    <section aria-label="Agent workflow" className="grid min-w-0 gap-2">
      <div className={between}>
        <h3 className="text-sm font-semibold">Agent workflow</h3>
        <span className="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
          <Server aria-hidden="true" className="size-3.5" />
          {s.Name}
        </span>
      </div>
      {!length && <p>No agent results available.</p>}
      <ol className="min-w-0">
        {Array.from({ length }, (_, index) => {
          const result = results[index],
            last = index === length - 1,
            binding = s.Bindings?.[keys[index]]
          const stop = blocked && last,
            pending = !result && task.Status === "running" && index === results.length
          const Icon = stop ? AlertCircle : result ? Check : pending ? Play : CircleDashed
          const actor = result ? result.AgentName : binding?.Spec.Name
          const name = result?.Role || stepName(s, keys[index])
          const model = result ? result.Model : binding?.Profiles[0]?.Label
          return (
            <li key={index} className="relative pl-9">
              {!last && (
                <span
                  className="absolute top-6 bottom-[-1.3rem] left-3 border-l"
                  aria-hidden="true"
                />
              )}
              <span
                className={cn(
                  "absolute left-0 top-[1.05rem] grid size-6 place-items-center rounded-full",
                  stop
                    ? "bg-warning text-warning-foreground"
                    : result
                      ? "bg-success text-success-foreground"
                      : pending
                        ? "bg-info text-info-foreground"
                        : "bg-muted text-muted-foreground",
                )}
              >
                <Icon className="size-3.5" strokeWidth={2.5} />
                <span className="sr-only">
                  {stop
                    ? "Needs attention"
                    : result
                      ? "Completed"
                      : pending
                        ? "In progress"
                        : "Planned"}
                </span>
              </span>
              <details
                className="group min-w-0 border-b last:border-b-0"
                open={last && !!result && task.Status === "review"}
              >
                <summary className="flex min-h-[3.35rem] list-none items-center gap-2 rounded-md py-2 hover:bg-muted/50 [&::-webkit-details-marker]:hidden">
                  <span className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-3 gap-y-1">
                    <span className="grid min-w-0">
                      <span className="text-sm font-medium">{name}</span>
                      <span className="text-xs text-muted-foreground">
                        {actor || (result ? "Agent unavailable" : "Unassigned")}
                      </span>
                    </span>
                    <ModelMark model={model} />
                  </span>
                  <ChevronRight
                    className="size-4 text-muted-foreground group-open:rotate-90"
                    aria-hidden="true"
                  />
                </summary>
                <div className="grid min-w-0 gap-1 pb-1.5 pr-2">
                  <p className="whitespace-pre-wrap text-[13px] leading-5 text-foreground">
                    {result?.Text || "This step has no recorded output yet."}
                  </p>
                  <span className="text-xs text-muted-foreground">
                    {result
                      ? result.SpecRevision
                        ? "Spec v" + result.SpecRevision
                        : "Spec unavailable"
                      : "Planned assignment"}
                  </span>
                </div>
              </details>
            </li>
          )
        })}
      </ol>
    </section>
  )
}

function Acceptance({ task }: { task: Task }) {
  const requirements = (task.Criteria || "").split("\n").filter((x) => x.trim())
  return (
    <section className="grid min-w-0 gap-2">
      {!!task.Inputs?.length && (
        <div className="grid gap-1 text-sm">
          <h3 className="font-semibold">Pinned references</h3>
          {task.Inputs.map((pin) => (
            <span key={pin.ID}>
              {pin.ID} · v{pin.Revision} · {pin.Checksum.slice(0, 10)}
            </span>
          ))}
        </div>
      )}
      <h3 className="text-sm font-semibold">Acceptance criteria</h3>
      {requirements.length ? (
        <ul className="grid list-disc gap-1 pl-5 text-sm text-muted-foreground">
          {requirements.map((criterion, i) => (
            <li key={i}>{criterion}</li>
          ))}
        </ul>
      ) : (
        <p>No acceptance criteria yet.</p>
      )}
    </section>
  )
}

export function TaskWorkspace({
  s,
  locked,
  go,
  dispatch,
  resources,
  requestError,
}: Props & { dispatch: Dispatch; resources?: SharedResource[]; requestError?: string }) {
  const conversation = useTaskConversation(s, dispatch)
  const [panel, show] = useState<Panel>("")
  const [notice, announce] = useState("")
  const [feedback, draft] = useState<Record<string, string>>({})
  const [route, setRoute] = useState(routeParams)
  const [wide, resize] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const firstRender = useRef(true)
  const listFocus = useRef("")
  const returnToDraft = useRef(false)
  const fromChat = useRef(false)
  const previousSelection = useRef("")
  const tasks = s.Tasks || []
  const rows: Row[] = tasks
    .map((t, i) => ({ ...t, number: i + 1 }))
    .sort(
      (a, b) => order(a) - order(b) || a.Priority.localeCompare(b.Priority) || a.number - b.number,
    )
  const specific = route.get("task")
  const listMode = route.get("layout") === "list"
  const split = wide && !listMode
  const current = rows.find((t) => t.ID === specific) || (!specific && split ? rows[0] : undefined)
  const code = !!(current && route.get("inspect") === "code" && current.Code)
  const chat = !!current && route.get("inspect") === "conversation"
  const solo = !!current && (!split || code)
  const blocker = rows.find((t) => ["review", "waiting", "running"].includes(t.Status))
  const missing = (task: Task) =>
    (task.DependsOn || []).filter(
      (id) => !tasks.some((other) => other.ID === id && other.DependencyReady),
    )
  const complete = rows.filter((t) => t.Status === "accepted").length
  const full = tasks.length >= 30
  const requestFocus = (id: string) =>
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        const target = document.getElementById(id) || document.getElementById("task-heading")
        target?.focus({ preventScroll: true })
        if (id.startsWith("item-") || id === "open-draft")
          target?.scrollIntoView({ block: "nearest" })
        else window.scrollTo(0, 0)
      }),
    )
  useEffect(() => {
    const host = root.current!
    const onResize = () => resize(host.clientWidth >= 858)
    const observer = new ResizeObserver(onResize)
    observer.observe(host)
    onResize()
    const history = () => {
      const q = routeParams()
      setRoute(q)
      show("")
    }
    window.addEventListener("popstate", history)
    return () => {
      observer.disconnect()
      window.removeEventListener("popstate", history)
    }
  }, [])
  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false
      return
    }
    if (returnToDraft.current && !code) {
      returnToDraft.current = false
      requestFocus("open-draft")
      return
    }
    if (solo) {
      requestFocus("detail-title")
    } else if (listFocus.current) {
      requestFocus("item-" + listFocus.current)
      listFocus.current = ""
    }
  }, [solo, code, specific])
  function move(id?: string, layout = listMode, inspect: boolean | "conversation" = false) {
    const params = routeParams()
    params.set("page", "tasks")
    params.set("project", s.ID + "~" + s.Current.ID)
    if (inspect === true) fromChat.current = chat
    if (id) previousSelection.current = id
    if (id) params.set("task", id)
    else params.delete("task")
    if (layout) params.set("layout", "list")
    else params.delete("layout")
    if (inspect) params.set("inspect", inspect === "conversation" ? "conversation" : "code")
    else params.delete("inspect")
    setRoute(params)
    writeRouteParams(params)
    show("")
    announce("")
  }
  function back() {
    if (code) {
      returnToDraft.current = true
      move(current?.ID, listMode, fromChat.current ? "conversation" : false)
      return
    }
    listFocus.current = current?.ID || ""
    move()
  }
  const action = async (op: string, text?: string, checkout?: Checkout, revision?: string) => {
    if (!current || locked) return
    const operation = __PREVIEW__
      ? "preview-" + op
      : op === "approve"
        ? "accept"
        : op === "changes"
          ? "reject"
          : "task"
    if (
      !(await dispatch({
        Op: operation,
        TaskID: current.ID,
        Text: text,
        Checkout: checkout,
        DraftRevision: revision,
        Choice: op === "approve" && current.Output === "report" ? "verified" : undefined,
      }))
    )
      return
    if (op === "changes") draft((old) => ({ ...old, [current.ID]: "" }))
    move(current.ID)
    if (s.Scheduled && operation === "task")
      announce("Request received. Track progress and capacity in Jobs.")
    if (__PREVIEW__)
      announce(
        op === "approve"
          ? "Approval simulated. No file was written."
          : op === "changes"
            ? "Feedback added to this preview."
            : "Sample run complete. No agent was contacted.",
      )
    requestFocus("detail-title")
  }
  function renderDetails(t: Row, visible: Row[], filtered: boolean, clear: () => void) {
    const index = visible.findIndex((r) => r.ID === t.ID)
    const unavailable = !s.Scheduled && !!(blocker && blocker.ID !== t.ID)
    const gate = s.Quality?.find((g) => g.Task === t.ID)
    const runnable = s.Scheduled || pendingSteps(s.Plan!, t).every((key) => ready(s, key))
    const review = t.Status === "review"
    const canEdit = !["running", "accepted", "review"].includes(t.Status)
    const codeButton = (
      <Button
        type="button"
        id="open-draft"
        onClick={() => move(t.ID, listMode, true)}
        variant={review ? "default" : "outline"}
      >
        <FileCode2 />
        {review ? "Review draft" : t.Status === "accepted" ? "View version" : "View draft"}
        <ArrowRight />
      </Button>
    )
    return (
      <article
        data-detail-page={solo ? "" : undefined}
        key={t.ID + (code ? "code" : "details")}
        aria-labelledby="detail-title"
        className={cn("task-detail min-w-0 text-sm", solo && "mx-auto w-full max-w-[52rem]")}
      >
        {solo && (
          <Button type="button" variant="ghost" className="mb-3 -ml-3" onClick={back}>
            <ArrowLeft />
            {code ? "Task details" : "All tasks"}
          </Button>
        )}
        {filtered && index < 0 && (
          <div className={line + " mb-2"}>
            <p>Outside current filters</p>
            <Button variant="link" type="button" onClick={clear}>
              Clear filters
            </Button>
          </div>
        )}
        {notice && (
          <p className="mb-3 font-medium" role="status">
            {notice}
          </p>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-muted-foreground">
            <span className="font-medium tabular-nums">#{t.number}</span>
            <span className="h-4 border-l" />
            <Priority p={t.Priority} full />
            <StatusPill task={t} />
          </div>
          {!code && (
            <div className="flex">
              {canEdit && (
                <Button
                  disabled={locked}
                  size="icon"
                  title="Edit task"
                  aria-label="Edit task"
                  variant="ghost"
                  onClick={() => show("edit")}
                  type="button"
                >
                  <Pencil />
                </Button>
              )}
              {index >= 0 && (
                <>
                  <Button
                    type="button"
                    size="icon"
                    title="Previous task"
                    aria-label="Previous task"
                    variant="ghost"
                    disabled={!index}
                    onClick={() =>
                      move(visible[index - 1].ID, listMode, chat ? "conversation" : false)
                    }
                  >
                    <ChevronUp />
                  </Button>
                  <Button
                    type="button"
                    size="icon"
                    aria-label="Next task"
                    title="Next task"
                    variant="ghost"
                    disabled={index >= visible.length - 1}
                    onClick={() =>
                      move(visible[index + 1].ID, listMode, chat ? "conversation" : false)
                    }
                  >
                    <ChevronDown />
                  </Button>
                </>
              )}
            </div>
          )}
        </div>
        <h2
          tabIndex={-1}
          id="detail-title"
          className="mt-2 text-[1.4rem] leading-tight font-semibold"
        >
          {t.Title}
        </h2>
        {!code && (
          <nav
            aria-label="Task detail"
            className="mt-3 flex flex-wrap items-center gap-x-5 border-b"
          >
            {(["Overview", "Conversation"] as const).map((text, i) => {
              const active = chat === !!i
              const Icon = i ? MessageSquare : LayoutList
              return (
                <button
                  key={text}
                  type="button"
                  className={cn(
                    "flex min-h-11 items-center gap-1.5 border-b-2 text-sm font-medium",
                    active
                      ? "border-foreground"
                      : "border-transparent text-muted-foreground hover:text-foreground",
                  )}
                  aria-current={active ? "page" : undefined}
                  onClick={() => {
                    if (!active) move(t.ID, listMode, i ? "conversation" : false)
                  }}
                >
                  <Icon className="size-4" />
                  {text}
                  {i === 1 && !!t.Conversation?.length && (
                    <span className="rounded bg-muted px-1.5 text-xs tabular-nums text-muted-foreground">
                      {t.Conversation.length}
                    </span>
                  )}
                </button>
              )
            })}
            {chat && t.Code && (
              <button
                id="open-draft"
                type="button"
                onClick={() => move(t.ID, listMode, true)}
                className="ml-auto flex min-h-11 items-center gap-1.5 text-[13px] font-medium hover:underline max-sm:px-2"
              >
                <FileCode2 className="size-4" />
                <span className="sr-only @xl:not-sr-only">
                  {review
                    ? "Review draft"
                    : t.Status === "accepted"
                      ? "View version"
                      : "View draft"}
                </span>
              </button>
            )}
          </nav>
        )}
        {chat ? (
          <>
            {review && t.Code && s.SupportsDecisions && (
              <div className={between + " my-3 rounded-lg border p-3"}>
                <div className="grid gap-1">
                  <strong>Draft decision</strong>
                  <p className="text-sm">Messages cannot approve or reject a draft.</p>
                </div>
                <div className={line}>
                  <Button size="sm" onClick={() => move(t.ID, listMode, true)}>
                    Review changes
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={locked}
                    onClick={() => show("feedback")}
                  >
                    Request changes
                  </Button>
                </div>
              </div>
            )}
            <TaskConversation task={t} s={s} locked={locked} go={go} form={conversation(t)} />
          </>
        ) : (
          <div className="mt-4 grid min-w-0 gap-4">
            {!!t.DependsOn?.length && !code && (
              <section className="grid gap-2 rounded-lg border p-3" aria-label="Task prerequisites">
                <div className={between}>
                  <h3 className="text-sm font-semibold">Prerequisites</h3>
                  <Tag v={missing(t).length ? "warning" : "success"}>
                    {t.DependsOn.length - missing(t).length} of {t.DependsOn.length} ready
                  </Tag>
                </div>
                {t.DependsOn.map((id) => {
                  const parent = rows.find((item) => item.ID === id)
                  return parent ? (
                    <button
                      className="flex min-h-10 items-center justify-between gap-2 rounded-md p-1 text-left hover:bg-accent focus-visible:outline-2 focus-visible:outline-ring"
                      key={id}
                      type="button"
                      onClick={() => move(id, listMode)}
                    >
                      <span>
                        #{parent.number} · {parent.Title}
                      </span>
                      <span className="flex shrink-0 items-center gap-1">
                        {parent.DependencyReady ? "Ready" : "Waiting"}
                        <ChevronRight className="size-4" aria-hidden="true" />
                      </span>
                    </button>
                  ) : (
                    <p key={id}>Task unavailable</p>
                  )
                })}
              </section>
            )}
            <Acceptance task={t} />
            {t.Brief && (
              <section className="grid gap-1">
                <h3 className="text-sm">Product outcome</h3>
                <p className="whitespace-pre-wrap wrap-anywhere">{t.Brief.Outcome}</p>
                <h3 className="text-sm">Feature design</h3>
                <p className="whitespace-pre-wrap wrap-anywhere">{t.Brief.Design}</p>
                <h3 className="text-sm">Implementation plan</h3>
                <p className="whitespace-pre-wrap wrap-anywhere">{t.Brief.Approach}</p>
                {t.Brief.Repository && (
                  <p className="text-xs text-muted-foreground">{t.Brief.Repository}</p>
                )}
                <p className="text-xs text-muted-foreground">
                  {t.Escalated
                    ? "An administrator must answer in Work Items before this task can run."
                    : "Technical and Product Owner review precede human approval."}
                </p>
              </section>
            )}
            {t.Decision && !review && t.Status !== "accepted" && (
              <section>
                <h3 className="mb-1 text-sm">
                  {t.Status === "rejected" ? "Your feedback" : "Needs attention"}
                </h3>
                <p className="whitespace-pre-wrap">{t.Decision}</p>
              </section>
            )}
            {code && t.Check && (
              <div className="flex flex-wrap items-center gap-2 text-sm">
                <Tag
                  v={
                    t.Check.Status === "fail"
                      ? "destructive"
                      : t.Check.Status === "pass"
                        ? "success"
                        : "warning"
                  }
                >
                  {t.Check.Label}
                </Tag>
                <span className="text-muted-foreground">
                  Revision {t.Check.Revision.slice(0, 10)} ·{" "}
                  {gate ? "Quality gate · " + gate.Status : "No project tests run"}
                </span>
                {gate && (
                  <Button
                    variant="outline"
                    type="button"
                    size="sm"
                    disabled={locked || !gate.Runnable}
                    onClick={() => dispatch({ Op: "runChecks", TaskID: t.ID })}
                  >
                    Run checks
                  </Button>
                )}
              </div>
            )}
            {code && t.Workspace ? (
              <RepositoryDraft task={t} key={t.Workspace.Revision} />
            ) : code ? (
              <section className="min-w-0 overflow-hidden rounded-lg border">
                <h3 className="flex flex-wrap items-center gap-2 border-b px-4 py-3 text-sm font-medium">
                  <Code2 className="size-4" />
                  {t.File || (t.Output ? t.Output + ".md" : "index.mjs")}
                  <span className="ml-auto text-xs font-normal text-muted-foreground">
                    {t.File ? "Approved version" : "Proposed version"}
                  </span>
                </h3>
                <pre
                  className="min-w-0 overflow-auto bg-muted/40 py-3 text-[13px] leading-6"
                  tabIndex={0}
                  aria-label={t.Output ? "Markdown draft" : "Module source"}
                >
                  {t.Code.split("\n").map((l, i) => (
                    <span className="grid grid-cols-[2.4rem_minmax(0,1fr)] gap-3 pr-3" key={i}>
                      <span
                        aria-hidden="true"
                        className="text-right text-muted-foreground select-none"
                      >
                        {i + 1}
                      </span>
                      <span>{l || " "}</span>
                    </span>
                  ))}
                </pre>
              </section>
            ) : (
              <div className="border-t pt-4">
                <Timeline s={s} task={t} />
              </div>
            )}
            {review ? (
              <section className="grid gap-2.5 border-t pt-4">
                <div className={between}>
                  <h3 className="text-sm font-semibold">
                    {code ? "Your decision" : "Ready for your review"}
                  </h3>
                  {!code && t.Code && (
                    <span className="flex items-center gap-1.5 text-xs text-muted-foreground">
                      <FileCode2 className="size-3.5" />
                      {t.Workspace
                        ? t.Workspace.Changed.length +
                          (t.Workspace.Changed.length === 1 ? " file changed" : " files changed")
                        : t.Output
                          ? t.Output + ".md"
                          : "index.mjs"}
                    </span>
                  )}
                </div>
                <p className="text-[13px]">
                  {code && t.Workspace
                    ? __PREVIEW__
                      ? "Preview only. Approval would save a local patch."
                      : "Approval saves a patch on " + s.Name + ". The repository stays unchanged."
                    : code
                      ? __PREVIEW__
                        ? "Approval saves a local version on the runner. Preview only."
                        : "Approval saves a local version on " + s.Name + "."
                      : "Review this draft before starting another task in " + s.Current.Name + "."}
                </p>
                <div className={line}>
                  {code ? (
                    <>
                      <Button
                        type="button"
                        disabled={
                          locked || (!!gate && !["passed", "warning"].includes(gate.Status))
                        }
                        onClick={() => show("approve")}
                      >
                        <Check />
                        {__PREVIEW__ ? "Preview approval" : "Approve and save version"}
                      </Button>
                      <Button
                        type="button"
                        variant="outline"
                        disabled={locked}
                        onClick={() => show("feedback")}
                      >
                        <MessageSquare />
                        Request changes
                      </Button>
                    </>
                  ) : t.Code ? (
                    codeButton
                  ) : (
                    <Tag v="warning">Draft unavailable</Tag>
                  )}
                </div>
              </section>
            ) : t.Status === "accepted" ? (
              <div className={between + " border-t pt-4"}>
                <span className="flex items-center gap-2">
                  <FileCode2 className="size-4" />
                  {t.File || "File unavailable"}
                </span>
                {!code && t.Code && codeButton}
              </div>
            ) : (
              !code && (
                <section className="grid gap-2.5 border-t pt-4">
                  {t.Status === "waiting" && (
                    <p>
                      The model quota is exhausted. Resume from the first unfinished step when
                      capacity returns.
                    </p>
                  )}
                  {missing(t).length ? (
                    <p>
                      Each prerequisite needs an approved draft with passing checks before this task
                      can start.
                    </p>
                  ) : unavailable ? (
                    <>
                      <p>Finish task #{blocker!.number} before starting this task.</p>
                      <div>
                        <Button type="button" variant="outline" onClick={() => move(blocker!.ID)}>
                          Open #{blocker!.number}
                          <ArrowRight />
                        </Button>
                      </div>
                    </>
                  ) : !runnable ? (
                    <div>
                      <p>Check agent and model assignments.</p>
                      <Button variant="outline" type="button" onClick={() => go("team")}>
                        Manage team
                      </Button>
                    </div>
                  ) : t.Status === "running" ? (
                    <Tag v="info">Agent work in progress</Tag>
                  ) : (
                    <div>
                      <Button type="button" disabled={locked} onClick={() => show("run")}>
                        <Play />
                        {__PREVIEW__
                          ? t.Status === "waiting"
                            ? "Preview resume"
                            : "Preview run"
                          : t.Status === "waiting"
                            ? "Resume from last step"
                            : "Run agents"}
                      </Button>
                    </div>
                  )}
                  {t.Code && <div>{codeButton}</div>}
                </section>
              )
            )}
          </div>
        )}
      </article>
    )
  }
  const openRow = (t: Row) => (
    <button
      id={"item-" + t.ID}
      type="button"
      aria-current={current?.ID === t.ID ? "true" : undefined}
      className="block min-w-0 w-full text-left after:absolute after:inset-0 focus-visible:underline"
      onClick={() => move(t.ID, listMode, chat ? "conversation" : false)}
    >
      <span className="block font-medium text-sm leading-5">{t.Title}</span>
      <span className="mt-2 flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
        <span className="tabular-nums">#{t.number}</span>
        <Priority p={t.Priority} />
        <span className="ml-auto">
          <StatusPill task={t} />
        </span>
      </span>
    </button>
  )
  const adjacent = !!current && split && !code
  return (
    <div ref={root} data-task-space="" className="min-w-0">
      {!solo && (
        <div className="flex min-w-0 flex-wrap items-center justify-between gap-3 pb-5">
          <div className="flex flex-wrap items-center gap-3">
            <h1 id="task-heading" tabIndex={-1}>
              Tasks
            </h1>
            <span className="flex items-center gap-1.5 text-[13px] text-muted-foreground tabular-nums">
              <CircleCheck className="size-4" />
              {complete} of {rows.length} approved locally
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {wide && (
              <div
                aria-label="Task layout"
                role="group"
                className="mr-1 flex rounded-lg border p-0.5"
              >
                {(["List", "Split"] as const).map((text, i) => {
                  const Icon = i ? PanelRight : LayoutList
                  return (
                    <Button
                      type="button"
                      key={text}
                      aria-pressed={i ? split : listMode}
                      className="aria-pressed:bg-muted aria-pressed:text-foreground text-muted-foreground"
                      variant="ghost"
                      size="sm"
                      onClick={() => {
                        if (!!i === split) return
                        if (current) previousSelection.current = current.ID
                        move(i ? previousSelection.current || undefined : undefined, !i)
                      }}
                    >
                      <Icon />
                      {text}
                    </Button>
                  )
                })}
              </div>
            )}
            <Button
              type="button"
              variant="outline"
              onClick={() => show(s.Ideas?.length ? "ideas" : "suggest")}
              disabled={locked || (full && !s.Ideas?.length)}
            >
              <ListChecks />
              {s.Ideas?.length ? "Suggestions (" + s.Ideas.length + ")" : "Suggest tasks"}
            </Button>
            <Button
              type="button"
              variant={split && current?.Status === "review" ? "outline" : "default"}
              onClick={() => show("new")}
              disabled={locked || full}
            >
              <Plus />
              Add task
            </Button>
          </div>
        </div>
      )}
      {full && !solo && (
        <p className="mb-4 text-sm">This project has reached its limit of 30 tasks.</p>
      )}
      {!tasks.length ? (
        <div className="grid justify-items-center gap-3 rounded-lg border py-14 text-center">
          <ListChecks className="size-7" />
          <h2>No tasks yet</h2>
          <p className="text-sm">Add your first task or ask an agent for suggestions.</p>
          <Button type="button" variant="outline" disabled={locked} onClick={() => show("new")}>
            <Plus />
            Create first task
          </Button>
        </div>
      ) : (
        <ListTable<Row>
          label="Tasks"
          rows={rows}
          rowKey={(t) => t.ID}
          scope={"projectTasks_" + s.ID + "_" + s.Current.ID}
          selectedKey={adjacent ? current?.ID : undefined}
          className={cn(
            (split || !wide) && "task-index",
            adjacent && "rounded-none border-0 border-r",
          )}
          searchText={(t) =>
            [
              t.Title,
              t.Criteria,
              t.Priority,
              "#" + t.number,
              ...(t.Results || []).map((r) => [r.AgentName, r.Model].join(" ")),
            ].join(" ")
          }
          filters={[
            {
              label: "Filter task status",
              all: "All statuses",
              value: (t) => statusOf(t.Status)[0],
            },
            { label: "Filter task priority", all: "All priorities", value: (t) => t.Priority },
            {
              label: "Filter by feature",
              all: "All work items",
              value: (t) =>
                s.Plan?.Features?.find((f) => f.TaskIDs?.includes(t.ID))?.Title || "Unassigned",
            },
          ]}
          segments={[
            { label: "All", match: () => true },
            { label: "Needs you", match: needs },
            { label: "Approved", match: (t) => t.Status === "accepted" },
          ]}
          columns={
            split || !wide
              ? [{ title: "Task", cell: openRow }]
              : [
                  {
                    title: "Task",
                    className: "w-[39%]",
                    cell: (t) => (
                      <button
                        type="button"
                        id={"item-" + t.ID}
                        className="flex items-start gap-3 text-left font-medium after:absolute after:inset-0 hover:underline"
                        onClick={() => move(t.ID, listMode, chat ? "conversation" : false)}
                      >
                        <span className="font-normal text-muted-foreground">#{t.number}</span>
                        {t.Title}
                      </button>
                    ),
                  },
                  { title: "Priority", cell: (t) => <Priority p={t.Priority} /> },
                  { title: "Status", cell: (t) => <StatusPill task={t} /> },
                  {
                    title: "Next step",
                    cell: (t) => (
                      <span className="flex items-center justify-between gap-2 text-muted-foreground">
                        {t.Status === "review"
                          ? "Review draft"
                          : t.Status === "accepted"
                            ? "View version"
                            : t.Status === "blocked"
                              ? "Check feedback"
                              : t.Status === "waiting"
                                ? "Resume"
                                : t.Status === "running"
                                  ? "View progress"
                                  : missing(t).length
                                    ? "Waiting for prerequisites"
                                    : blocker
                                      ? "Waiting for #" + blocker.number
                                      : "Run agents"}
                        <ChevronRight className="size-4" />
                      </span>
                    ),
                  },
                ]
          }
          renderPane={(list, visible, filtered, clear) => (
            <div
              className={cn(
                "min-w-0",
                adjacent && "task-split grid items-start overflow-clip rounded-xl border",
              )}
            >
              <div className={cn("min-w-0", solo && "hidden", adjacent && "task-list-wrap")}>
                {specific && !current && (
                  <div className={line + " p-3"}>
                    <Tag v="warning">This task is unavailable</Tag>
                    <Button type="button" variant="outline" onClick={() => move()}>
                      Show tasks
                    </Button>
                  </div>
                )}
                {list}
              </div>
              {current && renderDetails(current, visible, filtered, clear)}
            </div>
          )}
        />
      )}
      {panel && (
        <TaskDialog
          key={panel + current?.ID}
          {...{ s, current, locked, go, panel, show, action, dispatch, resources, requestError }}
          feedback={current ? feedback[current.ID] || "" : ""}
          setFeedback={(value) => current && draft((old) => ({ ...old, [current.ID]: value }))}
        />
      )}
    </div>
  )
}

function TaskDialog({
  requestError,
  resources,
  s,
  current,
  locked,
  go,
  panel,
  show,
  action,
  dispatch,
  feedback,
  setFeedback,
}: Omit<Props, "send"> & {
  requestError?: string
  resources?: SharedResource[]
  dispatch: Dispatch
  current?: Row
  panel: Exclude<Panel, "">
  show: (next: Panel) => void
  action: (op: string, text?: string, checkout?: Checkout, revision?: string) => Promise<void>
  feedback: string
  setFeedback: (value: string) => void
}) {
  const source = useCheckout(s, current, resources)
  const [submitted, setSubmitted] = useState(false)
  const [revision] = useState(current?.DraftRevision || current?.Workspace?.Revision)
  const changed =
    (panel === "approve" || panel === "feedback") &&
    revision !== (current?.DraftRevision || current?.Workspace?.Revision)
  const copy = {
    new: ["New task", "Add this task to the project backlog."],
    edit: [
      "Edit task",
      __PREVIEW__
        ? "Changes apply to this task in the preview."
        : "Update the task before running agents.",
    ],
    suggest: [
      "Suggest tasks",
      __PREVIEW__
        ? "Use a planning goal to preview task suggestions. No model is contacted."
        : "The planning agent receives the goal, task titles and shared resource names.",
    ],
    ideas: ["Task suggestions", "Only the suggestions you choose will enter the backlog."],
    approve: [
      __PREVIEW__ ? "Preview approval" : "Approve this draft?",
      __PREVIEW__
        ? "A real approval would save this draft on " + s.Name + ". No file will be written."
        : "Save a local version on " + s.Name + ". This does not merge or deploy.",
    ],
    feedback: [
      "Request changes",
      __PREVIEW__
        ? "Explain what should change in the next draft. Feedback stays in this preview."
        : "Explain what should change in the next draft. Start a new run when you are ready.",
    ],
    run: __PREVIEW__
      ? ["Preview agent run", "Show a sample result for this task. No agent will run."]
      : [
          "Run agents?",
          "Models receive the project goal, task, feedback, code, prior notes and shared resource names. Task conversations stay separate.",
        ],
  }[panel]
  const [title, desc] = copy
  const editing = panel === "edit" ? current : undefined
  const [dependencies, setDependencies] = useState<string[]>(() => editing?.DependsOn || [])
  const options = (s.Tasks || []).filter((task) => task.ID !== editing?.ID)
  const wouldCycle = (task: Task, seen = new Set<string>()): boolean => {
    if (task.ID === editing?.ID) return true
    if (seen.has(task.ID)) return false
    seen.add(task.ID)
    return (task.DependsOn || []).some((id) =>
      s.Tasks.some((parent) => parent.ID === id && wouldCycle(parent, seen)),
    )
  }
  const submit = async (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (locked || changed || (panel === "run" && !current?.Output && source.blocked)) return
    setSubmitted(true)
    const f = new FormData(e.currentTarget)
    if (panel === "approve" && current?.Output === "report" && !f.get("verified")) return
    const field = (k: string) => String(f.get(k) || "").trim()
    if (panel === "new" || panel === "edit") {
      if (!field("title")) return
      if (
        !(await dispatch({
          Op: editing ? "edit" : "add",
          TaskID: editing?.ID,
          Text: field("title"),
          Priority: field("priority"),
          Output: s.SupportsEvaluation ? (field("output") as Task["Output"]) : undefined,
          Criteria: field("criteria"),
          DependsOn: s.SupportsDependencies ? dependencies : undefined,
        }))
      )
        return
      show("")
    } else if (panel === "suggest") {
      if (!(await dispatch({ Op: "planTasks", Text: field("goal") }))) return
      show(__PREVIEW__ ? "ideas" : "")
    } else
      await action(
        panel === "feedback" ? "changes" : panel,
        feedback.trim(),
        panel === "run" && !current?.Output ? source.checkout : undefined,
        panel === "approve" || (panel === "feedback" && s.SupportsDecisions) ? revision : undefined,
      )
  }
  const planning = ready(s, "Product Owner")
  return (
    <Modal title={title} desc={desc} close={() => show("")} restoreFocusId="detail-title">
      {panel === "ideas" ? (
        <ListTable
          label="Suggestions"
          rows={s.Ideas.map((idea, i) => ({ ...idea, i }))}
          rowKey={(i) => i.i}
          searchText={(i) => i.Title + " " + i.Criteria}
          filters={[{ label: "Filter priority", all: "All priorities", value: (i) => i.Priority }]}
          columns={[
            {
              title: "Task",
              cell: (i) => (
                <>
                  <strong>{i.Title}</strong>
                  <p>{i.Criteria}</p>
                </>
              ),
            },
            { title: "Priority", cell: (i) => i.Priority },
            {
              title: "Actions",
              cell: (i) => (
                <div className={line}>
                  {["idea", "dismiss"].map((op) => (
                    <Button
                      type="button"
                      disabled={locked}
                      key={op}
                      variant={op === "idea" ? "outline" : "ghost"}
                      onClick={async () => {
                        if (
                          !(await dispatch({ Op: op, Choice: String(i.i), Priority: i.Priority }))
                        )
                          return
                        if (s.Ideas.length <= 1) show("")
                      }}
                    >
                      {op === "idea" ? "Add to backlog" : "Dismiss"}
                    </Button>
                  ))}
                </div>
              ),
            },
          ]}
        />
      ) : (
        <form className={stack + " text-sm"} onSubmit={submit}>
          {panel === "new" || panel === "edit" ? (
            <>
              <label className="grid gap-2">
                Title
                <Input
                  name="title"
                  autoComplete="off"
                  defaultValue={editing?.Title}
                  required
                  minLength={2}
                  maxLength={110}
                  pattern=".*\S.*"
                />
              </label>
              <label className="grid gap-2">
                Acceptance criteria
                <Textarea
                  className="min-h-28"
                  name="criteria"
                  defaultValue={editing?.Criteria}
                  maxLength={850}
                />
              </label>
              {s.SupportsEvaluation && (
                <label className="grid gap-2">
                  Deliverable
                  <NativeSelect name="output" defaultValue={editing?.Output || ""}>
                    <option value="">Code or repository change</option>
                    <option value="document">Document or decision</option>
                    <option value="report">Verification report</option>
                  </NativeSelect>
                </label>
              )}
              <label className="grid gap-2">
                Priority
                <NativeSelect name="priority" defaultValue={editing?.Priority || "P2"}>
                  <option value="P1">P1 High</option>
                  <option value="P2">P2 Normal</option>
                  <option value="P3">P3 Low</option>
                </NativeSelect>
              </label>
              {s.SupportsDependencies && !!options.length && (
                <details className="grid min-w-0 gap-3">
                  <summary className="cursor-pointer py-2 font-medium">
                    Prerequisites ({dependencies.length})
                  </summary>
                  <p className="mb-3">
                    Select required tasks. Each draft needs approval and passing checks.
                  </p>
                  <ListTable
                    label="Prerequisites"
                    rows={options}
                    rowKey={(task) => task.ID}
                    searchText={(task) => task.Title}
                    filters={[
                      {
                        label: "Prerequisite status",
                        all: "All statuses",
                        value: (task) => (task.DependencyReady ? "Ready" : "Waiting"),
                      },
                    ]}
                    columns={[
                      {
                        title: "Required task",
                        cell: (task) => (
                          <label className="flex min-h-9 items-center gap-2">
                            <Checkbox
                              checked={dependencies.includes(task.ID)}
                              disabled={wouldCycle(task)}
                              onCheckedChange={(value) =>
                                setDependencies((prev) =>
                                  value === true
                                    ? [...prev, task.ID]
                                    : prev.filter((id) => id !== task.ID),
                                )
                              }
                            />
                            {task.Title}
                          </label>
                        ),
                      },
                      {
                        title: "Status",
                        cell: (task) =>
                          wouldCycle(task)
                            ? "Would create a cycle"
                            : task.DependencyReady
                              ? "Ready"
                              : "Waiting",
                      },
                    ]}
                  />
                </details>
              )}
            </>
          ) : panel === "suggest" ? (
            <>
              <label className="grid gap-2">
                Planning goal
                <Textarea
                  name="goal"
                  defaultValue={s.Current.Goal}
                  required
                  minLength={3}
                  maxLength={750}
                />
              </label>
              {planning ? (
                <div className={between}>
                  <span>{s.Bindings?.["Product Owner"].Spec.Name}</span>
                  <ModelMark model={s.Bindings?.["Product Owner"].Profiles[0].Label} />
                </div>
              ) : (
                <Button type="button" variant="outline" onClick={() => go("team")}>
                  Check planning agent
                </Button>
              )}
            </>
          ) : (
            <>
              <strong>
                #{current?.number} {current?.Title}
              </strong>
              {panel === "run" &&
                (current?.Output ? (
                  <p>
                    The draft will be a local Markdown {current.Output}. Review its evidence before
                    approval.
                  </p>
                ) : (
                  source.fields
                ))}
              {changed && (
                <p role="alert">This draft changed. Close this dialog and review the new draft.</p>
              )}
              {panel === "approve" && current?.Check && (
                <p>
                  {current.Check.Label} · Revision {current.Check.Revision.slice(0, 10)}.{" "}
                  {s.Quality?.find((g) => g.Task === current.ID)?.Reason ?? "No project tests run."}{" "}
                  {current.Output && "Review the Markdown before saving."}
                </p>
              )}
              {panel === "approve" && current?.Output === "report" && (
                <label className="flex items-start gap-2 text-sm">
                  <Checkbox required name="verified" />I checked the inputs, cases and results. No
                  blocking failure remains.
                </label>
              )}
              {panel === "approve" && current?.Workspace && (
                <p className="break-all text-sm">
                  {current.Workspace.Label} · {current.Workspace.Branch} ·{" "}
                  {current.Workspace.Commit.slice(0, 9)}
                </p>
              )}
              {panel === "feedback" && (
                <label className="grid gap-2">
                  Feedback
                  <Textarea
                    name="feedback"
                    placeholder="Describe the change you need"
                    required
                    maxLength={650}
                    value={feedback}
                    onChange={(e) => setFeedback(e.target.value)}
                  />
                </label>
              )}
            </>
          )}
          {submitted && requestError && (
            <p role="alert">
              <Tag v="destructive">{requestError}</Tag>
            </p>
          )}
          {submitted && locked && panel === "run" && source.checkout && (
            <p role="status">
              <Tag v="info">Reading selected files…</Tag>
            </p>
          )}
          <div className={line + " justify-end"}>
            <Button type="button" variant="outline" onClick={() => show("")}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={
                locked ||
                changed ||
                (panel === "run" && !current?.Output && source.blocked) ||
                (panel === "feedback" && !feedback.trim()) ||
                (panel === "suggest" && !planning)
              }
            >
              {
                {
                  new: "Add task",
                  edit: "Save changes",
                  suggest: "Generate suggestions",
                  approve: __PREVIEW__ ? "Simulate approval" : "Approve and save",
                  feedback: __PREVIEW__ ? "Simulate request" : "Request changes",
                  run: __PREVIEW__ ? "Simulate run" : "Run agents",
                }[panel]
              }
            </Button>
          </div>
        </form>
      )}
    </Modal>
  )
}
