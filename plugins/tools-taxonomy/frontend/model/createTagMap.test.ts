import { describe, expect, it, vi } from 'vitest'
import { effectScope, watchEffect } from 'vue'
import type { ApiError, Disposable, Result, VaultChangeEvent } from '@numen/plugin-sdk'
import type { TagMapResponse, TagsByPath } from '../types'
import { createTagMap } from './createTagMap'

const flush = async () => {
  for (let i = 0; i < 10; i++) await Promise.resolve()
}

const WHOLE: TagMapResponse = {
  tags: { 'notes/Quay.md': ['Port', 'Sea'], 'notes/Dock.md': ['Port', 'Sea', 'Quay'] },
}

const createFeed = (initial: TagsByPath = WHOLE.tags) => {
  let current: TagsByPath = initial
  const listeners = new Set<(event: VaultChangeEvent) => void | Promise<void>>()
  const signals: (AbortSignal | undefined)[] = []
  const getTagMap = vi.fn(
    async (options?: { signal?: AbortSignal }): Promise<Result<TagMapResponse, ApiError>> => {
      signals.push(options?.signal)
      return { ok: true, value: { tags: current } }
    },
  )
  const api = { getTagMap }
  const events = {
    onVaultChange: (handler: (event: VaultChangeEvent) => void | Promise<void>): Disposable => {
      listeners.add(handler)
      return {
        dispose: () => {
          listeners.delete(handler)
        },
      }
    },
  }
  return {
    api,
    events,
    getTagMap,
    signals,
    changeVault: async (next: TagsByPath) => {
      current = next
      for (const listener of listeners) await listener({})
      await flush()
    },
  }
}

describe('the tag map', () => {
  it('does not call getTagMap before getTags or waitForLoad', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api, events: feed.events })

    await feed.changeVault({ 'notes/Quay.md': ['Port'] })

    expect(feed.getTagMap).not.toHaveBeenCalled()
    map.stop()
  })

  it('gives the tags of a path as the backend holds them, in order', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api })

    await map.waitForLoad()

    expect(map.getTags('notes/Dock.md')).toStrictEqual(['Port', 'Sea', 'Quay'])
    expect(map.getTags('notes/Quay.md')).toStrictEqual(['Port', 'Sea'])
    map.stop()
  })

  it('gives no tags for a path the map does not hold', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api })

    await map.waitForLoad()

    expect(map.getTags('notes/Pier.md')).toStrictEqual([])
    expect(map.getTags('notes')).toStrictEqual([])
    map.stop()
  })

  it('gives no tags before the first answer', () => {
    const map = createTagMap({
      api: { getTagMap: () => new Promise<never>(() => undefined) },
    })

    expect(map.getTags('notes/Quay.md')).toStrictEqual([])
    map.stop()
  })

  it('reads the map once for any number of paths', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api })
    await map.waitForLoad()

    for (let i = 0; i < 100; i++) map.getTags(`notes/Note ${i}.md`)
    map.getTags('notes/Quay.md')
    map.getTags('notes/Quay.md')

    expect(feed.getTagMap).toHaveBeenCalledTimes(1)
    map.stop()
  })

  it('takes a change of one path from setTags without a request and keeps the other paths', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api })
    await map.waitForLoad()

    map.setTags({ 'notes/Quay.md': ['Port', 'Sea', 'Dock'] })

    expect(map.getTags('notes/Quay.md')).toStrictEqual(['Port', 'Sea', 'Dock'])
    expect(map.getTags('notes/Dock.md')).toStrictEqual(['Port', 'Sea', 'Quay'])
    expect(feed.getTagMap).toHaveBeenCalledTimes(1)
    map.stop()
  })

  it('holds the tags of a path that had none when setTags names it', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api })
    await map.waitForLoad()

    map.setTags({ 'notes/Pier.md': ['Port'] })

    expect(map.getTags('notes/Pier.md')).toStrictEqual(['Port'])
    map.stop()
  })

  it('forgets the tags of a path setTags names with an empty list', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api })
    await map.waitForLoad()

    map.setTags({ 'notes/Quay.md': [] })

    expect(map.getTags('notes/Quay.md')).toStrictEqual([])
    expect(map.getTags('notes/Dock.md')).toStrictEqual(['Port', 'Sea', 'Quay'])
    map.stop()
  })

  it('notifies a watcher of a path when a vault change changes the tags of that path', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api, events: feed.events })
    await map.waitForLoad()
    const seen: string[] = []
    const scope = effectScope()
    scope.run(() => watchEffect(() => seen.push(map.getTags('notes/Quay.md').join(', '))))

    await feed.changeVault({ 'notes/Quay.md': ['Sea'], 'notes/Dock.md': ['Port', 'Sea', 'Quay'] })

    expect(seen).toStrictEqual(['Port, Sea', 'Sea'])
    scope.stop()
    map.stop()
  })

  it('does not notify a watcher of a path when a vault change changes only another path', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api, events: feed.events })
    await map.waitForLoad()
    const seen: string[] = []
    const scope = effectScope()
    scope.run(() => watchEffect(() => seen.push(map.getTags('notes/Quay.md').join(', '))))

    await feed.changeVault({ 'notes/Quay.md': ['Port', 'Sea'], 'notes/Dock.md': ['Port'] })

    expect(seen).toStrictEqual(['Port, Sea'])
    scope.stop()
    map.stop()
  })

  it('reloads on the next read after a vault change when no watcher is active', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api, events: feed.events })
    const scope = effectScope()
    scope.run(() => watchEffect(() => map.getTags('notes/Quay.md')))
    await flush()
    expect(feed.getTagMap).toHaveBeenCalledTimes(1)

    scope.stop()
    await feed.changeVault({ 'notes/Quay.md': ['Sea'] })
    expect(feed.getTagMap).toHaveBeenCalledTimes(1)

    await map.waitForLoad()
    expect(feed.getTagMap).toHaveBeenCalledTimes(2)
    expect(map.getTags('notes/Quay.md')).toStrictEqual(['Sea'])
    map.stop()
  })

  it('keeps a snapshot applied during a pending write and refreshes', async () => {
    const feed = createFeed()
    const map = createTagMap({ api: feed.api, events: feed.events })
    const scope = effectScope()
    scope.run(() => watchEffect(() => map.getTags('notes/Quay.md')))
    await flush()

    const finishWrite = map.beginWrite()
    await feed.changeVault({ 'notes/Quay.md': ['Port', 'Sea', 'Harbor'] })
    expect(map.getTags('notes/Quay.md')).toStrictEqual(['Port', 'Sea', 'Harbor'])

    finishWrite({ 'notes/Quay.md': ['Port'] })
    expect(map.getTags('notes/Quay.md')).toStrictEqual(['Port', 'Sea', 'Harbor'])
    await flush()
    expect(feed.getTagMap).toHaveBeenCalledTimes(3)
    scope.stop()
    map.stop()
  })

  it('aborts an in-flight read when it is stopped', async () => {
    const signals: (AbortSignal | undefined)[] = []
    const map = createTagMap({
      api: {
        getTagMap: (options) => {
          signals.push(options?.signal)
          return new Promise<never>(() => undefined)
        },
      },
    })
    map.getTags('notes/Quay.md')
    await flush()

    map.stop()

    expect(signals[0]?.aborted).toBe(true)
  })

  it('updates a path when a tag list of equal length changes one element and deletes emptied paths on reload', async () => {
    const feed = createFeed({ 'a.md': ['Port', 'Sea'], 'b.md': ['Quay'] })
    const map = createTagMap({ api: feed.api, events: feed.events })
    const scope = effectScope()
    scope.run(() => watchEffect(() => map.getTags('a.md')))
    await flush()

    map.setTags({ 'a.md': ['Port', 'Dock'] })
    expect(map.getTags('a.md')).toStrictEqual(['Port', 'Dock'])

    map.setTags({ 'a.md': [] })
    expect(map.getTags('a.md')).toBe(map.getTags('missing.md'))

    await feed.changeVault({ 'a.md': [] })
    expect(map.getTags('b.md')).toStrictEqual([])
    expect(map.getTags('a.md')).toStrictEqual([])

    scope.stop()
    map.stop()
  })

  it('recovers when getTagMap rejects and retries on the next load', async () => {
    const getTagMap = vi
      .fn<() => Promise<Result<TagMapResponse, ApiError>>>()
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ ok: true, value: { tags: { 'a.md': ['Port'] } } })
    const map = createTagMap({ api: { getTagMap } })

    await map.waitForLoad()
    expect(map.getTags('a.md')).toStrictEqual([])

    await map.waitForLoad()
    expect(map.getTags('a.md')).toStrictEqual(['Port'])
    expect(getTagMap).toHaveBeenCalledTimes(2)
    map.stop()
  })

  it('ignores late read results after stop and does not reload on vault change or waitForLoad once stopped', async () => {
    let resolveRead!: (res: Result<TagMapResponse, ApiError>) => void
    const listeners: ((event: VaultChangeEvent) => void | Promise<void>)[] = []
    const getTagMap = vi.fn(
      () =>
        new Promise<Result<TagMapResponse, ApiError>>((resolve) => {
          resolveRead = resolve
        }),
    )
    const map = createTagMap({
      api: { getTagMap },
      events: {
        onVaultChange: (handler) => {
          listeners.push(handler)
          return { dispose: () => undefined }
        },
      },
    })
    const scope = effectScope()
    scope.run(() => watchEffect(() => map.getTags('a.md')))

    await listeners[0]?.({})
    map.stop()
    resolveRead({ ok: true, value: { tags: { 'a.md': ['Port'] } } })
    await flush()

    expect(map.getTags('a.md')).toStrictEqual([])
    await listeners[0]?.({})
    await map.waitForLoad()
    expect(getTagMap).toHaveBeenCalledTimes(1)
    scope.stop()
  })

  it('reloads after an in-flight read is invalidated only when a scope is active', async () => {
    let resolveRead!: (res: Result<TagMapResponse, ApiError>) => void
    const listeners: ((event: VaultChangeEvent) => void | Promise<void>)[] = []
    const getTagMap = vi
      .fn<() => Promise<Result<TagMapResponse, ApiError>>>()
      .mockImplementationOnce(
        () =>
          new Promise<Result<TagMapResponse, ApiError>>((resolve) => {
            resolveRead = resolve
          }),
      )
      .mockResolvedValue({ ok: true, value: { tags: { 'a.md': ['Fresh'] } } })
    const map = createTagMap({
      api: { getTagMap },
      events: {
        onVaultChange: (handler) => {
          listeners.push(handler)
          return { dispose: () => undefined }
        },
      },
    })

    const pending = map.waitForLoad()
    await listeners[0]?.({})
    resolveRead({ ok: true, value: { tags: { 'a.md': ['Stale'] } } })
    await pending
    await flush()

    expect(getTagMap).toHaveBeenCalledTimes(1)

    await map.waitForLoad()
    expect(getTagMap).toHaveBeenCalledTimes(2)
    expect(map.getTags('a.md')).toStrictEqual(['Fresh'])
    map.stop()
  })

  it('aborts an in-flight read on setTags and handles beginWrite version, duplicate, empty, and stopped finishes', async () => {
    let resolveRead!: (res: Result<TagMapResponse, ApiError>) => void
    const signals: (AbortSignal | undefined)[] = []
    const getTagMap = vi
      .fn<(options?: { signal?: AbortSignal }) => Promise<Result<TagMapResponse, ApiError>>>()
      .mockImplementationOnce((options) => {
        signals.push(options?.signal)
        return new Promise<Result<TagMapResponse, ApiError>>((resolve) => {
          resolveRead = resolve
        })
      })
      .mockResolvedValue({ ok: true, value: { tags: { 'a.md': ['Server'] } } })
    const map = createTagMap({ api: { getTagMap } })

    const loading = map.waitForLoad()
    map.setTags({ 'a.md': ['Local'] })
    expect(signals[0]?.aborted).toBe(true)
    resolveRead({ ok: true, value: { tags: { 'a.md': ['Stale'] } } })
    await loading
    expect(map.getTags('a.md')).toStrictEqual(['Local'])

    // beginWrite -> finish applies once and ignores duplicate or empty calls
    const finishEmpty = map.beginWrite()
    finishEmpty(undefined)
    finishEmpty({ 'a.md': ['Ignored'] })
    expect(map.getTags('a.md')).toStrictEqual(['Local'])

    const finishOnce = map.beginWrite()
    finishOnce({ 'a.md': ['Written'] })
    finishOnce({ 'a.md': ['Second'] })
    expect(map.getTags('a.md')).toStrictEqual(['Written'])

    // finish after stop is ignored
    const finishAfterStop = map.beginWrite()
    map.stop()
    finishAfterStop({ 'a.md': ['AfterStop'] })
    expect(map.getTags('a.md')).toStrictEqual(['Written'])
  })

  it('detects version advances across both setTags and readOnce when a pending write finishes', async () => {
    const getTagMap = vi.fn(async (): Promise<Result<TagMapResponse, ApiError>> => ({
      ok: true,
      value: { tags: { 'a.md': ['Server'] } },
    }))
    const map = createTagMap({ api: { getTagMap } })

    const finishStale = map.beginWrite()
    map.setTags({ 'a.md': ['Mid'] })
    await map.waitForLoad()
    expect(map.getTags('a.md')).toStrictEqual(['Server'])

    finishStale({ 'a.md': ['StaleWrite'] })
    expect(map.getTags('a.md')).toStrictEqual(['Server'])
    map.stop()
  })

  it('is loaded once the response was read and not before', async () => {
    let release: () => void = () => undefined
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    const map = createTagMap({
      api: {
        getTagMap: async (): Promise<Result<TagMapResponse, ApiError>> => {
          await gate
          return { ok: true, value: { tags: { 'notes/Quay.md': ['Port'] } } }
        },
      },
    })
    let isLoaded = false
    const loading = map.waitForLoad().then(() => {
      isLoaded = true
    })
    await flush()
    const before = isLoaded
    release()
    await loading

    expect([before, isLoaded, map.getTags('notes/Quay.md')]).toStrictEqual([false, true, ['Port']])
  })

  it('is loaded when the request fails', async () => {
    const map = createTagMap({
      api: {
        getTagMap: async (): Promise<Result<TagMapResponse, ApiError>> => ({
          ok: false,
          error: { code: 'unavailable', message: 'down' },
        }),
      },
    })

    await map.waitForLoad()

    expect(map.getTags('notes/Quay.md')).toStrictEqual([])
  })

  it('resolves waitForLoad after the first read even when a vault change queues a refresh', async () => {
    let releaseFirst: () => void = () => undefined
    let releaseSecond: () => void = () => undefined
    const firstGate = new Promise<void>((resolve) => {
      releaseFirst = resolve
    })
    const secondGate = new Promise<void>((resolve) => {
      releaseSecond = resolve
    })
    let calls = 0
    let onVaultChange: ((event: VaultChangeEvent) => void | Promise<void>) | undefined
    const map = createTagMap({
      api: {
        getTagMap: async (): Promise<Result<TagMapResponse, ApiError>> => {
          calls += 1
          if (calls === 1) {
            await firstGate
            return { ok: true, value: { tags: { 'notes/Quay.md': ['Port'] } } }
          }
          await secondGate
          return { ok: true, value: { tags: { 'notes/Quay.md': ['Port', 'Sea'] } } }
        },
      },
      events: {
        onVaultChange: (handler): Disposable => {
          onVaultChange = handler
          return { dispose: () => undefined }
        },
      },
    })
    const scope = effectScope()
    scope.run(() => watchEffect(() => map.getTags('notes/Quay.md')))
    let isLoaded = false
    const loading = map.waitForLoad().then(() => {
      isLoaded = true
    })
    await onVaultChange?.({})
    releaseFirst()
    await loading

    expect([isLoaded, calls, map.getTags('notes/Quay.md')]).toStrictEqual([true, 2, ['Port']])

    releaseSecond()
    await flush()
    expect(map.getTags('notes/Quay.md')).toStrictEqual(['Port', 'Sea'])
    scope.stop()
    map.stop()
  })
})
