import { useRef, useState } from "react"
import { Plus } from "lucide-react"
import { Input } from "./components/ui/input"
import { Button } from "./components/ui/button"
import { Tag } from "./common"
import { figmaFileKey, type Resource } from "./connection-data"

export function FigmaFileInput({
  rows,
  disabled,
  add,
}: {
  rows: Resource[]
  disabled: boolean
  add: (key: string) => Promise<boolean>
}) {
  const [link, setLink] = useState("")
  const [invalid, setInvalid] = useState(false)
  const field = useRef<HTMLInputElement>(null)
  const first = __PREVIEW__ && !rows.some((row) => row.ID === "sample-SampleCheckout01")
  const sample = __PREVIEW__
    ? first
      ? "https://www.figma.com/design/SampleCheckout01/Mobile-checkout"
      : "https://www.figma.com/design/SampleLibrary02/Component-library"
    : ""
  if (rows.length >= 10) return <Tag v="warning">10 files added. Remove a file to add another.</Tag>
  return (
    <form
      noValidate
      className="grid min-w-0 gap-2"
      onSubmit={async (event) => {
        event.preventDefault()
        if (disabled) return
        const key = figmaFileKey(link)
        if (!key) {
          setInvalid(true)
          field.current?.focus()
          return
        }
        if (await add(key)) setLink("")
        requestAnimationFrame(() => field.current?.focus())
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-1">
        <label htmlFor="figma-file-link" className="text-sm font-medium">
          Figma file link
        </label>
        {__PREVIEW__ && (first || !rows.some((row) => row.ID === "sample-SampleLibrary02")) && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={disabled}
            onClick={() => {
              setInvalid(false)
              setLink(sample)
              field.current?.focus()
            }}
          >
            Use sample link
          </Button>
        )}
      </div>
      <div className="flex min-w-0 flex-wrap gap-2">
        <Input
          ref={field}
          id="figma-file-link"
          name="figma-file-link"
          type="url"
          inputMode="url"
          className="min-w-0 flex-1 basis-44 text-base sm:text-sm"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          aria-invalid={invalid}
          disabled={disabled}
          aria-describedby="figma-file-hint"
          value={link}
          placeholder="Paste a file link"
          onChange={(event) => {
            setLink(event.target.value)
            setInvalid(false)
          }}
        />
        <Button type="submit" disabled={disabled}>
          <Plus />
          Add file
        </Button>
      </div>
      <div className="text-sm text-muted-foreground" id="figma-file-hint">
        {invalid ? (
          <span role="alert">
            <Tag v="destructive">Paste an HTTPS file link from figma.com.</Tag>
          </span>
        ) : (
          "Links to frames apply to the whole file. Only file and folder names can be shared."
        )}
      </div>
    </form>
  )
}
