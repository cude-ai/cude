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
    const capture = async (name) => {
      if (!process.env.CAPTURE_DIR) return
      await page.evaluate(() => document.fonts.ready)
      await page.evaluate(async () => {
        for (const a of document.getAnimations())
          if (a.effect.getTiming().iterations !== Infinity) await a.finished.catch(() => {})
      })
      await page.screenshot({ path: path.join(process.env.CAPTURE_DIR, name + ".png") })
    }
    const fits = async () =>
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    try {
      for (const width of [1440, 390, 320, 1024]) {
        const mobile = width < 768
        await page.setViewport({ width, height: mobile ? 844 : 940 })
        await page.goto("about:blank")
        await page.goto(
          file + "#page=integrations&panel=subscriptions&mode=" + (mobile ? "dark" : "light"),
        )
        await see("Add subscription")
        await see("ChatGPT Pro")
        await fits()
        const anchor = '[aria-label="Model access"]'
        const open = 'button[aria-label="Open Integration pages"]'
        const narrow = await page.evaluate(
          (s) => !!document.querySelector(s)?.getBoundingClientRect().width,
          open,
        )
        if (!narrow)
          assert.ok(
            await page.evaluate(
              (s) =>
                document.querySelector(s).getBoundingClientRect().x <
                document.querySelector("#accounts-title").getBoundingClientRect().x,
              anchor,
            ),
          )
        if (width === 1440) await capture("subscriptions-1440")
        const before = page.url()
        await button("Add subscription")
        await page.waitForSelector('[role=dialog] input[placeholder="e.g. Team ChatGPT"]')
        const checkbox = '[role=dialog] [aria-label="Select dev-node-01"]'
        await page.type('[role=dialog] input[placeholder="e.g. Team ChatGPT"]', "ChatGPT Mobile")
        await page.click(checkbox)
        const search = "[role=dialog] input[type=search]"
        await page.type(search, "edge")
        assert.equal(await page.$(checkbox), null)
        assert.equal(page.url(), before)
        await page.click(search, { clickCount: 3 })
        await page.keyboard.press("Backspace")
        await page.waitForSelector(checkbox + "[aria-checked=true]")
        await fits()
        if (width === 390) {
          await page.evaluate(() => {
            let n = document.querySelector("[role=dialog] input")
            while (n) {
              n.scrollTop = 0
              n = n.parentElement
            }
          })
          await capture("add-390")
        }
        await page.keyboard.press("Escape")
        await page.waitForSelector("[role=dialog]", { hidden: true })
        await page.waitForFunction(() =>
          document.activeElement?.textContent.includes("Add subscription"),
        )
        await button("Add subscription")
        await page.waitForSelector(checkbox)
        await page.type('[role=dialog] input[placeholder="e.g. Team ChatGPT"]', "Design review")
        await page.click(checkbox)
        await button("Save subscription")
        await see("is assigned")
        await page.keyboard.press("Escape")
        await page.waitForSelector("[role=dialog]", { hidden: true })
        await page.click('[aria-label="Edit Claude Design"]')
        await page.waitForSelector("[role=dialog]")
        await button("Save subscription")
        await see("Subscription saved")
        if (narrow) await page.click(open)
        const nav = (narrow ? "[role=dialog] " : "") + anchor
        await page.waitForSelector(nav, { visible: true })
        await page.focus(nav)
        await page.keyboard.press("Enter")
        await see("Verify access")
        assert.ok(page.url().includes("panel=models"))
        assert.equal(
          await page.evaluate(() => document.body.innerText.includes("Add subscription")),
          false,
        )
        await fits()
        if (width === 1440) await capture("models-1440")
        await button("Verify access")
        await see("Send test")
        await button("Send test")
        await see("Preview only")
        await page.goBack()
        await see("Add subscription")
      }
    } catch (e) {
      console.error(
        errors,
        page.url().slice(-84),
        await page.evaluate(() => document.body.innerText.slice(-520)),
      )
      throw e
    }
    assert.deepEqual(errors, [])
    console.log("PASS provider UI, four viewports")
  } finally {
    await browser.close()
  }
}
test().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
