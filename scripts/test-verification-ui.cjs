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
    p.setDefaultTimeout(4500)
    const errors = []
    p.on("pageerror", (err) => errors.push(err.message))
    p.on("request", (r) => {
      if (/^https?:/.test(r.url())) errors.push("unexpected network request")
    })
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR24-v1.0.html")).href
    const table = 'table[aria-label="Task verification"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search task verification"]'
    const waitText = (text) =>
      p.waitForFunction((t) => document.body.innerText.includes(t), {}, text)
    const button = async (text) => {
      const present = await p.evaluate((t) => {
        const el = [...document.querySelectorAll("button")].find(
          (el) => el.textContent.trim() === t && !el.disabled,
        )
        el?.focus()
        return document.activeElement === el
      }, text)
      assert(present, text)
      await p.keyboard.press("Enter")
    }
    for (const width of [1440, 390, 320, 1024]) {
      await p.setViewport({ width, height: width < 768 ? 844 : 940 })
      await p.goto("about:blank")
      await p.goto(
        file +
          "#page=tasks&project=sample~demo-01&panel=verification&mode=" +
          (width < 768 ? "dark" : "light"),
      )
      await p.waitForSelector(table)
      await waitText("1 of 5 work items passed")
      const fit = async () =>
        assert.deepEqual(
          await p.evaluate(() =>
            [
              document.documentElement,
              ...document.querySelectorAll(
                "main,[role=dialog],[data-slot=list],[data-slot=table-container]",
              ),
            ]
              .filter((el) => el.scrollWidth > el.clientWidth + 3)
              .map((el) => el.tagName),
          ),
          [],
          String(width),
        )
      await fit()
      await p.select('select[aria-label="Verification result"]', "Ready")
      await waitText("1 of 8 shown")
      assert.equal(await p.$$eval("tbody tr", (els) => els.length), 1)
      await p.type(search, "missing")
      await p.waitForSelector(table + " a", { hidden: true })
      await button("Clear filters")
      await waitText("8 results")
      assert.equal(await p.evaluate(() => document.activeElement?.type), "search")
      await button("Hybrid policy")
      await p.waitForSelector("[role=dialog] select")
      await fit()
      await p.keyboard.press("Escape")
      await p.waitForSelector("[role=dialog]", { hidden: true })
      await p.waitForFunction(() => document.activeElement?.textContent.trim() === "Hybrid policy")
      await button("Hybrid policy")
      await p.waitForSelector("[role=dialog] select")
      await p.select("[role=dialog] select", "strict")
      await button("Save policy")
      await waitText("Strict policy")
      await waitText("Hybrid · Scope v1")
      await p.click(table + ' a[href*="feature=health"]')
      await waitText("Required tasks")
      await p.goBack()
      await p.waitForSelector(table)
      await p.click(table + ' a[href*="task=1"]')
      await waitText("Conversation")
      await p.goBack()
      await p.waitForSelector(table)
      await p.select(preview, "stale")
      await waitText("Verification unavailable")
      assert.equal(await p.$(table), null)
      await p.select(preview, "empty")
      await waitText("Add a task to start comparing evidence.")
      await p.select(preview, "full")
      await waitText("8 results")
      console.log(
        "PASS Verification, filters, keyboard, scope pinning, history, stale and empty at",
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
