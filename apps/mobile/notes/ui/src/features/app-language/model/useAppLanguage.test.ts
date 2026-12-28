import { flushPromises } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { asFailure } from '@numen/result'
import { getLanguage, setLanguage } from '@numen/ui'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { useAppLanguage } from './useAppLanguage'

afterEach(() => {
  setLanguage('en')
  vi.restoreAllMocks()
})

describe('the language of the application', () => {
  it('is the one of the system until another is chosen, which stays after reopening', async () => {
    vi.spyOn(globalThis.navigator, 'language', 'get').mockReturnValue('ru-RU')
    const storage = createMemoryStorage()

    const initial = useAppLanguage(storage)
    await flushPromises()
    expect(initial.choice.value).toBe('system')
    expect(getLanguage()).toBe('ru')

    await initial.save('en')
    expect(getLanguage()).toBe('en')

    setLanguage('ru')
    const reopened = useAppLanguage(storage)
    await flushPromises()
    expect(reopened.choice.value).toBe('en')
    expect(getLanguage()).toBe('en')
  })

  it('stays as it was when the choice is not stored', async () => {
    const language = useAppLanguage({
      getItem: () => null,
      setItem: () => {
        throw new Error('preferences are not available')
      },
    })
    await flushPromises()

    expect(await language.save('ru')).toStrictEqual(
      asFailure('the phone could not store the setting'),
    )

    expect(language.choice.value).toBe('system')
    expect(getLanguage()).toBe('en')
  })
})
