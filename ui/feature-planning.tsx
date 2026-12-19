import { useState } from "react"
import { ClipboardCheck, ListPlus, Network, Send, UserRound } from "lucide-react"
import type { Action, Feature, Task } from "./types"
import { Button } from "./components/ui/button"
import { Textarea } from "./components/ui/textarea"
import { between, line, Modal, stack, Tag } from "./common"
import { ListTable } from "./list-table"

type Props = {
  feature: Feature
  tasks: Task[]
  locked: boolean
  admin: boolean
  submit: (a: Action) => Promise<boolean>
}
export function Planning({ feature, tasks, admin, locked, submit }: Props) {
  const proposal = feature.Proposal
  const [editing, edit] = useState(false)
  const [feedback, write] = useState("")
  const [question, select] = useState<Task>()
  const [answer, setAnswer] = useState("")
  const send = async (a: Action) => {
    if (await submit({ ...a, FeatureID: feature.ID })) {
      edit(false)
      write("")
      select(undefined)
      setAnswer("")
    }
  }
  const canRequest = !feature.Review && !feature.Decision && tasks.length < 30
  const items = (proposal?.Items || []).map((item, i) => ({ ...item, number: i + 1 }))
  const questions = tasks.filter((t) => t.Escalated && t.Brief?.Feature === feature.ID)
  if (!canRequest && !proposal && !questions.length) return null
  const request =
    proposal && !admin ? null : (
      <Button
        size="sm"
        disabled={locked || !canRequest}
        variant="outline"
        onClick={() => edit(true)}
      >
        <Network />
        {proposal ? "Revise plan" : "Draft plan"}
      </Button>
    )
  const decide = (choice: string) =>
    send({ Op: "decidePlan", Choice: choice, Manifest: proposal?.ID })
  return (
    <section aria-label="Feature planning" className={stack}>
      {questions.length > 0 && (
        <ListTable
          label="Open questions"
          rows={questions}
          rowKey={(t) => t.ID}
          searchText={(t) => t.Title + " " + t.Decision}
          filters={[
            { label: "Question priority", all: "All priorities", value: (t) => t.Priority },
          ]}
          columns={[
            { title: "Task", cell: (t) => t.Title },
            { title: "Decision needed", cell: (t) => t.Decision },
            {
              title: "Actions",
              cell: (t) =>
                admin ? (
                  <Button size="sm" disabled={locked} onClick={() => select(t)}>
                    Answer
                  </Button>
                ) : (
                  "Waiting for admin"
                ),
            },
          ]}
        />
      )}
      {question && (
        <Modal
          title="Answer a task question"
          desc={question.Title}
          close={() => {
            select(undefined)
            setAnswer("")
          }}
          icon={<UserRound />}
        >
          <div className={stack}>
            <p className="text-sm">{question.Decision}</p>
            <label className="grid gap-2 text-sm">
              Administrator response
              <Textarea
                autoFocus
                maxLength={1200}
                value={answer}
                onChange={(e) => setAnswer(e.target.value)}
              />
            </label>
            <Button
              disabled={
                locked ||
                !answer.trim() ||
                !questions.some((t) => t.ID === question.ID && t.Decision === question.Decision)
              }
              onClick={() => send({ Op: "resolveBlock", TaskID: question.ID, Text: answer })}
            >
              Save response
            </Button>
            <p className="text-xs text-muted-foreground">
              Start the task again when you are ready.
            </p>
          </div>
        </Modal>
      )}
      {editing && (
        <Modal
          title={proposal ? "Revise plan" : "Draft a development plan"}
          desc={feature.Title}
          icon={<Network />}
          close={() => edit(false)}
        >
          <form
            className={stack}
            onSubmit={(e) => {
              e.preventDefault()
              void send({ Op: "planTasks", Text: feedback.trim() })
            }}
          >
            <p className="text-sm">
              The Product Owner proposes up to six new tasks. The Architect orders the work and
              identifies dependencies. Review their proposal before adding anything to the backlog.
            </p>
            {proposal?.Question && <p className="text-sm font-medium">{proposal.Question}</p>}
            <label className="grid gap-2 text-sm font-medium">
              {proposal ? "Feedback for the next plan" : "Additional context (optional)"}
              <Textarea
                autoFocus
                maxLength={1200}
                value={feedback}
                onChange={(e) => write(e.target.value)}
                placeholder="Describe constraints, decisions or missing requirements."
              />
            </label>
            <p className="text-xs text-muted-foreground">
              Uses the assigned models and their subscription quota.{" "}
              {proposal ? "The new proposal replaces this draft." : ""}
            </p>
            <div className={line + " justify-end"}>
              <Button type="button" variant="outline" onClick={() => edit(false)}>
                Cancel
              </Button>
              <Button disabled={locked || !canRequest || (!!proposal && !feedback.trim())}>
                <Send />
                Request plan
              </Button>
            </div>
          </form>
        </Modal>
      )}
      {proposal ? (
        <div className="grid min-w-0 gap-4 rounded-lg border p-4">
          <div className={between}>
            <div className={line}>
              <ClipboardCheck className="size-4" aria-hidden />
              <h2 className="text-base">Proposed plan</h2>
              <Tag v={proposal.Question ? "warning" : "info"}>
                {proposal.Question ? "Decision needed" : "Awaiting review"}
              </Tag>
            </div>
            <span className="text-xs text-muted-foreground">
              Round {proposal.Rounds} · Scope v{feature.Revision}
            </span>
          </div>
          <div className="grid min-w-0 gap-4 rounded-md bg-muted/50 p-4 text-sm sm:grid-cols-2">
            <div className="grid min-w-0 content-start gap-1.5">
              <h3 className="flex items-center gap-2 text-sm font-medium">
                <UserRound className="size-4" />
                Product Owner
              </h3>
              <p className="whitespace-pre-wrap wrap-anywhere">{proposal.Outcome}</p>
            </div>
            <div className="grid min-w-0 content-start gap-1.5">
              <h3 className="flex items-center gap-2 text-sm font-medium">
                <Network className="size-4" />
                Architect
              </h3>
              <p className="whitespace-pre-wrap wrap-anywhere">{proposal.Design}</p>
              {proposal.Cause && <p>Proposed cause · {proposal.Cause}</p>}
              {proposal.Fix && <p>Proposed fix · {proposal.Fix}</p>}
            </div>
          </div>
          {proposal.Question ? (
            <p className="text-sm font-medium wrap-anywhere">{proposal.Question}</p>
          ) : (
            <ListTable
              key={proposal.ID}
              label="Proposed tasks"
              compact
              rows={items}
              rowKey={(i) => i.number}
              searchText={(i) => [i.Title, i.Criteria, i.Approach, i.Repository].join(" ")}
              filters={[
                { label: "Proposed priority", all: "All priorities", value: (i) => i.Priority },
              ]}
              columns={[
                {
                  title: "Task and acceptance criteria",
                  cell: (i) => (
                    <div className="grid min-w-0 gap-1">
                      <strong className="font-medium">
                        {i.number}. {i.Title}
                      </strong>
                      <p className="text-xs text-muted-foreground">{i.Criteria}</p>
                    </div>
                  ),
                },
                {
                  title: "Approach",
                  cell: (i) => (
                    <div className="grid gap-1">
                      <span>{i.Approach}</span>
                      <span className="text-xs capitalize text-muted-foreground">
                        {i.Repository || i.Output || "Module"} · {i.Priority}
                      </span>
                    </div>
                  ),
                },
                {
                  title: "Depends on",
                  cell: (i) => i.After?.map((n) => "#" + n).join(", ") || "None",
                },
              ]}
              renderPane={(list, visible, filtered, clear) => (
                <div className="grid min-w-0 gap-4">
                  {list}
                  {admin && (
                    <div className={between}>
                      <span className="text-xs text-muted-foreground">
                        Start development separately after adding tasks.
                      </span>
                      {filtered && visible.length !== items.length ? (
                        <Button size="sm" variant="outline" onClick={clear}>
                          Show all tasks to approve
                        </Button>
                      ) : (
                        <Button
                          disabled={locked || !items.length}
                          size="sm"
                          onClick={() => decide("adopt")}
                        >
                          <ListPlus />
                          Add {items.length} {items.length === 1 ? "task" : "tasks"} to backlog
                        </Button>
                      )}
                    </div>
                  )}
                </div>
              )}
            />
          )}
          <div className={between}>
            <div className={line}>
              {request}
              {admin && (
                <Button
                  disabled={locked}
                  variant="ghost"
                  size="sm"
                  onClick={() => decide("discard")}
                >
                  Discard plan
                </Button>
              )}
            </div>
            {!admin && (
              <span className="text-sm text-muted-foreground">
                An administrator must accept or discard the plan.
              </span>
            )}
          </div>
        </div>
      ) : (
        canRequest && (
          <div className={between + " rounded-lg border p-4"}>
            <div className="grid gap-1">
              <h2 className="text-base">Development plan</h2>
              <p className="text-sm text-muted-foreground">
                Ask the Product Owner and Architect for tasks and dependencies.
              </p>
            </div>
            {request}
          </div>
        )
      )}
    </section>
  )
}
