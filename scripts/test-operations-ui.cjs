const pptr = require("puppeteer-core")
const assert = require("node:assert/strict")
const path = require("node:path")
const { pathToFileURL } = require("node:url")
const sleep = (ms = 190) => new Promise((resolve) => setTimeout(resolve, ms))
async function check() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    headless: true,
    pipe: process.platform === "darwin",
    dumpio: !!process.env.CI,
    args: process.platform === "darwin" ? ["--single-process", "--disable-gpu"] : ["--disable-gpu"],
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
      await open("settings&panel=operations")
      await includes("Hub readiness")
      await includes("Wait time · p95")
      assert.equal(await p.$("#audit-title"), null)
      if (!mobile) {
        assert.ok(await p.evaluate(() => {
          const nav = document.querySelector('nav[aria-label="Settings pages"]')
          return nav.getBoundingClientRect().x < document.querySelector("#operations-title").getBoundingClientRect().x
        }))
      }
      await capture("operations")
      // One-time inline review copies of the synthetic offline fixture for the guide.
      if (process.env.GITHUB_ACTIONS && (width === 1440 || width === 390)) {
        const png = await p.screenshot({ type: "png", encoding: "base64" })
        for (const part of png.match(/.{1,4096}/g)) console.log("PreviewPNG-" + width + " " + part)
      }
      await press("Refresh")
      await includes("Backlog over five minutes")
      const search = 'input[aria-label="Search operational checks"]'
      await p.type(search, "subscription")
      await sleep()
      await includes("Backlog over five minutes")
      assert.equal(await p.evaluate(() => document.body.innerText.includes("Runner offline")), false)
      await p.focus(search)
      await p.keyboard.press("Tab")
      assert.equal(await p.evaluate(() => document.activeElement.tagName !== "BODY"), true)
      await section("Audit integrity")
      assert.equal(await p.$("#operations-title"), null)
      await p.goBack()
      await sleep(350)
      await includes("Hub readiness")
      await p.reload()
      await sleep(420)
      await includes("Capacity and demand")
    }
    assert.deepEqual(errors, [])
    console.log("PASS operational checks, keyboard focus, navigation and four viewports")
  } finally {
    await browser.close()
  }
}
check().catch((err) => {
  console.error(err)
  process.exitCode = 1
})
