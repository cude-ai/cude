import { ListTable } from "./list-table"
import { useRef, type ReactNode } from "react"
import { CheckCircle2, Circle, Info, TriangleAlert, CircleX } from "lucide-react"
import { Badge } from "./components/ui/badge"
import { stepName, ready, needsChoice, teamRoles } from "./agent-data"
import { Dialog, DialogContent, DialogTitle, DialogDescription } from "./components/ui/dialog"
import type { State, Model, Send, Page } from "./types"
export type Props = {
  s: State
  send: Send
  go: (p: Page, role?: string, agentID?: string) => void
  locked: boolean
}
export function Tag({
  v,
  children,
}: {
  v: "success" | "warning" | "destructive" | "info" | "neutral"
  children: ReactNode
}) {
  const Icon = {
    success: CheckCircle2,
    warning: TriangleAlert,
    destructive: CircleX,
    info: Info,
    neutral: Circle,
  }[v]
  return (
    <Badge variant={v}>
      <Icon aria-hidden="true" />
      {children}
    </Badge>
  )
}
export function statusLabel(value: string) {
  const label: Record<string, string> = {
    ok: "Verified",
    login: "Sign in required",
    missing: "Not installed",
    unknown: "Unverified",
    quota: "Quota reached",
    error: "Error",
    accepted: "Approved",
    running: "Running",
    review: "In review",
    backlog: "Queued",
    waiting: "Waiting for quota",
    blocked: "Blocked",
    rejected: "Changes requested",
    marker: "Detected",
    read: "Read",
    archived: "Archived",
  }
  return label[value] || "Unverified"
}
export function Status({ value }: { value: string }) {
  return (
    <Tag
      v={
        ["ok", "accepted", "read"].includes(value)
          ? "success"
          : value === "error"
            ? "destructive"
            : ["review", "running"].includes(value)
              ? "info"
              : ["login", "waiting", "quota", "rejected", "blocked"].includes(value)
                ? "warning"
                : "neutral"
      }
    >
      {statusLabel(value)}
    </Tag>
  )
}
export function fmt(t?: string) {
  return t
    ? new Date(t).toLocaleString("en-GB", {
        hour: "2-digit",
        minute: "2-digit",
        day: "numeric",
        month: "short",
      })
    : "Not checked"
}
export function label(m?: Model) {
  return m
    ? m.Label.replaceAll(" · ", " / ") +
        (m.Effort && !m.Label.includes(m.Effort) ? " / " + m.Effort : "")
    : "None selected"
}
export function Modal({
  title,
  desc,
  close,
  restoreFocusId,
  wide,
  icon,
  children,
}: {
  wide?: boolean
  icon?: ReactNode
  restoreFocusId?: string
  title: string
  desc: string
  close: () => void
  children: ReactNode
}) {
  const trigger = useRef(document.activeElement as HTMLElement | null)
  return (
    <Dialog
      open
      onOpenChange={(state) => {
        if (!state) close()
      }}
    >
      <DialogContent
        onCloseAutoFocus={(event) => {
          event.preventDefault()
          const initial = trigger.current
          const fallback = restoreFocusId ? document.getElementById(restoreFocusId) : null
          if (initial?.isConnected && initial !== document.body && !initial.matches(":disabled"))
            initial.focus()
          else if (fallback && !fallback.matches(":disabled")) fallback.focus()
          else document.getElementById("main")?.focus({ preventScroll: true })
        }}
        className={"max-h-[90dvh] overflow-y-auto sm:max-w-xl" + (wide ? " md:max-w-3xl" : "")}
      >
        <DialogTitle className="flex items-center gap-3 pr-9">
          {icon}
          {title}
        </DialogTitle>
        <DialogDescription>{desc}</DialogDescription>
        {children}
      </DialogContent>
    </Dialog>
  )
}
export const line = "flex flex-wrap items-center gap-2"
export const between = line + " justify-between"
export const stack = "grid min-w-0 gap-4"
export function Choices({ s, roles, go }: { s: State; roles: string[]; go: Props["go"] }) {
  const rows = roles.map((role) => {
    const b = s.Bindings?.[role],
      ok = ready(s, role),
      choose = needsChoice(s, role),
      useTeam = choose && teamRoles(s).includes(role)
    const message = ok
      ? "Ready"
      : !b
        ? choose
          ? useTeam
            ? "Choose an agent in Team"
            : "Choose a team after installation"
          : "No agent assigned"
        : !b.Profiles.length
          ? "Choose models"
          : "Check model access"
    return { role, b, ok, choose, useTeam, message }
  })
  return (
    <ListTable
      label="Step assignments"
      rows={rows}
      rowKey={({ role }) => role}
      searchText={({ role, b }) =>
        [stepName(s, role), b?.Spec.Name, ...(b?.Profiles || []).map(label)].join(" ")
      }
      filters={[{ label: "Filter step status", all: "All statuses", value: (row) => row.message }]}
      columns={[
        {
          title: "Step",
          cell: ({ role, b }) => (
            <>
              <strong>{b?.Spec.Name || stepName(s, role)}</strong>
              {b && (
                <p>
                  {b.Spec.Name !== stepName(s, role) ? stepName(s, role) + " · " : ""}Spec v
                  {b.Spec.Revision}
                </p>
              )}
            </>
          ),
        },
        {
          title: "Model priority",
          cell: ({ ok, b, message }) => (ok ? b!.Profiles.map(label).join(" → ") : message),
        },
        {
          title: "Status",
          cell: ({ ok, choose, useTeam, b, role }) =>
            ok ? (
              <Tag v="success">Ready</Tag>
            ) : !choose || useTeam ? (
              <button
                type="button"
                className="min-h-10 font-medium underline underline-offset-4"
                onClick={() => (useTeam ? go("team") : go("agents", role))}
              >
                {useTeam ? "Choose agent" : b ? "Configure" : "Assign agent"}
              </button>
            ) : (
              <Tag v="neutral">Pending</Tag>
            ),
        },
      ]}
    />
  )
}
