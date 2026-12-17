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
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR18-v1.0.html")).href
    const open = async (query) => {
      await p.goto("about:blank")
      await p.goto(file + "#page=" + query + "&mode=" + (p.viewport().width < 500 ? "dark" : "light"))
      await sleep(420)
    }
    const press = async (text) => {
      for (const el of await p.$$("button")) {
        if (
          await el.evaluate((n, t) => n.innerText.trim() === t && n.offsetWidth && !n.disabled, text)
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
          path: path.join(process.env.CAPTURE_DIR, "DR18-" + name + "-" + width + ".png"),
          fullPage,
        })
    }
    for (const width of [1440, 390, 320, 1024]) {
      const mobile = width < 768
      await p.setViewport({ width, height: mobile ? 844 : 940 })
      await open("settings&panel=sso")
      await includes("Single Sign On")
      await capture("sso", mobile)
      assert.equal(await p.$eval("input[type=password]", (e) => e.value), "")
      await section("Users")
      assert.equal(await p.$("#oidc-callback"), null)
      await capture("users")
      await label("Manage Theo Martin")
      await press("Suspend user")
      await includes("Access suspended.")
      await label("Manage Theo Martin")
      await press("Restore access")
      await includes("Access restored.")
      await section("Invitations")
      await capture("invitations")
      await press("Invite user")
      await capture("invite")
      await p.type("[type=email]", "test@example.org")
      await press("Create invitation")
      await includes("test@example.org")
      await label("Revoke test@example.org")
      await p.keyboard.press("Escape")
      await sleep()
      assert.equal(await p.evaluate(() => document.activeElement?.ariaLabel), "Revoke test@example.org")
      await label("Revoke test@example.org")
      await press("Revoke invitation")
      await includes("Invitation revoked.")
      await p.reload()
      await sleep(440)
      await includes("Invitations")
      await section("Single Sign On")
      await click("#enable-sso")
      await press("Save changes")
      await includes("SSO is disabled")
      await section("Invitations")
      await includes("Enable Single Sign On before sharing")
      await p.goBack()
      await sleep(320)
      await includes("Identity provider")
      await p.select('[aria-label="Preview state"]', "stale")
      await sleep()
      assert(await p.$eval("#enable-sso", (e) => e.disabled))
      await open("activities")
      await includes("maya@northwind.example")
      await capture("activity")
      await p.select('[aria-label="Filter by actor"]', "a")
      await sleep()
      assert(!(await p.$eval("table", (n) => n.innerText)).includes("theo@northwind.example"))
      await open("settings&screen=login")
      await capture("login")
      await press("Continue with SSO")
      await includes("Projects")
      console.log(
        "PASS SSO, directory, access changes, invitations, keyboard, history, stale controls, activity filter and login at " +
          width,
      )
    }
    assert.deepEqual(errors, [])
  } finally {
    await browser.close()
  }
}
check().catch((e) => {
  console.error(e)
  process.exit(1)
})
