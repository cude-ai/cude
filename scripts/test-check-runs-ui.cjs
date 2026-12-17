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
    const page = file + "#page=tasks&project=sample~demo-01&panel=checks"
    const table = 'table[aria-label="Quality gates"]'
    const search = 'input[aria-label="Search quality gates"]'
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

      const press = async (text) => {
        const el = await p.evaluateHandle(
          (t) =>
            [...document.querySelectorAll("main button")].find((b) => b.textContent.trim() === t),
          text,
        )
        assert(el.asElement(), text)
        await el.asElement().focus()
        await p.keyboard.press("Enter")
      }
      assert.equal(await p.$eval(menu + " [aria-current=page]", (e) => e.ariaLabel), "Check runs")
      if (!mobile)
        assert(
          await p.evaluate(() => {
            const r = document
              .querySelector("[data-slot=secondary-sidebar]")
              .getBoundingClientRect()
            const o = document.querySelector("nav[aria-label=Organization]").getBoundingClientRect()
            return (
              Math.abs(r.bottom - innerHeight) <= 1 &&
              r.left >= o.right - 1 &&
              r.left - o.right < 32
            )
          }),
        )
      assert.equal(await p.$('table[aria-label="Project checks"]'), null)
      await fit()
      await shot("quality-gates", width)
      await p.type(search, "Validate")
      await p.waitForFunction(() => document.querySelectorAll("tbody tr").length === 1)
      await press("View evidence")
      await p.waitForSelector('table[aria-label="Repository results"]')
      assert(p.url().includes("run=check-43"))
      await fit()
      await shot("verification-summary", width)
      for (const [view, label] of [
        ["Steps", "Check steps"],
        ["Coverage", "Line coverage"],
        ["Review", "Independent assessments"],
        ["Logs", "Runner logs"],
        ["Evidence", "Repository evidence"],
        ["Tests", "Test cases"],
      ]) {
        await press(view)
        await p.waitForSelector('table[aria-label="' + label + '"]')
        assert.equal(await p.$('table[aria-label="Repository results"]'), null)
        await fit()
        if (view === "Review" || view === "Tests")
          await shot("verification-" + view.toLowerCase(), width)
      }
      await p.reload()
      await waitText("Rejects an empty query")
      await p.goBack()
      await waitText("Recorded inputs")
      await press("Run history")
      await p.waitForSelector('table[aria-label="Run history"]')
      await press("Quality gates")
      await p.waitForSelector(table)
      await press("Retry")
      await waitText("Sample checks passed.")
      await fit()
      await go(page + "&detail=history&run=missing")
      await waitText("Run unavailable")
      await fit()
    }
    assert.deepEqual(errors, [])
    console.log(
      "Verification routes, filters, keyboard, history, retry and responsive layouts passed",
    )
  } finally {
    await browser.close()
  }
}
test().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
