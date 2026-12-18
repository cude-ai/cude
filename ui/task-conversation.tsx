import { useEffect, useRef, useState, type FormEvent } from "react"
import {
  ArrowUp,
  Bot,
  ChevronDown,
  CircleHelp,
  Info,
  LoaderCircle,
  MessagesSquare,
} from "lucide-react"
import { ready, teamRoles, stepName } from "./agent-data"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { Textarea } from "./components/ui/textarea"
import { ProviderLogo } from "./provider-logo"
import { Tag } from "./common"
import type { State, Action, Task, Page, TaskTurn } from "./types"

type Pending = { id: string; version: number; text: string; name: string; at: number }
type Composer = {
  text: string
  recipient?: string
  agent?: string
  pending?: Pending
  problem?: string
}
export type Dispatch = (action: Action) => Promise<boolean>

// Mounted once per active machine/project. Never persist unsent text or put it in a link.
export function useTaskConversation(s: State, dispatch: Dispatch) {
  const [forms, update] = useState<Map<string, Composer>>(() => new Map())
  const submitting = useRef(false)
  const patch = (key: string, change: Partial<Composer>, request?: string) => {
    update((prev) => {
      const original = prev.get(key) || { text: "" }
      if (request && original.pending?.id !== request) return prev
      return new Map(prev).set(key, { ...original, ...change })
    })
  }
  useEffect(() => {
    for (const [key, state] of forms) {
      const pending = state.pending
      if (!pending) continue
      const t = s.Tasks?.find((task) => task.ID === key)
      if (t?.Conversation?.some((turn) => turn.ID === pending.id)) {
        patch(key, { text: "", pending: undefined, problem: undefined }, pending.id)
      } else if (
        !s.Busy &&
        ((!s.Scheduled && s.Version !== pending.version) ||
          Date.now() - pending.at > (s.Scheduled ? 620000 : 320000))
      ) {
        patch(
          key,
          {
            pending: undefined,
            problem: s.Error || "No reply was confirmed. Check the conversation before retrying.",
          },
          pending.id,
        )
      }
    }
  }, [s, forms])
  function forTask(task: Task) {
    const value: Composer = forms.get(task.ID) || { text: "" }
    const change = (input: Partial<Composer>) => patch(task.ID, input)
    async function send(recipient: string) {
      const text = value.text.trim(),
        binding = s.Bindings?.[recipient]
      if (!text || value.pending || submitting.current || !binding || !ready(s, recipient)) return
      submitting.current = true
      const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), (n) =>
        n.toString(16).padStart(2, "0"),
      ).join("")
      change({
        pending: { id, version: s.Version, text, name: binding.Spec.Name, at: Date.now() },
        problem: undefined,
      })
      try {
        const ok = await dispatch({
          Op: "askTask",
          TaskID: task.ID,
          Recipient: recipient,
          Text: text,
          MessageID: id,
        })
        if (!ok)
          patch(
            task.ID,
            { pending: undefined, problem: "Message not confirmed. Your draft is still here." },
            id,
          )
      } finally {
        submitting.current = false
      }
    }
    return { value, change, send }
  }
  return forTask
}
type FormState = ReturnType<ReturnType<typeof useTaskConversation>>

function Turn({ item }: { item: TaskTurn }) {
  const engine = item.Engine
  const mark =
    engine === "gemini" || engine === "claude" || engine === "codex" || engine === "opencode"
      ? engine
      : null
  const date = new Date(item.At)
  const known = Number.isFinite(date.getTime())
  return (
    <div className="grid min-w-0 gap-4">
      <div className="max-w-[90%] justify-self-end rounded-2xl rounded-br-sm bg-muted px-4 py-2.5 text-sm whitespace-pre-wrap [overflow-wrap:anywhere]">
        <span className="sr-only">You asked </span>
        {item.Question}
      </div>
      <div className="flex min-w-0 items-start gap-2.5">
        <div
          className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-full border bg-background"
          aria-hidden="true"
        >
          {mark ? (
            <span className="scale-[0.76]">
              <ProviderLogo brand={mark} />
            </span>
          ) : (
            <Bot className="size-4" />
          )}
        </div>
        <div className="grid min-w-0 flex-1 gap-1 [overflow-wrap:anywhere]">
          <div className="flex min-w-0 flex-wrap items-baseline gap-x-2 gap-y-0.5">
            <strong className="text-sm font-semibold" title={"Spec v" + item.SpecRevision}>
              {item.AgentName}
            </strong>
            <span className="text-xs text-muted-foreground">{item.Model}</span>
            {known && (
              <time
                className="ml-auto text-xs text-muted-foreground tabular-nums"
                dateTime={item.At}
                title={date.toLocaleString("en-GB")}
              >
                {date.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}
              </time>
            )}
          </div>
          <div className="text-sm leading-[1.55] whitespace-pre-wrap [overflow-wrap:anywhere]">
            {item.Answer}
          </div>
        </div>
      </div>
    </div>
  )
}

export function TaskConversation({
  s,
  task,
  form,
  locked,
  go,
}: {
  s: State
  task: Task
  form: FormState
  locked: boolean
  go: (page: Page) => void
}) {
  const { value, change, send } = form
  const log = useRef<HTMLDivElement>(null)
  const input = useRef<HTMLTextAreaElement>(null)
  const turns = task.Conversation || []
  const last = turns.at(-1)
  const seen = new Set<string>()
  const keys = teamRoles(s).filter((k) => {
    const id = s.Bindings?.[k]?.Spec.ID
    if (!id || seen.has(id)) return false
    seen.add(id)
    return true
  })
  const suggested = last?.AgentID || task.Results?.at(-1)?.AgentID
  const preferred = keys.find((k) => s.Bindings?.[k].AgentID === suggested && ready(s, k))
  const key = value.recipient ?? preferred ?? keys.find((k) => ready(s, k)) ?? keys[0] ?? ""
  const binding = s.Bindings?.[key]
  const valid = !!binding && keys.includes(key) && (!value.agent || value.agent === binding.AgentID)
  const name = valid ? binding!.Spec.Name : "an agent"
  const model = valid ? (s.Scheduled ? "Hub selection" : binding!.Profiles[0]?.Label) : ""
  const allowed = valid && ready(s, key)
  const closed = s.Projects?.some((p) => p.ID === s.Current.ID && (p.Canceled || p.Archived))
  const pending = value.pending
  const bytes = new TextEncoder().encode(value.text.trim()).length
  const inactive = locked || !!pending || !!s.Busy || task.Status === "running"
  const tooLong = bytes > 1500
  useEffect(() => {
    const box = log.current
    if (box) box.scrollTop = box.scrollHeight
  }, [task.ID, last?.ID, pending?.id])
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!allowed || !s.SupportsConversation || !bytes || tooLong || inactive) return
    void send(key)
    input.current?.focus({ preventScroll: true })
  }
  const starter =
    task.Status === "review"
      ? "What should I check before approval?"
      : task.Status === "blocked"
        ? "How can we resolve the blocker?"
        : "What are the main risks in this task?"
  return (
    <section aria-label="Task conversation" className="grid min-w-0 gap-4 pt-3">
      <div
        ref={log}
        role="log"
        tabIndex={0}
        aria-label="Conversation history"
        aria-live="polite"
        aria-relevant="additions"
        className="task-thread grid [overflow-wrap:anywhere] min-w-0 content-start gap-5 overflow-y-auto py-1 pr-1"
      >
        {task.EarlierTurns && (
          <p className="text-center text-xs">The last 20 exchanges are kept for this task.</p>
        )}
        {turns.map((item) => (
          <Turn key={item.ID} item={item} />
        ))}
        {!turns.length && !pending && (
          <div className="grid justify-items-center gap-2 px-2 py-6 text-center">
            <MessagesSquare className="size-6 text-muted-foreground" />
            <h3 className="text-base">Ask about this task</h3>
            <p className="max-w-sm text-sm">
              Choose a teammate to discuss the criteria, the draft or an agent’s findings.
            </p>
            {!closed && s.SupportsConversation && allowed && (
              <Button
                type="button"
                disabled={inactive}
                variant="outline"
                className="mt-2 max-w-full"
                onClick={() => {
                  change({ text: starter, agent: binding!.AgentID, recipient: key })
                  input.current?.focus()
                }}
              >
                <CircleHelp />
                {starter}
              </Button>
            )}
          </div>
        )}
        {pending && !turns.some((t) => t.ID === pending.id) && (
          <div className="grid min-w-0 gap-3 [overflow-wrap:anywhere]">
            <div className="max-w-[90%] justify-self-end rounded-2xl rounded-br-sm bg-muted px-4 py-2.5 whitespace-pre-wrap">
              {pending.text}
            </div>
            <span role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
              <LoaderCircle className="size-4 motion-safe:animate-spin" />
              Waiting for {pending.name}
            </span>
          </div>
        )}
      </div>
      {value.problem && (
        <div role="alert">
          <Tag v="destructive">{value.problem}</Tag>
        </div>
      )}
      {closed ? (
        <p className="text-sm text-muted-foreground">Conversation history is read only.</p>
      ) : !s.SupportsConversation ? (
        <div>
          <Tag v="warning">Update Cude Runner to use conversations.</Tag>
        </div>
      ) : (
        <>
          {!allowed && (
            <div className="flex flex-wrap items-center justify-between gap-2">
              <Tag v="warning">
                {!keys.length
                  ? "No agents assigned"
                  : valid
                    ? "Check model access"
                    : "Select an assigned agent"}
              </Tag>
              <Button type="button" variant="outline" onClick={() => go("team")}>
                Manage team
              </Button>
            </div>
          )}
          {keys.length > 0 && (
            <form onSubmit={submit} className="grid min-w-0 gap-2.5">
              <div className="grid min-w-0 rounded-xl border border-input focus-within:ring-2 focus-within:ring-ring">
                <label htmlFor="question" className="sr-only">
                  Message {name}
                </label>
                <Textarea
                  ref={input}
                  id="question"
                  name="question"
                  autoComplete="off"
                  placeholder={"Message " + name + "…"}
                  rows={2}
                  className="min-h-[4.625rem] max-h-40 resize-none rounded-xl border-none px-4 py-3.5 shadow-none focus-visible:ring-0"
                  value={pending ? "" : value.text}
                  readOnly={!!pending || locked}
                  aria-describedby="chat-help"
                  aria-invalid={tooLong}
                  onChange={(e) =>
                    change({
                      text: e.target.value,
                      recipient: valid ? key : undefined,
                      agent: valid ? binding!.AgentID : undefined,
                      problem: undefined,
                    })
                  }
                  onKeyDown={(e) => {
                    if (
                      e.key === "Enter" &&
                      !e.nativeEvent.isComposing &&
                      (e.metaKey || e.ctrlKey)
                    ) {
                      e.preventDefault()
                      e.currentTarget.form?.requestSubmit()
                    }
                  }}
                />
                <div className="flex min-w-0 items-center gap-2 px-2.5 pb-2">
                  <div className="relative min-w-0 flex-1 basis-32 sm:max-w-56">
                    <Bot
                      className="pointer-events-none absolute top-1/2 left-2.5 z-10 size-4 -translate-y-1/2"
                      aria-hidden="true"
                    />
                    <NativeSelect
                      className="truncate border-input bg-background pl-8 text-sm"
                      aria-label="Recipient"
                      disabled={!!pending || locked}
                      value={valid ? key : ""}
                      onChange={(e) => {
                        const k = e.target.value
                        change({
                          recipient: k,
                          agent: s.Bindings?.[k]?.AgentID,
                          problem: undefined,
                        })
                        input.current?.focus()
                      }}
                    >
                      {!valid && (
                        <option value="" disabled>
                          Choose agent
                        </option>
                      )}
                      {keys.map((k) => (
                        <option key={k} value={k}>
                          {s.Bindings![k].Spec.Name}
                          {ready(s, k) ? "" : " (unavailable)"}
                        </option>
                      ))}
                    </NativeSelect>
                  </div>
                  {model && (
                    <span
                      className="hidden max-w-[42%] truncate text-xs text-muted-foreground @xl:block"
                      title={model}
                    >
                      {model}
                    </span>
                  )}
                  <Button
                    type="submit"
                    className="ml-auto"
                    disabled={!allowed || inactive || !bytes || tooLong}
                    title="Send message (Ctrl or Command + Enter)"
                    aria-label="Send message"
                  >
                    <ArrowUp />
                    <span className="hidden sm:inline">Send</span>
                  </Button>
                </div>
              </div>
              {tooLong && (
                <div role="alert">
                  <Tag v="destructive">
                    Shorten the message to 1,500 UTF-8 bytes ({bytes} used).
                  </Tag>
                </div>
              )}
              {inactive && !pending && (
                <div role="status">
                  <Tag v="neutral">
                    {s.Busy || task.Status === "running"
                      ? "Runner busy. Wait for this job to finish."
                      : "Sending is paused until the runner is ready."}
                  </Tag>
                </div>
              )}
              <details className="group min-w-0 text-xs text-muted-foreground">
                <summary className="flex cursor-pointer min-h-8 flex-wrap items-center gap-x-1.5 gap-y-1 rounded-sm marker:content-none [&::-webkit-details-marker]:hidden">
                  <Info className="size-3.5" />
                  <span className="font-medium">Task context</span>
                  <ChevronDown className="size-3.5 group-open:rotate-180" />
                  <span className="ml-auto">
                    {__PREVIEW__ ? "Simulated replies" : "Advice only"}
                  </span>
                </summary>
                <p id="chat-help" className="mt-1 leading-5">
                  Your message, project goal, task, draft, agent results and last six exchanges can
                  go to the selected agent’s configured models on{" "}
                  {s.Scheduled ? "an eligible Runner" : s.Name}. The latest 20 exchanges stay on
                  this task. Avoid secrets. Messages cannot edit or approve work.
                </p>
                {valid && (
                  <p className="mt-1">
                    {stepName(s, key)} / Spec v{binding!.Spec.Revision} /{" "}
                    {s.Scheduled
                      ? "Model and Runner selected by the Hub"
                      : binding!.Profiles.map((m) => m.Label).join(" → ") || "No models"}
                  </p>
                )}
              </details>
            </form>
          )}
        </>
      )}
    </section>
  )
}
