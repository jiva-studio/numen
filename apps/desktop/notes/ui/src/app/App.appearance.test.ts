/**
 * The commands of the settings that decide how the window is drawn, made from the
 * declarations the core serves: the theme, light or dark, and the two sizes.
 *
 * A theme, a half and a size are applied as the keyboard moves over the list, so the tests check
 * what the window shows while the list is navigated and what it shows after the list is left.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import {
  requests,
  listCards,
  mountWindowWithPalette,
  mockVaultState,
  settle,
} from '@/testing/window'
import { SETTINGS_WORDS, type PluginSettingInfo } from '@/entities/settings'

const MARKER = 'data-appearance'
const IS_MODE = 'mode'
const IS_THEME = 'theme'
const IS_SIZES = 'sizes'

/** What the core declares for the settings of the shell that the palette offers. */
const SHELL: readonly PluginSettingInfo[] = [
  {
    key: 'appearance.theme',
    type: 'enum',
    title: 'Theme',
    description: '',
    default: 'preset:numen',
    palette: true,
    icon: 'palette',
    preview: true,
    optionsFrom: 'themes',
  },
  {
    key: 'appearance.mode',
    type: 'enum',
    title: 'Light or dark',
    description: '',
    default: 'system',
    palette: true,
    icon: 'contrast',
    preview: true,
    options: [
      { value: 'system', title: 'System', detail: '' },
      { value: 'light', title: 'Light', detail: '' },
      { value: 'dark', title: 'Dark', detail: '' },
    ],
  },
  {
    key: 'appearance.interfaceScale',
    type: 'range',
    title: 'Interface size',
    description: '',
    default: 1,
    palette: true,
    icon: 'ruler',
    preview: true,
    min: 0.8,
    max: 2,
    step: 0.1,
  },
  {
    key: 'appearance.textScale',
    type: 'range',
    title: 'Reading size',
    description: '',
    default: 1,
    palette: true,
    icon: 'a-large-small',
    preview: true,
    min: 0.8,
    max: 1.75,
    step: 0.1,
  },
]

describe('the commands of the settings over how the window is drawn', () => {
  /** What the mode's element holds while the tokens are read as a pair. */
  const PAIR = ':root { color-scheme: light dark; }'
  /** The file of the applied theme, as the page was served. */
  const SERVED = ':root { --numen-surface: #101014 }'
  /** What the page was served drawn at, which is as it is designed. */
  const SIZED = ':root { --numen-interface-scale: 1; --numen-text-scale: 1; }'

  const createStyle = (is: string, css: string) => {
    const one = document.createElement('style')
    one.setAttribute(MARKER, is)
    one.textContent = css
    return one
  }

  /** The elements of the mode, the theme and the sizes, in order; the editor tokens are not among them. */
  const getHeadStyles = () =>
    [IS_MODE, IS_THEME, IS_SIZES].map(
      (is) => document.head.querySelector(`style[${MARKER}="${is}"]`)?.textContent,
    )

  /** The markers of the elements of the head, in order. */
  const getHeadMarkers = () =>
    [...document.head.querySelectorAll('style')].map((one) => one.getAttribute(MARKER))

  const field = () => document.body.querySelector<HTMLInputElement>('[data-palette="field"]')

  const press = async (key: string) => {
    field()?.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    await settle()
  }

  const type = async (text: string) => {
    const into = field()
    if (!into) return
    into.value = text
    into.dispatchEvent(new Event('input'))
    await settle()
  }

  /** The page as the window's handler serves it, before the window is drawn. */
  beforeEach(() => {
    mockVaultState.app = SHELL
    for (const one of document.head.querySelectorAll('style')) one.remove()
    document.head.append(
      createStyle(IS_MODE, PAIR),
      createStyle(IS_THEME, SERVED),
      createStyle(IS_SIZES, SIZED),
    )
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  /** The keyboard settled on a row. */
  const wait = () => vi.advanceTimersByTimeAsync(200)

  /** The window drawn with the commands open. */
  const openPalette = async () => {
    const window = await mountWindowWithPalette()
    globalThis.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', ctrlKey: true }))
    await settle()
    return window
  }

  /** The commands open, and the one the words typed name taken up. */
  const runCommand = async (words: string) => {
    const window = await openPalette()
    await type(words)
    await press('Enter')
    return window
  }

  /** The groups standing, by the name each carries. */
  const groups = () =>
    [...document.body.querySelectorAll('[data-palette="title"]')].map((one) =>
      one.textContent?.trim(),
    )

  /** The row the keyboard is standing on, read off the document. */
  const getStandingRow = () =>
    document.body.querySelector('[data-here] [data-palette="name"]')?.textContent?.trim()

  describe('the editor tokens', () => {
    it('are written after the mode, the theme and the sizes once the window has started', async () => {
      await mountWindowWithPalette()

      expect(getHeadMarkers()).toStrictEqual([IS_MODE, IS_THEME, IS_SIZES, 'editor'])
    })
  })

  describe('the step that offers the themes', () => {
    it('draws the themes in a group named for the setting, and opens on the applied theme', async () => {
      mockVaultState.applied = 'mine:sea'

      await runCommand('theme')

      expect(groups()).toStrictEqual(['Theme'])
      expect(getStandingRow()).toBe('sea')
      expect(getHeadStyles()).toStrictEqual([PAIR, SERVED, SIZED])
    })

    it('applies the theme the keyboard moves to', async () => {
      await runCommand('theme')

      await press('ArrowDown')

      expect(getHeadStyles()).toStrictEqual([PAIR, ':root { --numen-surface: mine:sea }', SIZED])
      expect(requests.settingsWritten).toStrictEqual([])
    })

    it('keeps the chosen theme applied, and writes it down', async () => {
      await runCommand('theme')
      await press('ArrowDown')

      await press('Enter')
      await wait()

      expect(requests.settingsWritten).toStrictEqual(['app.appearance.theme "mine:sea"'])
      expect(getHeadStyles()).toStrictEqual([PAIR, ':root { --numen-surface: mine:sea }', SIZED])
    })
  })

  describe('the step that offers light and dark', () => {
    it('writes the half that was chosen, leaving the theme where it was', async () => {
      await runCommand('light')
      await press('End')

      await press('Enter')
      await wait()

      expect(requests.settingsWritten).toStrictEqual(['app.appearance.mode "dark"'])
      expect(getHeadStyles()).toStrictEqual([':root { color-scheme: dark; }', SERVED, SIZED])
    })
  })

  describe('the step that offers how large the interface is drawn', () => {
    it('keeps drawing at the size that was chosen, and writes it down', async () => {
      await runCommand('interface')
      await press('End')

      await press('Enter')
      await wait()

      expect(requests.settingsWritten).toStrictEqual(['app.appearance.interfaceScale 2'])
      expect(getHeadStyles().at(-1)).toBe(
        ':root { --numen-interface-scale: 2; --numen-text-scale: 1; }',
      )
    })

    it('says what the settings rejected, where the window says what it could not do', async () => {
      mockVaultState.writeError = 'appearance.interfaceScale is 2, which is outside 0.8 to 1.5'
      await runCommand('interface')
      await press('End')

      await press('Enter')
      await wait()

      expect(listCards().join(' ')).toContain(SETTINGS_WORDS.unturned)
      expect(getHeadStyles()).toStrictEqual([PAIR, SERVED, SIZED])
    })
  })

  describe('the step that offers how large the text is set', () => {
    it('writes the size that was chosen alongside the interface’s, which remains', async () => {
      await runCommand('reading')
      await press('End')

      await press('Enter')
      await wait()

      expect(requests.settingsWritten).toStrictEqual(['app.appearance.textScale 1.75'])
      expect(getHeadStyles().at(-1)).toBe(
        ':root { --numen-interface-scale: 1; --numen-text-scale: 1.75; }',
      )
    })
  })
})
