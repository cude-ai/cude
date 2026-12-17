import type { Provider } from "./connection-data"
import github from "./brands/github.svg"
import githubDark from "./brands/github-dark.svg"
import gitlab from "./brands/gitlab.svg"
import azure from "./brands/azure.svg"
import cloudflare from "./brands/cloudflare.svg"
import figma from "./brands/figma.svg"
import infisical from "./brands/infisical.svg"
import infisicalDark from "./brands/infisical-dark.svg"
import claude from "./brands/claude.svg"
import openai from "./brands/openai.svg"
import openaiDark from "./brands/openai-dark.svg"
import gemini from "./brands/gemini.png"
import opencode from "./brands/opencode.svg"
import opencodeDark from "./brands/opencode-dark.svg"

type Brand = Provider | "claude" | "codex" | "gemini" | "opencode"
const logos: Record<Brand, [string, string?]> = {
  github: [github, githubDark],
  gitlab: [gitlab],
  azure: [azure],
  cloudflare: [cloudflare],
  figma: [figma],
  infisical: [infisical, infisicalDark],
  claude: [claude],
  codex: [openai, openaiDark],
  gemini: [gemini],
  opencode: [opencode, opencodeDark],
}

// The adjacent product name is the accessible label. Keep each mark's original proportions.
export function ProviderLogo({ brand }: { brand: Brand }) {
  const [light, dark] = logos[brand]
  const size =
    brand === "gitlab"
      ? "size-14"
      : brand === "codex"
        ? "size-10"
        : ["infisical", "gemini"].includes(brand)
          ? "size-7"
          : "size-6"
  const style = "pointer-events-none absolute max-w-none object-contain " + size
  return (
    <span
      aria-hidden="true"
      data-brand={brand}
      className="relative grid size-7 shrink-0 place-items-center"
    >
      <img alt="" src={light} className={style + (dark ? " dark:hidden" : "")} />
      {dark && <img alt="" src={dark} className={style + " hidden dark:block"} />}
    </span>
  )
}
