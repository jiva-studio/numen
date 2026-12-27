/** The choice among the themes of the settings, over a source of themes the test answers for. */
import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type { ThemeSource } from '@/entities/theme'
import { getThemeName, useThemeChoice } from './themeChoice'

const LIST = [
  { id: 'dracula', name: 'Dracula' },
  { id: 'nord', name: 'Nord' },
]

const createSource = (apply: ThemeSource['apply']): ThemeSource => ({
  list: LIST,
  applied: 'nord',
  mode: ref('system'),
  chooseMode: () => undefined,
  apply,
})

describe('useThemeChoice', () => {
  it('starts at the theme applied and keeps the one chosen', async () => {
    const choice = useThemeChoice(createSource(() => Promise.resolve({ ok: true })))
    expect(getThemeName(choice)).toBe('Nord')

    choice.choose('dracula')
    await flushPromises()

    expect(getThemeName(choice)).toBe('Dracula')
  })

  it('goes back to the theme applied when the one chosen is not', async () => {
    const choice = useThemeChoice(
      createSource(() => Promise.resolve({ ok: false, applied: 'nord' })),
    )

    choice.choose('dracula')
    expect(getThemeName(choice)).toBe('Dracula')
    await flushPromises()

    expect(getThemeName(choice)).toBe('Nord')
  })
})
