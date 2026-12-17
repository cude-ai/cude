const { readFileSync } = require("node:fs")
const { strict: assert } = require("node:assert")
const { JSDOM, VirtualConsole } = require("jsdom")
const wait = (ms = 55) => new Promise((resolve) => setTimeout(resolve, ms))
const preview = readFileSync("ui/preview/cude-DR24-v1.0.html", "utf8")
const hosted = readFileSync("ui/dist/index.html", "utf8").replace(
  '<script src="/app.js"></script>',
  () => "<script>" + readFileSync("ui/dist/app.js", "utf8") + "</script>",
)
for (const css of [readFileSync("ui/dist/app.css", "utf8"), preview.split("</style>")[0]]) {
  for (const rule of [
    "grid-template-columns:12.25rem minmax(0,1fr)",
    "grid-template-columns:13.25rem minmax(0,1fr)",
    "height:calc(100dvh - var(--header-height))",
    "max-width:86rem",
    "container:list/inline-size",
    "@container list",
  ])
    assert(css.includes(rule), "Missing compiled rule " + rule)
}
console.log(
  "PASS Compiled CSS / both sidebar columns, full-height rail, independent page width, responsive list rules in both builds",
)
const machine = {
  Online: true,
  Pending: false,
  State: {
    ID: "build",
    Name: "build-node-02",
    Platform: "linux / arm64",
    Version: 1,
    Engines: [{ Key: "codex", Label: "Codex", Installed: true, Login: "codex login" }],
    Auth: {},
    Models: [],
    Current: { ID: "" },
    Projects: [],
    Events: [],
    Phase: "choose",
    SupportsAgents: true,
  },
}
async function test(offline, width, theme, entry = "machine") {
  let requests = []
  const errors = []
  const logger = new VirtualConsole()
  logger.on("jsdomError", (e) => {
    if (e.type !== "css parsing") errors.push(e.message.slice(0, 125))
  })
  logger.on("error", (e) => errors.push(String(e).slice(0, 125)))
  const dom = new JSDOM(offline ? preview : hosted, {
    virtualConsole: logger,
    url: offline
      ? "file:///cude-DR24-v1.0.html" +
        (entry === "machine"
          ? "#page=machine&machine=build&panel=auth"
          : entry === "landing"
            ? "#page=integrations&panel=development"
            : entry === "conversation"
              ? "#page=tasks&project=sample~demo-01&task=3&inspect=conversation"
              : "#page=integrations&panel=ai")
      : "http://127.0.0.1:7411/?" +
        (entry === "machine" ? "page=machine&machine=build&panel=agents" : entry),
    runScripts: "dangerously",
    pretendToBeVisual: true,
    beforeParse(w) {
      w.matchMedia = () => ({ matches: theme === "dark" })
      w.innerWidth = width
      w.scrollTo = () => {}
      w.structuredClone = structuredClone
      w.TextEncoder = TextEncoder
      w.HTMLElement.prototype.scrollIntoView = () => {}
      w.PointerEvent = w.MouseEvent
      w.ResizeObserver = class {
        observe() {}
        disconnect() {}
        unobserve() {}
      }
      w.fetch = async (path) => {
        requests.push(path)
        if (path === "/api/integrations") {
          if (entry.includes("delay")) await wait(320)
          return {
            ok: true,
            status: 200,
            json: async () => ({
              Version: 1,
              Providers: [
                {
                  Provider: "github",
                  Connected: true,
                  Org: "",
                  Resources: [{ ID: "1", Name: "example", Group: "Sample" }],
                  Selected: ["1"],
                  Checked: "",
                  Stale: false,
                  Partial: false,
                  Missing: [],
                  Scope: "",
                  Callback: "",
                },
              ],
            }),
          }
        }
        return {
          ok: true,
          status: 200,
          json: async () =>
            structuredClone({
              Machines: [machine],
              Catalog: { Version: 1, Agents: [], Assignments: [], Teams: [] },
              Downloads: true,
            }),
        }
      }
    },
  })
  const d = dom.window.document
  const q = (s) => d.querySelector(s)
  const click = async (el) => {
    assert(el, "button missing")
    assert(!el.disabled, "Disabled " + el.textContent)
    el.focus()
    el.click()
    await wait()
  }
  const byText = (t, root = d) =>
    Array.from(root.querySelectorAll("button")).find((el) => el.textContent.trim() === t)
  const press = async (t) => click(byText(t, q("[role=dialog]") || d))
  const change = async (el, v) => {
    assert(el)
    el.value = v
    el.dispatchEvent(new dom.window.Event("change", { bubbles: true }))
    await wait()
  }
  const scenario = async (v) => change(q('select[aria-label="Preview state"]'), v)
  const sidebar = (label) => q('nav[aria-label="Machine settings"] button[aria-label="' + label + '"]')
  const tool = (name) => q('#machine-panel button[aria-label="' + name + '"]')
  const panel = () => q("#machine-panel").textContent
  const dialog = () => q("[role=dialog]")
  const expectPanel = (label) => assert.equal(sidebar(label).getAttribute("aria-current"), "page")
  const escape = async () => {
    d.activeElement.dispatchEvent(
      new dom.window.KeyboardEvent("keydown", {
        key: "Escape",
        code: "Escape",
        bubbles: true,
        cancelable: true,
      }),
    )
    await wait()
  }
  try {
    await wait(120)
    assert.deepEqual(errors, [])
    assert.equal(d.documentElement.classList.contains("dark"), theme === "dark")
    const favicon = q('link[rel="icon"][type="image/svg+xml"]')
    if (offline) {
      assert.match(favicon.href, /^data:image\/svg\+xml;base64,/)
      assert.match(q('aside [aria-label="cude projects"] img').src, /^data:image\/svg\+xml/)
    } else {
      assert.equal(favicon.getAttribute("href"), "/brands/cude-icon.svg")
      assert.equal(q('link[rel="apple-touch-icon"]').getAttribute("href"), "/brands/cude-icon.png")
      const brand = () => q('aside [aria-label="cude projects"] img').getAttribute("src")
      const logo = (dark) => "/brands/cude-ai" + (dark ? "-dark" : "") + ".svg"
      assert.equal(brand(), logo(theme === "dark"))
      if (entry === "machine" && theme === "light") {
        await click(q('[aria-label="Switch to dark mode"]'))
        assert.equal(brand(), logo(true))
        await click(q('[aria-label="Collapse sidebar"]'))
        assert.equal(brand(), favicon.getAttribute("href"))
        await click(q('[aria-label="Switch to light mode"]'))
        await click(q('[aria-label="Expand sidebar"]'))
        assert.equal(brand(), logo(false))
      }
    }
    function assertSplit(id, rail) {
      const content = q("#" + id)
      assert(content && content.querySelector("h1"), "Place the page heading in the right column")
      assert.equal(q("main h1"), content.querySelector("h1"))
      const layout = content.closest('[data-slot="feature-layout"]')
      assert(layout)
      const sidebar = layout.firstElementChild
      assert.equal(sidebar.getAttribute("data-slot"), "secondary-sidebar")
      assert.equal(sidebar.firstElementChild, q(rail))
      assert(sidebar.className.includes("sticky") && sidebar.className.includes("border-r"))
      assert(content.className.includes("mx-auto") && content.className.includes("max-w-"))
      for (let node = layout; node; node = node.parentElement) {
        assert(
          !/max-w-|mx-auto|\bpx-/.test(node.className),
          "No width cap, margin or padding around the rail",
        )
        if (node.id === "main") break
      }
      assert.equal(content.parentElement, layout)
      assert(layout.className.includes("md:grid-cols-"))
      assert(sidebar.className.includes("md:block"))
    }
    if (entry === "conversation") {
      const log = () => q('[aria-label="Conversation history"]').textContent
      assert(log().includes("Backend Developer") && log().includes("Reviewer"))
      assert(!q("pre"))
      await change(q('[aria-label="Recipient"]'), "planned.1.draft")
      const el = q("#question")
      assert.equal(d.activeElement, el)
      Object.getOwnPropertyDescriptor(dom.window.HTMLTextAreaElement.prototype, "value").set.call(
        el,
        "What do we test next?",
      )
      el.dispatchEvent(new dom.window.Event("input", { bubbles: true }))
      await wait()
      await click(q('[aria-label="Send message"]'))
      await wait(240)
      assert(log().includes("What do we test next?"))
      assert.equal(q("#question").value, "")
      assert.equal(requests.length, 0)
      assert.deepEqual(errors, [])
      console.log(
        "PASS Offline task conversation / agent selection, draft, local reply, no requests at " + width,
      )
      return
    }
    if (entry === "landing") {
      assertSplit("integration-content", 'nav[aria-label="Integration pages"]')
      assert.equal(q("main h1").textContent, "Development resources")
      assert.equal(
        q('[aria-label="Integration pages"] [aria-current="page"]').textContent,
        "Development",
      )
      assert(q("#provider-figma"))
      assert.equal(requests.length, 0)
      console.log("PASS Offline integrations / Development resources and Figma with left navigation")
      return
    }
    if (entry === "lists") {
      const byLabel = (label) => q('[aria-label="' + label + '"]')
      const table = (label) => {
        const el = q('table[aria-label="' + label + '"]')
        assert(el, label + " table missing")
        const list = el.closest('[data-slot="list"]')
        assert(
          list.querySelector("input[type=search]") &&
            (list.querySelector("select") || list.querySelector('[aria-label="Task filters"]')),
        )
        assert(el.querySelector("th[scope=col]"))
        const ids = Array.from(d.querySelectorAll("[id]"), (el) => el.id)
        assert.equal(new Set(ids).size, ids.length, "unique element IDs")
        return el.querySelectorAll("tbody tr")
      }
      const search = async (label, term) => {
        const el = byLabel("Search " + label)
        assert(el, label + " missing search")
        el.focus()
        Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, "value").set.call(
          el,
          term,
        )
        el.dispatchEvent(new dom.window.Event("input", { bubbles: true }))
        await wait()
        assert.equal(d.activeElement, el)
      }
      const nav = async (name) => click(q('aside nav button[aria-label="' + name + '"]'))
      assert.equal(table("Subscriptions").length, 4)
      assert.equal(d.querySelectorAll("main table [data-brand]").length, 4)
      await search("subscriptions", "codeX")
      assert.equal(table("Subscriptions").length, 1)
      await press("Clear filters")
      assert.equal(d.activeElement, byLabel("Search subscriptions"))
      await click(byLabel("Manage OpenCode"))
      assert(table("Installed machines").length >= 2)
      await click(byLabel("Select build-node-02"))
      await search("installed machines", "edge")
      assert(!byLabel("Select build-node-02"))
      await press("Clear filters")
      assert.equal(byLabel("Select build-node-02").getAttribute("aria-checked"), "true")
      await escape()
      await click(byLabel("Development"))
      assert.equal(table("Integrations").length, 6)
      const brands = () =>
        Array.from(d.querySelectorAll("main table [data-brand]"), (el) => el.dataset.brand).sort()
      assert.deepEqual(brands(), ["azure", "cloudflare", "figma", "github", "gitlab", "infisical"])
      await click(byLabel("Connect Figma"))
      assert.match(dialog().textContent, /file_metadata:read/)
      assert.match(dialog().textContent, /oauth\/figma\/callback/)
      await press("Simulate connection")
      const addLink = async (link) => {
        const input = q("#figma-file-link")
        Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, "value").set.call(
          input,
          link,
        )
        input.dispatchEvent(new dom.window.Event("input", { bubbles: true }))
        await wait()
        await press("Add file")
      }
      assert(byText("Review access").disabled)
      for (const bad of [
        "http://www.figma.com/design/Key/Bad",
        "https://figma.com.invalid/design/Key/Bad",
        "https://fake@www.figma.com/file/Key/Name",
        "https://www.figma.com/files/team/987",
        "https://www.figma.com/file/id%2Fmeta/Name",
      ]) {
        await addLink(bad)
        assert.equal(q("#figma-file-link").getAttribute("aria-invalid"), "true")
        assert.equal(d.activeElement, q("#figma-file-link"))
      }
      await addLink("https://www.figma.com/design/SampleCheckout01/Example?node-id=1-2&t=example")
      assert.equal(table("files").length, 1)
      assert(!dom.window.location.href.includes("SampleCheckout01"))
      await addLink("https://figma.com/file/SampleCheckout01/Copy")
      assert.match(dialog().textContent, /already listed/)
      await press("Use sample link")
      await press("Add file")
      assert.equal(table("files").length, 2)
      await search("files", "checkout")
      assert.equal(table("files").length, 1)
      await press("Refresh")
      assert.equal(table("files").length, 1)
      await press("Review access")
      assert.equal(table("Selected resources").length, 2)
      await press("Save access")
      assert.match(q("#provider-figma").closest("tr").textContent, /2 files/)
      await click(byLabel("Manage Figma"))
      await click(byLabel("Remove Mobile checkout from cude"))
      await press("Cancel")
      assert.equal(table("files").length, 2)
      await click(byLabel("Remove Mobile checkout from cude"))
      await press("Remove file")
      assert.equal(table("files").length, 1)
      await press("Disconnect")
      await press("Disconnect Figma")
      assert(byLabel("Connect Figma"))
      assert.equal(requests.length, 0)
      console.log(
        "PASS Figma / " +
          width +
          " px / link validation, deduplication, hidden selection, refresh, review, removal and disconnect",
      )
      await search("integrations", "github")
      assert.equal(table("Integrations").length, 1)
      await click(q("#provider-github"))
      assert(dialog().querySelector("table"))
      await escape()
      await nav("Projects")
      assert.equal(table("Projects").length, 4)
      assert(table("Recent activity").length > 0)
      await search("projects", "no such project")
      assert.equal(table("Projects").length, 0)
      assert.match(q("main").textContent, /No matching projects/)
      await press("Clear filters")
      await search("projects", "catalog api")
      assert.equal(table("Projects").length, 1)
      await click(byLabel("Open Catalog API"))
      const projectSection = async (label) => {
        const target = q('nav[aria-label="Project pages"] button[aria-label="' + label + '"]')
        await click(target)
        assert.equal(q('nav[aria-label="Project pages"] [aria-current=page]').ariaLabel, label)
      }
      assertSplit("project-content", 'nav[aria-label="Project pages"]')
      const count = table("Tasks").length
      assert(count > 1)
      await click(byLabel("Task filters"))
      await change(byLabel("Filter task priority"), byLabel("Filter task priority").options[1].value)
      assert(table("Tasks").length < count)
      await press("Clear filters")
      await click(table("Tasks")[0].querySelector("button"))
      assert(q("#detail-title"))
      assert(!dialog())
      await press("All tasks")
      await projectSection("Resources")
      assert(table("Shared resources"))
      assert(!byLabel("Tasks") || !q('table[aria-label="Tasks"]'))
      await projectSection("Development pipeline")
      assert(table("Pipeline steps").length >= 3)
      await projectSection("Team")
      assert(table("Team steps").length >= 3)
      await projectSection("Tasks")
      assert.equal(table("Tasks").length, count)
      await nav("Agents")
      assertSplit("agent-content", 'aside[aria-label="Agent directory"]')
      assert(table("Machine assignments").length > 0)
      const type = async (el, text) => {
        assert(el)
        Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, "value").set.call(
          el,
          text,
        )
        el.dispatchEvent(new dom.window.Event("input", { bubbles: true }))
        await wait()
      }
      await press("New agent")
      assert(!dialog().textContent.includes("Workflow role"))
      assert.equal(byLabel("Agent template").options.length, 6)
      assert(Array.from(byLabel("Agent template").options).some((o) => o.value === "qa-agent"))
      await change(byLabel("Agent template"), "architect")
      await type(dialog().querySelector("input"), "Accessibility consultant")
      await press("Create agent")
      assert(!dialog())
      assert.match(q("main").textContent, /Accessibility consultant/)
      await nav("Workflows")
      assertSplit("workflow-content", 'nav[aria-label="Workflow pages"]')
      assert.equal(table("Workflows").length, 3)
      await press("New workflow")
      await type(byLabel("Workflow name"), "Product quality")
      const agent = Array.from(byLabel("Step 1 agent").options).find(
        (o) => o.textContent === "Accessibility consultant",
      )
      assert(agent)
      await change(byLabel("Step 1 agent"), agent.value)
      await press("Add step")
      await type(byLabel("Step 2 name"), "Check high priority items")
      await change(byLabel("Step 2 condition"), "P1")
      await click(byLabel("Move step 2 up"))
      assert.equal(byLabel("Step 1 name").value, "Check high priority items")
      await press("Create workflow")
      assert.match(dialog().textContent, /draft must precede/)
      await click(byLabel("Move step 1 down"))
      await press("Create workflow")
      assert(!dialog())
      assert.equal(table("Workflows").length, 4)
      await click(table("Workflows")[3].querySelector("button"))
      await type(byLabel("Workflow name"), "Product quality updated")
      await press("Save new version")
      await click(q('nav[aria-label="Workflow pages"] [aria-label="Versions"]'))
      assert.equal(table("Workflow versions").length, 5)
      await press("Review and restore")
      await press("Save new version")
      assert.equal(table("Workflow versions").length, 6)
      await click(q('nav[aria-label="Workflow pages"] [aria-label="Templates"]'))
      assert.equal(table("Workflow templates").length, 3)
      await press("Use template")
      assert(dialog().querySelector("input").value.endsWith(" copy"))
      await escape()
      await nav("Projects")
      await click(byLabel("Open Storefront"))
      await projectSection("Development pipeline")
      const workflowOption = Array.from(byLabel("Development workflow").options).find((o) =>
        o.textContent.includes("Product quality · v3"),
      )
      assert(workflowOption)
      await change(byLabel("Development workflow"), workflowOption.value)
      await press("Apply workflow")
      assert.match(q("main h2").textContent, /Product quality · v3/)
      await projectSection("Team")
      const assignment = byLabel("Implementation agent")
      assert(assignment)
      await change(assignment, "frontend")
      await press("Save team")
      assert.match(q("main").textContent, /Team saved/)
      await nav("Machines")
      assert(table("Machines").length > 1)
      await search("machines", "build-node")
      assert.equal(table("Machines").length, 1)
      await click(byLabel("Open build-node-02"))
      assert.equal(table("CLI tools").length, 4)
      await click(sidebar("Agents"))
      assert(table("Assigned agents").length > 0)
      await nav("Activities")
      assert(table("Activities").length > 0)
      await scenario("new")
      assertSplit("project-content", 'nav[aria-label="Setup pages"]')
      assert(table("Connected resources").length > 0)
      assert(
        !q("main").textContent.includes("Setup Agent") &&
          !q("main").textContent.includes("Explore Agent"),
      )
      await press("View setup plan")
      assert.equal(byLabel("Development workflow").value, "standard.1")
      await change(byLabel("Recommendation model"), "codex")
      await press("Simulate recommendation")
      assert.equal(byLabel("Development workflow").value, "planned.1")
      assert(byText("Setup disabled in preview").disabled)
      console.log(
        "PASS Workflow editor / " +
          width +
          " px " +
          theme +
          " DOM / agents without roles, templates, ordered conditional steps, validation, version restore, project switch, team override, optional setup advice",
      )
      await scenario("empty")
      await nav("Machines")
      assert.equal(table("Machines").length, 0)
      assert.match(q("main").textContent, /No machines connected/)
      assert.deepEqual(errors, [])
      assert.equal(requests.length, 0)
      console.log(
        "PASS Standard lists / " +
          width +
          " px " +
          theme +
          " DOM / filtering, clear focus, filtered selection, project subpages, task detail, agents, machines, activities, setup, empty state",
      )
      return
    }
    if (entry !== "machine") {
      const route = () => (offline ? dom.window.location.hash : dom.window.location.search)
      const section = (name) => q('nav[aria-label="Integration pages"] a[aria-label="' + name + '"]')
      const mobile = () => q("button[aria-label='Open Integration pages']")
      const inventory = () => requests.filter((path) => path === "/api/integrations").length
      const current = (page) => {
        const ai = page === "AI"
        assertSplit("integration-content", 'nav[aria-label="Integration pages"]')
        assert.equal(section(page).getAttribute("aria-current"), "page")
        assert(mobile())
        assert.equal(d.title, page + " · Integrations · cude")
        assert.equal(
          q("#integration-content h1").textContent,
          ai ? "AI subscriptions" : "Development resources",
        )
        assert.equal(!!q("#subscriptions-title"), ai)
        assert.equal(!!q("[aria-label='Search integrations']"), !ai)
        if (ai) assert(!q("#provider-github"))
        else assert(!q('[aria-label$=" OpenCode"]'))
      }
      if (entry.includes("result=")) {
        current("Development")
        assert.match(dialog().textContent, /Manage GitHub/)
        assert(!route().includes("provider=") && !route().includes("result="))
        assert.match(route(), /panel=development/)
        assert.equal(inventory(), 1)
        console.log(
          "PASS OAuth return with legacy URL / Development only, resource selection, callback parameters cleared",
        )
      } else if (entry.includes("delay")) {
        await click(section("AI"))
        await wait(340)
        current("AI")
        assert(!dialog())
        assert.match(route(), /panel=ai/)
        console.log("PASS late Development response cannot change AI route")
      } else {
        current("AI")
        assert.equal(inventory(), 0)
        assert.match(section("Development").href, /panel=development/)
        await click(section("Development"))
        current("Development")
        assert.equal(d.activeElement, section("Development"))
        assert.match(route(), /panel=development/)
        await click(q('a[href="#main"]'))
        assert.equal(d.activeElement, q("#main"))
        current("Development")
        assert.equal(inventory(), offline ? 0 : 1)
        await change(q('[aria-label="Filter connections"]'), "connected")
        assert.match(route(), /connections=connected/)
        await click(mobile())
        assert(dialog().className.includes("left-0"))
        await click(dialog().querySelector('a[aria-label="AI"]'))
        assert(!dialog())
        current("AI")
        assert(!route().includes("connections="))
        assert.equal(inventory(), offline ? 0 : 1)
        dom.window.history.back()
        await wait(100)
        current("Development")
        assert.equal(q('[aria-label="Filter connections"]').value, "connected")
        dom.window.history.forward()
        await wait(100)
        current("AI")
        if (offline) {
          await scenario("stale")
          assert(q('[aria-label$=" OpenCode"]').disabled)
          await click(section("Development"))
          current("Development")
          assert(q("#provider-github").disabled)
          await scenario("full")
          current("Development")
          await scenario("new")
          await press("Manage development integrations")
          current("Development")
          await click(q('aside nav button[aria-label="Agents"]'))
          assertSplit("agent-content", 'aside[aria-label="Agent directory"]')
          assert.equal(requests.length, 0)
        }
        console.log(
          "PASS " +
            (offline ? "offline" : "hosted") +
            " integration routes / " +
            width +
            " px " +
            theme +
            " DOM / one active page, dedicated fetch, sidebar, left drawer, title, back, forward, filters",
        )
      }
      assert.deepEqual(errors, [])
      return
    }
    assertSplit("machine-content", 'nav[aria-label="Machine settings"]')
    assert.deepEqual(
      Array.from(d.querySelectorAll('nav[aria-label="Machine settings"] button')).map(
        (b) => b.ariaLabel,
      ),
      ["CLI Auth", "Agents", "Access"],
    )
    if (!offline) {
      expectPanel("Agents")
      assert.match(panel(), /No agents assigned/)
      await click(sidebar("CLI Auth"))
      assert.match(dom.window.location.search, /panel=auth/)
      assert.equal(tool("Connect Codex"), null)
      assert.match(panel(), /codex login --device-auth/)
      assert(!hosted.includes("Simulate installation"))
      const focus = sidebar("CLI Auth")
      await wait(1360)
      assert.equal(d.activeElement, focus)
      assert(requests.length >= 2)
      expectPanel("CLI Auth")
      dom.window.history.back()
      await wait(100)
      expectPanel("Agents")
      await click(sidebar("Access"))
      assert.match(dom.window.location.search, /panel=access/)
      assert.deepEqual(errors, [])
      console.log(
        "PASS hosted UI with mock API / deep link, empty assignments, no simulated controls, history, poll selection and focus",
      )
      return
    }
    expectPanel("CLI Auth")
    assert.match(panel(), /1 of 4 tools verified/)
    assert.match(panel(), /Not installed/)
    assert.match(panel(), /Unverified/)
    assert.match(panel(), /may use quota/)
    await click(tool("Install Claude Code"))
    assert.match(dialog().textContent, /build-node-02/)
    await press("Simulate installation")
    assert.equal(dialog(), null)
    await press("Refresh status")
    await click(tool("Check status for Claude Code"))
    assert.match(panel(), /Sign in required/)
    assert.match(panel(), /1 of 4 tools verified/)
    await click(tool("Sign in Claude Code"))
    assert.match(dialog().textContent, /Claude subscription/)
    assert(!dialog().textContent.includes("API key"))
    assert.equal(dialog().querySelectorAll("input,textarea").length, 0)
    await press("Simulate sign in")
    assert.match(panel(), /2 of 4 tools verified/)
    await click(tool("Remove Claude Code"))
    await escape()
    assert.equal(dialog(), null)
    assert.equal(d.activeElement, tool("Remove Claude Code"))
    await click(tool("Sign in Gemini CLI"))
    assert.match(dialog().textContent, /Google account/)
    await press("Simulate sign in")
    assert.match(panel(), /2 of 4 tools verified/)
    await click(tool("Verify with request for Gemini CLI"))
    assert.match(panel(), /3 of 4 tools verified/)
    const nav = async (label) => click(q('aside nav button[aria-label="' + label + '"]'))
    const labelled = (label) => q('[aria-label="' + label + '"]')
    await nav("Integrations")
    assert.match(q("main").textContent, /AI subscriptions/)
    await click(labelled("Manage OpenCode"))
    await press("Install by default")
    assert.match(dialog().textContent, /Included in the default/)
    // The async defaults update must finish before the next selection.
    for (let i = 0; i < 20 && labelled("Select build-node-02")?.disabled; i++) await wait()
    await click(labelled("Select build-node-02"))
    await click(labelled("Select edge-node-03"))
    await press("Simulate sign-in (2)")
    assert.match(dialog().textContent, /Sign-in simulated/)
    await press("Close")
    await nav("Machines")
    await press("Connect machine")
    await change(dialog().querySelector("select"), "local")
    assert.match(dialog().textContent, /--tools organization/)
    await click(dialog().querySelector('[aria-label="Claude Code"]'))
    assert.match(dialog().textContent, /--tools opencode,claude/)
    await click(dialog().querySelector('[aria-label="OpenCode"]'))
    await click(dialog().querySelector('[aria-label="Claude Code"]'))
    assert(!dialog().textContent.includes("--tools"))
    await escape()
    await nav("Integrations")
    await click(labelled("Manage OpenCode"))
    await click(labelled("Open build-node-02"))
    assert.match(panel(), /4 of 4 tools verified/)
    await click(sidebar("Agents"))
    assert.match(panel(), /Product Owner/)
    assert.match(panel(), /GPT-5.5/)
    await click(q('button[aria-label="Open Machine settings"]'))
    assert(dialog().className.includes("left-0"))
    await click(dialog().querySelector('button[aria-label="Access"]'))
    assert(!dialog())
    expectPanel("Access")
    assert.match(panel(), /new pairing code/)
    const revoke = byText("Revoke access")
    await click(revoke)
    assert(byText("Revoke access", dialog()).disabled)
    await press("Cancel")
    assert.equal(d.activeElement, revoke)
    await scenario("stale")
    assert(byText("Revoke access").disabled)
    await click(sidebar("CLI Auth"))
    assert(tool("Install Claude Code").disabled)
    assert(byText("Refresh status").disabled)
    await scenario("denied")
    assert(!q("#machine-panel"))
    assert.match(q("main").textContent, /Access denied/)
    await scenario("loading")
    assert.match(q("main").textContent, /Loading workspace/)
    await scenario("error")
    assert.match(q("main").textContent, /Connection failed/)
    await scenario("new")
    const explore = Array.from(d.querySelectorAll("details")).find((el) =>
      el.textContent.includes("Explore locally"),
    )
    assert(explore && !explore.open)
    assert.match(explore.textContent, /What Explore can inspect/)
    assert.match(explore.textContent, /Sample repository/)
    await click(explore.querySelector("summary"))
    assert(explore.open)
    assert.equal(requests.length, 0)
    assert.deepEqual(errors, [])
    console.log(
      "PASS offline UI / " +
        width +
        " px " +
        theme +
        " DOM / four CLI tools, multi-machine subscriptions, install options, access, verification, agent models, left drawer, Escape, focus, stale, denied, error, loading, Explore scope, no network requests",
    )
  } catch (err) {
    console.error(
      errors,
      d.querySelector("main")?.textContent?.slice(0, 275),
      dialog()?.textContent?.slice(0, 210),
    )
    throw err
  } finally {
    dom.window.close()
  }
}
;(async () => {
  await test(true, 1440, "light", "conversation")
  await test(true, 390, "dark", "conversation")
  await test(true, 1440, "light", "landing")
  await test(true, 2048, "light", "lists")
  await test(true, 390, "dark", "lists")
  await test(true, 1440, "light", "default")
  await test(true, 390, "dark", "default")
  await test(false, 1280, "light", "page=integrations&panel=ai")
  await test(false, 1024, "dark", "page=integrations&provider=github&result=choose")
  await test(false, 1280, "dark", "page=integrations&panel=development&delay=1")
  await test(true, 1440, "light")
  await test(true, 390, "dark")
  await test(false, 1280, "light")
})().catch((err) => {
  console.error(err.stack?.slice(0, 800))
  process.exitCode = 1
})
