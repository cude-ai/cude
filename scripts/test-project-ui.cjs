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
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR20-v1.0.html")).href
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
      await p.goto(file + "#page=projects&mode=" + (mobile ? "dark" : "light"))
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
            path: path.join(process.env.CAPTURE_DIR, "DR20-" + name + "-" + width + ".png"),
          })
      }
      const list = async (text) => {
        if (mobile) await button("Open Project lists")
        await click(
          (mobile ? "[role=dialog] " : "") +
            'nav[aria-label="Project lists"] button[aria-label="' +
            text +
            '"]',
        )
        await wait(150)
      }
      await capture("projects")
      await button("Cancel Catalog API")
      await visible("Cancel project?")
      await capture("cancel")
      await p.keyboard.press("Escape")
      await wait()
      assert.equal(await p.evaluate(() => document.activeElement?.ariaLabel), "Cancel Catalog API")
      await button("Cancel Catalog API")
      await press("Cancel project")
      await visible("Catalog API canceled.")
      assert.equal(await p.evaluate(() => document.activeElement?.ariaLabel), "Open Catalog API")
      await capture("canceled")
      await button("Open Catalog API")
      await visible("Canceled · Read only")
      assert(
        await p.$eval("main", (el) =>
          Array.from(el.querySelectorAll("button")).some(
            (b) => b.disabled && b.textContent.includes("Add task"),
          ),
        ),
      )
      if (!(await p.$("#detail-title"))) await click("#item-3")
      await click("nav[aria-label='Task detail'] button:nth-child(2)")
      await visible("Conversation history is read only")
      assert.equal(await p.$("#question"), null)
      await press("Back to projects")
      await button("Archive Catalog API")
      await press("Archive project")
      assert.equal(await p.$('[aria-label="Open Catalog API"]'), null)
      assert.equal(await p.evaluate(() => document.activeElement?.id), "projects-heading")
      await button("Archive Inventory Import")
      await capture("confirm-archive")
      await press("Archive project")
      await list("Archived")
      assert(p.url().includes("panel=archived"))
      await visible("Archived projects")
      await visible("Complete")
      await visible("Canceled")
      await capture("archive")
      await button("Restore Catalog API")
      await press("Restore project")
      await visible("It remains canceled")
      await list("Projects")
      await button("Reopen Catalog API")
      await press("Reopen project")
      assert(await p.$('[aria-label="Cancel Catalog API"]'))
      await p.select('[aria-label="Preview state"]', "working")
      await wait(350)
      await button("Cancel Catalog API")
      await visible("Stop the current job?")
      await press("Stop job")
      await visible("Cancel project?")
      await press("Keep project")
      assert(await p.$('[aria-label="Cancel Catalog API"]'))
      await list("Archived")
      await p.reload()
      await wait(350)
      await visible("Archived projects")
      await button("Restore Supplier Import")
      await press("Restore project")
      await visible("No archived projects")
      await press("View projects")
      await p.type('[aria-label="Search projects"]', "supplier")
      await visible("Supplier Import")
      assert.equal(await p.$('[aria-label="Open Catalog API"]'), null)
      await p.select('[aria-label="Preview state"]', "stale")
      await wait()
      assert(await p.$eval('[aria-label="Archive Supplier Import"]', (b) => b.disabled))
      await p.goto("about:blank")
      console.log(
        "PASS Project cancellation, read-only detail, archive, restore, reopen, stop and navigation at " +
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
  process.exit(1)
})
