import { afterEach, describe, expect, it } from 'vitest'
import { computed } from 'vue'
import { createTranslator, setLanguage } from './index'

afterEach(() => {
  setLanguage('en')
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
