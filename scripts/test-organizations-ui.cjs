// Launch the built Hub with disposable synthetic data. Never print the dashboard link.
const assert = require("node:assert/strict")
const path = require("node:path")
const fs = require("node:fs")
const os = require("node:os")
const { spawn } = require("node:child_process")
const { createInterface } = require("node:readline")
const { once } = require("node:events")
const pptr = require("puppeteer-core")
async function run() {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "cude-organizations-"))
  const bin = path.resolve(process.argv[2] || "bin/cude")
  const child = spawn(bin, ["hub", "--data", path.join(root, "hub"), "--port", "0"], {
    env: { HOME: root, PATH: root },
    stdio: ["ignore", "pipe", "ignore"],
  })
  let browser
  try {
    const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]()
    await lines.next()
    const link = (await lines.next()).value
    assert(link?.startsWith("http://127.0.0.1:"))
    const base = new URL(link).origin
    browser = await pptr.launch({
      executablePath: process.env.CHROME_PATH,
      headless: true,
      pipe: true,
      args: ["--single-process", "--disable-gpu"],
    })
    const p = await browser.newPage()
    const errors = []
    p.on("pageerror", (err) => errors.push(err.message))
    p.on("request", (r) => {
      if (/^https?:/.test(r.url()) && new URL(r.url()).origin !== base)
        errors.push("external request")
    })
    p.setDefaultTimeout(7500)
    const open = 'header [aria-label^="Switch organization,"]'
    const dialog = '[role="dialog"]'
    const input = dialog + ' input[autocomplete="off"]:not([type=search])'
    const ready = async (name) =>
      p.waitForFunction(
        (q, n) => document.querySelector(q)?.textContent.trim() === n,
        {},
        open,
        name,
      )
    const enter = async (q) => {
      await p.waitForSelector(q, { visible: true })
      await p.focus(q)
      await p.keyboard.press("Enter")
    }
    const button = async (text) => {
      const handle = await p.waitForFunction(
        (text) =>
          Array.from(document.querySelectorAll("[role=dialog] button")).find(
            (e) => e.textContent.trim() === text && !e.disabled,
          ),
        {},
        text,
      )
      await handle.asElement().focus()
      await p.keyboard.press("Enter")
    }
    const edit = async (name) => {
      await p.waitForSelector(input)
      await p.focus(input)
      await p.keyboard.press("Home")
      await p.keyboard.down("Shift")
      await p.keyboard.press("End")
      await p.keyboard.up("Shift")
      await p.keyboard.press("Backspace")
      await p.keyboard.type(name)
    }
    const show = async () => {
      await enter(open)
      await p.waitForSelector('table[aria-label="Organizations"]', { visible: true })
    }
    const dismiss = async () => {
      await p.keyboard.press("Escape")
      await p.waitForSelector(dialog, { hidden: true })
    }
    const shot = async (name, width) => {
      await p.evaluate(async () => {
        await Promise.all(
          document
            .getAnimations()
            .filter((x) => x.effect?.getTiming().iterations !== Infinity)
            .map((a) => a.finished.catch(() => {})),
        )
      })
      const overflow = await p.evaluate(() =>
        [
          document.documentElement,
          ...document.querySelectorAll("header,[role=dialog],[role=dialog] [data-slot=list]"),
        ]
          .filter((el) => el.scrollWidth > el.clientWidth + 2)
          .map((el) => el.tagName),
      )
      assert.deepEqual(overflow, [])
      if (process.env.CAPTURE_DIR && [1440, 390].includes(width))
        await p.screenshot({
          path: path.join(process.env.CAPTURE_DIR, name + "-" + width + ".png"),
        })
    }
    await p.setViewport({ width: 1440, height: 940 })
    await p.goto(link)
    await ready("My organization")
    await show()
    await button("Rename current")
    await edit("Northwind")
    await button("Save name")
    await ready("Northwind")
    for (const name of ["Fabrikam", "Contoso Labs"]) {
      await show()
      await button("New organization")
      await edit(name)
      await button("Create organization")
      await ready(name)
      assert.match(new URL(p.url()).pathname, /^\/o\/[a-f0-9]{24}\/$/)
      await p.reload()
      await ready(name)
      await show()
      await enter('[aria-label="Switch to Northwind"]')
      await ready("Northwind")
      assert.equal(new URL(p.url()).pathname, "/")
    }
    for (const width of [1440, 390, 320, 1024]) {
      const mobile = width < 768
      await p.setViewport({ width, height: mobile ? 844 : 940 })
      await p.goto(base + "/?page=projects&mode=" + (mobile ? "dark" : "light"))
      await ready("Northwind")
      await show()
      await shot("organizations", width)
      const search = 'input[aria-label="Search organizations"]'
      await p.type(search, "contoso")
      assert.equal(await p.$$eval("[role=dialog] tbody tr", (rows) => rows.length), 1)
      await p.type(search, "xyz")
      await p.waitForFunction(
        () => !document.querySelector('[aria-label="Switch to Contoso Labs"]'),
      )
      await dismiss()
      assert.equal(
        await p.evaluate((q) => document.activeElement === document.querySelector(q), open),
        true,
      )
      await show()
      await button("New organization")
      await edit("Woodgrove")
      await shot("create-organization", width)
      await edit("northwind")
      await button("Create organization")
      await p.waitForSelector("[role=dialog] [role=alert]")
      await button("Back")
      await enter('[aria-label="Switch to Contoso Labs"]')
      await ready("Contoso Labs")
      assert.equal(new URL(p.url()).search, "")
      await p.goBack()
      await ready("Northwind")
    }
    assert.deepEqual(errors, [])
    console.log(
      "PASS Hub owner creation, rename, duplicate names, membership search, switching, reload, history, keyboard and four viewports",
    )
  } finally {
    if (browser) await browser.close()
    if (child.exitCode === null) {
      const exit = once(child, "exit")
      child.kill("SIGTERM")
      await exit
    }
    fs.rmSync(root, { recursive: true, force: true })
  }
}
run().catch((e) => {
  console.error(e.message.replace(/#[a-f0-9]{64}/g, "#redacted"))
  console.error(
    e.stack
      .split("\n")
      .filter((l) => l.includes("test-organizations-ui.cjs:"))
      .join("\n"),
  )
  process.exitCode = 1
})
