import type { Evaluation, State, TaskEvaluation } from "./types"

import passedTask from "../packages/contracts/verification-example.json"
import { progress } from "./feature-data"

// Synthetic projection for the disconnected review. Live views consume only Hub results.
export function sampleEvaluation(s: State): Evaluation {
  const rows = (s.Tasks || []).map((t): TaskEvaluation => {
    const f = s.Plan?.Features?.find((f) => f.TaskIDs?.includes(t.ID))
    const changes = (f?.Changes || [])
      .map((c, i) => ({ c, i }))
      .filter(({ c }) => f?.Links?.[c.Repository + "/" + c.Number]?.includes(t.ID))
    const merged = changes.filter(({ i }) => f?.Evidence?.[i]?.Commit).length
    const complete = f?.Confirmed && progress(f, s.Tasks).ready && t.Status === "accepted"
    if (complete && t.ID === passedTask.TaskID && f.ID === passedTask.FeatureID && f.Revision === 1)
      return { ...passedTask, Policy: "hybrid", Result: "Ready" }
    const ready = t.Status === "accepted" && !!t.Output
    const blocked = t.Status === "blocked" || t.Status === "rejected"
    const reason = blocked
      ? "Resolve the task feedback and run it again."
      : t.Status === "review"
        ? "Review the draft and its local checks."
        : t.Status !== "accepted"
          ? "Finish the draft and local review."
          : !changes.length
            ? "Link the task to a change in the feature scope."
            : "Verify the linked merges in Features."
    return {
      TaskID: t.ID,
      FeatureID: f?.ID || "",
      Policy: f?.Verification || s.Plan?.Verification || "hybrid",
      Current: complete ? "Completed" : t.Status === "accepted" ? "Approved locally" : t.Status,
      Result: ready
        ? "Ready"
        : blocked
          ? "Blocked"
          : (t.Status === "accepted" && merged === changes.length && merged > 0) ||
              t.Status === "review"
            ? "Unavailable"
            : "Waiting",
      Check:
        t.Check?.Label ||
        (t.Status === "accepted"
          ? "Syntax passed"
          : t.Status === "review"
            ? "Syntax unavailable"
            : blocked
              ? "Check failed"
              : "Not run"),
      Merged: merged,
      Required: changes.length,
      Matched: ready ? merged : 0,
      Reasons: ready
        ? []
        : t.Status === "accepted" && merged > 0
          ? ["Verify the approved files at the merge commit."]
          : t.Status === "review"
            ? ["Local verification is unavailable for this draft.", reason]
            : [reason],
    }
  })
  const scopes = (s.Plan?.Features || []).map((f) => {
    const Reasons: string[] = []
    if (!f.TaskIDs?.length) Reasons.push("Add the required tasks.")
    else if (f.TaskIDs.some((id) => !rows.some((r) => r.TaskID === id && r.Result === "Ready")))
      Reasons.push("Resolve outstanding task checks.")
    if (!f.FinalChanges?.length) Reasons.push("Identify the final change for this feature.")
    if (f.Changes?.some((_, i) => !f.Evidence?.[i])) Reasons.push("Verify outstanding merges.")
    return { FeatureID: f.ID, Reasons }
  })
  return {
    Scopes: scopes,
    ReadyScopes: scopes.filter((f) => !f.Reasons.length).length,
    Rows: rows,
    Current: rows.filter((r) => r.Current === "Completed").length,
    Verified: rows.filter((r) => r.Result === "Ready").length,
  }
}
