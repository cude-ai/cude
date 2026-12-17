const assert = require("node:assert/strict")
const path = require("node:path")
const { pathToFileURL } = require("node:url")
const pptr = require("puppeteer-core")

async function test() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    headless: true,
    pipe: true,
    args: ["--single-process", "--disable-gpu"],
  })
  try {
    const p = await browser.newPage()
    p.setDefaultTimeout(5000)
    const errors = []
    p.on("pageerror", (err) => errors.push(err.message))
    p.on("request", (r) => {
      if (/^https?:/.test(r.url())) errors.push("unexpected network request")
    })
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR24-v1.0.html")).href
    const page = file + "#page=tasks&project=sample~demo-01&panel=executions"
    const table = 'table[aria-label="Executions"]'
    const attempts = 'table[aria-label="Model attempts"]'
    const search = 'input[aria-label="Search executions"]'
    const menu = 'nav[aria-label="Project pages"]'
    const preview = 'select[aria-label="Preview state"]'
    const waitText = (text) =>
      p.waitForFunction((t) => document.body.innerText.includes(t), {}, text)
    const enter = async (selector) => {
      await p.focus(selector)
      await p.keyboard.press("Enter")
    }
    const fit = async () =>
      assert.deepEqual(
        await p.evaluate(() =>
          [
            document.documentElement,
            ...document.querySelectorAll("main,[data-slot=list],[data-slot=table-container]"),
          ]
            .filter((e) => e.scrollWidth > e.clientWidth + 3)
            .map((e) => [e.tagName, e.scrollWidth, e.clientWidth]),
        ),
        [],
      )
    const shot = async (name, width) => {
      if (!process.env.CAPTURE_DIR || ![390, 1440].includes(width)) return
      await p.evaluate(() => window.scrollTo(0, 0))
      await p.screenshot({ path: path.join(process.env.CAPTURE_DIR, name + "-" + width + ".png") })
    }
    const go = async (url) => {
      await p.goto("about:blank")
      await p.goto(url)
    }
    for (const width of [1440, 390, 320, 1024]) {
      const mobile = width < 768
      await p.setViewport({ width, height: mobile ? 844 : 940 })
      await go(page + "&mode=" + (mobile ? "dark" : "light"))
      await p.waitForSelector(table)
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 7)
      assert.equal(await p.$eval(menu + " [aria-current=page]", (e) => e.ariaLabel), "Executions")
      if (!mobile)
        assert(
          await p.evaluate(() => {
            const rail = document
              .querySelector("[data-slot=secondary-sidebar]")
              .getBoundingClientRect()
            const org = document
              .querySelector("nav[aria-label=Organization]")
              .getBoundingClientRect()
            return (
              Math.abs(rail.bottom - innerHeight) <= 1 &&
              rail.left >= org.right - 1 &&
              rail.left - org.right < 32
            )
          }),
        )
      await fit()
      await shot("executions", width)
      await p.type(search, "no-match")
      await waitText("No matching executions.")
      await p.click("[data-slot=list] button")
      assert(await p.$eval(search, (e) => e === document.activeElement))
      await p.select('select[aria-label="Execution outcome"]', "Interrupted")
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 1)
      await enter(table + " tbody button")
      await waitText("Interruption detected")
      await waitText("Unavailable")
      assert.equal(await p.$(table), null)
      await p.goBack()
      await p.waitForSelector(table)
      assert.equal(
        await p.$eval('select[aria-label="Execution outcome"]', (e) => e.value),
        "Interrupted",
      )
      await p.select('select[aria-label="Execution outcome"]', "")
      await p.type(search, "fable52-high")
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 1)
      await enter(table + " tbody button")
      await p.waitForSelector(attempts)
      assert.match(p.url(), /run=[0-9]{19}-[a-f0-9]{24}/)
      assert.equal(await p.evaluate(() => document.activeElement.tagName), "H1")
      await waitText("Quota reached")
      await waitText("284 MiB")
      await waitText("11.75 s")
      await waitText("0 B")
      await fit()
      await shot("execution-details", width)
      await p.reload()
      await p.waitForSelector(attempts)
      await p.select('select[aria-label="Model CLI"]', "Codex")
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 1)
      await p.goBack()
      await p.waitForSelector(table)
      assert.equal(await p.$eval(search, (e) => e.value), "fable52-high")
      await p.goForward()
      await p.waitForSelector(attempts)
      if (mobile) {
        await enter('button[aria-label="Open Project pages"]')
        await p.waitForSelector("[role=dialog]")
        await enter('[role=dialog] button[aria-label="Metrics"]')
      } else await enter(menu + ' button[aria-label="Metrics"]')
      await p.waitForSelector('table[aria-label="Project metrics"]')
      assert(!(await p.$(attempts)))
      assert(!p.url().includes("run="))
      await go(page)
      await p.waitForSelector(table)
      await p.select(preview, "stale")
      await waitText("Refresh the workspace to read execution history.")
      await p.select(preview, "empty")
      await waitText("No executions on this page.")
      await go(page + "&runner=offline")
      await waitText("The Runner is offline.")
      await go(page + "&runner=private")
      await waitText("--share-executions")
      assert(!(await p.$(table)))
      console.log(
        "PASS executions, separate run details, CPU and peak memory, filtering, keyboard, history, mobile drawer and missing states",
        width,
      )
    }
    assert.deepEqual(errors, [])
  } finally {
    await browser.close()
  }
}
test().catch((err) => {
  console.error(err)
  process.exitCode = 1
})
