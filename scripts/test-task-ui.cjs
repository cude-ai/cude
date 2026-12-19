const puppeteer = require("puppeteer-core")
const path = require("path")
const assert = require("node:assert/strict")
const { pathToFileURL } = require("node:url")
const wait = (ms = 250) => new Promise((resolve) => setTimeout(resolve, ms))
async function render() {
  const executablePath = process.env.CHROME_PATH
  const browser = await puppeteer.launch({
    executablePath,
    headless: true,
    pipe: true,
    args: ["--single-process", "--disable-gpu"],
    timeout: 10000,
  })
  try {
    const p = await browser.newPage(),
      error = [],
      requests = []
    p.on("pageerror", (err) => error.push(err.message))
    p.on("request", (r) => {
      if (/^https?:/.test(r.url())) requests.push("network")
    })
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR24-v1.0.html")).href
    const load = async (w, h = 940, query = "#page=tasks&project=sample~demo-01") => {
      await p.setViewport({ width: w, height: h })
      await p.goto("about:blank")
      await p.goto(file + query)
      await wait(180)
      assert(await p.$("[data-task-space]"))
    }
    const label = async (sel = "body") => p.$eval(sel, (n) => n.innerText)
    const has = async (text) => {
      if (!(await label()).includes(text))
        throw Error("Missing " + text + " / " + (await label()).slice(-400))
    }
    const click = async (selector) => {
      await p.click(selector)
      await wait(185)
    }
    const press = async (text) => {
      for (const b of await p.$$("button")) {
        if (
          await b.evaluate((n, l) => n.innerText.trim() === l && n.offsetWidth && !n.disabled, text)
        ) {
          await b.click()
          await wait(220)
          return
        }
      }
      throw Error("No control: " + text + " / " + (await label()).slice(-400))
    }
    const trigger = async (state) => {
      await p.select('[aria-label="Preview state"]', state)
      await wait(250)
    }
    const focus = () => p.evaluate(() => document.activeElement?.id)
    const check = async () => {
      const issue = await p.evaluate(() => {
        const layout = [
          document.documentElement,
          ...document.querySelectorAll(
            "main, [data-slot=feature-content], [data-explorer],.task-detail, .task-list-wrap,[role=dialog],.task-detail pre",
          ),
        ]
        const overflow = layout
          .filter((n) => n.scrollWidth > n.clientWidth + 3)
          .map((n) => n.nodeName + ":" + n.scrollWidth + "/" + n.clientWidth)
        const aside = document.querySelector("aside")?.getBoundingClientRect(),
          header = document.querySelector("header")?.getBoundingClientRect()
        if (aside?.width && header && aside.right > header.left) overflow.push("header")
        const a = document
            .querySelector("[data-slot=sheet-trigger][aria-label='Open Project pages']")
            ?.getBoundingClientRect(),
          b = document.querySelector(".task-detail>button")?.getBoundingClientRect()
        if (a?.width && b && b.right > a.left && a.bottom > b.top) overflow.push("back")
        return overflow
      })
      assert.deepEqual(issue, [])
    }
    for (const width of [1440, 390]) {
      const screenshot = async (name) => {
        await check()
        if (process.env.CAPTURE_DIR)
          await p.screenshot({
            path: path.join(process.env.CAPTURE_DIR, "DR24-" + name + "-" + width + ".png"),
          })
      }
      await load(
        width,
        width === 390 ? 844 : 940,
        "#page=tasks&project=sample~demo-01&task=3&inspect=code&mode=" +
          (width === 390 ? "dark" : "light"),
      )
      await has("2 files changed")
      await screenshot("patch")
      await p.select('[aria-label="Show changes in"]', "tests/search.test.ts")
      assert.equal((await p.$$("pre")).length, 1)
      await has("repeat(121)")
      await press("Request changes")
      await p.type("textarea", "Add a test for a 120-character input.")
      await press("Simulate request")
      await press("Preview run")
      await has("File paths")
      const field = '[aria-label="File paths"]'
      const submit = "[role=dialog] button[type=submit]"
      await screenshot("source")
      await p.focus(field)
      await p.keyboard.press("End")
      await p.keyboard.type("\n../unsafe.ts")
      await has("Use relative source")
      assert(await p.$eval(submit, (n) => n.disabled))
      await p.keyboard.press("Escape")
      await wait(350)
      await press("Preview run")
      await p.select('[aria-label="Repository"]', "github:1")
      await press("Simulate run")
      await press("Review draft")
      assert(
        await p.evaluate(() =>
          [...document.querySelectorAll("button")].some(
            (b) => b.textContent.trim() === "Preview approval" && b.disabled,
          ),
        ),
      )
      await press("Run checks")
      await has("Quality gate · passed")
      await press("Preview approval")
      await press("Simulate approval")
      await has("accepted-3.patch")
    }
    console.log(
      "PASS Repository selection, path validation, file navigation and local patch approval",
    )
    const openChat = async () => click("nav[aria-label='Task detail'] button:nth-child(2)")
    const history = () => label('[aria-label="Conversation history"]')
    for (const width of [1440, 390]) {
      await load(
        width,
        width === 390 ? 844 : 940,
        "#page=tasks&project=sample~demo-01&task=3&inspect=conversation",
      )
      await has("Conversation")
      await check()
      assert((await history()).includes("Backend Developer"))
      assert((await history()).includes("Claude Opus 5.5"))
      await p.select('[aria-label="Recipient"]', "planned.1.draft")
      await wait(100)
      assert.equal(await focus(), "question")
      await p.evaluate(() => {
        const el = document.querySelector("#question")
        const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set
        setter.call(el, "€".repeat(501))
        el.dispatchEvent(new Event("input", { bubbles: true }))
      })
      await wait(100)
      assert(await p.$eval("[aria-label='Send message']", (e) => e.disabled))
      await has("1,500 UTF-8 bytes")
      await check()
      await p.focus("#question")
      await p.evaluate(() => document.querySelector("#question").select())
      await p.keyboard.press("Backspace")
      await p.type("#question", "Boundary test?")
      await press("Overview")
      assert.equal(await p.$("#question"), null)
      await openChat()
      if (width === 1440) {
        await click("#item-5")
        await has("Ask about this task")
        assert.equal(await p.$eval("#question", (n) => n.value), "")
        await click("#item-3")
      }
      assert.equal(await p.$eval("#question", (n) => n.value), "Boundary test?")
      await p.focus("#question")
      await p.keyboard.down("Control")
      await p.keyboard.press("Enter")
      await p.keyboard.up("Control")
      await wait(380)
      const content = await history()
      assert(content.includes("Boundary test?") && content.split("Backend Developer").length === 3)
      assert(!p.url().includes("Boundary"))
      assert.equal(await p.$eval("#question", (n) => n.value), "")
      await click('nav[aria-label="Task detail"] button:last-child')
      await has("Proposed version")
      await press("Task details")
      assert((await history()).includes("Boundary test?"))
      await check()
    }
    console.log(
      "PASS Task chat / UTF-8 limits, agent selection, keyboard send, private draft isolation, reply and draft round-trip on desktop and mobile",
    )
    await load(1440)
    await has("Validate search queries")
    await click("#item-5")
    await has("Finish task #3")
    await press("Open #3")
    await has("Review draft")
    await press("List")
    await has("Next step")
    await press("Split")
    await click('[aria-label="Task filters"]')
    await p.select('[aria-label="Filter task priority"]', "P1")
    await wait(120)
    assert.equal((await p.$$("button[id^=item-]")).length, 3)
    await p.reload()
    await wait(350)
    assert.equal((await p.$$("button[id^=item-]")).length, 3)
    await click('[aria-label="Task filters"]')
    await press("Clear filters")
    await p.type('[aria-label="Search tasks"]', "unknown-123")
    await has("No matching tasks")
    await press("Clear filters")
    assert.equal((await p.$$("button[id^=item-]")).length, 8)
    await click('button[aria-pressed][class*="border-b-2"]:nth-child(2)')
    assert.equal((await p.$$("button[id^=item-]")).length, 2)
    console.log(
      "PASS Split and list, blocker navigation, priority and text filters, no results, refresh and Needs you",
    )
    await press("Review draft")
    await has("Proposed version")
    await press("Request changes")
    await p.type("textarea", "Add a test for 121 characters.")
    await p.keyboard.press("Escape")
    await wait(350)
    await press("Request changes")
    assert.equal(await p.$eval("textarea", (a) => a.value), "Add a test for 121 characters.")
    await press("Simulate request")
    await has("Changes requested")
    await has("Add a test for 121 characters.")
    await press("Preview run")
    await p.select('[aria-label="Source"]', "module")
    await press("Simulate run")
    await press("Review draft")
    await press("Preview approval")
    await press("Simulate approval")
    await has("accepted-3.mjs")
    await has("3 of 8 approved")
    console.log(
      "PASS Draft, feedback retained across Escape, request changes, simulated rerun, human review and approval",
    )
    await load(1440)
    await press("Add task")
    await p.type("input[name=title]", "Verify search filters")
    await click("form button[type=submit]")
    await has("Verify search filters")
    await press("Suggest tasks")
    await press("Generate suggestions")
    await press("Add to backlog")
    await has("Sort search results")
    console.log("PASS Add task, suggest tasks and accept a suggestion")
    await load(1440)
    for (const [scene, txt] of [
      ["working", "Agent work in progress"],
      ["quota", "Preview resume"],
      ["stale", "Showing the last"],
      ["loading", "Loading workspace"],
      ["error", "Connection failed"],
      ["denied", "Access denied"],
      ["empty", "No tasks yet"],
      ["full", "Review draft"],
    ]) {
      await trigger(scene)
      await has(txt)
      if (scene === "stale") assert(await p.$eval("main button[disabled]", (b) => b.disabled))
      await check()
    }
    console.log(
      "PASS Running, quota pause, stale, loading, error, permission, empty and full scenarios",
    )
    await load(390, 844)
    await p.type('[aria-label="Search tasks"]', "valid")
    await click("#item-3")
    await press("Review draft")
    await press("Task details")
    await press("All tasks")
    assert.equal(await p.$eval('[aria-label="Search tasks"]', (n) => n.value), "valid")
    assert.equal(await focus(), "item-3")
    await p.keyboard.press("Enter")
    await wait(350)
    await has("Agent workflow")
    await p.goBack()
    await wait(280)
    await has("Add task")
    console.log(
      "PASS Mobile task, code, back, search preserved, keyboard focus, Enter and browser history",
    )
    for (const width of [320, 375, 390, 414, 768, 1024, 1180, 1280, 1440, 1920]) {
      await load(width, width < 768 ? 844 : 800)
      await check()
      await click("#item-3")
      await check()
      await openChat()
      await check()
      await press("Overview")
      await press("Review draft")
      await check()
    }
    console.log(
      "PASS List, details and draft layouts from 320 to 1920 px, separate header and rail",
    )
    await p.goto(pathToFileURL(path.resolve("ui/preview/cude-DR24-viewports-v1.0.html")).href)
    await wait(550)
    assert.equal(p.frames().length, 3)
    for (const frame of p.frames().slice(1)) assert(await frame.$('[aria-label="Access tokens"]'))
    await press("Metrics")
    await wait(450)
    for (const frame of p.frames().slice(1)) assert(await frame.$('[aria-label="Project metrics"]'))
    await press("Knowledge")
    await wait(450)
    for (const frame of p.frames().slice(1))
      assert(await frame.$('[aria-label="Project knowledge"]'))
    await press("Approvals")
    await wait(450)
    for (const frame of p.frames().slice(1)) assert(await frame.$('[aria-label="Approval inbox"]'))
    await press("Dependencies")
    await wait(450)
    for (const frame of p.frames().slice(1))
      assert(await frame.$('[aria-label="Task prerequisites"]'))
    await press("History")
    await wait(450)
    for (const frame of p.frames().slice(1))
      assert(await frame.$('[aria-label="Project revisions"]'))
    await press("Work Items")
    await wait(450)
    for (const frame of p.frames().slice(1)) assert(await frame.$("#add-feature"))
    await press("Conversation")
    await wait(450)
    for (const frame of p.frames().slice(1)) assert(await frame.$("[data-task-space]"))
    await press("Draft")
    await wait(450)
    for (const frame of p.frames().slice(1)) assert(await frame.$("pre"))
    for (let i = 0; i < 25; i++) {
      await p.keyboard.press("Tab")
      if (await p.evaluate(() => document.activeElement?.nodeName === "IFRAME")) break
    }
    const visible = await Promise.all(
      p
        .frames()
        .slice(1)
        .map((f) =>
          f.evaluate(() => {
            const el = document.activeElement
            return !!(
              document.hasFocus() &&
              el?.matches(":focus-visible") &&
              (getComputedStyle(el).outlineStyle !== "none" ||
                getComputedStyle(el).boxShadow !== "none")
            )
          }),
        ),
    )
    assert(visible.some(Boolean))
    assert.deepEqual(error, [])
    assert.deepEqual(requests, [])
    console.log(
      "PASS Responsive comparison, keyboard inside frame, no JS errors and no network calls",
    )
  } finally {
    await browser.close()
  }
}
render().catch((e) => {
  console.error(e)
  process.exit(1)
})
