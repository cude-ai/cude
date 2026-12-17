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
    const file = pathToFileURL(path.resolve("ui/preview/cude-DR20-v1.0.html")).href
    const table = 'section[aria-label="Task prerequisites"]'
    const preview = 'select[aria-label="Preview state"]'
    const search = 'input[aria-label="Search available prerequisites"]'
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
          "#page=tasks&project=sample~demo-01&task=8&mode=" +
          (width < 768 ? "dark" : "light"),
      )
      await p.waitForSelector(table)
      await waitText("1 of 2 ready")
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
      await p.focus(table+" button:last-child")
      await p.keyboard.press("Enter")
      await p.waitForFunction(()=>location.hash.includes("task=3"))
      await p.goBack()
      await p.waitForSelector(table)
      await p.click('[aria-label="Edit task"]')
      await p.waitForSelector("[role=dialog] summary")
      await p.focus("[role=dialog] summary")
      await p.keyboard.press("Enter")
      await p.waitForSelector(search, {visible:true})
      await p.type(search, "Normalize")
      await waitText("1 of 7 shown")
      await p.focus('[role=dialog] [role=checkbox]')
      await p.keyboard.press("Space")
      await waitText("Prerequisites (3)")
      await fit()
      await button("Save changes")
      await waitText("2 of 3 ready")
      assert.equal(await p.$$("section[aria-label='Task prerequisites'] button").then(r=>r.length),3)
      console.log("PASS prerequisite links, keyboard, filters and saved hidden rows at", width)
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
