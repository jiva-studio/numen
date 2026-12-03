import { describe, expect, it, vi } from 'vitest'
import type { BackgroundTask, Failure, IndexStats, Result } from '@numen/plugin-sdk'
import { createMockBackgroundTaskHost, createMockHostServices } from '@numen/plugin-sdk/testing'
import { createIndexStats, type Activity, type Timer } from './stats'
import { REFRESH_MS, SETTLE_MS } from './waits'

const STATS: IndexStats = {
  recipe: 'local|bge-m3|1024|512|mean|int8@0.4',
  model: 'bge-m3',
  dimensions: 1024,
  chunkCount: 10,
  vectorCount: 10,
  sourceCount: 2,
  extensions: [{ extension: 'md', sourceCount: 2, chunkCount: 10 }],
  databaseBytes: 0,
  vectorBytes: 0,
}

const START = Date.UTC(2026, 10, 2, 12)

const task = (id: string, state: BackgroundTask['state'] = 'running'): BackgroundTask => ({
  id,
  label: 'Indexing',
  about: 'Garden/Roses.md',
  state,
  progress: { completedCount: 3, total: 40, counting: '' },
  error: '',
  allowed: { cancel: true, retry: false },
  actionLabel: '',
})

const flush = async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve()
}

const setup = (answers: Array<Result<IndexStats, Failure>>, isActive = true) => {
  const waits: Array<{ run: () => void; delayMs: number; id: number }> = []
  let nextId = 0
  const clear = vi.fn((handle: number) => {
    const index = waits.findIndex((one) => one.id === handle)
    if (index !== -1) waits.splice(index, 1)
  })
  const timer: Timer = {
    set: (run, delayMs) => {
      waits.push({ run, delayMs, id: nextId })
      return nextId++
    },
    clear,
  }
  const state = { isActive }
  const wakes = new Set<() => void>()
  const activity: Activity = {
    isActive: () => state.isActive,
    onActive: (run) => {
      wakes.add(run)
      return () => wakes.delete(run)
    },
  }
  let calls = 0
  const get = vi.fn(async () => answers[Math.min(calls++, answers.length - 1)]!)
  const tasks = createMockBackgroundTaskHost()
  const { events } = createMockHostServices()
  const clock = { at: START, now: () => clock.at }
  const model = createIndexStats({ api: { get }, timer, activity, clock, tasks, events })
  const tickAll = () => waits.splice(0).forEach((one) => one.run())
  return { model, get, waits, clear, state, wakes, tickAll, tasks, events, clock }
}

const ok = (stats: IndexStats): Result<IndexStats, Failure> => ({ ok: true, value: stats })
const failed: Result<IndexStats, Failure> = {
  ok: false,
  error: { error: 'noModel', message: 'no embedding model is installed' },
}

describe('the index stats model', () => {
  it('asks once at start and keeps the answer', async () => {
    const { model, get, waits } = setup([ok(STATS)])
    expect(model.phase.value).toBe('loading')

    model.start()
    await flush()

    expect(get).toHaveBeenCalledTimes(1)
    expect(model.stats.value).toEqual({
      vectors: 10,
      chunks: 10,
      waiting: 0,
      sources: 2,
      kinds: [{ kind: 'notes', sources: 2, chunks: 10 }],
      model: 'bge-m3',
      recipe: 'local|bge-m3|1024|512|mean|int8@0.4',
      dimensions: 1024,
      databaseBytes: 0,
      vectorBytes: 0,
    })
    expect(model.phase.value).toBe('ready')
    expect(waits).toEqual([])
  })

  it('does not ask again while the popover is closed and no task starts or ends', async () => {
    const { model, get, waits, wakes, tasks } = setup([ok(STATS)])
    model.start()
    await flush()

    tasks.setTasks([])
    await flush()

    expect(get).toHaveBeenCalledTimes(1)
    expect(waits).toEqual([])
    expect(wakes.size).toBe(0)
  })

  it('asks when a background task starts or ends, and not on its progress', async () => {
    const { model, get, tasks } = setup([
      ok(STATS),
      ok({ ...STATS, vectorCount: 11, chunkCount: 40 }),
    ])
    model.start()
    await flush()

    tasks.setTasks([task('indexing')])
    await flush()
    expect(get).toHaveBeenCalledTimes(2)
    expect(model.stats.value?.vectors).toBe(11)

    tasks.setTasks([
      { ...task('indexing'), progress: { completedCount: 9, total: 40, counting: '' } },
    ])
    await flush()
    expect(get).toHaveBeenCalledTimes(2)

    tasks.setTasks([task('indexing', 'failed')])
    await flush()
    expect(get).toHaveBeenCalledTimes(3)
  })

  it('asks when the vault changes, and once more after the host has newer counts', async () => {
    const { model, get, waits, tickAll, events } = setup([
      ok(STATS),
      ok(STATS),
      ok({ ...STATS, vectorCount: 9, chunkCount: 9 }),
    ])
    model.start()
    await flush()

    events.emitVaultChange({ paths: ['Garden/Roses.md'] })
    await flush()
    expect(get).toHaveBeenCalledTimes(2)
    expect(waits.map((one) => one.delayMs)).toEqual([SETTLE_MS])

    tickAll()
    await flush()
    expect(get).toHaveBeenCalledTimes(3)
    expect(model.stats.value?.vectors).toBe(9)
    expect(waits).toEqual([])
  })

  it('waits for the last of several changes before the second ask', async () => {
    const { model, waits, events } = setup([ok(STATS)])
    model.start()
    await flush()

    events.emitVaultChange({ paths: ['Garden/Roses.md'] })
    events.emitVaultChange({ paths: ['Garden/Tulips.md'] })
    await flush()

    expect(waits.map((one) => one.delayMs)).toEqual([SETTLE_MS])
  })

  it('asks every two seconds while the popover is open and the window is in use', async () => {
    const { model, get, waits, tickAll } = setup([
      ok(STATS),
      ok(STATS),
      ok({ ...STATS, vectorCount: 11, chunkCount: 11 }),
    ])
    model.start()
    await flush()

    model.open()
    await flush()
    expect(get).toHaveBeenCalledTimes(2)
    expect(waits.map((one) => one.delayMs)).toEqual([REFRESH_MS])

    tickAll()
    await flush()
    expect(get).toHaveBeenCalledTimes(3)
    expect(model.stats.value?.vectors).toBe(11)
    expect(waits.map((one) => one.delayMs)).toEqual([REFRESH_MS])
  })

  it('stops the asks every two seconds when the popover closes', async () => {
    const { model, get, waits, wakes } = setup([ok(STATS)])
    model.start()
    await flush()
    model.open()
    await flush()

    model.close()

    expect(waits).toEqual([])
    expect(wakes.size).toBe(0)
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('does not ask with the popover open while the window is out of use, and asks when it returns', async () => {
    const { model, get, state, wakes, tickAll } = setup([ok(STATS)])
    model.start()
    model.open()
    await flush()
    state.isActive = false

    tickAll()
    await flush()
    expect(get).toHaveBeenCalledTimes(1)

    state.isActive = true
    wakes.forEach((wake) => wake())
    await flush()
    expect(get).toHaveBeenCalledTimes(2)
  })

  it('does not start an ask while one is under way', async () => {
    const { model, get, wakes } = setup([ok(STATS)])
    model.start()
    model.open()
    wakes.forEach((wake) => wake())
    await flush()

    expect(get).toHaveBeenCalledTimes(1)
  })

  it('is unavailable where the backend has no index to show, and recovers when it has', async () => {
    const { model, tasks } = setup([failed, ok(STATS)])
    model.start()
    await flush()
    expect(model.phase.value).toBe('unavailable')
    expect(model.stats.value).toBeNull()

    tasks.setTasks([task('indexing')])
    await flush()

    expect(model.phase.value).toBe('ready')
  })

  it('is unavailable where the call itself fails', async () => {
    const model = createIndexStats({
      api: { get: () => Promise.reject(new Error('offline')) },
      timer: { set: () => 0, clear: () => undefined },
      activity: { isActive: () => true, onActive: () => () => undefined },
      clock: { now: () => START },
    })

    model.start()
    await flush()

    expect(model.phase.value).toBe('unavailable')
  })

  it('stops asking and forgets the window, the vault and the tasks on stop', async () => {
    const { model, get, waits, wakes, tasks, events } = setup([ok(STATS)])
    model.start()
    model.open()
    await flush()

    model.stop()
    tasks.setTasks([task('indexing')])
    events.emitVaultChange({ paths: ['Garden/Roses.md'] })
    await flush()

    expect(waits).toEqual([])
    expect(wakes.size).toBe(0)
    expect(get).toHaveBeenCalledTimes(1)
  })

  it('ignores an answer that arrives after stop', async () => {
    const { model } = setup([ok(STATS)])
    model.start()
    model.stop()
    await flush()

    expect(model.stats.value).toBeNull()
  })

  it('ignores open before start, ignores duplicate open, and can reopen after close', async () => {
    const { model, get, waits, clear, wakes } = setup([ok(STATS)])

    model.open()
    expect(get).not.toHaveBeenCalled()
    expect(waits).toEqual([])
    expect(wakes.size).toBe(0)

    model.close()
    expect(clear).not.toHaveBeenCalled()

    model.start()
    await flush()
    expect(get).toHaveBeenCalledTimes(1)

    model.open()
    model.open()
    await flush()
    expect(get).toHaveBeenCalledTimes(2)
    expect(waits.map((one) => one.delayMs)).toEqual([REFRESH_MS])
    expect(wakes.size).toBe(1)

    model.close()
    expect(waits).toEqual([])

    model.open()
    await flush()
    expect(get).toHaveBeenCalledTimes(3)
    expect(waits.map((one) => one.delayMs)).toEqual([REFRESH_MS])
  })

  it('tracks cancelling tasks, ignores task order, and separates task ids', async () => {
    const { model, get, tasks } = setup([ok(STATS)])
    model.start()
    await flush()
    expect(get).toHaveBeenCalledTimes(1)

    tasks.setTasks([task('a', 'running')])
    await flush()
    expect(get).toHaveBeenCalledTimes(2)

    tasks.setTasks([task('b', 'cancelling'), task('a', 'running')])
    await flush()
    expect(get).toHaveBeenCalledTimes(3)

    tasks.setTasks([task('a', 'running'), task('b', 'cancelling')])
    await flush()
    expect(get).toHaveBeenCalledTimes(3)

    tasks.setTasks([task('a', 'running')])
    await flush()
    expect(get).toHaveBeenCalledTimes(4)

    tasks.setTasks([task('a'), task('bc')])
    await flush()
    expect(get).toHaveBeenCalledTimes(5)

    tasks.setTasks([task('ab'), task('c')])
    await flush()
    expect(get).toHaveBeenCalledTimes(6)
  })

  it('does not clear an absent settle timer, and clears a pending settle timer on stop', async () => {
    const { model, waits, clear, events } = setup([ok(STATS)])
    model.start()
    await flush()

    events.emitVaultChange({ paths: ['Garden/Roses.md'] })
    expect(clear).not.toHaveBeenCalled()
    expect(waits.map((one) => one.delayMs)).toEqual([SETTLE_MS])

    model.stop()
    expect(waits).toEqual([])
    expect(clear).toHaveBeenCalledTimes(1)
  })

  it('does not schedule another refresh if closed or stopped during a tick', async () => {
    const waits: Array<{ run: () => void; delayMs: number; id: number }> = []
    let nextId = 0
    const timer: Timer = {
      set: (run, delayMs) => {
        waits.push({ run, delayMs, id: nextId })
        return nextId++
      },
      clear: (handle) => {
        const index = waits.findIndex((one) => one.id === handle)
        if (index !== -1) waits.splice(index, 1)
      },
    }
    let onCheck: () => void = () => undefined
    const model = createIndexStats({
      api: { get: vi.fn(async () => ok(STATS)) },
      timer,
      activity: {
        isActive: () => {
          onCheck()
          return false
        },
        onActive: () => () => undefined,
      },
      clock: { now: () => START },
    })

    model.start()
    await flush()
    model.open()
    await flush()

    onCheck = () => model.close()
    waits.splice(0).forEach((one) => one.run())
    expect(waits).toEqual([])

    model.open()
    await flush()
    onCheck = () => model.stop()
    waits.splice(0).forEach((one) => one.run())
    expect(waits).toEqual([])
  })

  it('ignores vault change callbacks fired after stop and stops cleanly without watchers', async () => {
    let vaultListener: (() => void | Promise<void>) | undefined
    const get = vi.fn(async () => ok(STATS))
    const waits: Array<{ run: () => void; delayMs: number; id: number }> = []
    const model = createIndexStats({
      api: { get },
      timer: {
        set: (run, delayMs) => {
          waits.push({ run, delayMs, id: waits.length })
          return waits.length - 1
        },
        clear: () => undefined,
      },
      activity: { isActive: () => true, onActive: () => () => undefined },
      clock: { now: () => START },
      events: {
        onVaultChange: (listener) => {
          vaultListener = () => listener({ paths: ['a.md'] })
          return { dispose: () => undefined }
        },
      },
    })

    model.start()
    await flush()
    model.stop()
    await vaultListener?.()
    await flush()

    expect(get).toHaveBeenCalledTimes(1)
    expect(waits).toEqual([])

    const bare = createIndexStats({
      api: { get },
      timer: { set: () => 0, clear: () => undefined },
      activity: { isActive: () => true, onActive: () => () => undefined },
      clock: { now: () => START },
    })
    expect(() => bare.stop()).not.toThrow()
  })

  it('measures the speed of embedding and the last change from the answers it reads', async () => {
    const { model, tickAll, clock } = setup([
      ok({ ...STATS, vectorCount: 100, chunkCount: 1000 }),
      ok({ ...STATS, vectorCount: 100, chunkCount: 1000 }),
      ok({ ...STATS, vectorCount: 140, chunkCount: 1000 }),
    ])
    model.start()
    await flush()
    expect(model.stats.value?.speed).toBeUndefined()
    expect(model.stats.value?.changedAt).toBeUndefined()

    model.open()
    await flush()
    clock.at = START + 2_000
    tickAll()
    await flush()

    expect(model.stats.value?.waiting).toBe(860)
    expect(model.stats.value?.speed).toBe(20)
    expect(model.stats.value?.changedAt).toBe('2026-11-02T12:00:02.000Z')
  })
})
