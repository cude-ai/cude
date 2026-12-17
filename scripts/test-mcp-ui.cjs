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
    const table = 'table[aria-label="Access tokens"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search access tokens"]'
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
      await p.goto(file + "#page=settings&panel=mcp&mode=" + (width < 768 ? "dark" : "light"))
      await p.waitForSelector(table)
      await waitText("Desktop assistant")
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
      await p.type(search, "Weekly")
      assert.equal(await p.$$eval("tbody tr", (rows) => rows.length), 1)
      await button("Refresh")
      assert.equal(await p.$eval(search, (e) => e.value), "Weekly")
      await p.click(search, { clickCount: 3 })
      await p.keyboard.press("Backspace")
      await button("Create token")
      await waitText("Create MCP token")
      await p.type('input[placeholder="Local editor"]', "Code partner")
      const access = 'select[aria-label="Token access"]'
      assert.equal(await p.$eval(access, (e) => e.value), "read")
      await p.select(access, "work")
      await waitText("use model quota")
      await fit()
      await button("Generate token")
      await waitText("Copy your token")
      await fit()
      assert.equal(
        await p.$eval('input[aria-label="New MCP token"]', (e) => e.value),
        "offline-example-no-access",
      )
      await button("Done")
      await waitText("Code partner")
      await button("Refresh")
      assert.equal(await p.$('input[aria-label="New MCP token"]'), null)
      await p.click('button[aria-label="Revoke Code partner"]')
      await waitText("Revoke token?")
      await button("Revoke token")
      await waitText("Token revoked.")
      assert.equal(await p.$('button[aria-label="Revoke Code partner"]'), null)
      await p.select(preview, "stale")
      await waitText("Refresh the workspace before changing tokens.")
      assert(
        await p.evaluate(
          () =>
            [...document.querySelectorAll("button")].find(
              (el) => el.textContent.trim() === "Create token",
            ).disabled,
        ),
      )
      await p.select(preview, "empty")
      await waitText("No tokens yet")
      await fit()
      console.log("PASS offline MCP list, issue, scope, refresh, revoke and stale UI", width)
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
