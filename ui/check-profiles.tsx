import { useState } from "react"
import { GitCommitHorizontal, ScanSearch, Save, Undo2, Trash2 } from "lucide-react"
import { Button } from "./components/ui/button"
import { Input } from "./components/ui/input"
import { NativeSelect } from "./components/ui/native-select"
import { between, line, Tag } from "./common"
import { ListTable } from "./list-table"
import { ready } from "./agent-data"
import type { SharedResource } from "./connection-data"
import type { State, Action, CheckPolicy, CheckProfile, CheckStep } from "./types"

type Props = {
  s: State
  resources?: SharedResource[]
  repository?: string
  select: (repo: string) => void
  admin: boolean
  stale: boolean
  locked: boolean
  dispatch: (a: Action) => Promise<boolean>
}
const identity = (s: CheckStep) => JSON.stringify([s.Directory, s.Name])
const command = (s: CheckStep) =>
  [s.Command, ...(s.Args || [])]
    .map((arg) => (/^[\w@./:+-]+$/.test(arg) ? arg : JSON.stringify(arg)))
    .join(" ")
const sameCommand = (a: CheckStep, b: CheckStep) =>
  identity(a) === identity(b) && command(a) === command(b)
const mode = (s: CheckStep) => (s.Required ? "Required" : "Optional")

export function CheckProfiles(props: Props) {
  const { s, resources, stale } = props
  const profiles = s.Plan?.Profiles || {}
  const repos = (resources || []).filter(
    (r) =>
      ["github", "gitlab"].includes(r.provider) &&
      (s.Plan?.Kind !== "connected" || s.Plan.ResourceKeys?.includes(r.key)),
  )
  const keys = [...new Set([...Object.keys(profiles), ...repos.map((r) => r.key)])]
  const repo = props.repository || keys[0]
  return (
    <section className="grid min-w-0 gap-5">
      <header className={between}>
        <div className="grid gap-1">
          <h1>Check profiles</h1>
          <p className="text-sm">
            Plan repository checks for {s.Current.Name}. Scanning runs no project commands.
          </p>
        </div>
      </header>
      {stale ? (
        <p role="status">Refresh the workspace to load repository profiles.</p>
      ) : !s.SupportsProfiles ? (
        <p role="status">Update Cude Runner to discover repository checks.</p>
      ) : !keys.length ? (
        <p role="status">
          {resources
            ? "Share a GitHub or GitLab repository in Development integrations to get started."
            : "Repository access is unavailable. Check Development integrations."}
        </p>
      ) : (
        <RepositoryProfile
          key={repo}
          {...props}
          repo={repo}
          profile={Object.hasOwn(profiles, repo) ? profiles[repo] : undefined}
          connected={repos.some((r) => r.key === repo)}
          options={keys.map((key) => {
            const r = repos.find((r) => r.key === key)
            return { key, label: r ? r.label + " · " + r.product : key }
          })}
        />
      )}
    </section>
  )
}

function RepositoryProfile({
  s,
  admin,
  locked,
  repo,
  profile: p,
  connected,
  options,
  select,
  dispatch,
}: Props & {
  repo: string
  profile?: CheckProfile
  connected: boolean
  options: { key: string; label: string }[]
}) {
  const qa = ready(s, "QA Agent")
  const [branch, setBranch] = useState<string>()
  const [withQA, chooseQA] = useState<boolean>()
  const [draft, setDraft] = useState<{ policy: CheckPolicy; revision: number }>()
  const [saving, pending] = useState(false)
  const [notice, notify] = useState("")
  const [editing, setEditing] = useState(false)
  const [showNew, preview] = useState(false)
  const suggestions = [...(p?.Suggested || []), ...(p?.Advice?.Additional || [])]
  const policy: CheckPolicy = draft?.policy ||
    p?.Policy || { Regression: "all-pass", MinimumCoverage: 0, Steps: suggestions }
  const revision = p?.Revision || 0
  const outdated = !!draft && draft.revision !== revision
  const disabled = locked || saving || !connected
  const viewSuggestions = showNew && !!p?.Policy && !draft
  const readonly = disabled || !admin || outdated || viewSuggestions
  const ref = branch ?? p?.Branch ?? "main"
  const ask = withQA ?? qa
  const patch = (data: Partial<CheckPolicy>) => {
    if (readonly) return
    setDraft({ policy: { ...policy, ...data }, revision })
    notify("")
  }
  const save = async (scan: boolean) => {
    if (
      disabled ||
      outdated ||
      (scan ? !!draft || !ref.trim() || (ask && !qa) : !admin || !p || !policy.Steps.length)
    )
      return
    pending(true)
    notify("")
    try {
      if (
        await dispatch({
          Op: scan ? "scanProfile" : "saveProfile",
          Profile: {
            Repository: repo,
            Branch: scan ? ref.trim() : p!.Branch,
            Revision: revision,
            WithQA: scan && ask,
            Policy: scan ? undefined : policy,
          },
        })
      ) {
        setDraft(undefined)
        preview(false)
        notify(
          __PREVIEW__
            ? scan
              ? "Sample profile refreshed."
              : "Sample settings saved."
            : "Request sent. Check the revision when the Runner finishes.",
        )
      }
    } finally {
      pending(false)
    }
  }
  const obsolete = policy.Steps.filter(
    (step) => !suggestions.some((other) => sameCommand(step, other)),
  )
  return (
    <>
      <div className="grid min-w-0 gap-3">
        <div className="flex min-w-0 flex-wrap items-end gap-3">
          <label className="grid min-w-0 flex-[2_1_15rem] gap-1.5 text-sm font-medium">
            Repository
            <NativeSelect
              aria-label="Repository"
              className="w-full"
              disabled={saving || !!draft || editing}
              value={repo}
              onChange={(e) => select(e.target.value)}
            >
              {!options.some((o) => o.key === repo) && (
                <option value={repo}>Unavailable repository</option>
              )}
              {options.map((o) => (
                <option key={o.key} value={o.key}>
                  {o.label}
                </option>
              ))}
            </NativeSelect>
          </label>
          <label className="grid min-w-0 flex-[1_1_7rem] gap-1.5 text-sm font-medium">
            Branch
            <Input
              aria-label="Branch"
              maxLength={240}
              disabled={disabled || editing || !!draft}
              value={ref}
              onChange={(e) => setBranch(e.target.value)}
            />
          </label>
          <label className="grid min-w-0 flex-[1_1_10rem] gap-1.5 text-sm font-medium">
            Discovery
            <NativeSelect
              className="w-full"
              aria-label="Discovery"
              value={ask ? "qa" : "local"}
              disabled={disabled || editing || !!draft}
              onChange={(e) => chooseQA(e.target.value === "qa")}
            >
              <option value="qa" disabled={!qa}>
                With QA Agent
              </option>
              <option value="local">Inventory only</option>
            </NativeSelect>
          </label>
          <Button
            disabled={disabled || editing || !!draft || !ref.trim() || (ask && !qa)}
            onClick={() => save(true)}
          >
            <ScanSearch />
            {p ? "Rescan" : "Scan repository"}
          </Button>
        </div>
        {!connected ? (
          <p role="status">
            Repository access is unavailable. Refresh the shared connection before scanning or
            editing.
          </p>
        ) : (
          <p className="text-xs">
            {ask && qa
              ? "The QA model receives tool names, test counts and proposed checks. Model usage applies."
              : qa
                ? "Inventory uses the mapped local clone without a model call."
                : "Assign a QA Agent in Team to include an AI test strategy."}
          </p>
        )}
        {notice && (
          <p role="status" className="text-sm">
            {notice}
          </p>
        )}
      </div>
      {!p ? (
        <p className="rounded-lg border p-5 text-sm">
          No profile yet. Map the repository on this Runner with <code>--worktree-repo</code> and
          scan a branch.
        </p>
      ) : (
        <>
          <div className="grid min-w-0 gap-3 rounded-lg border p-4">
            <div className={between}>
              <div className={line}>
                <h2>Revision {revision}</h2>
                <span className="inline-flex min-w-0 items-center gap-1.5 text-xs">
                  <GitCommitHorizontal className="size-4 shrink-0" />
                  <code className="break-all" title={p.Commit}>
                    {p.Branch} · {p.Commit.slice(0, 10)}
                  </code>
                </span>
              </div>
              <Tag v={p.Policy ? "neutral" : "info"}>
                {p.Policy ? "Owner settings" : "Suggested settings"}
              </Tag>
            </div>
            <p className="text-sm">
              {p.Tools?.join(" · ") || "Unknown toolchain"} · {p.Tests} test{" "}
              {p.Tests === 1 ? "file" : "files"}
            </p>
            {p.Advice && (
              <div className="grid gap-1 border-t pt-3">
                <h3 className="text-sm">
                  QA strategy{" "}
                  <span className="ml-1 text-xs font-normal text-muted-foreground">
                    {p.Advice.Model} · spec v{p.Advice.SpecRevision}
                  </span>
                </h3>
                <p className="text-sm [overflow-wrap:anywhere]">{p.Advice.Strategy}</p>
              </div>
            )}
          </div>
          <div className="grid min-w-0 gap-3">
            <div className={between}>
              <h2>{viewSuggestions ? "Latest suggestions" : "Verification rules"}</h2>
              <div className={line}>
                {p.Policy && !draft && !editing && (
                  <Button variant="outline" size="sm" onClick={() => preview(!viewSuggestions)}>
                    {viewSuggestions ? "Show saved rules" : "Show suggestions"}
                  </Button>
                )}
                {draft && (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={saving || editing}
                    onClick={() => setDraft(undefined)}
                  >
                    <Undo2 />
                    Discard
                  </Button>
                )}
                {admin && !viewSuggestions && (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={
                      readonly ||
                      editing ||
                      !policy.Steps.length ||
                      JSON.stringify(policy) === JSON.stringify(p.Policy)
                    }
                    onClick={() => save(false)}
                  >
                    <Save />
                    Save rules
                  </Button>
                )}
              </div>
            </div>
            {outdated && (
              <p role="alert">
                This profile changed. Discard your draft to load the latest settings.
              </p>
            )}
            {p.Policy && !viewSuggestions && obsolete.length > 0 && (
              <p className="text-sm" role="status">
                {obsolete.length} saved checks differ from the latest suggestions. Your rules are
                unchanged.
              </p>
            )}
            {!viewSuggestions && (
              <div className="flex min-w-0 flex-wrap gap-3">
                <label className="grid min-w-0 flex-[2_1_14rem] gap-1.5 text-sm font-medium">
                  Regression policy
                  <NativeSelect
                    className="w-full"
                    aria-label="Regression policy"
                    value={policy.Regression}
                    disabled={readonly}
                    onChange={(e) =>
                      patch({ Regression: e.target.value as CheckPolicy["Regression"] })
                    }
                  >
                    <option value="all-pass">All checks must pass</option>
                    <option value="no-new-regressions">No new regressions</option>
                  </NativeSelect>
                </label>
                <label className="grid min-w-0 flex-[1_1_9rem] gap-1.5 text-sm font-medium">
                  Minimum coverage (%)
                  <Input
                    type="number"
                    aria-label="Minimum coverage"
                    min={0}
                    max={100}
                    disabled={readonly}
                    value={policy.MinimumCoverage}
                    onChange={(e) => {
                      const n = Number(e.target.value)
                      if (Number.isInteger(n) && n >= 0 && n <= 100) patch({ MinimumCoverage: n })
                    }}
                  />
                </label>
                {s.SupportsChecks && (
                  <label className="grid min-w-0 flex-[1_1_9rem] gap-1.5 text-sm font-medium">
                    Max. drop (points)
                    <Input
                      type="number"
                      aria-label="Maximum coverage drop"
                      min={0}
                      max={100}
                      disabled={readonly}
                      placeholder="Off"
                      value={policy.MaximumDrop ?? ""}
                      onChange={(e) => {
                        const n = Number(e.target.value)
                        if (Number.isInteger(n) && n >= 0 && n <= 100)
                          patch({ MaximumDrop: e.target.value === "" ? undefined : n })
                      }}
                    />
                  </label>
                )}
                {admin && (
                  <label className="grid min-w-0 flex-[1_1_11rem] gap-1.5 text-sm font-medium">
                    Requirement preset
                    <NativeSelect
                      aria-label="Apply a requirement preset"
                      value=""
                      disabled={readonly || !policy.Steps.length || editing}
                      onChange={(event) => {
                        const preset = event.target.value
                        if (!preset) return
                        patch({
                          Steps: policy.Steps.map((step) => {
                            const source = suggestions.find((item) => sameCommand(item, step))
                            if (preset === "full") return { ...step, Required: true }
                            if (!source) return step
                            return {
                              ...step,
                              Required:
                                preset === "standard"
                                  ? source.Required
                                  : source.Required &&
                                    /dependencies|lint|type.?check|check:types|vet|format/i.test(
                                      source.Name,
                                    ),
                            }
                          }),
                        })
                      }}
                    >
                      <option value="">Set requirements…</option>
                      <option value="quick">Quick · static checks</option>
                      <option value="standard">Standard · suggested</option>
                      <option value="full">Full · all required</option>
                    </NativeSelect>
                  </label>
                )}
                {s.SupportsChecks && (
                  <div className="flex flex-wrap gap-4 text-sm">
                    {(["RequireQA", "RequireReview"] as const).map((key) => (
                      <label key={key} className={line}>
                        <input
                          type="checkbox"
                          disabled={readonly}
                          checked={!!policy[key]}
                          onChange={(e) => patch({ [key]: e.target.checked })}
                        />
                        {key === "RequireQA" ? "Require QA Agent" : "Require independent review"}
                      </label>
                    ))}
                  </div>
                )}
                {admin && !editing && (
                  <Button
                    variant="outline"
                    className="self-end"
                    disabled={readonly || policy.Steps.length >= 64}
                    onClick={() => {
                      patch({})
                      setEditing(true)
                    }}
                  >
                    Add check
                  </Button>
                )}
              </div>
            )}
            {editing && admin && !viewSuggestions && (
              <CustomStep
                disabled={readonly}
                steps={policy.Steps}
                finish={(step) => {
                  if (step) patch({ Steps: [...policy.Steps, step] })
                  setEditing(false)
                }}
              />
            )}
            <ListTable
              key={viewSuggestions ? "suggested" : "policy"}
              label="Project checks"
              scope="checks"
              rows={viewSuggestions ? suggestions : policy.Steps}
              rowKey={identity}
              searchText={(step) => [step.Name, step.Directory, command(step)].join(" ")}
              filters={[
                { label: "Check requirement", all: "All requirements", value: mode },
                { label: "Directory", all: "All directories", value: (step) => step.Directory },
              ]}
              columns={[
                {
                  title: "Check",
                  cell: (step) => (
                    <strong className="font-medium [overflow-wrap:anywhere]">{step.Name}</strong>
                  ),
                },
                {
                  title: "Directory",
                  cell: (step) => <code className="break-all text-xs">{step.Directory}</code>,
                },
                {
                  title: "Command",
                  cell: (step) => (
                    <code className="whitespace-pre-wrap break-all text-xs">{command(step)}</code>
                  ),
                },
                {
                  title: "Requirement",
                  cell: (step) => (
                    <div className="flex items-center gap-1">
                      <NativeSelect
                        aria-label={step.Name + " in " + step.Directory}
                        value={mode(step)}
                        disabled={readonly}
                        onChange={(e) =>
                          patch({
                            Steps: policy.Steps.map((item) =>
                              identity(item) === identity(step)
                                ? { ...item, Required: e.target.value === "Required" }
                                : item,
                            ),
                          })
                        }
                      >
                        <option>Required</option>
                        <option>Optional</option>
                      </NativeSelect>
                      {admin && !viewSuggestions && (
                        <Button
                          size="icon"
                          variant="ghost"
                          aria-label={"Remove " + step.Name + " in " + step.Directory}
                          disabled={readonly || editing}
                          onClick={() =>
                            patch({
                              Steps: policy.Steps.filter(
                                (item) => identity(item) !== identity(step),
                              ),
                            })
                          }
                        >
                          <Trash2 />
                        </Button>
                      )}
                    </div>
                  ),
                },
              ]}
              empty="No checks yet. An administrator can add a custom check."
            />
            <p className="text-xs">
              Run saved rules in Check runs. Commands and supplemental QA tests execute with the
              Runner account’s access. Keep secrets out of arguments.
            </p>
          </div>
        </>
      )}
    </>
  )
}

function CustomStep({
  steps,
  disabled,
  finish,
}: {
  steps: CheckStep[]
  disabled: boolean
  finish: (step?: CheckStep) => void
}) {
  const [error, setError] = useState("")
  return (
    <form
      className="grid min-w-0 gap-3 rounded-lg border p-4 text-sm"
      onSubmit={(event) => {
        event.preventDefault()
        if (disabled) return
        const form = new FormData(event.currentTarget)
        const field = (key: string) => String(form.get(key) || "").trim()
        const step: CheckStep = {
          Name: field("name"),
          Directory: field("directory"),
          Command: field("executable"),
          Args: [],
          Required: true,
        }
        if (
          !step.Name ||
          !step.Command ||
          !step.Directory ||
          step.Directory.includes("\\") ||
          (step.Directory !== "." &&
            step.Directory.split("/").some((part) => ["", ".", ".."].includes(part)))
        ) {
          setError(
            "Enter a name, executable and a relative directory. Use . for the repository root.",
          )
          return
        }
        if (steps.some((other) => identity(other) === identity(step))) {
          setError("Use a unique check name in this directory.")
          return
        }
        try {
          const args = JSON.parse(field("args") || "[]")
          if (
            !Array.isArray(args) ||
            args.length > 32 ||
            args.some(
              (a) =>
                typeof a !== "string" ||
                a.includes("\0") ||
                new TextEncoder().encode(a).length > 1024,
            )
          )
            throw Error()
          step.Args = args
        } catch {
          setError('Use a JSON array with up to 32 short strings, such as ["test", "./..."].')
          return
        }
        finish(step)
      }}
    >
      <h3>Custom check</h3>
      <div className="grid min-w-0 gap-3 sm:grid-cols-2">
        <label className="grid min-w-0 gap-1">
          Check name
          <Input
            name="name"
            disabled={disabled}
            maxLength={80}
            required
            placeholder="Contract tests"
          />
        </label>
        <label className="grid min-w-0 gap-1">
          Working directory
          <Input name="directory" disabled={disabled} maxLength={240} required defaultValue="." />
        </label>
        <label className="grid min-w-0 gap-1">
          Executable
          <Input
            name="executable"
            disabled={disabled}
            maxLength={256}
            required
            placeholder="pnpm"
          />
        </label>
        <label className="grid min-w-0 gap-1">
          Arguments (JSON array)
          <Input name="args" disabled={disabled} placeholder='["run", "test:contract"]' />
        </label>
      </div>
      <p className="text-xs">
        All workspace members can read these settings. Keep secrets out of commands.
      </p>
      {error && <p role="alert">{error}</p>}
      <div className={line}>
        <Button type="submit" disabled={disabled} size="sm">
          Add to rules
        </Button>
        <Button type="button" variant="outline" size="sm" onClick={() => finish()}>
          Cancel
        </Button>
      </div>
    </form>
  )
}
