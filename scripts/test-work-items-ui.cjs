const pptr = require("puppeteer-core"),
  assert = require("node:assert/strict")
const { pathToFileURL } = require("node:url")
const path = require("node:path")
const wait = (ms = 180) => new Promise((resolve) => setTimeout(resolve, ms))
async function test() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    headless: true,
    pipe: process.platform === "darwin",
    args: process.platform === "darwin" ? ["--single-process", "--disable-gpu"] : ["--disable-gpu"],
  })
  try {
    const p = await browser.newPage(),
      errors = []
    p.on("pageerror", (e) => errors.push(e.message))
    p.on("request", (r) => {
      if (/^https?:/.test(r.url())) errors.push("unexpected network request")
    })
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR24-v1.0.html")).href
    const click = async (selector) => {
      await p.click(selector)
      await wait()
    }
    const button = async (label) => click('button[aria-label="' + label + '"]')
    const visible = async (text) =>
      assert((await p.$eval("body", (n) => n.innerText)).includes(text), text)
    const press = async (text) => {
      const ok = await p.evaluate((t) => {
        const root = document.querySelector("[role=dialog]") || document
        const el = Array.from(root.querySelectorAll("button")).find(
          (n) => n.textContent.trim() === t && n.getBoundingClientRect().width && !n.disabled,
        )
        if (el) el.click()
        return !!el
      }, text)
      assert(ok, text)
      await wait()
    }
    for (const width of [1440, 390, 320, 1024]) {
      const mobile = width < 768
      await p.setViewport({ width, height: mobile ? 844 : 940 })
      await p.goto("about:blank")
      await p.goto(
        file +
          "#page=tasks&project=sample~demo-01&panel=features&mode=" +
          (mobile ? "dark" : "light"),
      )
      await wait(400)
      const capture = async (name) => {
        const issues = await p.evaluate(() =>
          [
            document.documentElement,
            ...document.querySelectorAll(
              "main,[role=dialog],[data-slot=list],[data-slot=table-container]",
            ),
          ]
            .filter((n) => n.scrollWidth > n.clientWidth + 3)
            .map((n) => n.tagName + " " + n.scrollWidth + "/" + n.clientWidth),
        )
        assert.deepEqual(issues, [], width + " " + name + " " + issues)
        if ((width === 1440 || width === 390) && process.env.CAPTURE_DIR)
          await p.screenshot({
            path: path.join(process.env.CAPTURE_DIR, "work-" + name + "-" + width + ".png"),
            fullPage: false,
          })
      }

      const tab = '[aria-label="Work item views"] button'
      const report = "CSV export drops the last row"
      await p.focus(tab + ":nth-child(3)")
      await p.keyboard.press("Enter")
      await wait()
      assert(p.url().includes("list_features_view=Bugs"))
      await p.reload()
      await wait(400)
      assert.equal(
        await p.$eval(tab + ":nth-child(3)", (n) => n.getAttribute("aria-pressed")),
        "true",
      )
      await click("#add-feature")
      await visible("Bug title")
      await p.type('[role=dialog] input[maxlength="120"]', report)
      await p.type("[role=dialog] textarea", "Export every selected row, including the last one.")
      await p.select('[aria-label="Severity"]', "critical")
      await capture("form")
      await press("Create bug")
      await visible(report)
      await button("Open " + report)
      await visible("Bug report")
      await press("Edit scope")
      await p.select('[aria-label="Reproduction"]', "reproduced")
      await wait()
      for (const [name, value] of Object.entries({
        "Steps to reproduce": "Select 50 rows and export CSV.",
        "Expected behavior": "50 data rows",
        "Actual behavior": "49 data rows",
        "Root cause": "The upper slice boundary excludes the final record.",
        "Fix plan": "Include the last selected row and cover single-row export.",
      })) {
        const handle = await p.evaluateHandle(
          (name) =>
            [...document.querySelectorAll("label")]
              .find((n) => n.innerText.trim() === name)
              ?.querySelector("textarea"),
          name,
        )
        await handle.type(value)
      }
      await press("Save scope")
      await wait()
      await visible("Ready to plan")
      await capture("detail")
      await press("All work items")
      await visible(report)
      await button("Work item filters")
      await p.select('[aria-label="Severity"]', "critical")
      await visible(report)
      await button("Work item filters")
      await click(tab + ":first-child")
      await wait()
      await button("Work item filters")
      await p.select('[aria-label="Severity"]', "")
      await button("Work item filters")
      await visible("Consistent product names")
      await capture("list")
      await click("#add-feature")
      for (const kind of ["improvement", "technical-debt", "research", "feature"]) {
        await p.select('[aria-label="Work item type"]', kind)
        await wait()
        assert.equal(await p.$('[aria-label="Severity"]'), null)
      }
      await p.keyboard.press("Escape")
      await wait()
      assert.deepEqual(errors, [])
      console.log(
        "PASS work item views, bug intake, diagnosis, filters, keyboard and layout at " + width,
      )
    }
  } finally {
    await browser.close()
  }
}
test().catch((err) => {
  console.error(err)
  process.exit(1)
})
