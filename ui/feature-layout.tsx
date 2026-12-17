import { routeParams } from "./route-params"
import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from "react"
import { PanelLeft } from "lucide-react"
import { Button } from "./components/ui/button"
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "./components/ui/sheet"
import { detailItem, detailLayout, detailRail, pageBody } from "./detail-navigation"

type Section<K extends string> = { id: K; label: string; count?: number }
type NavigationProps<K extends string> = {
  label: string
  controls: string
  items: readonly Section<K>[]
  current: K
  select: (next: K) => void
  href?: (next: K) => string
}
export function SectionNavigation<K extends string>({
  label,
  controls,
  items,
  current,
  select,
  href,
}: NavigationProps<K>) {
  return (
    <nav aria-label={label} className={detailRail}>
      {items.map(({ id, label: title, count }) => {
        const content = (
          <>
            <span className="min-w-0 flex-1">{title}</span>
            {count !== undefined && (
              <span className="text-xs font-normal text-muted-foreground tabular-nums">{count}</span>
            )}
          </>
        )
        const props = {
          "aria-label": title,
          "aria-controls": controls,
          "aria-current": current === id ? ("page" as const) : undefined,
          className: detailItem,
        }
        return href ? (
          <Button variant="ghost" key={id} asChild {...props}>
            <a
              href={href(id)}
              onClick={(event) => {
                if (
                  event.button !== 0 ||
                  event.metaKey ||
                  event.ctrlKey ||
                  event.altKey ||
                  event.shiftKey
                )
                  return
                event.preventDefault()
                select(id)
              }}
            >
              {content}
            </a>
          </Button>
        ) : (
          <Button variant="ghost" key={id} type="button" {...props} onClick={() => select(id)}>
            {content}
          </Button>
        )
      })}
    </nav>
  )
}

export const PageNotices = createContext<ReactNode>(null)
type LayoutProps = { id: string; label: string; navigation: ReactNode; children: ReactNode }

export function FeatureLayout({ id, label, navigation, children }: LayoutProps) {
  const [open, setOpen] = useState(
    () => __PREVIEW__ && innerWidth < 768 && routeParams().get("drawer") === "open",
  )
  const moved = useRef(false)
  const content = useRef<HTMLDivElement>(null)
  const notices = useContext(PageNotices)
  useEffect(() => {
    const resize = () => {
      if (window.matchMedia("(min-width: 48rem)").matches) setOpen(false)
    }
    window.addEventListener("resize", resize)
    return () => window.removeEventListener("resize", resize)
  }, [])
  return (
    <div className={detailLayout} data-slot="feature-layout">
      <div
        data-slot="secondary-sidebar"
        className="sticky top-[var(--header-height)] hidden h-[calc(100dvh-var(--header-height))] min-w-0 overflow-y-auto border-r bg-background px-2.5 py-5 md:block"
      >
        {navigation}
      </div>
      <div
        ref={content}
        id={id}
        tabIndex={-1}
        data-slot="feature-content"
        className={pageBody + " @container focus:outline-none"}
      >
        <div className="mb-3 md:hidden">
          <Sheet
            open={open}
            onOpenChange={(value) => {
              moved.current = false
              setOpen(value)
            }}
          >
            <SheetTrigger asChild>
              <Button variant="outline" type="button" aria-label={"Open " + label}>
                <PanelLeft />
                {label}
              </Button>
            </SheetTrigger>
            <SheetContent
              side="left"
              className="w-[min(18rem,88vw)] gap-4 overflow-y-auto p-3"
              onCloseAutoFocus={(event) => {
                if (moved.current) {
                  event.preventDefault()
                  content.current?.focus({ preventScroll: true })
                }
              }}
            >
              <SheetTitle className="px-3 pt-2 pr-12">{label}</SheetTitle>
              <SheetDescription className="sr-only">Select the page to open.</SheetDescription>
              <div
                onClick={(event) => {
                  if (
                    event.metaKey ||
                    event.ctrlKey ||
                    event.shiftKey ||
                    event.altKey ||
                    !(event.target as Element).closest("a,button")
                  )
                    return
                  moved.current = true
                  setOpen(false)
                }}
              >
                {navigation}
              </div>
            </SheetContent>
          </Sheet>
        </div>
        {notices}
        <div className="grid min-w-0 content-start gap-6">{children}</div>
      </div>
    </div>
  )
}
