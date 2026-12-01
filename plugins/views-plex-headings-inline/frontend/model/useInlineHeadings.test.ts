import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, nextTick, ref, shallowRef, type EffectScope } from 'vue'
import type { NoteHeading } from '@numen/plugin-sdk'
import { useInlineHeadings, type InlineSource } from './useInlineHeadings'

interface Deferred<T> {
  promise: Promise<T>
  resolve: (value: T) => void
  reject: (reason?: unknown) => void
}

function createDeferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const createHeading = (text: string, line = 1, level = 2): NoteHeading => ({
  text,
  level,
  line,
})

const scopes: EffectScope[] = []

afterEach(() => {
  while (scopes.length > 0) scopes.pop()?.stop()
})

function createHarness(
  getHeadings: InlineSource['notes']['getHeadings'],
  initialLimit = 6,
  initialPath = 'notes/a.md',
) {
  const pathRef = ref(initialPath)
  const headingLimit = shallowRef(initialLimit)
  const open = vi.fn()
  const reportFailure = vi.fn()
  const dispose = vi.fn()
  let vaultListener: (() => void) | undefined

  const source: InlineSource = {
    notes: { getHeadings },
    settings: { headingLimit },
    open,
    onVaultChange: (listener) => {
      vaultListener = listener
      return { dispose }
    },
    reportFailure,
  }

  const scope = effectScope()
  scopes.push(scope)
  const state = scope.run(() => useInlineHeadings(source, () => pathRef.value))!

  return {
    scope,
    state,
    pathRef,
    headingLimit,
    open,
    reportFailure,
    dispose,
    triggerVaultChange: () => vaultListener?.(),
  }
}

describe('useInlineHeadings', () => {
  it('starts empty and unloaded before the first read settles', () => {
    const pending = createDeferred<Map<string, readonly NoteHeading[]>>()
    const { state } = createHarness(() => pending.promise)

    expect(state.headings.value).toStrictEqual([])
    expect(state.isLoaded.value).toBe(false)
  })

  it('loads headings, slices by headingLimit, and marks loaded', async () => {
    const items = [createHeading('One', 1), createHeading('Two', 5), createHeading('Three', 9)]
    const { state, headingLimit } = createHarness(async () => new Map([['notes/a.md', items]]), 2)

    await flushPromises()

    expect(state.isLoaded.value).toBe(true)
    expect(state.headings.value).toStrictEqual(items.slice(0, 2))

    headingLimit.value = 3
    expect(state.headings.value).toStrictEqual(items)
  })

  it('falls back to empty headings when the response map omits the path', async () => {
    const { state } = createHarness(async () => new Map())

    await flushPromises()

    expect(state.headings.value).toStrictEqual([])
    expect(state.isLoaded.value).toBe(true)
  })

  it('re-reads headings when path changes or the vault changes', async () => {
    const calls: (readonly string[])[] = []
    let version = 0
    const { state, pathRef, triggerVaultChange } = createHarness(async (paths) => {
      calls.push(paths)
      version += 1
      return new Map([[paths[0]!, [createHeading(`${paths[0]}#${version}`, version)]]])
    })

    await flushPromises()
    expect(state.headings.value).toStrictEqual([createHeading('notes/a.md#1', 1)])

    pathRef.value = 'notes/b.md'
    await nextTick()
    await flushPromises()
    expect(state.headings.value).toStrictEqual([createHeading('notes/b.md#2', 2)])

    triggerVaultChange()
    await nextTick()
    await flushPromises()
    expect(state.headings.value).toStrictEqual([createHeading('notes/b.md#3', 3)])
    expect(calls).toStrictEqual([['notes/a.md'], ['notes/b.md'], ['notes/b.md']])
  })

  it('ignores out-of-order responses and keeps isLoaded false until the current request settles', async () => {
    const first = createDeferred<Map<string, readonly NoteHeading[]>>()
    const second = createDeferred<Map<string, readonly NoteHeading[]>>()
    const queue = [first, second]
    const { state, pathRef } = createHarness(() => queue.shift()!.promise)

    pathRef.value = 'notes/b.md'
    await nextTick()

    first.resolve(new Map([['notes/a.md', [createHeading('Old', 1)]]]))
    await flushPromises()

    expect(state.headings.value).toStrictEqual([])
    expect(state.isLoaded.value).toBe(false)

    second.resolve(new Map([['notes/b.md', [createHeading('Current', 2)]]]))
    await flushPromises()

    expect(state.headings.value).toStrictEqual([createHeading('Current', 2)])
    expect(state.isLoaded.value).toBe(true)
  })

  it('reports failures for the current request and still marks loaded', async () => {
    const boom = new Error('read failed')
    const { state, reportFailure } = createHarness(async () => {
      throw boom
    })

    await flushPromises()

    expect(reportFailure).toHaveBeenCalledTimes(1)
    expect(reportFailure).toHaveBeenCalledWith(boom)
    expect(state.isLoaded.value).toBe(true)
  })

  it('suppresses failures from superseded requests', async () => {
    const first = createDeferred<Map<string, readonly NoteHeading[]>>()
    const second = createDeferred<Map<string, readonly NoteHeading[]>>()
    const queue = [first, second]
    const { state, pathRef, reportFailure } = createHarness(() => queue.shift()!.promise)

    pathRef.value = 'notes/b.md'
    await nextTick()

    first.reject(new Error('stale error'))
    await flushPromises()

    expect(reportFailure).not.toHaveBeenCalled()
    expect(state.isLoaded.value).toBe(false)

    second.resolve(new Map([['notes/b.md', [createHeading('Fresh', 3)]]]))
    await flushPromises()

    expect(state.headings.value).toStrictEqual([createHeading('Fresh', 3)])
    expect(state.isLoaded.value).toBe(true)
  })

  it('disposes the vault subscription and closes the request guard when the scope stops', async () => {
    const pending = createDeferred<Map<string, readonly NoteHeading[]>>()
    const { scope, state, dispose, reportFailure } = createHarness(() => pending.promise)

    scope.stop()
    expect(dispose).toHaveBeenCalledTimes(1)

    pending.resolve(new Map([['notes/a.md', [createHeading('After dispose', 1)]]]))
    await flushPromises()

    expect(state.headings.value).toStrictEqual([])
    expect(state.isLoaded.value).toBe(false)
    expect(reportFailure).not.toHaveBeenCalled()
  })

  it('opens the current path at the chosen line', () => {
    const { state, pathRef, open } = createHarness(async () => new Map())

    state.choose(14)
    pathRef.value = 'notes/other.md'
    state.choose(22)

    expect(open).toHaveBeenNthCalledWith(1, 'notes/a.md', 14)
    expect(open).toHaveBeenNthCalledWith(2, 'notes/other.md', 22)
  })
})
