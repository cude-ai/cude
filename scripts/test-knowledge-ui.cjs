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
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR23-v1.0.html")).href
    const table = 'table[aria-label="Project knowledge"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search project knowledge"]'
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
          "#page=tasks&project=sample~demo-01&panel=knowledge&mode=" +
          (width < 768 ? "dark" : "light"),
      )
      await p.waitForSelector(table)
      await waitText("Search pagination")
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
      await p.type(search, "pagination")
      await p.click('[aria-label="Open Search pagination"]')
      await p.waitForSelector('[aria-label="Saved version"]')
      await p.select('[aria-label="Saved version"]', "1")
      assert(
        await p.$eval(
          "[role=dialog] textarea",
          (e) => e.disabled && e.value.includes("10 results"),
        ),
      )
      await p.select('[aria-label="Saved version"]', "2")
      await fit()
      await p.type("[role=dialog] textarea", " Test the cursor.")
      await button("Save new version")
      await waitText("v3")
      await button("Add reference")
      await p.waitForSelector("[role=dialog] textarea")
      await p.type("[role=dialog] input:not([aria-label])", "Query limit")
      await p.type("[role=dialog] textarea", "Limit input to 120 characters.")
      await p.click('[role=checkbox][aria-label="Add a health check"]')
      await waitText("A completed feature uses")
      await p.click('[role=checkbox][aria-label="Add a health check"]')
      await p.click('[role=checkbox][aria-label="Validate search queries"]')
      await waitText("Review affected work")
      await button("Save reference")
      await p.waitForSelector("[role=dialog]", { hidden: true })
      await p.select(preview, "stale")
      await waitText("Refresh the project to load the latest references.")
      await p.select(preview, "empty")
      await waitText("No references yet")
      console.log(
        "PASS immutable versions, keyboard save, assignments, completion lock and empty states",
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
