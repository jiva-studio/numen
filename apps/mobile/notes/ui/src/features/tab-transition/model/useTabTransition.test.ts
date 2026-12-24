import { flushPromises } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { useTabTransition } from './useTabTransition'

describe('tab transition preference', () => {
  it('defaults to simple and reapplies the saved mode after reopening', async () => {
    const stored = new Map<string, string>()
    const preferences = {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => {
        stored.set(key, value)
      },
    }

    const initial = useTabTransition(preferences)
    expect(initial.isSimple.value).toBe(true)
    await flushPromises()
    expect(initial.isSimple.value).toBe(true)
    await initial.save(false)

    const reopened = useTabTransition(preferences)
    await flushPromises()
    expect(reopened.isSimple.value).toBe(false)
    await reopened.save(true)
    expect(reopened.isSimple.value).toBe(true)
  })

  it('saves Standard after the saved mode could not be read', async () => {
    const stored = new Map([['numen.tabs.transition', 'simple']])
    const preferences = {
      getItem: () => {
        throw new Error('preferences are not available')
      },
      setItem: (key: string, value: string) => {
        stored.set(key, value)
      },
    }

    const transition = useTabTransition(preferences)
    await flushPromises()
    expect(transition.error.value).toBe('Could not read the tab transition setting.')
    expect(await transition.save(false)).toStrictEqual(asValue(undefined))

    expect(stored.get('numen.tabs.transition')).toBe('standard')
    expect(transition.error.value).toBe('')
  })

  it('returns why a mode was not saved and keeps the one in force', async () => {
    const transition = useTabTransition({
      getItem: () => null,
      setItem: () => {
        throw new Error('preferences are not available')
      },
    })
    await flushPromises()

    expect(await transition.save(false)).toStrictEqual(
      asFailure('the phone could not store the setting'),
    )

    expect(transition.isSimple.value).toBe(true)
    expect(transition.error.value).toBe('')
    expect(transition.isBusy.value).toBe(false)
  })
})
