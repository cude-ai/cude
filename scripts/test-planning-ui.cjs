// Exercise the compiled offline review with synthetic data at desktop and mobile widths.
const pptr = require("puppeteer-core")
const assert = require("node:assert/strict")
const path = require("node:path")
const { pathToFileURL } = require("node:url")
async function test() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    headless: true,
    pipe: true,
    args: ["--single-process", "--disable-gpu"],
  })
  try {
    const page = await browser.newPage()
    const errors = []
    page.on("pageerror", (e) => errors.push(e.message))
    page.on("request", (r) => {
      if (/^https?:/.test(r.url())) errors.push("External request")
    })
    page.setDefaultTimeout(5000)
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR24-v1.0.html")).href
    const button = async (text) => {
      const node = await page.waitForFunction(
        (t) =>
          Array.from(
            (document.querySelector('[role="dialog"]') || document).querySelectorAll("button"),
          ).find((b) => !b.disabled && b.innerText.trim() === t),
        {},
        text,
      )
      await node.asElement().focus()
      await page.keyboard.press("Enter")
    }
    const see = async (text) =>
      page.waitForFunction((t) => document.body.innerText.includes(t), {}, text)
    for (const width of [1440, 390, 320, 1024]) {
      const mobile = width < 768
      await page.setViewport({ width, height: mobile ? 844 : 940 })
      await page.goto("about:blank")
      await page.goto(
        file +
          "#page=tasks&project=sample~demo-01&panel=features&feature=errors&mode=" +
          (mobile ? "dark" : "light"),
      )
      await see("Error reference")
      await button("Draft plan")
      await page.waitForSelector("[role=dialog] textarea")
      await page.keyboard.press("Escape")
      await page.waitForSelector("[role=dialog]", { hidden: true })
      await button("Draft plan")
      await page.waitForSelector("[role=dialog] textarea")
      await page.type("[role=dialog] textarea", "Include both valid and invalid requests.")
      await button("Request plan")
      await see("Proposed plan")
      await see("Check request examples")
      await see("Add 2 tasks to backlog")
      const root = '[aria-label="Feature planning"]'
      const capture = async (name) => {
        await page.evaluate(async () => document.fonts.ready)
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1))
        if (process.env.CAPTURE_DIR && [1440, 390].includes(width)) {
          await page.screenshot({
            path: path.join(process.env.CAPTURE_DIR, name + "-" + width + ".png"),
          })
        }
      }
      await page.$eval(root, (el) => el.scrollIntoView({ block: "start" }))
      await capture("plan")
      const search = root + ' [aria-label="Search proposed tasks"]'
      await page.type(search, "Describe")
      await see("Show all tasks to approve")
      assert(!(await page.$eval(root, (el) => el.innerText.includes("Add 2 tasks to backlog"))))
      await button("Show all tasks to approve")
      await button("Revise plan")
      await page.waitForSelector("[role=dialog] textarea")
      await capture("feedback")
      await page.keyboard.press("Escape")
      await page.waitForSelector("[role=dialog]", { hidden: true })
      await button("Add 2 tasks to backlog")
      await see("0 of 2 approved locally")
      assert(!(await page.evaluate(() => document.body.innerText.includes("Proposed plan"))))
      await button("Draft plan")
      await page.waitForSelector("[role=dialog] textarea")
      await button("Request plan")
      await button("Discard plan")
      await see("Draft plan")
      await button("All work items")
      await page.waitForSelector('[aria-label="Search work items"]')
      await page.goBack()
      await see("Error reference")
      await see("0 of 2 approved locally")
      console.log("PASS feature plan, keyboard, filter guard, adoption, discard and history", width)
    }
    assert.deepEqual(errors, [])
  } finally {
    await browser.close()
  }
}
test().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
