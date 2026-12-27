/** The language of dictation, kept in preferences held in memory. */
import { describe, expect, it } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { WORDS } from '../words'
import { useDictationLanguage } from './useDictationLanguage'

const failStorage = (): never => {
  throw new Error('the storage is full')
}

describe('useDictationLanguage', () => {
  it('is automatic at first and keeps the language chosen for the next start', async () => {
    const storage = createMemoryStorage()
    const first = useDictationLanguage(storage)
    await flushPromises()
    expect(first.language.value).toBe('auto')

    expect(await first.save('pt-BR')).toEqual({ ok: true, value: undefined })
    expect(first.language.value).toBe('pt-BR')

    const next = useDictationLanguage(storage)
    expect(await next.getLanguage()).toBe('pt-BR')
    expect(next.language.value).toBe('pt-BR')
  })

  it('keeps the last language and says why when the one chosen is not stored', async () => {
    const dictation = useDictationLanguage({ ...createMemoryStorage(), setItem: failStorage })
    await flushPromises()

    expect(await dictation.save('pt-BR')).toEqual({ ok: false, error: WORDS.languageNotStored })

    expect(dictation.language.value).toBe('auto')
    expect(dictation.isBusy.value).toBe(false)
  })

  it('is automatic and says why when the stored language cannot be read', async () => {
    const dictation = useDictationLanguage({ ...createMemoryStorage(), getItem: failStorage })

    expect(await dictation.getLanguage()).toBe('auto')

    expect(dictation.error.value).toBe(WORDS.languageLoadError)
  })
})
