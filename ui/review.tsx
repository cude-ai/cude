import { useLayoutEffect, useRef, useState } from "react"
import { createRoot } from "react-dom/client"
import { Button } from "./components/ui/button"
import { Tag } from "./common"

const bytes = Uint8Array.from(atob(document.getElementById("release")!.textContent!.trim()), (c) =>
  c.charCodeAt(0),
)
const offline = URL.createObjectURL(new Blob([bytes], { type: "text/html;charset=utf-8" }))
const pages = [
  ["Single Sign On", "page=settings&panel=sso"],
  ["Users", "page=settings&panel=users"],
  ["Invitations", "page=settings&panel=invitations"],
  ["Activities", "page=activities"],
  ["Sign in", "page=settings&screen=login"],
  ["Projects", "page=projects"],
  ["Archived", "page=projects&panel=archived"],
  ["Conversation", "page=tasks&project=sample~demo-01&task=3&inspect=conversation"],
  ["Overview", "page=tasks&project=sample~demo-01&task=3"],
  ["List", "page=tasks&project=sample~demo-01&layout=list"],
  ["Draft", "page=tasks&project=sample~demo-01&task=3&inspect=code"],
  ["Blocked", "page=tasks&project=sample~demo-01&task=4"],
  ["Dependencies", "page=tasks&project=sample~demo-01&task=8"],
  ["Backlog", "page=tasks&project=sample~demo-01&task=5"],
  ["Work Items", "page=tasks&project=sample~demo-01&panel=features"],
  ["Merge checks", "page=tasks&project=sample~demo-01&panel=features&feature=normalization"],
  ["Verification", "page=tasks&project=sample~demo-01&panel=verification"],
  ["Approvals", "page=tasks&project=sample~demo-01&panel=approvals"],
  ["History", "page=tasks&project=sample~demo-01&panel=history&runner=offline"],
  ["Knowledge", "page=tasks&project=sample~demo-01&panel=knowledge"],
  ["Metrics", "page=tasks&project=sample~demo-01&panel=metrics&runner=offline"],
  ["MCP", "page=settings&panel=mcp"],
] as const
function Viewport({ page, width, height }: { page: string; width: number; height: number }) {
  const box = useRef<HTMLDivElement>(null)
  const [scale, resize] = useState(1)
  useLayoutEffect(() => {
    const target = box.current!
    const fit = () => resize(Math.min(1, target.clientWidth / width))
    fit()
    const observer = new ResizeObserver(fit)
    observer.observe(target)
    return () => observer.disconnect()
  }, [width])
  const mobile = width === 390
  return (
    <section className="min-w-0">
      <h2 className="mb-2 text-sm">
        {mobile ? "Mobile" : "Desktop"} · {width} × {height} px
      </h2>
      <div
        ref={box}
        className="w-full overflow-hidden rounded-lg border bg-background focus-within:ring-2 focus-within:ring-ring"
        style={{ height: height * scale + 2, maxWidth: width + 2 }}
      >
        <iframe
          key={page}
          className="block origin-top-left border-0 focus:outline-2 focus:-outline-offset-2 focus:outline-ring"
          title={mobile ? "Mobile workspace" : "Desktop workspace"}
          width={width}
          height={height}
          style={{ width, height, transform: "scale(" + scale + ")" }}
          src={offline + "#" + page + (mobile ? "&mode=dark" : "&mode=light")}
        />
      </div>
    </section>
  )
}
function Review() {
  const [selected, select] = useState(pages.findIndex(([title]) => title === "MCP"))
  return (
    <main className="mx-auto grid min-w-0 max-w-[121rem] gap-5 p-4 sm:p-6">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-wrap items-center gap-3">
          <h1>cude · DR-24 / v1.0</h1>
          <Tag v="neutral">Design review</Tag>
        </div>
        <nav className="flex flex-wrap gap-1" aria-label="Review pages">
          {pages.map(([name], index) => (
            <Button
              key={name}
              aria-pressed={selected === index}
              variant={selected === index ? "default" : "ghost"}
              onClick={() => select(index)}
            >
              {name}
            </Button>
          ))}
        </nav>
      </header>
      <div className="grid min-w-0 items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(19rem,21%)]">
        <Viewport page={pages[selected][1]} width={1440} height={940} />
        <Viewport page={pages[selected][1]} width={390} height={844} />
      </div>
      <p className="text-sm">Can you find the last approval while the runner is offline?</p>
    </main>
  )
}
createRoot(document.getElementById("root")!).render(<Review />)
