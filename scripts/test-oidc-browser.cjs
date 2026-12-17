// Started by TestOIDCAuthorization with two disposable loopback HTTP servers.
const pptr = require("puppeteer-core")
const fs = require("node:fs")
const assert = require("node:assert/strict")
const config = JSON.parse(fs.readFileSync(0, "utf8"))
let step = "startup"
async function run() {
  const browser = await pptr.launch({
    executablePath: process.env.CHROME_PATH,
    pipe: true,
    headless: true,
    args: [
      "--single-process",
      "--disable-gpu",
      "--ignore-certificate-errors-spki-list=" + config.fingerprint,
    ],
  })
  try {
    const p = await browser.newPage()
    await p.setViewport({ width: 1440, height: 940 })
    p.setDefaultTimeout(7500)
    const see = async (text) => {
      step = text
      await p.waitForFunction((t) => document.body.innerText.includes(t), {}, text)
    }
    const press = async (text) => {
      await see(text)
      await p.evaluate((t) => {
        const target = Array.from(document.querySelectorAll("button")).find(
          (el) => el.offsetWidth && !el.disabled && el.innerText.trim() === t,
        )
        if (!target) throw Error("Unavailable")
        target.click()
      }, text)
    }
    step = "administrator"
    await p.goto(config.root + "/?page=settings&panel=sso#" + config.admin)
    await see("Issuer URL")
    await p.type("[type=url]", config.issuer)
    await p.type('input[placeholder="Application client ID"]', "client")
    await p.type("[type=password]", "fixture-value")
    await p.click("#enable-sso")
    await press("Save changes")
    await see("Single Sign On settings saved.")
    assert.equal(await p.$eval("[type=password]", (e) => e.value), "")
    await press("Invitations")
    await press("Invite user")
    await p.waitForSelector("[type=email]")
    await p.type("[type=email]", "alice@example.org")
    await p.select("[role=dialog] select", "Admin")
    await press("Create invitation")
    await see("Invitation created")
    await p.click('[aria-label="LA · Account for Local administrator"]')
    await press("Sign out")
    await see("Continue with SSO")
    await press("Continue with SSO")
    await see("Connect your first machine")
    step = "viewer"
    await p.waitForSelector('[aria-label="AE · Account for Alice Example"]')
    assert(
      await p.evaluate(
        () =>
          !sessionStorage.getItem("cude.dashboard") &&
          !location.href.includes("code=") &&
          !document.cookie.includes("cude_sso"),
      ),
    )
    await press("Settings")
    await see("Identity provider")
    await press("Users")
    await see("Alice Example (you)")
    await press("Invitations")
    await see("Accepted")
    await press("Invite user")
    await p.waitForSelector("[type=email]")
    await p.type("[type=email]", "team@example.org")
    await press("Create invitation")
    await see("Invitation created")
    await press("Activities")
    await see("Invited team@example.org")
    await see("Accepted invitation and signed in")
    assert(
      await p.evaluate(() =>
        Array.from(document.querySelectorAll("tbody tr")).some(
          (tr) =>
            tr.innerText.includes("Invited team@example.org") &&
            tr.innerText.includes("alice@example.org") &&
            tr.innerText.includes("Alice Example"),
        ),
      ),
    )
    await p.reload()
    await see("Invited team@example.org")
    await p.click('[aria-label="AE · Account for Alice Example"]')
    await press("Sign out")
    await see("Continue with SSO")
    console.log(
      "PASS Local TLS provider, hosted setup, invitation, SSO callback, session, actor, reload and logout",
    )
  } finally {
    await browser.close()
  }
}
run().catch(() => {
  console.error("Browser check failed at " + step)
  process.exit(1)
})
