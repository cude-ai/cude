const { readFileSync } = require("node:fs")
const { strict: assert } = require("node:assert")
const { JSDOM, VirtualConsole } = require("jsdom")

const main = readFileSync("ui/preview/cude-DR24-v1.0.html")
const review = readFileSync("ui/preview/cude-DR24-viewports-v1.0.html", "utf8")
const wait = () => new Promise((resolve) => setTimeout(resolve, 125))
const errors = []
const logger = new VirtualConsole()
logger.on("jsdomError", (error) => {
  if (error.type !== "css parsing") errors.push(error.message.slice(0, 100))
})
logger.on("error", (error) => errors.push(String(error).slice(0, 100)))
function open(html, url, width) {
  return new JSDOM(html, {
    url,
    runScripts: "dangerously",
    pretendToBeVisual: true,
    virtualConsole: logger,
    beforeParse(w) {
      w.innerWidth = width
      w.structuredClone = structuredClone
      w.TextEncoder = TextEncoder
      w.HTMLElement.prototype.scrollIntoView = w.scrollTo = () => {}
      w.matchMedia = () => ({ matches: false })
      w.PointerEvent = w.MouseEvent
      w.ResizeObserver = class {
        observe() {}
        disconnect() {}
        unobserve() {}
      }
      w.URL.createObjectURL = () => "blob:null/review"
      w.fetch = () => {
        throw new Error("Unexpected request")
      }
    },
  })
}
async function check() {
  const wrapper = open(review, "file:///review.html", 1900)
  await wait()
  const d = wrapper.window.document
  const decoded = Buffer.from(d.getElementById("release").textContent, "base64")
  assert(decoded.equals(main))
  const frames = () => Array.from(d.querySelectorAll("iframe"))
  assert.deepEqual(
    frames().map((f) => [f.width, f.height]),
    [
      ["1440", "940"],
      ["390", "844"],
    ],
  )
  const buttons = Array.from(d.querySelectorAll("nav button"))
  assert.equal(buttons.length, 22)
  for (const [i, button] of buttons.entries()) {
    button.click()
    await wait()
    for (const f of frames()) {
      const mobile = +f.width === 390
      const app = open(decoded.toString(), f.src, +f.width)
      await wait()
      const doc = app.window.document
      const expected = [
        "Single Sign On",
        "Users",
        "Invitations",
        "Activities",
        "Sign in to cude",
        "Projects",
        "Archived projects",
        "Validate search queries",
        "Validate search queries",
        "Tasks",
        "Validate search queries",
        "Handle duplicate results",
        "Document response errors",
        "Paginate search results",
        "Work Items",
        "Consistent product names",
        "Verification",
        "Approvals",
        "Project history",
        "Knowledge",
        "Development metrics",
        "MCP server",
      ][i]
      const heading =
        doc.querySelector("#detail-title")?.textContent ||
        doc.querySelector("h1")?.textContent ||
        ""
      assert.equal(!!doc.querySelector('[aria-label="Conversation history"]'), i === 7)
      assert.equal(!!doc.querySelector("pre"), i === 10)
      assert(heading.includes(expected), [button.textContent, f.src, heading, errors])
      assert.equal(doc.documentElement.classList.contains("dark"), mobile)
      assert.equal(!!doc.querySelector('[role="dialog"]'), false)
      app.window.close()
    }
  }
  wrapper.window.close()
  assert.deepEqual(errors, [])
  console.log(
    "PASS Offline comparison / identical release bytes, twenty-two pages in two DOM viewports, task subpages and dark theme",
  )
}
check().catch((e) => {
  console.error(e)
  process.exit(1)
})
