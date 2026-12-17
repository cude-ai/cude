import lightLogo from "../assets/brand/cude-ai.svg"
import darkLogo from "../assets/brand/cude-ai-dark.svg"
import icon from "../assets/brand/cude-icon.svg"

export function CudeLogo({
  dark,
  compact = false,
  alt = "Cude.ai",
  className,
}: {
  dark: boolean
  compact?: boolean
  alt?: string
  className: string
}) {
  return (
    <img
      src={compact ? icon : dark ? darkLogo : lightLogo}
      alt={alt}
      width={compact ? 216 : 1000}
      height={216}
      className={className}
    />
  )
}
