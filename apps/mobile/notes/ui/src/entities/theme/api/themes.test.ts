/** The themes of the phone and what each choice draws and writes, with the theme service of the core stood in for. */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { THEME_MODE, THEME_ORIGIN, WIRE_ERROR_CODE } from '@numen/core-client'
import { createCoreTransport, type CoreAnswers } from '@numen/core-client/testing'
import type * as Ui from '@numen/ui'
import { createThemeClients } from '@/shared/api/clients'
import { createThemeSource } from './themes'

const { reported, setDarkMode } = vi.hoisted(() => ({
  reported: [] as unknown[],
  setDarkMode: vi.fn(async (_request: { mode: string }) => undefined),
}))

vi.mock('@/shared/api/numenCore', () => ({ NumenCore: { setDarkMode } }))

vi.mock('@numen/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof Ui>()),
  reportFailure: (error: unknown) => reported.push(error),
}))

const NUMEN = 'preset:numen'
const DRACULA = 'plugin:md.numen.themes.presets/dracula'
const NORD = 'plugin:md.numen.themes.presets/nord'
const THEME_CSS: Record<string, string> = {
  [DRACULA]: ':root { --numen-surface: #282a36; }',
  [NORD]: ':root { --numen-surface: #2e3440; }',
}
const THEMES = [
  { name: NUMEN, title: 'numen', origin: THEME_ORIGIN.PRESET },
  { name: DRACULA, title: 'Dracula', origin: THEME_ORIGIN.PLUGIN },
  { name: NORD, title: 'Nord', origin: THEME_ORIGIN.PLUGIN },
]
const READ_ONLY = {
  error: WIRE_ERROR_CODE.BODY_UNWRITABLE,
  detail: 'the settings file is read-only',
}

type ThemeAnswers = NonNullable<CoreAnswers['theme']>

async function openThemes({
  applied = NUMEN,
  mode = THEME_MODE.SYSTEM,
  readTheme = ({ name }) => ({ css: THEME_CSS[name] ?? '' }),
  writeAppearance = () => ({}),
}: Partial<ThemeAnswers> & {
  applied?: string
  mode?: (typeof THEME_MODE)[keyof typeof THEME_MODE]
} = {}) {
  const writes: { name: string; mode: number }[] = []
  const transport = createCoreTransport({
    theme: {
      listThemes: () => ({ themes: THEMES, appliedTheme: applied, mode }),
      readTheme,
      writeAppearance: (request, context) => {
        writes.push({ name: request.name, mode: request.mode })
        return writeAppearance(request, context)
      },
    },
  })
  return { source: await createThemeSource(createThemeClients(transport)), writes }
}

function createGate() {
  let open = (): void => undefined
  const opened = new Promise<void>((resolve) => {
    open = resolve
  })
  return { opened, open }
}

const readStyle = (id: string): string | null | undefined =>
  document.getElementById(id)?.textContent
const drainReports = (): string[] => reported.splice(0).map(String)

afterEach(() => {
  for (const style of document.head.querySelectorAll('style[id^="numen-theme"]')) style.remove()
  setDarkMode.mockClear()
  expect(reported.splice(0)).toEqual([])
})

describe('the theme and the mode the settings apply', () => {
  it('are drawn at the start', async () => {
    const { source, writes } = await openThemes({ applied: NORD, mode: THEME_MODE.DARK })
    await vi.waitFor(() => expect(readStyle('numen-theme')).toBe(THEME_CSS[NORD]))

    expect(source.applied).toBe(NORD)
    expect(source.mode.value).toBe('dark')
    expect(readStyle('numen-theme-mode')).toContain('color-scheme: dark')
    expect(writes).toEqual([])
  })
})

describe('a mode chosen', () => {
  it('is drawn and written with the theme applied, and a theme chosen is written with the mode', async () => {
    const { source, writes } = await openThemes()

    source.chooseMode('dark')
    expect(readStyle('numen-theme-mode')).toContain('color-scheme: dark')
    expect(await source.apply(NORD)).toEqual({ ok: true })
    source.chooseMode('light')
    expect(readStyle('numen-theme-mode')).toContain('color-scheme: light;')
    await vi.waitFor(() => expect(writes).toHaveLength(3))
    source.chooseMode('system')
    expect(readStyle('numen-theme-mode')).toContain('color-scheme: light dark')
    await vi.waitFor(() => expect(writes).toHaveLength(4))

    expect(writes).toEqual([
      { name: NUMEN, mode: THEME_MODE.DARK },
      { name: NORD, mode: THEME_MODE.DARK },
      { name: NORD, mode: THEME_MODE.LIGHT },
      { name: NORD, mode: THEME_MODE.SYSTEM },
    ])
    expect(setDarkMode.mock.calls.map(([request]) => request.mode)).toEqual([
      'system',
      'dark',
      'light',
      'system',
    ])
  })

  it('stays when an earlier write of the same mode fails', async () => {
    const first = createGate()
    let count = 0
    const { source, writes } = await openThemes({
      writeAppearance: async () => {
        count += 1
        if (count > 1) return {}
        await first.opened
        return READ_ONLY
      },
    })

    source.chooseMode('dark')
    await vi.waitFor(() => expect(writes).toHaveLength(1))
    source.chooseMode('light')
    source.chooseMode('dark')
    first.open()
    await vi.waitFor(() => expect(writes).toHaveLength(2))
    await flushPromises()

    expect(drainReports()).toEqual(['Error: the settings file is read-only'])
    expect(source.mode.value).toBe('dark')
    expect(readStyle('numen-theme-mode')).toContain('color-scheme: dark')
    expect(writes.map((one) => one.mode)).toEqual([THEME_MODE.DARK, THEME_MODE.DARK])
  })

  it('goes back to the mode saved when it is not written', async () => {
    const { source } = await openThemes({ mode: THEME_MODE.DARK, writeAppearance: () => READ_ONLY })

    source.chooseMode('light')
    await vi.waitFor(() => expect(source.mode.value).toBe('dark'))

    expect(drainReports()).toEqual(['Error: the settings file is read-only'])
    expect(readStyle('numen-theme-mode')).toContain('color-scheme: dark')
  })
})

describe('a theme chosen', () => {
  it('is the one applied from then on, and the theme of Numen has no stylesheet and an empty id', async () => {
    const { source, writes } = await openThemes()

    await source.apply(DRACULA)
    expect(source.applied).toBe(DRACULA)
    expect(readStyle('numen-theme')).toBe(THEME_CSS[DRACULA])

    await source.apply('')
    expect(source.applied).toBe('')
    expect(readStyle('numen-theme')).toBe('')
    expect(writes.map((one) => one.name)).toEqual([DRACULA, NUMEN])
  })

  it('is the only one written when it is chosen while the one before is still read', async () => {
    const dracula = createGate()
    let isDraculaChosen = false
    const { source, writes } = await openThemes({
      readTheme: async ({ name }) => {
        if (name === DRACULA && isDraculaChosen) await dracula.opened
        return { css: THEME_CSS[name] ?? '' }
      },
    })
    await flushPromises()
    isDraculaChosen = true

    const first = source.apply(DRACULA)
    await flushPromises()
    const last = source.apply(NORD)
    dracula.open()
    await Promise.all([first, last])

    expect(readStyle('numen-theme')).toBe(THEME_CSS[NORD])
    expect(writes).toEqual([{ name: NORD, mode: THEME_MODE.SYSTEM }])
  })

  it('gives way to the theme applied when it is not written, also while that theme is still read', async () => {
    const nord = createGate()
    const { source } = await openThemes({
      applied: NORD,
      readTheme: async ({ name }) => {
        if (name === NORD) await nord.opened
        return { css: THEME_CSS[name] ?? '' }
      },
      writeAppearance: () => READ_ONLY,
    })

    const result = source.apply(DRACULA)
    nord.open()

    expect(await result).toEqual({ ok: false, applied: NORD })
    expect(source.applied).toBe(NORD)
    expect(readStyle('numen-theme')).toBe(THEME_CSS[NORD])
    expect(drainReports()).toEqual(['Error: the settings file is read-only'])
  })
})
