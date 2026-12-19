const pptr = require("puppeteer-core"),
  assert = require("node:assert/strict")
const { pathToFileURL } = require("node:url")
const path = require("node:path")
const wait = (ms = 180) => new Promise((resolve) => setTimeout(resolve, ms))
async function test() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    headless: true,
    pipe: true,
    args: ["--single-process", "--disable-gpu"],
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
            path: path.join(process.env.CAPTURE_DIR, "DR24-" + name + "-" + width + ".png"),
            fullPage: name !== "form",
          })
      }
      await visible("Merges verified")
      await capture("features")
      await click("#add-feature")
      await visible("Acceptance criteria")
      await click('[role=dialog] input[maxlength="120"]')
      await p.keyboard.type("Clarify error messages")
      await p.type("[role=dialog] textarea", "Return the error code with an example.")
      await click("[role=dialog] [role=checkbox]")
      await press("Add change")
      await p.type("[role=dialog] input[type=number]", "112")
      await capture("form")
      await press("Create feature")
      await visible("Clarify error messages")
      await click("#add-feature")
      await p.keyboard.press("Escape")
      await wait()
      assert.equal(await p.evaluate(() => document.activeElement?.id), "add-feature")
      await p.type('[aria-label="Search work items"]', "Consistent")
      await button("Open Consistent product names")
      await visible("1 of 2 verified")
      await capture("merge")
      await press("Edit scope")
      await visible("Saving a new scope resets merge checks.")
      await p.keyboard.press("Escape")
      await wait()
      await button("Verify merge 87")
      await visible("2 of 2 verified")
      await press("Open approvals")
      await press("Run work item checks")
      await press("Review revisions")
      await press("Accept and authorize")
      await p.goBack()
      await visible("2 of 2 verified")
      await press("Verify and complete")
      await press("Complete feature")
      await visible("Completed")
      await press("All work items")
      assert.equal(await p.$eval('[aria-label="Search work items"]', (n) => n.value), "Consistent")
      await p.goBack()
      await wait()
      await visible("Consistent product names")
      await p.goto("about:blank")
      await p.goto(file + "#page=machines&mode=" + (mobile ? "dark" : "light"))
      await wait(350)
      await press("Connect machine")
      await p.select("[role=dialog] select", "local")
      await wait()
      await visible("runner install --hub")
      await visible("runner start")
      await visible("install.sh")
      await capture("runner")
      await p.keyboard.press("Escape")
      await wait()
      assert.deepEqual(errors, [])
      console.log(
        "PASS Feature creation, scope, merge checks, confirmation, focus and history at " + width,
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
