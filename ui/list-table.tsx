import { useRef, useState, useEffect, type ReactNode } from "react"
import { ListFilter, Search } from "lucide-react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "./components/ui/table"
import { routeParams, writeRouteParams } from "./route-params"
import { cn } from "./lib/utils"

type Filter<T> = {
  label: string
  all: string
  value: (row: T) => string
  options?: [string, string][]
  param?: string
}
type Column<T> = {
  title: string
  cell: (row: T) => ReactNode
  className?: string
}
type Props<T> = {
  label: string
  rows: T[]
  rowKey: (row: T) => string | number
  searchText: (row: T) => string
  filters: Filter<T>[]
  columns: Column<T>[]
  empty?: ReactNode
  summary?: ReactNode
  toolbar?: (visible: T[]) => ReactNode
  scope?: string
  searchParam?: string
  compact?: boolean
  className?: string
  renderPane?: (list: ReactNode, visible: T[], filtered: boolean, clear: () => void) => ReactNode
  selectedKey?: string
  segments?: { label: string; match: (row: T) => boolean }[]
}

// Persist only explicitly scoped page filters. Dialog filters never leave the component.
export function ListTable<T>({
  label,
  rows,
  rowKey,
  searchText,
  filters,
  columns,
  empty,
  summary,
  toolbar,
  scope,
  searchParam,
  compact,
  className,
  renderPane,
  selectedKey,
  segments,
}: Props<T>) {
  const field = useRef<HTMLInputElement>(null)
  const prefix = "list_" + scope + "_"
  const query = searchParam || prefix + "search"
  const fields = filters.map((filter, i) => ({ ...filter, key: filter.param || prefix + i }))
  const segment = prefix + "view"
  const keys = [query, ...fields.map((f) => f.key), ...(segments ? [segment] : [])]
  const [expanded, expand] = useState(false)
  useEffect(() => {
    if (!segments || !scope) return
    const restore = () => {
      const q = routeParams()
      setValues(Object.fromEntries(keys.map((k) => [k, q.get(k) || ""])))
    }
    window.addEventListener("popstate", restore)
    return () => window.removeEventListener("popstate", restore)
  }, [scope, !!segments])
  const [values, setValues] = useState<Record<string, string>>(() => {
    if (!scope) return {}
    const params = routeParams()
    return Object.fromEntries(
      keys.map((key) => {
        const value = params.get(key) || ""
        return [key, key === "connections" && value === "all" ? "" : value]
      }),
    )
  })
  function update(next: Record<string, string>) {
    setValues(next)
    if (!scope) return
    const params = routeParams()
    if (!params.has("page")) {
      if (__PREVIEW__) {
        if (segments) {
          params.set("page", "tasks")
          params.set("project", "sample~demo-01")
        } else {
          params.set("page", "integrations")
          params.set("panel", "development")
        }
      } else params.set("page", "projects")
    }
    for (const key of keys) {
      if (next[key]) params.set(key, next[key])
      else params.delete(key)
    }
    writeRouteParams(params, true)
  }
  const term = (values[query] || "").trim().toLowerCase()
  const activeTab = segments?.find((t) => t.label === values[segment])
  const matches = rows.filter(
    (row) =>
      (!term || searchText(row).toLowerCase().includes(term)) &&
      fields.every((filter) => !values[filter.key] || filter.value(row) === values[filter.key]),
  )
  const visible = activeTab ? matches.filter(activeTab.match) : matches
  const filterCount = fields.filter((f) => values[f.key]).length
  const filtered = keys.some((key) => !!values[key])
  const noun = label.toLowerCase()
  const clear = () => {
    update({})
    field.current?.focus()
  }
  const table = (
    <div
      data-slot="list"
      data-explorer={segments ? "" : undefined}
      className={cn("@container/list min-w-0 rounded-lg border bg-background", className)}
    >
      <div className="flex min-w-0 flex-wrap items-center gap-2 p-3 @2xl/list:p-4">
        <div
          className={
            segments
              ? "relative min-w-0 flex-1 @2xl/list:max-w-[22rem]"
              : "relative w-full min-w-0 @md/list:w-60"
          }
        >
          <Search
            aria-hidden="true"
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
          />
          <Input
            ref={field}
            type="search"
            autoComplete="off"
            className="pl-9"
            placeholder={"Search " + noun}
            aria-label={"Search " + noun}
            value={values[query] || ""}
            onChange={(event) => update({ ...values, [query]: event.target.value })}
            onKeyDown={(e) => {
              if (e.key === "Enter") e.preventDefault()
            }}
          />
        </div>
        {segments && (
          <Button
            aria-label={scope === "features" ? "Work item filters" : "Task filters"}
            aria-expanded={expanded}
            type="button"
            variant={expanded || filterCount ? "secondary" : "outline"}
            onClick={() => expand(!expanded)}
          >
            <ListFilter />
            Filters{filterCount ? " (" + filterCount + ")" : ""}
          </Button>
        )}
        {segments && expanded && <div className="basis-full" />}
        {(!segments || expanded) &&
          fields.map((filter) => {
            const options =
              filter.options ||
              Array.from(new Set(rows.map(filter.value).filter(Boolean)))
                .sort()
                .map((v) => [v, v])
            const value = values[filter.key] || ""
            return (
              <div
                key={filter.key}
                className="relative w-full min-w-0 @md/list:w-auto @md/list:max-w-64"
              >
                <ListFilter
                  aria-hidden="true"
                  className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
                />
                <NativeSelect
                  className="pl-9"
                  aria-label={filter.label}
                  value={value}
                  onChange={(event) => update({ ...values, [filter.key]: event.target.value })}
                >
                  <option value="">{filter.all}</option>
                  {value && !options.some(([key]) => key === value) && (
                    <option value={value}>Unavailable</option>
                  )}
                  {options.map(([key, text]) => (
                    <option key={key} value={key}>
                      {text}
                    </option>
                  ))}
                </NativeSelect>
              </div>
            )
          })}
        {filtered && (!segments || expanded) && (
          <Button variant="ghost" size="sm" type="button" onClick={clear}>
            Clear filters
          </Button>
        )}
        <span
          role="status"
          aria-atomic="true"
          className={
            segments
              ? "ml-auto text-xs text-muted-foreground tabular-nums sr-only @2xl/list:not-sr-only"
              : "ml-auto text-xs text-muted-foreground tabular-nums"
          }
        >
          {filtered
            ? visible.length + " of " + rows.length + " shown"
            : (summary ?? rows.length + (rows.length === 1 ? " result" : " results"))}
        </span>
      </div>
      {segments && (
        <div
          role="group"
          aria-label={scope === "features" ? "Work item views" : "Task views"}
          className="flex flex-wrap gap-x-4 px-4 text-sm"
        >
          {segments.map((t, i) => {
            const on = activeTab === t || (!activeTab && !i)
            return (
              <button
                key={t.label}
                type="button"
                aria-pressed={on}
                onClick={() => update({ ...values, [segment]: i ? t.label : "" })}
                className={cn(
                  "flex min-h-10 items-center gap-1.5 border-b-2 pb-1 text-[13px] font-medium",
                  on
                    ? "border-foreground"
                    : "border-transparent text-muted-foreground hover:text-foreground",
                )}
              >
                {t.label}
                <span className="text-xs tabular-nums text-muted-foreground">
                  {matches.filter(t.match).length}
                </span>
              </button>
            )
          })}
        </div>
      )}
      {toolbar && !!visible.length && (
        <div className="border-t px-3 py-2 text-sm">{toolbar(visible)}</div>
      )}
      <div
        data-compact={compact || undefined}
        className={cn("min-w-0 border-t", compact && "max-h-64 overflow-y-auto")}
      >
        <Table role="table" aria-label={label}>
          <TableHeader role="rowgroup" className="bg-muted/60">
            <TableRow role="row">
              {columns.map((column) => (
                <TableHead
                  role="columnheader"
                  key={column.title}
                  scope="col"
                  className={cn(
                    "h-9 px-4 text-xs whitespace-normal text-muted-foreground",
                    column.title === "Actions" && "text-right",
                    column.className,
                  )}
                >
                  {column.title}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody role="rowgroup">
            {visible.map((row) => (
              <TableRow
                key={rowKey(row)}
                data-state={
                  selectedKey !== undefined && rowKey(row) === selectedKey ? "selected" : undefined
                }
                role="row"
                className="relative focus-within:bg-muted/40"
              >
                {columns.map(({ title, cell, className }) => (
                  <TableCell
                    key={title}
                    role="cell"
                    className={cn(
                      "min-w-0 px-4 py-3 whitespace-normal [overflow-wrap:anywhere]",
                      title === "Actions" && "text-right",
                      className,
                    )}
                  >
                    <span
                      data-slot="cell-label"
                      aria-hidden="true"
                      className="hidden text-xs text-muted-foreground"
                    >
                      {title}
                    </span>
                    <div className="min-w-0">{cell(row)}</div>
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {!visible.length && (
          <div className="p-6 text-center text-sm text-muted-foreground">
            {rows.length ? "No matching " + noun + "." : empty || "No " + noun + " available."}
            {!!segments && filtered && (
              <div>
                <Button variant="link" type="button" onClick={clear}>
                  Clear filters
                </Button>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  )
  return renderPane ? renderPane(table, visible, filtered, clear) : table
}
