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
    const table = 'table[aria-label="Project metrics"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search project metrics"]'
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
          "#page=tasks&project=sample~demo-01&panel=metrics&runner=offline&mode=" +
          (width < 768 ? "dark" : "light"),
      )
      await p.waitForSelector(table)
      await waitText("28 min")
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
      await waitText("34.2%")
      assert.equal(await p.$$eval("tbody tr", (rows) => rows.length), 6)
      assert(
        await p.evaluate(() =>
          Array.from(document.querySelectorAll("td span")).some((c) => c.textContent === "0"),
        ),
      )
      await p.type(search, "Runner")
      assert.equal(await p.$$eval("tbody tr", (rows) => rows.length), 1)
      await button("Refresh")
      await waitText("Runner utilization")
      assert.equal(await p.$eval(search, (e) => e.value), "Runner")
      await p.select(preview, "stale")
      await waitText("Refresh the workspace to read the latest metrics.")
      await p.select(preview, "empty")
      await waitText("A second revision is needed")
      await fit()
      assert.equal(
        await p.$$eval(
          "tbody tr",
          (rows) => rows.filter((r) => r.textContent.includes("Unavailable")).length,
        ),
        6,
      )
      console.log(
        "PASS measured, missing, keyboard refresh, query persistence, offline and stale metrics",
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
