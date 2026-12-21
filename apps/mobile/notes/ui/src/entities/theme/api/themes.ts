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

/** What became of a theme chosen: applied, or not, with the theme still applied (empty for the theme of Numen). */
type ThemeApplied = { readonly ok: true } | { readonly ok: false; readonly applied: string }

/** The themes the phone can draw in, the one applied (empty for the theme of Numen) and what applies another. */
export interface ThemeSource {
  readonly list: readonly PhoneTheme[]
  readonly applied: string
  readonly apply: (id: string) => Promise<ThemeApplied>
}

function writeStyle(id: string, css: string): void {
  const style =
    document.getElementById(id) ?? document.head.appendChild(document.createElement('style'))
  style.id = id
  style.textContent = css
}

function getShownId(name: string): string {
  return name === NUMEN_THEME ? '' : name
}

/**
 * Reads the themes from the core, draws the theme applied and, once read, the swatch of every theme. The themes chosen
 * are applied one after another, and a theme a later choice replaces before its turn is skipped, so the settings end at
 * the last one chosen.
 */
export async function createThemeSource(rpc: ThemeClients): Promise<ThemeSource> {
  const client = createThemeClient(rpc)
  const appearance = await client.getAppearance()
  let applied = appearance.applied
  let appliedCss = ''
  let chosen = applied

  async function readCss(name: string): Promise<string> {
    return name === NUMEN_THEME ? '' : client.readTheme(name)
  }

  async function drawApplied(): Promise<void> {
    const css = await readCss(applied)
    if (chosen !== applied) return
    appliedCss = css
    writeStyle(THEME_STYLE, css)
  }

  async function drawSwatches(): Promise<void> {
    const sheets = await Promise.all(
      appearance.themes
        .filter((one) => one.name !== NUMEN_THEME)
        .map(async ({ name }) =>
          (await client.readTheme(name)).replaceAll(':root', `[data-numen-theme="${name}"]`),
        ),
    )
    // The theme of Numen is the tokens the page is built with, so its swatch is drawn in them.
    const numen = numenTokens.replaceAll(':root', '[data-numen-theme="numen"]')
    writeStyle(SWATCH_STYLE, [numen, ...sheets].join('\n'))
  }

  function fail(error: unknown): ThemeApplied {
    reportFailure(error)
    writeStyle(THEME_STYLE, appliedCss)
    return { ok: false, applied: getShownId(applied) }
  }

  async function saveTheme(name: string): Promise<ThemeApplied> {
    if (name !== chosen) return { ok: true }
    try {
      const css = await readCss(name)
      if (name !== chosen) return { ok: true }
      writeStyle(THEME_STYLE, css)
      const written = await client.writeAppearance(name, appearance.mode)
      if (!written.ok) return fail(new Error(written.error.message))
      applied = name
      appliedCss = css
      return { ok: true }
    } catch (error) {
      return fail(error)
    }
  }

  let turn: Promise<unknown> = drawApplied().catch(reportFailure)
  runInBackground(drawSwatches(), reportFailure)
  return {
    list: appearance.themes
      .filter((one) => one.name !== NUMEN_THEME)
      .map((one) => ({ id: one.name, name: one.title })),
    get applied() {
      return getShownId(applied)
    },
    apply: (id) => {
      const name = id || NUMEN_THEME
      chosen = name
      const result = turn.then(() => saveTheme(name))
      turn = result
      return result
    },
  }
}
