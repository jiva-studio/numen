/** The notes a vault opened lately, kept per vault in a storage held in memory, with a timer the test fires. */
import { describe, expect, it } from 'vitest'
import { effectScope } from 'vue'
import { flushPromises } from '@vue/test-utils'
import type { Timer } from '@numen/mobile-ui'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import { useRecentNotes, type RecentStorage } from './useRecentNotes'

function createStorage(kept: Record<string, string> = {}) {
  const storage = createMemoryStorage(kept)
  return { storage, items: storage.items }
}

function createManualTimer() {
  const pending = new Map<number, () => void>()
  let last = 0
  const timer: Timer = {
    start: (run) => {
      last += 1
      pending.set(last, run)
      return last
    },
    stop: (handle) => {
      pending.delete(handle)
    },
  }
  const fire = (): void => {
    const runs = [...pending.values()]
    pending.clear()
    runs.forEach((run) => run())
  }
  return { timer, pending, fire }
}

function useRecent(vaultId: string, storage: RecentStorage, timer: Timer) {
  const scope = effectScope()
  const recent = scope.run(() => useRecentNotes(vaultId, storage, timer))
  if (!recent) throw new Error('the scope ran nothing')
  return { recent, scope }
}

describe('useRecentNotes', () => {
  it('puts each note opened first, once', () => {
    const { recent } = useRecent('garden', createStorage().storage, createManualTimer().timer)

    recent.remember('Tomatoes.md')
    recent.remember('Beans.md')
    recent.remember('Tomatoes.md')

    expect(recent.recent.value).toStrictEqual(['Tomatoes.md', 'Beans.md'])
  })

  it('keeps the recent notes of each vault apart across restarts', async () => {
    const { storage } = createStorage()
    const { timer } = createManualTimer()
    useRecent('garden', storage, timer).recent.remember('Tomatoes.md')
    useRecent('kitchen', storage, timer).recent.remember('Bread.md')

    await flushPromises()
    const garden = useRecent('garden', storage, timer)
    const kitchen = useRecent('kitchen', storage, timer)
    await flushPromises()

    expect(garden.recent.recent.value).toStrictEqual(['Tomatoes.md'])
    expect(kitchen.recent.recent.value).toStrictEqual(['Bread.md'])
  })

  it('keeps an opening made before preferences finish loading', async () => {
    const storage = createMemoryStorage({ 'numen.recent.garden': '["Beans.md"]' })
    const { recent } = useRecent('garden', storage, createManualTimer().timer)

    recent.remember('Tomatoes.md')
    await flushPromises()

    expect(recent.recent.value).toStrictEqual(['Tomatoes.md', 'Beans.md'])
    expect(storage.getItem('numen.recent.garden')).toBe('["Tomatoes.md","Beans.md"]')
  })

  it('keeps the last twenty', async () => {
    const { storage } = createStorage()
    const { timer } = createManualTimer()
    const { recent } = useRecent('garden', storage, timer)

    for (let day = 1; day <= 25; day += 1) recent.remember(`Day ${day}.md`)

    expect(recent.recent.value).toHaveLength(20)
    expect(recent.recent.value[0]).toBe('Day 25.md')
    await flushPromises()
    const restored = useRecent('garden', storage, timer)
    await flushPromises()
    expect(restored.recent.recent.value).toStrictEqual(recent.recent.value)
  })

  it('starts empty from a storage that holds no list', () => {
    const { storage } = createStorage({ 'numen.recent.garden': '{"path":"Tomatoes.md"}' })

    expect(
      useRecent('garden', storage, createManualTimer().timer).recent.recent.value,
    ).toStrictEqual([])
  })

  it('marks a note just made fresh until the moment passes', () => {
    const { timer, fire } = createManualTimer()
    const { recent } = useRecent('garden', createStorage().storage, timer)

    recent.add('Seeds.md')

    expect(recent.recent.value).toStrictEqual(['Seeds.md'])
    expect(recent.fresh.value).toBe('Seeds.md')
    fire()
    expect(recent.fresh.value).toBe('')
  })

  it('marks only the last note made fresh', () => {
    const { timer, pending, fire } = createManualTimer()
    const { recent } = useRecent('garden', createStorage().storage, timer)

    recent.add('Seeds.md')
    recent.add('Soil.md')

    expect(pending.size).toBe(1)
    expect(recent.fresh.value).toBe('Soil.md')
    fire()
    expect(recent.fresh.value).toBe('')
  })

  it('stops the fresh timer when its scope is disposed', () => {
    const { timer, pending } = createManualTimer()
    const { recent, scope } = useRecent('garden', createStorage().storage, timer)
    recent.add('Seeds.md')

    scope.stop()

    expect(pending.size).toBe(0)
  })
})
