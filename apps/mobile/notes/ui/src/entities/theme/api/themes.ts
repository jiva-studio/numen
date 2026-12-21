/**
 * The themes the phone draws in, as the core lists them: the theme of Numen, the themes of the enabled plugins and the
 * person's own. The theme the settings apply is drawn into the page, each theme draws its swatch, and a theme chosen is
 * drawn and written into the settings.
 */
import { createThemeClient } from '@numen/core-client'
import { reportFailure, runInBackground } from '@numen/ui'
import numenTokens from '@numen/ui/tokens.css?raw'
import type { ThemeClients } from '@/shared/api/clients'

/** The theme of Numen, applied while none other is chosen. */
const NUMEN_THEME = 'preset:numen'

/** The style element that holds the stylesheet of the theme applied. */
const THEME_STYLE = 'numen-theme'

/** The style element that holds the stylesheet of every theme, each scoped to its swatch. */
const SWATCH_STYLE = 'numen-theme-swatches'

/** A theme the phone can draw in. */
export interface PhoneTheme {
  readonly id: string
  readonly name: string
}

/** The themes the phone can draw in, the one applied (empty for the theme of Numen) and what applies another. */
export interface ThemeSource {
  readonly list: readonly PhoneTheme[]
  readonly applied: string
  readonly apply: (id: string) => void
}

function writeStyle(id: string, css: string): void {
  const style = document.getElementById(id) ?? document.head.appendChild(document.createElement('style'))
  style.id = id
  style.textContent = css
}

/** Reads the themes from the core, draws the theme applied and, once read, the swatch of every theme. */
export async function createThemeSource(rpc: ThemeClients): Promise<ThemeSource> {
  const client = createThemeClient(rpc)
  const appearance = await client.getAppearance()
  let chosen = appearance.applied

  async function draw(name: string): Promise<void> {
    const css = name === NUMEN_THEME ? '' : await client.readTheme(name)
    if (name === chosen) writeStyle(THEME_STYLE, css)
  }

  async function drawSwatches(): Promise<void> {
    const sheets = await Promise.all(
      appearance.themes
        .filter((one) => one.name !== NUMEN_THEME)
        .map(async ({ name }) => (await client.readTheme(name)).replaceAll(':root', `[data-numen-theme="${name}"]`)),
    )
    // The theme of Numen is the tokens the page is built with, so its swatch is drawn in them.
    const numen = numenTokens.replaceAll(':root', '[data-numen-theme="numen"]')
    writeStyle(SWATCH_STYLE, [numen, ...sheets].join('\n'))
  }

  async function choose(name: string): Promise<void> {
    chosen = name
    await draw(name)
    const written = await client.writeAppearance(name, appearance.mode)
    if (!written.ok) throw new Error(written.error.message)
  }

  runInBackground(draw(chosen), reportFailure)
  runInBackground(drawSwatches(), reportFailure)
  return {
    list: appearance.themes
      .filter((one) => one.name !== NUMEN_THEME)
      .map((one) => ({ id: one.name, name: one.title })),
    applied: chosen === NUMEN_THEME ? '' : chosen,
    apply: (id) => runInBackground(choose(id || NUMEN_THEME), reportFailure),
  }
}
