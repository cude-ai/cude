import type { Feature, ProjectStats, Task } from "./types"

export function progress(f: Feature, tasks: Task[]) {
  const members = f.TaskIDs || []
  const changes = f.Changes || []
  const approved = members.filter((id) =>
    tasks.some((t) => t.ID === id && t.Status === "accepted"),
  ).length
  const merged = changes.filter((_, i) => f.Evidence?.[i]?.Commit).length
  const ready =
    !!members.length && approved === members.length && !!changes.length && merged === changes.length
  const status = ready
    ? f.Confirmed
      ? "Completed"
      : "Ready to confirm"
    : !members.length
      ? "Planning"
      : tasks.some(
            (t) =>
              members.includes(t.ID) &&
              ["blocked", "waiting", "rejected", "error"].includes(t.Status),
          )
        ? "Needs attention"
        : approved < members.length
          ? "In development"
          : !changes.length
            ? "Needs a change"
            : "Awaiting merge"
  return { approved, merged, ready, status }
}

export function featureDone(f: Feature, tasks: Task[]) {
  return f.Confirmed && progress(f, tasks).ready
}

export function scopeDone(stats: ProjectStats) {
  return (
    !!stats.VerifiedScope &&
    !!stats.Total &&
    stats.Completed === stats.Total &&
    !!stats.FeatureCount &&
    stats.CompletedFeatures === stats.FeatureCount
  )
}
