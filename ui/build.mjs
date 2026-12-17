import { build } from "esbuild"
import { execFileSync } from "node:child_process"
import { copyFileSync, mkdirSync, writeFileSync, readFileSync } from "node:fs"
mkdirSync("dist", { recursive: true })
mkdirSync("preview", { recursive: true })
mkdirSync("dist/brands", { recursive: true })
copyFileSync("../assets/brand/cude-icon.png", "dist/brands/cude-icon.png")
const inlineIcon =
  "data:image/svg+xml;base64," + readFileSync("../assets/brand/cude-icon.svg", "base64")
execFileSync(
  "../node_modules/.bin/tailwindcss",
  ["-i", "theme.css", "-o", "dist/app.css", "--minify"],
  {
    stdio: "inherit",
  },
)
const header = readFileSync("theme.css", "utf8").split("@import")[0]
const cssFile = "dist/app.css"
writeFileSync(
  cssFile,
  header +
    readFileSync(cssFile, "utf8").replaceAll(
      "--tw-ring-offset-color:#fff",
      "--tw-ring-offset-color:var(--background)",
    ),
)
for (const preview of [true, false]) {
  const result = await build({
    entryPoints: ["main.tsx"],
    outdir: "dist",
    assetNames: "brands/[name]",
    publicPath: "/",
    loader: { ".svg": preview ? "dataurl" : "file", ".png": preview ? "dataurl" : "file" },
    bundle: true,
    format: "iife",
    jsx: "automatic",
    write: false,
    minify: true,
    define: { __PREVIEW__: String(preview), "process.env.NODE_ENV": '"production"' },
    legalComments: "inline",
    target: "es2022",
  })
  const js = result.outputFiles.find((file) => file.path.endsWith(".js")).text
  for (const asset of result.outputFiles) {
    if (!asset.path.endsWith(".js")) writeFileSync(asset.path, asset.contents)
  }
  if (
    !preview &&
    [
      "Northwind/shop.example",
      "82d61bcd87e1494b4cededc721f79a45ca1e6482",
      "Catalog API",
      "Supplier Import",
      "Preview state",
      "Simulate installation",
      "Simulate approval",
      "Simulate connection",
      "Simulated replies",
      "Simulate run",
      "What would you test before approving?",
      "SampleCheckout01",
      "maya@northwind.example",
      "id.northwind.example",
      "SampleLibrary02",
      "1789012345000000000",
    ].some((sample) => js.includes(sample))
  ) {
    throw new Error("Offline review data reached the hub bundle.")
  }
  const css = readFileSync("dist/app.css", "utf8")
  const title = "cude | Organization"
  const icons = preview
    ? `<link rel="icon" type="image/svg+xml" sizes="any" href="${inlineIcon}">`
    : '<link rel="icon" type="image/png" sizes="1024x1024" href="/brands/cude-icon.png">' +
      '<link rel="icon" type="image/svg+xml" sizes="any" href="/brands/cude-icon.svg">' +
      '<link rel="apple-touch-icon" href="/brands/cude-icon.png">'
  const head =
    '<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="application-name" content="cude"><meta name="description" content="Manage projects, agents, machines and integrations across your organization."><title>' +
    title +
    "</title>" +
    icons
  const body =
    '</head><body><div id="root"></div><noscript>Enable JavaScript to use this workspace.</noscript>'
  if (preview)
    writeFileSync(
      "preview/cude-DR24-v1.0.html",
      head +
        '<meta http-equiv="Content-Security-Policy" content="default-src \u0027none\u0027; connect-src \u0027none\u0027; style-src \u0027unsafe-inline\u0027; script-src \u0027unsafe-inline\u0027; img-src data:; form-action \u0027none\u0027"><style>' +
        css +
        "</style>" +
        body +
        "<script>" +
        js.replace(/<\/script/gi, "<\\/script") +
        "</script></body></html>",
    )
  else {
    writeFileSync("dist/app.js", js)
    writeFileSync(
      "dist/index.html",
      head +
        '<link rel="stylesheet" href="/app.css">' +
        body +
        '<script src="/app.js"></script></body></html>',
    )
  }
}

// Render the same compiled workspace in two independent, offline viewports.
const review = await build({
  entryPoints: ["review.tsx"],
  bundle: true,
  format: "iife",
  jsx: "automatic",
  write: false,
  minify: true,
  target: "es2022",
  define: { __PREVIEW__: "true", "process.env.NODE_ENV": '"production"' },
})
const release = readFileSync("preview/cude-DR24-v1.0.html")
const reviewHead = release
  .toString()
  .split('<div id="root">')[0]
  .replace("default-src 'none';", "default-src 'none'; frame-src blob:;")
  .replace("cude | Organization", "cude | DR-24 responsive review")
writeFileSync(
  "preview/cude-DR24-viewports-v1.0.html",
  reviewHead +
    '<div id="root"></div><script type="application/octet-stream" id="release">' +
    release.toString("base64") +
    "</script><script>" +
    review.outputFiles[0].text.replace(/<\/script/gi, "<\\/script") +
    "</script></body></html>",
)
