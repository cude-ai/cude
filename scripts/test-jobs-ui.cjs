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
    const page = file + "#page=jobs&panel=overview"
    const table = 'table[aria-label="Jobs"]'
    const search = 'input[aria-label="Search jobs"]'
    const menu = 'nav[aria-label="Job pages"]'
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
      assert.equal(await p.$eval(menu + " [aria-current=page]", (e) => e.ariaLabel), "Overview")
      assert.equal(await p.$('table[aria-label="Runner capacity"]'), null)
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
      await fit()
      await shot("jobs", width)
      await press("Pause scheduling")
      await waitText("Resume scheduling")
      await press("Resume scheduling")
      await p.type(search, "Validate")
      await p.waitForFunction(() => document.querySelectorAll("tbody tr").length === 1)
      await enter('button[aria-label="Open Validate cart totals"]')
      await p.waitForSelector('table[aria-label="Job attempts"]')
      assert(p.url().includes("detail=job-921"))
      await fit()
      await shot("job", width)
      await p.reload()
      await waitText("Cancel job")
      await p.goBack()
      await p.waitForSelector(table)
      const open = async (label) => {
        if (mobile) {
          await enter('button[aria-label="Open Job pages"]')
          await p.waitForSelector("[role=dialog] " + menu)
        }
        await enter((mobile ? "[role=dialog] " : "") + menu + ' button[aria-label="' + label + '"]')
        if (mobile) await p.waitForSelector("[role=dialog]", { hidden: true })
      }
      await open("Capacity")
      await p.waitForSelector('table[aria-label="Runner capacity"]')
      assert.equal(await p.$(table), null)
      await fit()
      await press("Drain")
      await waitText("Enable")
      await open("Notifications")
      await waitText("Mark all as read")
      await press("Mark all as read")
      await waitText("Mark unread")
      await open("Scheduling settings")
      await waitText("Save scheduling settings")
      await fit()
      await p.select('select[name="mode"]', "manual")
      await press("Save scheduling settings")
      await open("Queue")
      await p.waitForSelector(table)
      assert.equal(await p.$('select[name="mode"]'), null)
      assert(p.url().includes("panel=queue"))
      await fit()
    }
    assert.deepEqual(errors, [])
    console.log("PASS Jobs navigation, filtering, policy, notifications and responsive controls")
  } finally {
    await browser.close()
  }
}
test().catch((error) => {
  console.error(error)
  process.exitCode = 1
})
