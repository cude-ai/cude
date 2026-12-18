const pptr = require("puppeteer-core")
const assert = require("node:assert/strict")
const path = require("node:path")
const { pathToFileURL } = require("node:url")
const sleep = (ms = 190) => new Promise((resolve) => setTimeout(resolve, ms))
async function check() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    headless: true,
    pipe: true,
    args: ["--single-process", "--disable-gpu"],
  })
  try {
    const p = await browser.newPage()
    const errors = []
    p.on("pageerror", (err) => errors.push(err.message))
    p.on("request", (r) => {
      if (/^https?:/.test(r.url())) errors.push("Network access in preview")
    })
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR24-v1.0.html")).href
    const open = async (query) => {
      await p.goto("about:blank")
      await p.goto(
        file + "#page=" + query + "&mode=" + (p.viewport().width < 500 ? "dark" : "light"),
      )
      await sleep(420)
    }
    const press = async (text) => {
      for (const el of await p.$$("button")) {
        if (
          await el.evaluate(
            (n, t) => n.innerText.trim() === t && n.offsetWidth && !n.disabled,
            text,
          )
        ) {
          await el.click()
          await sleep()
          return
        }
      }
      throw Error("No button " + text)
    }
    const click = async (selector) => {
      await p.click(selector)
      await sleep()
    }
    const label = async (text) => click('[aria-label="' + text + '"]')
    const includes = async (text) =>
      assert((await p.$eval("body", (n) => n.innerText)).includes(text), text)
    const section = async (name) => {
      if (p.viewport().width < 768) await label("Open Settings pages")
      await click(
        (p.viewport().width < 768 ? "[role=dialog] " : "") +
          'nav[aria-label="Settings pages"] [aria-label="' +
          name +
          '"]',
      )
      await sleep(130)
      await includes(name)
    }
    const capture = async (name, fullPage = false) => {
      const width = p.viewport().width
      const issues = await p.evaluate(() => {
        const a = document.querySelector("aside")?.getBoundingClientRect(),
          h = document.querySelector("header")?.getBoundingClientRect()
        const problems = [
          document.documentElement,
          ...document.querySelectorAll(
            "main,form,[role=dialog],[data-slot=list],[data-slot=table-container]",
          ),
        ]
          .filter((n) => n.scrollWidth > n.clientWidth + 3)
          .map((n) => n.tagName + " " + n.scrollWidth + "/" + n.clientWidth)
        if (a?.width && h && a.right > h.left && a.top < h.bottom) problems.push("header overlap")
        return problems
      })
      assert.deepEqual(issues, [], width + " " + name + " " + issues)
      if ((width === 1440 || width === 390) && process.env.CAPTURE_DIR)
        await p.screenshot({
          path: path.join(process.env.CAPTURE_DIR, "DR24-" + name + "-" + width + ".png"),
          fullPage,
        })
    }
    for (const width of [1440, 390, 320, 1024]) {
      const mobile = width < 768
      await p.setViewport({ width, height: mobile ? 844 : 940 })
      await open("settings&panel=audit")
      await includes("Integrity verified")
      if (!mobile)
        assert.ok(
          await p.evaluate(
            () =>
              document.querySelector('nav[aria-label="Settings pages"]').getBoundingClientRect().x <
              document.querySelector("#audit-title").getBoundingClientRect().x,
          ),
        )
      await capture("audit")
      const head = await p.$eval("main code", (el) => el.textContent)
      const search = 'input[aria-label="Search hub events"]'
      await p.type(search, "no results please")
      await sleep()
      assert.equal(
        await p.evaluate(() => document.body.innerText.includes("Updated subscription defaults")),
        false,
      )
      await p.click(search, { clickCount: 3 })
      await p.keyboard.press("Backspace")
      await includes("Updated subscription defaults")
      await press("Compare checkpoint")
      await p.keyboard.press("Escape")
      await sleep()
      assert.equal(
        await p.evaluate(() => document.activeElement?.textContent.trim()),
        "Compare checkpoint",
      )
      await p.keyboard.press("Enter")
      await p.waitForSelector("[role=dialog] input")
      await p.type("[role=dialog] input", head)
      await press("Compare")
      await includes("Matches current checkpoint")
      await press("Compare checkpoint")
      await p.type("[role=dialog] input", "0".repeat(64))
      await press("Compare")
      await includes("No match in retained history")
      await section("Users")
      assert.equal(await p.$("#audit-title"), null)
      await label("Manage Theo Martin")
      await press("Sign out on all devices")
      await capture("sessions")
      await press("Revoke sessions and tokens")
      await includes("Sessions and MCP tokens revoked.")
      await section("MCP")
      await label("Rotate Desktop assistant")
      await includes("Rotate token?")
      await capture("rotate")
      await press("Rotate token")
      await includes("Copy your token")
      await press("Done")
      assert.equal(await p.$('[aria-label="New MCP token"]'), null)
      assert.equal(await p.$('[aria-label="Rotate Local editor"]'), null)
      await p.goBack()
      await sleep(350)
      await includes("Manage access for people")
      assert.equal(await p.$("#mcp-endpoint"), null)
    }
    assert.deepEqual(errors, [])
    console.log("PASS audit comparison, revocation and MCP rotation on four viewports")
  } finally {
    await browser.close()
  }
}
check().catch((err) => {
  console.error(err)
  process.exitCode = 1
})
