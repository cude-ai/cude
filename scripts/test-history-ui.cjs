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
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR20-v1.0.html")).href
    const table = 'table[aria-label="Project revisions"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search project revisions"]'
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
          "#page=tasks&project=sample~demo-01&panel=history&runner=offline&mode=" +
          (width < 768 ? "dark" : "light"),
      )
      await p.waitForSelector(table)
      await waitText("Runner offline")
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
      await p.select('select[aria-label="Recorded by"]', "Maya Chen")
      await waitText("2 of 7 shown")
      await p.type(search, "missing")
      await button("Clear filters")
      await waitText("7 results")
      await button("Revision 7")
      const detail = 'table[aria-label="Revision tasks"]'
      await p.waitForSelector(detail)
      assert.equal(await p.$(table), null)
      assert(p.url().includes("revision=7"))
      await fit()
      await p.goBack()
      await p.waitForSelector(table)
      await p.waitForFunction(() => document.activeElement?.id === "revision-7")
      await p.goForward()
      await p.waitForSelector(detail)
      await p.reload()
      await p.waitForSelector(detail)
      await button("All revisions")
      await p.waitForSelector(table)
      await p.select(preview, "stale")
      await waitText("The Hub connection is stale")
      await p.select(preview, "empty")
      await waitText("No revisions have been saved yet.")
      await p.select(preview, "full")
      await waitText("7 results")
      console.log("PASS offline history, filters, focus, back, reload, stale and empty at", width)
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
