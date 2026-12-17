import type { CheckRun, Gate } from "./check-runs"
export const sampleGates: Gate[] = [
  {
    Task: "3",
    Feature: "",
    Title: "Validate search queries",
    Run: "check-43",
    Status: "failed",
    Reason: "API tests · One new failure.",
    Runnable: true,
  },
  {
    Task: "2",
    Feature: "",
    Title: "Normalize product names",
    Run: "check-42",
    Status: "passed",
    Reason: "All required checks passed.",
    Runnable: true,
  },
  {
    Task: "",
    Feature: "normalization",
    Title: "Consistent product names",
    Run: "check-41",
    Status: "stale",
    Reason: "Reviewed heads changed. Run checks again.",
    Runnable: true,
  },
]
export function sampleRun(g: Gate): CheckRun {
  const failed = g.Status === "failed",
    id = g.Run,
    elapsed = Number(id.split("-")[1]) || 44
  const date = (seconds: number) =>
    new Date(Date.now() - (45 - elapsed) * 360000 - seconds * 1000).toISOString()
  const steps = ["Type check", "Unit tests", "API tests"].map((Name, i) => ({
    Name,
    Directory: ".",
    Status: i === 2 && failed ? "failed" : "passed",
    Required: true,
    Reason: i === 2 && failed ? "One new failure." : "",
    Log: "repo-01-candidate-0" + (i + 1),
    Format: i ? "JUnit" : "",
    DurationMS: [1240, 2601, 5308][i],
    Exit: i === 2 && failed ? 1 : 0,
    ToolHash: "d".repeat(64),
    CommandHash: "e".repeat(64),
    Truncated: false,
    Coverage: i ? 85 + i : null,
    Tests: {
      Passed: [0, 51, failed ? 8 : 9][i],
      Failed: i === 2 && failed ? 1 : 0,
      Skipped: 0,
      NewFailures: i === 2 && failed ? 1 : 0,
      ExistingFailures: 0,
      Removed: 0,
      Added: i === 2 ? 1 : 0,
      Fixed: 0,
      Cases: !i
        ? []
        : i === 1
          ? [{ Name: "Trims leading whitespace", Status: "passed", Change: "", DurationMS: 13 }]
          : [
              {
                Name: "Rejects an empty query",
                Status: failed ? "failed" : "passed",
                Change: failed ? "new failure" : "added",
                DurationMS: 92,
              },
              { Name: "Returns matching products", Status: "passed", Change: "", DurationMS: 81 },
            ],
    },
  }))
  return {
    ID: id,
    Machine: "sample",
    Project: "demo-01",
    Task: g.Task,
    Feature: g.Feature,
    Title: g.Title,
    Started: date(12),
    Finished: date(0),
    Binding: "a".repeat(64),
    Environment: "b".repeat(64),
    Revisions: { [g.Task || "2"]: "c".repeat(64) },
    Status: failed ? "failed" : "passed",
    Reason: failed ? g.Reason : "All required checks passed.",
    Repositories: [
      {
        Repository: "github:1",
        Revision: 3,
        Base: "e87af31".padEnd(40, "0"),
        Tree: "af327d2".padEnd(40, "8"),
        Fingerprint: "f".repeat(64),
        Heads: null,
        Status: failed ? "failed" : "passed",
        Reason: failed
          ? "Empty queries returned HTTP 200 instead of 400."
          : "All required checks passed.",
        Steps: steps,
        Baseline: steps.map((s) => ({
          ...s,
          Status: "passed",
          Exit: 0,
          Log: s.Log.replace("candidate", "baseline"),
          Coverage: s.Coverage && s.Coverage - 1,
        })),
        QA: {
          Agent: "qa-agent",
          Model: "gpt55-high",
          Revision: 1,
          Verdict: failed ? "failed" : "verified",
          Plan: "Check valid requests and boundary cases.",
          Assessment: failed ? "The empty input case failed." : "All cases passed.",
        },
        Review: {
          Agent: "reviewer",
          Model: "codex",
          Revision: 2,
          Verdict: failed ? "changes-requested" : "approved",
          Summary: failed
            ? "Reject blank queries before searching."
            : "The change meets the criteria.",
          Findings: failed
            ? [
                {
                  Severity: "high",
                  Category: "Validation",
                  File: "src/search.ts",
                  Line: 18,
                  Description: "Whitespace bypasses validation.",
                  Recommendation: "Trim the query before checking its length.",
                  Status: "open",
                },
              ]
            : [],
        },
      },
    ],
  }
}
