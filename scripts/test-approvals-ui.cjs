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
    const table = 'table[aria-label="Approval inbox"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search approval inbox"]'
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
          "#page=tasks&project=sample~demo-01&panel=approvals&mode=" +
          (width < 768 ? "dark" : "light"),
      )
      await p.waitForSelector(table)
      await waitText("1 of 2 merges verified")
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
      await button("Accept item & merge")
      await p.select("[role=dialog] select", "separate")
      await button("Save policy")
      await waitText("Separate acceptance")
      await button("Run work item checks")
      await button("Review revisions")
      await waitText("Accept and authorize")
      await fit()
      await p.select('[role=dialog] select[aria-label="Merge state"]', "Pending")
      await waitText("Show all 2 requests")
      assert(
        await p.evaluate(() =>
          Array.from(document.querySelectorAll("button")).some(
            (b) => b.disabled && b.textContent.includes("Accept and authorize"),
          ),
        ),
      )
      await p.keyboard.press("Escape")
      await p.waitForSelector("[role=dialog]", { hidden: true })
      await button("Review revisions")
      await button("Accept and authorize")
      await waitText("Awaiting merge")
      await waitText("1 of 2 merges verified")
      await p.type(search, "Validate")
      await waitText("1 of 2 shown")
      await button("Open task")
      await p.waitForSelector('nav[aria-label="Task detail"] button:nth-child(2)')
      await p.click('nav[aria-label="Task detail"] button:nth-child(2)')
      await waitText("Messages cannot approve or reject a draft.")
      await button("Request changes")
      await p.waitForSelector("[role=dialog] textarea")
      await p.keyboard.press("Escape")
      await p.waitForSelector("[role=dialog]", { hidden: true })
      await button("Review changes")
      await waitText("Validate search queries")
      await p.goto("about:blank")
      await p.goto(file + "#page=tasks&project=sample~demo-01&panel=approvals")
      await p.waitForSelector(table)
      await p.select(preview, "stale")
      await waitText("Refresh the project before reviewing approvals.")
      await p.select(preview, "empty")
      await waitText("No decisions are waiting for review.")
      console.log(
        "PASS acceptance policy, filtered decisions, partial merge, conversation, stale and empty at",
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
