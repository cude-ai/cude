// TestHubRunnerRoundTrip supplies a temporary Hub, a native Runner and synthetic records.
const pptr = require("puppeteer-core")
const fs = require("node:fs")
const assert = require("node:assert/strict")
const config = JSON.parse(fs.readFileSync(0, "utf8"))
let step = "startup"
async function run() {
  const browser = await pptr.launch({
    pipe: true,
    headless: true,
    executablePath: process.env.CHROME_PATH,
    args: ["--single-process", "--disable-gpu"],
  })
  try {
    const p = await browser.newPage()
    await p.setViewport({ width: 1440, height: 940 })
    p.setDefaultTimeout(10500)
    const list = 'table[aria-label="Executions"]'
    const details = 'table[aria-label="Model attempts"]'
    const errors = []
    let reads = 0
    p.on("pageerror", () => errors.push("page error"))
    p.on("request", (r) => {
      const url = new URL(r.url())
      if (url.pathname === "/api/executions") reads++
      if (url.pathname === "/api/integrations" || url.pathname === "/api/action")
        errors.push("unrelated request")
    })
    const press = async (text) => {
      const found = await p.evaluate((t) => {
        const button = [...document.querySelectorAll("button")].find(
          (el) => el.offsetWidth && !el.disabled && el.textContent.trim() === t,
        )
        button?.focus()
        return button === document.activeElement
      }, text)
      assert(found)
      await p.keyboard.press("Enter")
    }
    step = "project scope"
    await p.goto(
      config.root + "/?page=tasks&project=" + config.project + "&panel=executions#" + config.admin,
    )
    await p.waitForSelector(list)
    assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 20)
    assert.equal(reads, 1)
    step = "older executions"
    await press("Older executions")
    await p.waitForSelector(list)
    assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 1)
    assert(new URL(p.url()).searchParams.has("before"))
    step = "detail and zero measurement"
    await p.click(list + " tbody button")
    await p.waitForSelector(details)
    assert.equal(new URL(p.url()).searchParams.get("run"), config.first)
    assert(
      await p.$eval(
        details,
        (t) => t.innerText.includes("0 μs") && t.innerText.includes("Unavailable"),
      ),
    )
    step = "return to cursor"
    await p.goBack()
    await p.waitForSelector(list)
    assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 1)
    assert.equal(reads, 4)
    step = "navigation during a read"
    const pending = p.waitForRequest((r) => r.url().endsWith("/api/executions"))
    await press("Refresh")
    await pending
    await p.click('nav[aria-label="Project pages"] button[aria-label="Metrics"]')
    await p.waitForFunction(() => document.body.innerText.includes("Development metrics"))
    await p.waitForResponse((r) => r.url().endsWith("/api/workspace"))
    assert(!(await p.$(list)))
    assert(!(await p.$(details)))
    assert.equal(reads, 5)
    assert.deepEqual(errors, [])
    console.log("PASS Hub browser reads, pagination, attempt details and navigation during refresh")
  } finally {
    await browser.close()
  }
}
run().catch(() => {
  console.error("Execution browser check failed at " + step)
  process.exitCode = 1
})
