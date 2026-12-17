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
    const page = file + "#page=tasks&project=sample~demo-01&panel=profiles"
    const table = 'table[aria-label="Project checks"]'
    const search = 'input[aria-label="Search project checks"]'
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
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 5)
      assert.equal(
        await p.$eval(menu + " [aria-current=page]", (e) => e.ariaLabel),
        "Check profiles",
      )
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
      await waitText("QA strategy")
      await fit()
      await shot("check-profiles", width)
      const repo = 'select[aria-label="Repository"]'
      const policy = 'select[aria-label="Regression policy"]'
      const row = 'select[aria-label="test:integration in ."]'
      const req = 'select[aria-label="Check requirement"]'
      const button = async (text) => {
        const b = await p.evaluateHandle(
          (t) =>
            [...document.querySelectorAll("main button")].find((el) => el.textContent.trim() === t),
          text,
        )
        await b.asElement().focus()
        await p.keyboard.press("Enter")
      }
      const preset = 'select[aria-label="Apply a requirement preset"]'
      await p.select(preset, "full")
      assert.equal(await p.$eval(row, (e) => e.value), "Required")
      await p.select(preset, "standard")
      assert.equal(await p.$eval(row, (e) => e.value), "Optional")
      await p.select(preset, "quick")
      assert.equal(await p.$eval('select[aria-label="build in ."]', (e) => e.value), "Optional")
      await button("Discard")
      await button("Add check")
      await p.type("input[name=name]", "Contract tests")
      await p.type("input[name=executable]", "pnpm")
      await p.type("input[name=args]", "invalid")
      await button("Add to rules")
      await waitText("Use a JSON array")
      await p.$eval("input[name=args]", (e) => (e.value = ""))
      await p.type("input[name=args]", '["run", "test:contract"]')
      await fit()
      await button("Add to rules")
      await waitText("pnpm run test:contract")
      await enter('button[aria-label="Remove Contract tests in ."]')
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 5)
      await button("Discard")
      await p.type(search, "no-match")
      await waitText("No matching project checks.")
      await p.click("[data-slot=list] button")
      assert(await p.$eval(search, (e) => e === document.activeElement))
      await p.select(req, "Optional")
      assert.equal(await p.$$eval("tbody tr", (rs) => rs.length), 1)
      await p.select(row, "Required")
      await waitText("No matching project checks.")
      await p.select(req, "")
      assert.equal(await p.$eval(row, (e) => e.value), "Required")
      assert(await p.$eval(repo, (e) => e.disabled))
      await p.select(policy, "no-new-regressions")
      const drop = 'input[aria-label="Maximum coverage drop"]'
      await p.type(drop, "2")
      await p.$$eval('main input[type="checkbox"]', (items) => items.forEach((e) => e.click()))
      await button("Save rules")
      await waitText("Owner settings")
      await waitText("Revision 4")
      await p.select('select[aria-label="Discovery"]', "local")
      await button("Rescan")
      await waitText("Revision 5")
      assert.equal(await p.$eval(drop, (e) => e.value), "2")
      assert.equal(
        await p.$$eval('main input[type="checkbox"]:checked', (items) => items.length),
        2,
      )
      assert.equal(await p.$eval(policy, (e) => e.value), "no-new-regressions")
      assert.equal(await p.$eval(row, (e) => e.value), "Required")
      await button("Show suggestions")
      await waitText("Latest suggestions")
      assert.equal(await p.$eval(row, (e) => e.value), "Optional")
      assert(await p.$eval(row, (e) => e.disabled))
      await fit()
      await p.select(repo, "github:2")
      await waitText("No profile yet")
      assert.match(p.url(), /repository=github%3A2/)
      assert(!(await p.$(table)))
      await p.reload()
      await waitText("No profile yet")
      await p.goBack()
      await p.waitForSelector(table)
      await p.goForward()
      await waitText("No profile yet")
      await button("Scan repository")
      await p.waitForSelector(table)
      await waitText("Revision 1")
      if (mobile) {
        await enter('button[aria-label="Open Project pages"]')
        await p.waitForSelector("[role=dialog]")
        await enter('[role=dialog] button[aria-label="Verification"]')
      } else await enter(menu + ' button[aria-label="Verification"]')
      await p.waitForSelector('table[aria-label="Task verification"]')
      assert(!(await p.$(table)))
      assert(!p.url().includes("repository="))
      await go(page + "&repository=constructor")
      await waitText("Repository access is unavailable")
      assert(!(await p.$(table)))
      assert(await p.$eval('input[aria-label="Branch"]', (e) => e.disabled))
      await go(page)
      await p.select(preview, "stale")
      await waitText("Refresh the workspace to load repository profiles.")
      assert(!(await p.$(table)))
      await p.select(preview, "empty")
      await waitText("Share a GitHub or GitLab repository")
      console.log(
        "PASS check profiles, keyboard navigation, saved rules, discovery, URL and empty states",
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
