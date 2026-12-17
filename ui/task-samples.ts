import type { SharedResource } from "./connection-data"
import type { Task, Machine, Action, AgentCatalog, State } from "./types"
import { attach, pendingSteps, stepName } from "./agent-data"

const draft = `export function parseQuery(input) {
  const query = String(input ?? "").trim()

  if (!query || query.length > 120) {
    return { status: 400, error: "Invalid query" }
  }

  return { status: 200, query }
}`

export function sampleTasks(
  create: (id: string, title: string, status: string, priority: string) => Task,
): Task[] {
  const rows = [
    [
      "Add a health check",
      "accepted",
      "P3",
      "Return a 200 response when the service is available.",
    ],
    [
      "Normalize product names",
      "accepted",
      "P2",
      "Apply consistent casing and remove extra spaces before comparing names.",
    ],
    [
      "Validate search queries",
      "review",
      "P1",
      "Trim whitespace before searching.\nReturn HTTP 400 for empty queries or queries longer than 120 characters.",
    ],
    [
      "Handle duplicate results",
      "blocked",
      "P1",
      "Return each product ID only once. Preserve the highest ranked result.",
    ],
    [
      "Paginate search results",
      "backlog",
      "P1",
      "Return 20 products per page and include the next cursor.",
    ],
    [
      "Filter products by category",
      "backlog",
      "P2",
      "Match one category and retain the original sort order.",
    ],
    [
      "Sort products by relevance",
      "backlog",
      "P2",
      "Give exact matches priority over partial matches.",
    ],
    [
      "Document response errors",
      "backlog",
      "P3",
      "Include examples of invalid queries and empty result sets.",
    ],
  ]
  return rows.map(([title, status, priority, Criteria], i) => {
    const task = { ...create(String(i + 1), title, status, priority), Criteria }
    if (i === 7) {
      task.Output = "document"
      task.DependsOn = ["1", "3"]
    }
    task.DependencyReady = status === "accepted"
    if (status === "backlog") return task
    const blocked = status === "blocked",
      approved = status === "accepted"
    const messages = approved
      ? i === 0
        ? [
            "Keep the response independent of the search index.",
            "Added a health endpoint.",
            "Verified the response shape by inspection.",
          ]
        : [
            "Use a single normalization rule.",
            "Trimmed spaces before lowercasing.",
            "The comparison keeps the original display name.",
          ]
      : blocked
        ? [
            "Keep the first item for each product ID.",
            "Used one entry per ID.",
            "The source is not always sorted. Compare scores before dropping duplicates.",
          ]
        : [
            "Validate input before calling the search index.",
            "Added trimming and a length check to the query parser.",
            "The guard covers both limits. Check inputs of 120 and 121 characters before accepting.",
          ]
    task.Results = [
      {
        Role: "Solution design",
        AgentName: "Architect",
        SpecRevision: 1,
        Model: "Gemini 3.5 Flash",
        Text: messages[0],
      },
      {
        Role: "Implementation",
        AgentName: "Backend Developer",
        SpecRevision: 2,
        Model: "GPT-5.5",
        Text: messages[1],
      },
      {
        Role: "Code review",
        AgentName: "Reviewer",
        SpecRevision: 1,
        Model: "Claude Opus 5.5",
        Text: messages[2],
      },
    ]
    task.Code = approved
      ? i === 0
        ? "export const health = () => ({ status: 200 })"
        : 'export const normalize = name => name.trim().replace(/\\s+/g, " ").toLowerCase()'
      : blocked
        ? "export const unique = rows => rows.filter((row, i) => rows.findIndex(x => x.id === row.id) === i)"
        : draft
    if (status === "review") {
      const paths = ["src/search.ts", "tests/search.test.ts"]
      task.Workspace = {
        Repository: "github:1",
        Branch: "main",
        Label: "northwind/catalog-api",
        Commit: "82d61bcd87e1494b4cededc721f79a45ca1e6482",
        Revision: "sample-1",
        Paths: paths,
        Changed: paths,
      }
      task.Code = `diff --git a/src/search.ts b/src/search.ts
--- a/src/search.ts
+++ b/src/search.ts
@@ -1,5 +1,5 @@
 export function parseQuery(input: string) {
-  const query = input
-  if (!query) return { status: 400 }
+  const query = input.trim()
+  if (!query || query.length > 120) return { status: 400 }
   return { status: 200, query }
 }
diff --git a/tests/search.test.ts b/tests/search.test.ts
--- a/tests/search.test.ts
+++ b/tests/search.test.ts
@@ -1,3 +1,5 @@
 test("rejects invalid queries", () => {
   expect(parseQuery("").status).toBe(400)
+  expect(parseQuery("   ").status).toBe(400)
+  expect(parseQuery("x".repeat(121)).status).toBe(400)
 })
`
      task.Conversation = [
        {
          ID: "example-one",
          At: new Date(Date.now() - 8 * 60000).toISOString(),
          Question: "Does the length check run before or after trimming?",
          Answer:
            "After trimming. A query with 120 characters and two trailing spaces still passes. Whitespace alone returns HTTP 400.",
          AgentID: "backend",
          AgentName: "Backend Developer",
          Model: "GPT-5.5",
          Engine: "codex",
          SpecRevision: 2,
        },
        {
          ID: "example-two",
          At: new Date(Date.now() - 3 * 60000).toISOString(),
          Question: "What would you test before approving?",
          Answer:
            "Try 120 and 121 characters, then a spaces-only query. Expect 200, 400 and 400 respectively. I haven’t run these tests.",
          AgentID: "reviewer",
          AgentName: "Reviewer",
          Model: "Claude Opus 5.5",
          Engine: "claude",
          SpecRevision: 1,
        },
      ]
    }
    if (blocked) task.Decision = messages[2]
    if (approved) task.File = "accepted-" + task.ID + ".mjs"
    return task
  })
}

// Preview actions never go to the hub. They only update the fixture in memory.
export function simulateTask(
  machine: Machine,
  a: Action,
  catalog: AgentCatalog,
  resources?: SharedResource[],
) {
  const s = machine.State,
    task = s.Tasks.find((item) => item.ID === a.TaskID)
  if (!task || !s.Plan) return machine
  if (a.Op === "askTask") {
    const b = attach(s, catalog).Bindings?.[a.Recipient || ""]
    if (!b || !b.Profiles[0] || !a.MessageID || !a.Text) return machine
    const model = b.Profiles[0]
    const answers: Record<string, string> = {
      reviewer:
        "Start with the exact acceptance criteria and check one valid case and one boundary case. Verify both before approving this draft.",
      backend:
        "I would add one focused test per acceptance criterion and check the response status and body together.",
      "product-owner":
        "I would clarify the expected result for invalid input and add a concrete example to the acceptance criteria.",
      architect:
        "Keep validation separate from the search index. This makes the failure cases easier to exercise independently.",
    }
    task.Conversation = [
      ...(task.Conversation || []),
      {
        ID: a.MessageID,
        At: new Date().toISOString(),
        Question: a.Text.trim(),
        Answer:
          answers[b.Spec.ID] ||
          "I would start by checking the acceptance criteria against the current draft.",
        AgentName: b.Spec.Name,
        AgentID: b.Spec.ID,
        SpecRevision: b.Spec.Revision,
        Engine: model.Engine,
        Model: model.Label,
      },
    ]
    if (task.Conversation.length > 20) {
      task.EarlierTurns = true
      task.Conversation = task.Conversation.slice(-20)
    }
    return machine
  }
  if (a.Op === "preview-approve" && task.Status === "review") {
    task.Status = "accepted"
    task.DependencyReady = true
    task.File = "accepted-" + task.ID + (task.Workspace ? ".patch" : task.Output ? ".md" : ".mjs")
  } else if (a.Op === "preview-changes" && task.Status === "review") {
    task.Decision = a.Text || ""
    task.Status = "rejected"
  } else if (
    a.Op === "preview-run" &&
    !s.Tasks.some(
      (t) =>
        t.Status === "review" ||
        t.Status === "running" ||
        (t.Status === "waiting" && t.ID !== task.ID),
    ) &&
    task.Status !== "accepted"
  ) {
    const state: State = attach(s, catalog)
    const keys = pendingSteps(s.Plan, task)
    if (task.Status !== "waiting") task.Results = []
    task.Status = "running"
    task.Decision = ""
    for (const key of keys) {
      const b = state.Bindings?.[key]
      task.Results.push({
        Role: stepName(state, key),
        AgentName: b?.Spec.Name,
        SpecRevision: b?.Spec.Revision,
        Model: b?.Profiles[0]?.Label || "Unavailable",
        Text: "Sample output for layout review. No agent ran.",
      })
    }
    task.Code = task.Output
      ? "# Example " + task.Output + "\nReview the criteria. No tests were run in this preview."
      : "// Example module for this preview only.\nexport const sample = true"
    task.Workspace = undefined
    if (a.Checkout) {
      const x = a.Checkout
      task.Workspace = {
        ...x,
        Label: resources?.find((r) => r.key === x.Repository)?.label || x.Repository,
        Commit: "82d61bcd87e1494b4cededc721f79a45ca1e6482",
        Changed: x.Paths,
        Revision: "sample-2",
      }
      task.Code = x.Paths.map(
        (p) =>
          "diff --git a/" +
          p +
          " b/" +
          p +
          "\n--- a/" +
          p +
          "\n+++ b/" +
          p +
          "\n@@ -1 +1 @@\n-Previous example\n+Updated example\n",
      ).join("")
    }
    task.Check = {
      Revision: task.Workspace?.Revision || "example-rev",
      Status: task.Workspace ? "unavailable" : "pass",
      Label: task.Workspace ? "Syntax unavailable" : task.Output ? "Text checked" : "Syntax passed",
    }
    task.Status = "review"
  }
  return machine
}
