import { useState } from "react"
import { AlertCircle, Download, FileCode2, GitBranch, GitCommitHorizontal } from "lucide-react"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { Textarea } from "./components/ui/textarea"
import { Input } from "./components/ui/input"
import { ProviderLogo } from "./provider-logo"
import { cn } from "./lib/utils"
import type { SharedResource } from "./connection-data"
import type { Checkout, State, Task } from "./types"

const sourcePath =
  /^([a-zA-Z0-9_][a-zA-Z0-9_.-]*\/)*[a-zA-Z0-9_][a-zA-Z0-9_.-]*\.(c|cc|cpp|cs|css|go|h|hpp|html|java|js|jsx|kt|md|mjs|php|py|rb|rs|scss|sql|swift|ts|tsx|vue)$/
function pathError(paths: string[]) {
  if (paths.length > 8) return "Choose up to eight files."
  if (new Set(paths.map((p) => p.toLowerCase())).size !== paths.length)
    return "Remove duplicate paths."
  if (
    paths.some(
      (p) =>
        p.length > 200 ||
        !sourcePath.test(p) ||
        /secret|credential|private[-_]?key|password|token|(^|\/)env\.|\.\.|\.\//i.test(p),
    )
  )
    return "Use relative source or Markdown paths. Hidden files, sensitive names and spaces are not supported."
  return ""
}

export function useCheckout(s: State, task?: Task, resources?: SharedResource[]) {
  const w = task?.Workspace
  const pinned = task?.Status === "waiting"
  const [mode, setMode] = useState(w ? "repo" : "module")
  const [key, setKey] = useState(w?.Repository || "")
  const [branch, setBranch] = useState(w?.Branch || "main")
  const [paths, setPaths] = useState(w?.Paths.join("\n") || "")
  const options = resources?.filter(
    (x) =>
      ["github", "gitlab"].includes(x.provider) &&
      (s.Plan?.Kind !== "connected" || s.Plan.ResourceKeys?.includes(x.key)),
  )
  const selected = options?.find((x) => x.key === key)
  const checkout: Checkout | undefined =
    mode === "repo"
      ? {
          Repository: key,
          Branch: branch.trim(),
          Paths: paths
            .split("\n")
            .map((p) => p.trim())
            .filter(Boolean),
        }
      : undefined
  const unavailable = !s.SupportsWorkspaces
    ? "Update Cude Runner for repository access."
    : !options
      ? "Repository access unavailable. Check Development integrations."
      : !options.length
        ? "Share a current GitHub or GitLab repository in Development integrations."
        : key && !selected
          ? "This repository is no longer shared. Refresh its access in Development integrations."
          : ""
  const invalid = checkout && pathError(checkout.Paths)
  const blocked =
    !!checkout &&
    (!!unavailable || !selected || !checkout.Branch || !checkout.Paths.length || !!invalid)
  const fields = (
    <div className="grid min-w-0 gap-4 text-sm [&_[data-slot=native-select-wrapper]]:w-full [&_[data-slot=native-select-wrapper]]:min-w-0">
      <label className="grid gap-1.5">
        Source
        <NativeSelect
          aria-label="Source"
          value={mode}
          disabled={pinned}
          onChange={(e) => setMode(e.target.value)}
        >
          <option value="module">Standalone module · index.mjs</option>
          <option value="repo" disabled={!s.SupportsWorkspaces}>
            Repository files
          </option>
        </NativeSelect>
      </label>
      {checkout && (
        <>
          <div className="grid min-w-0 gap-3 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
            <label className="grid min-w-0 gap-1.5">
              Repository
              <NativeSelect
                aria-label="Repository"
                required
                disabled={pinned || !options?.length}
                value={selected ? key : ""}
                onChange={(e) => setKey(e.target.value)}
              >
                <option value="">
                  {key && !selected ? "Access unavailable" : "Select a repository"}
                </option>
                {options?.map((x) => (
                  <option key={x.key} value={x.key}>
                    {x.product} · {x.label}
                  </option>
                ))}
              </NativeSelect>
            </label>
            <label className="grid gap-1.5">
              Branch
              <Input
                name="branch"
                required
                maxLength={240}
                value={branch}
                disabled={pinned}
                onChange={(e) => setBranch(e.target.value)}
              />
            </label>
          </div>
          <label className="grid gap-1.5">
            File paths
            <Textarea
              aria-label="File paths"
              placeholder={"src/search.ts\ntests/search.test.ts"}
              rows={3}
              className="max-h-40 font-mono text-[13px]"
              maxLength={1800}
              required
              disabled={pinned}
              value={paths}
              aria-invalid={!!invalid}
              aria-describedby="path-help"
              onChange={(e) => setPaths(e.target.value)}
            />
            <span id="path-help" className="text-xs font-normal text-muted-foreground">
              One existing source file per line. Up to 8 files and 24 KiB total.
            </span>
          </label>
          {pinned && w && (
            <p className="break-all">Resume at {w.Commit}. Edit the task to change the source.</p>
          )}
          <p className="text-[13px] leading-5 text-muted-foreground">
            Selected files go to the runner and assigned models. Exclude secrets. Approval saves a
            local patch and leaves the repository unchanged.
          </p>
        </>
      )}
      {((checkout && (invalid || unavailable)) || !s.SupportsWorkspaces) && (
        <p role="status" className="flex items-start gap-2 text-sm">
          <AlertCircle className="mt-0.5 size-4 shrink-0" />
          {invalid || unavailable}
        </p>
      )}
    </div>
  )
  return { checkout, blocked, fields }
}

export function RepositoryDraft({ task }: { task: Task }) {
  const w = task.Workspace!
  const [path, select] = useState("")
  const sections = task.Code.split("\ndiff --git ")
  const chosen = w.Changed.includes(path) ? path : ""
  const download = () => {
    const link = document.createElement("a")
    const url = URL.createObjectURL(new Blob([task.Code], { type: "text/x-patch" }))
    link.href = url
    link.download = "accepted-" + task.ID + ".patch"
    link.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
  return (
    <section aria-label="Repository changes" className="grid min-w-0 gap-2.5">
      <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2 text-[13px]">
        <span className="flex min-w-0 items-center gap-2 font-medium [overflow-wrap:anywhere]">
          <ProviderLogo brand={w.Repository.startsWith("github:") ? "github" : "gitlab"} />
          {w.Label}
        </span>
        <span className="flex min-w-0 items-center gap-1.5 [overflow-wrap:anywhere]">
          <GitBranch className="size-4 shrink-0 text-muted-foreground" />
          {w.Branch}
        </span>
        <details className="min-w-0">
          <summary className="flex cursor-pointer items-center gap-1.5 font-mono underline-offset-4 hover:underline">
            <GitCommitHorizontal className="size-4 text-muted-foreground" />
            {w.Commit.slice(0, 9)}
            <span className="sr-only">Show base commit</span>
          </summary>
          <code className="block break-all">{w.Commit}</code>
        </details>
      </div>
      <div className="flex min-w-0 flex-wrap items-center justify-between gap-2">
        <h3 className="mr-auto font-semibold">
          {w.Changed.length} {w.Changed.length === 1 ? "file" : "files"} changed
        </h3>
        {task.Status === "accepted" && !__PREVIEW__ ? (
          <Button size="sm" variant="outline" type="button" onClick={download}>
            <Download />
            Download patch
          </Button>
        ) : (
          <span className="text-xs text-muted-foreground">
            {task.File ? "Approved locally" : "Proposed version"}
          </span>
        )}
        {w.Changed.length > 1 && (
          <div className="min-w-0 [&_[data-slot=native-select-wrapper]]:max-w-full">
            <NativeSelect
              size="sm"
              aria-label="Show changes in"
              value={chosen}
              onChange={(e) => select(e.target.value)}
            >
              <option value="">All files</option>
              {w.Changed.map((p) => (
                <option key={p}>{p}</option>
              ))}
            </NativeSelect>
          </div>
        )}
      </div>
      {sections.map((section, i) => {
        const file = w.Changed[i]
        if (chosen && chosen !== file) return null
        const lines = section.split("\n").slice(3, i === sections.length - 1 ? -1 : undefined)
        return (
          <section key={file} className="min-w-0 overflow-hidden rounded-lg border">
            <h4 className="flex min-w-0 items-center gap-2 border-b bg-muted/50 px-3 py-2 font-mono text-[13px] font-medium [overflow-wrap:anywhere]">
              <FileCode2 className="size-4 shrink-0 text-muted-foreground" />
              {file}
            </h4>
            <pre
              tabIndex={0}
              aria-label={"Changes in " + file}
              className="min-w-0 overflow-auto text-[13px] leading-[1.375rem] whitespace-pre-wrap [overflow-wrap:anywhere]"
            >
              {lines.map((l, n) => (
                <span
                  key={n}
                  className={cn(
                    "block px-3",
                    l.startsWith("+")
                      ? "bg-success text-success-foreground"
                      : l.startsWith("-")
                        ? "bg-destructive/15 text-foreground dark:bg-destructive/30"
                        : l.startsWith("@@")
                          ? "border-b text-xs leading-6 text-muted-foreground"
                          : "",
                  )}
                >
                  {l || " "}
                </span>
              ))}
            </pre>
          </section>
        )
      })}
    </section>
  )
}
