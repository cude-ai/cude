import { useState } from "react"
import { Copy, Check } from "lucide-react"
import { Button } from "./components/ui/button"
import { NativeSelect } from "./components/ui/native-select"
import { tools } from "./subscriptions"
import type { ToolDefaults } from "./types"
import { Checkbox } from "./components/ui/checkbox"
import { Input } from "./components/ui/input"
import { Modal, Tag, stack, line, between } from "./common"

function Command({ title, value }: { title: string; value: string }) {
  const [state, set] = useState("")
  return (
    <div className="min-w-0 rounded-md bg-muted p-3">
      <div className={between}>
        <strong>{title}</strong>
        <Button
          variant="ghost"
          size="sm"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(value)
              set("Copied")
            } catch {
              set("Select text to copy")
            }
          }}
        >
          {state === "Copied" ? <Check /> : <Copy />}
          {state || "Copy"}
        </Button>
      </div>
      <pre className="mt-1 select-all">{value}</pre>
    </div>
  )
}

export function PairMachine({
  defaults,
  downloads,
  close,
  generate,
}: {
  defaults: ToolDefaults
  downloads: boolean
  close: () => void
  generate: () => Promise<string>
}) {
  const [selected, setSelected] = useState<string[] | null>(null)
  const [interactive, allow] = useState(true)
  const chosen = selected ?? defaults.Tools
  const flag = selected === null && defaults.Tools.length ? "organization" : chosen.join(",")
  const secure = location.protocol === "https:"
  const [mode, select] = useState(secure ? "https" : "tunnel")
  const [target, setTarget] = useState("")
  const [platform, setPlatform] = useState("linux-amd64")
  const [code, setCode] = useState(""),
    [busy, setBusy] = useState(false),
    [error, setError] = useState("")
  const port = __PREVIEW__ ? "7411" : location.port || "7341"
  const host =
    mode === "tunnel"
      ? "http://127.0.0.1:17341"
      : mode === "https"
        ? location.origin
        : "http://127.0.0.1:" + port
  const valid = /^[a-zA-Z0-9_][a-zA-Z0-9_.-]*@[a-zA-Z0-9][a-zA-Z0-9.-]*$/.test(target)
  const file = "cude-" + platform
  const download =
    "curl -fsS " +
    host +
    "/downloads/" +
    file +
    " -o " +
    file +
    "\n" +
    "curl -fsS " +
    host +
    "/downloads/SHA256SUMS -o SHA256SUMS\n" +
    "grep '  " +
    file +
    "$' SHA256SUMS | " +
    (platform.startsWith("darwin") ? "shasum -a 256" : "sha256sum") +
    " -c - && chmod +x " +
    file
  const command =
    (downloads ? "./" + file : "cude") +
    " runner join --hub " +
    host +
    (flag ? " --tools " + flag : "") +
    (interactive ? " --interactive-login" : "")
  const issue = async () => {
    setBusy(true)
    setError("")
    try {
      setCode(await generate())
    } catch {
      setCode("")
      setError("Could not create a code. Reopen the private dashboard.")
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title="Connect machine"
      desc="Start Cude Runner on the machine that will execute your agents."
      close={close}
    >
      <div className={stack + " text-sm"}>
        {__PREVIEW__ && (
          <div>
            <Tag v="neutral">Preview only / Pairing disabled</Tag>
          </div>
        )}
        <label className="grid gap-1 font-medium">
          Connection
          <NativeSelect value={mode} onChange={(e) => select(e.target.value)}>
            {!secure && <option value="tunnel">Remote machine / SSH tunnel</option>}
            {secure && <option value="https">Remote machine / HTTPS</option>}
            {!secure && <option value="local">This computer / Localhost</option>}
          </NativeSelect>
        </label>
        {mode === "tunnel" && (
          <>
            <label className="grid gap-1">
              SSH destination on the hub host
              <Input
                value={target}
                placeholder="user@hub.example.com"
                onChange={(e) => setTarget(e.target.value.trim())}
                aria-invalid={!!target && !valid}
              />
            </label>
            {target && !valid && <p role="alert">Enter a user and host in the format user@host.</p>}
            {valid ? (
              <Command
                key={target}
                title="Keep this tunnel open on the runner"
                value={
                  "ssh -NT -o ExitOnForwardFailure=yes -L 127.0.0.1:17341:127.0.0.1:" +
                  port +
                  " " +
                  target
                }
              />
            ) : (
              <p>
                The remote machine needs SSH access to the computer running the hub. Enter its
                destination for the tunnel command.
              </p>
            )}
          </>
        )}
        {(mode !== "tunnel" || valid) && (
          <>
            {downloads && (
              <>
                <label className="grid gap-1 font-medium">
                  Runner platform
                  <NativeSelect value={platform} onChange={(e) => setPlatform(e.target.value)}>
                    <option value="linux-amd64">Linux / x86-64</option>
                    <option value="linux-arm64">Linux / ARM64</option>
                    <option value="darwin-arm64">macOS / Apple Silicon</option>
                    <option value="darwin-amd64">macOS / Intel</option>
                  </NativeSelect>
                </label>
                <Command
                  key={download}
                  title="Download in a new directory and verify"
                  value={download}
                />
              </>
            )}
            <fieldset className="grid gap-3 border-y py-4">
              <legend className="px-1 font-semibold">AI tools to install</legend>
              <p>
                Choose any tools or skip this step. Cude keeps existing installations and downloads
                missing tools for the runner account.
              </p>
              <div className="grid gap-3 sm:grid-cols-2">
                {tools.map((t) => (
                  <label key={t.id} className={line}>
                    <Checkbox
                      aria-label={t.cli}
                      checked={chosen.includes(t.id)}
                      onCheckedChange={(v) =>
                        setSelected(v === true ? [...chosen, t.id] : chosen.filter((id) => id !== t.id))
                      }
                    />
                    {t.cli}
                  </label>
                ))}
              </div>
              {defaults.Tools.length > 0 &&
                (selected === null ? (
                  <p>Using the latest organization defaults each time this command starts.</p>
                ) : (
                  <Button
                    type="button"
                    className="justify-self-start"
                    variant="ghost"
                    size="sm"
                    onClick={() => setSelected(null)}
                  >
                    Use organization defaults
                  </Button>
                ))}
              <label className={line}>
                <Checkbox checked={interactive} onCheckedChange={(v) => allow(v === true)} />
                Allow sign-in prompts in this terminal
              </label>
              <p>Complete subscription sign-in separately on this machine. Session files stay here.</p>
            </fieldset>
            <Command
              key={command}
              title={mode === "tunnel" ? "Join from another runner terminal" : "Start Cude Runner"}
              value={command}
            />
            <p>
              Keep Cude Runner open. Paste the code at its prompt. Use a separate data directory for each
              runner.
            </p>
            <div className={line}>
              <Button disabled={busy || __PREVIEW__} onClick={issue}>
                {busy ? "Generating…" : code ? "Replace code" : "Generate pairing code"}
              </Button>
              {code && <code className="select-all rounded border p-2">{code}</code>}
            </div>
            {code && (
              <p role="status">
                Single use · Expires in five minutes. Close this dialog once the runner connects.
              </p>
            )}
            {error && (
              <div role="alert">
                <Tag v="destructive">{error}</Tag>
              </div>
            )}
          </>
        )}
      </div>
    </Modal>
  )
}
