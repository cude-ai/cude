import { useState } from "react"
import { Button } from "./components/ui/button"
import { Modal, line } from "./common"
import { tools } from "./subscriptions"
import type { State, Engine, Send } from "./types"

const labels = {
  installCLI: "Install",
  updateCLI: "Update",
  removeCLI: "Remove",
  connectCLI: "Sign in",
}
type Operation = keyof typeof labels

export function ToolActions({
  admin,
  s,
  engine,
  locked,
  send,
}: {
  admin: boolean
  s: State
  engine: Engine
  locked: boolean
  send: Send
}) {
  const [op, choose] = useState<Operation | null>(null)
  const provider = tools.find((t) => t.id === engine.Key)
  if (!s.SupportsTools || !provider) return null
  const verified = s.Auth?.[engine.Key]?.Value === "ok"
  const managed = !!engine.ManagedVersion
  const button = (action: Operation) => (
    <Button
      type="button"
      aria-haspopup="dialog"
      variant={action === "removeCLI" ? "ghost" : "outline"}
      disabled={locked || (!admin && action !== "connectCLI")}
      aria-label={labels[action] + " " + engine.Label}
      onClick={() => choose(action)}
    >
      {labels[action]}
    </Button>
  )
  const body =
    op === "connectCLI"
      ? provider.tip
      : op === "removeCLI"
        ? "Remove only the cude-managed copy. Account credentials and global agent definitions will remain. Assignments may need a new model."
        : "The runner will download and verify the pinned release for its own account. Existing system installations will stay in place."
  return (
    <>
      {engine.Installed ? (
        <>
          {!verified && s.InteractiveLogin && button("connectCLI")}
          {managed &&
            engine.Release &&
            engine.ManagedVersion !== engine.Release &&
            button("updateCLI")}
          {managed && button("removeCLI")}
        </>
      ) : (
        engine.Release && button("installCLI")
      )}
      {op && (
        <Modal title={labels[op] + " · " + engine.Label} desc={body} close={() => choose(null)}>
          <div className="grid gap-1 border-y py-3 text-sm">
            <strong className="break-all">{s.Name}</strong>
            <p>
              {s.Platform} ·{" "}
              {op === "connectCLI"
                ? provider.method
                : op === "removeCLI"
                  ? engine.ManagedVersion
                  : engine.Release}
            </p>
          </div>
          {op === "installCLI" && (
            <p className="text-sm">
              Sign in after installation.{" "}
              {engine.Key === "gemini" && "This package includes a private Node.js runtime."}
            </p>
          )}
          {op === "connectCLI" && (
            <p className="text-sm">
              Use the runner terminal to finish sign-in. Credentials stay on that machine.
            </p>
          )}
          {__PREVIEW__ && (
            <p className="text-sm">Offline simulation. No software or accounts will change.</p>
          )}
          <div className={line + " justify-end"}>
            <Button variant="outline" type="button" onClick={() => choose(null)}>
              Cancel
            </Button>
            <Button
              variant={op === "removeCLI" ? "destructive" : "default"}
              type="button"
              disabled={locked}
              onClick={() => {
                choose(null)
                void send({ Op: op, Choice: engine.Key })
              }}
            >
              {__PREVIEW__
                ? op === "installCLI"
                  ? "Simulate installation"
                  : "Simulate " + labels[op].toLowerCase()
                : op === "connectCLI"
                  ? "Start sign-in"
                  : labels[op]}
            </Button>
          </div>
        </Modal>
      )}
    </>
  )
}
