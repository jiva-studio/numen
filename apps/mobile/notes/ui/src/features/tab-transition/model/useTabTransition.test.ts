import { flushPromises } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import { useTabTransition } from './useTabTransition'

describe('tab transition preference', () => {
  it('defaults to standard and reapplies the saved mode after reopening', async () => {
    const stored = new Map<string, string>()
    const preferences = {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => {
        stored.set(key, value)
      },
    }

    const initial = useTabTransition(preferences)
    await flushPromises()
    expect(initial.isSimple.value).toBe(false)
    await initial.save(true)

    const reopened = useTabTransition(preferences)
    await flushPromises()
    expect(reopened.isSimple.value).toBe(true)
    await reopened.save(false)
    expect(reopened.isSimple.value).toBe(false)
  })
})
