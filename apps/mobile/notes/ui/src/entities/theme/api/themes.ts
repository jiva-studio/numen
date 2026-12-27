/**
 * The themes the phone draws in, as the core lists them: the theme of Numen, the themes of the enabled plugins and the
 * person's own. The theme the settings apply is drawn into the page, each theme draws its swatch, and a theme chosen is
 * drawn and written into the settings.
 */
import { ref, type Ref } from 'vue'
import {
  createAppearanceClient,
  type AppearanceClient,
  type ThemeAppearance,
  type ThemeMode,
} from '@numen/core-client'
import { reportFailure, runInBackground } from '@numen/ui'
import numenTokens from '@numen/ui/tokens.css?raw'
import type { ThemeClients } from '@/shared/api/clients'
import { NumenCore } from '@/shared/api/numenCore'

export type { ThemeMode }

/** The theme of Numen, applied while none other is chosen. */
const NUMEN_THEME = 'preset:numen'

/** The style element that holds the stylesheet of the theme applied. */
const THEME_STYLE = 'numen-theme'

const MODE_STYLE = 'numen-theme-mode'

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
  readonly mode: Readonly<Ref<ThemeMode>>
  readonly chooseMode: (mode: ThemeMode) => void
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

function drawMode(mode: ThemeMode): void {
  const scheme = mode === 'system' ? 'light dark' : mode
  writeStyle(MODE_STYLE, `:root { color-scheme: ${scheme}; }`)
  runInBackground(NumenCore.setDarkMode({ mode }), reportFailure)
}

async function drawSwatches(client: AppearanceClient, appearance: ThemeAppearance): Promise<void> {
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

/**
 * Reads the themes from the core, draws the theme applied and, once read, the swatch of every theme. The themes chosen
 * are applied one after another, and a theme a later choice replaces before its turn is skipped, so the settings end at
 * the last one chosen.
 */
export async function createThemeSource(rpc: ThemeClients): Promise<ThemeSource> {
  const client = createAppearanceClient(rpc)
  const appearance = await client.getAppearance()
  const mode = ref(appearance.mode)
  let savedMode = appearance.mode
  let modeRevision = 0
  // The theme's stylesheet follows the mode and can pin a single palette.
  drawMode(mode.value)
  let applied = appearance.applied
  let appliedCss = ''
  let chosen = applied

  async function readCss(name: string): Promise<string> {
    return name === NUMEN_THEME ? '' : client.readTheme(name)
  }

  async function drawApplied(): Promise<void> {
    const css = await readCss(applied)
    appliedCss = css
    if (chosen !== applied) return
    writeStyle(THEME_STYLE, css)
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
      const written = await client.writeAppearance(name, savedMode)
      if (!written.ok) return fail(new Error(written.error.message))
      applied = name
      appliedCss = css
      return { ok: true }
    } catch (error) {
      return fail(error)
    }
  }

  async function saveMode(next: ThemeMode, revision: number): Promise<void> {
    if (revision !== modeRevision) return
    try {
      const written = await client.writeAppearance(applied, next)
      if (!written.ok) throw new Error(written.error.message)
      savedMode = next
    } catch (error) {
      reportFailure(error)
      if (revision !== modeRevision) return
      mode.value = savedMode
      drawMode(savedMode)
    }
  }

  let turn: Promise<unknown> = drawApplied().catch(reportFailure)
  runInBackground(drawSwatches(client, appearance), reportFailure)
  return {
    mode,
    chooseMode: (next) => {
      if (next === mode.value) return
      mode.value = next
      drawMode(next)
      const revision = ++modeRevision
      turn = turn.then(() => saveMode(next, revision))
    },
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
