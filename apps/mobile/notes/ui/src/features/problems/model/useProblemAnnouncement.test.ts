import { describe, expect, it } from 'vitest'
import { effectScope, shallowRef } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { createMemoryStorage } from '@/shared/testing/memoryStorage'
import type { Problem, ProblemSources } from '../lib/problems'
import { useProblemAnnouncement } from './useProblemAnnouncement'

const FULL = {
  id: 'org.example.plugin/storage-full',
  key: 'storage-full',
  text: 'Cloud storage is full',
  severity: 'error',
} as const
const SOURCES: ProblemSources = {
  syncProblem: '',
  isVaultSynced: false,
  identity: undefined,
  subscription: null,
  isSubscriptionConfirmed: false,
  health: [FULL],
}

async function launch(storage: ReturnType<typeof createMemoryStorage>, sources = SOURCES) {
  const current = shallowRef(sources)
  const announced: Problem[] = []
  const scope = effectScope()
  scope.run(() => useProblemAnnouncement(current, storage, (problem) => announced.push(problem)))
  await flushPromises()
  return { current, scope, listTitles: () => announced.map((one) => one.title) }
}

describe('useProblemAnnouncement', () => {
  it('announces a problem at the first launch and not at the next one', async () => {
    const storage = createMemoryStorage()

    const first = await launch(storage)
    first.scope.stop()
    const second = await launch(storage)

    expect(first.listTitles()).toStrictEqual([FULL.text])
    expect(second.listTitles()).toStrictEqual([])
  })

  it('announces nothing before it knows what it announced earlier', async () => {
    let answer: (value: string) => void = () => undefined
    const storage = {
      ...createMemoryStorage(),
      getItem: () => new Promise<string>((resolve) => (answer = resolve)),
    }
    const app = await launch(storage as never)
    expect(app.listTitles()).toStrictEqual([])

    answer(JSON.stringify([FULL.id]))
    await flushPromises()

    expect(app.listTitles()).toStrictEqual([])
  })

  it('announces a problem that returned', async () => {
    const app = await launch(createMemoryStorage())

    app.current.value = { ...SOURCES, health: [] }
    await flushPromises()
    app.current.value = SOURCES
    await flushPromises()

    expect(app.listTitles()).toStrictEqual([FULL.text, FULL.text])
  })
})
