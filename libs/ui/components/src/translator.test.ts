import { afterEach, describe, expect, it, vi } from 'vitest'
import { computed } from 'vue'
import { applyLanguageChoice, createTranslator, getLanguage, setLanguage } from './index'

afterEach(() => {
  setLanguage('en')
  vi.restoreAllMocks()
})

describe('createTranslator', () => {
  it('changes a computed text when the language changes', () => {
    const t = createTranslator({ en: { greeting: 'Hello' }, ru: { greeting: 'Привет' } })
    const text = computed(() => t('greeting'))
    expect(text.value).toBe('Hello')

    setLanguage('ru')

    expect(text.value).toBe('Привет')
  })

  it('shows English when it has no texts in the language', () => {
    const t = createTranslator({ en: { greeting: 'Hello' } })

    setLanguage('ru')

    expect(t('greeting')).toBe('Hello')
  })
})

describe('applyLanguageChoice', () => {
  it.each([
    ['ru-RU', 'ru'],
    ['ru', 'ru'],
    ['de-DE', 'en'],
  ])('shows a system in %s as %s', (system, shown) => {
    vi.spyOn(globalThis.navigator, 'language', 'get').mockReturnValue(system)

    applyLanguageChoice('system')

    expect(getLanguage()).toBe(shown)
  })

  it('shows the chosen language whatever the system has', () => {
    vi.spyOn(globalThis.navigator, 'language', 'get').mockReturnValue('ru-RU')

    applyLanguageChoice('en')

    expect(getLanguage()).toBe('en')
  })
})
