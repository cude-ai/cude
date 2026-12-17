import type { Run, ExecutionPage } from "./executions"
import type { Scenario } from "./types"

export function sampleExecutions(
  state: Scenario,
  runner: string,
  project: string,
  run?: string,
  before?: string,
): ExecutionPage {
  const values = [
    ["3", "task", "review", "worktree"],
    ["4", "task", "interrupted", "snapshot"],
    ["3", "askTask", "succeeded", "temporary"],
    ["2", "task", "review", "worktree"],
    ["4", "task", "blocked", "snapshot"],
    ["1", "task", "succeeded", "temporary"],
    ["", "planTasks", "succeeded", "temporary"],
  ]
  const rows: Run[] = values.map(([task, operation, outcome, workspace], i) => {
    const start = Date.UTC(2026, 11, 17, 14, 32) - i * 1740000
    const stamp = (sec: number) => new Date(start + sec * 1000).toISOString()
    const interrupted = outcome === "interrupted"
    const running = state === "working" && i === 0
    const id = String(BigInt("1789012345000000000") - BigInt(i)) + "-" + String(i + 1).repeat(24)
    const duration = [96, 0, 9, 38, 53, 22, 17][i]
    const profiles = i === 0 ? ["claude", "codex", "gemini"] : ["codex"]
    return {
      id,
      runner,
      project,
      task,
      operation,
      workspace,
      ...(workspace !== "temporary"
        ? { repository: "github:142", baseCommit: "e328b2f3".padEnd(40, "c") }
        : {}),
      outcome: running ? "running" : outcome,
      cleanup: running ? "pending" : interrupted ? "needs-attention" : "removed",
      startedAt: stamp(0),
      endedAt: running || interrupted ? null : stamp(duration),
      interruptionDetectedAt: interrupted ? stamp(144) : undefined,
      workspaceBytes:
        running || interrupted ? null : workspace === "temporary" ? 0 : i === 0 ? 1945600 : 48640,
      attempts: profiles.map((engine, n) => {
        const open = interrupted || (running && n === 2)
        return {
          id: String(n + 1).repeat(16),
          agent: n === 2 ? "reviewer" : "developer",
          agentRevision: n === 2 ? 2 : 4,
          engine,
          model: i === 0 ? ["fable52-high", "gpt55-high", "gemini35-flash"][n] : "codex",
          startedAt: stamp([0, 5, 72][n]),
          endedAt: open ? null : stamp(i === 0 ? [5, 72, 96][n] : duration),
          outcome: open
            ? running
              ? "running"
              : "interrupted"
            : i === 0 && n === 0
              ? "quota"
              : "succeeded",
          cleanup: open ? (running ? "pending" : "needs-attention") : "removed",
          cpuMicros: open ? null : i === 0 ? [340000, 8610000, 2800000][n] : i * 340000,
          peakRSSBytes: open ? null : (i === 0 ? [58, 284, 156][n] : 124) * 1024 ** 2,
          sessionBytes: open ? null : [0, 16384, 1024][n],
        }
      }),
    }
  })
  return {
    runs:
      state === "empty" || runner !== "sample" || project !== "demo-01"
        ? []
        : rows.filter((x) => (run ? x.id === run : !before || x.id < before)),
    more: false,
    partial: false,
  }
}
