/**
 * The reader that the views of the plex share: one read of the notes related to a note, however many
 * views show it, kept while a view uses it and read again when the vault changes it. The notes that
 * views ask for in the same tick are read with one call of the vault.
 */
import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import type { Disposable, NoteGraph, VaultChangeEvent } from '@numen/plugin-sdk'
import { createNotesReader, type NoteLease } from './notesReader'

const PEAR = 'notes/Pear rows.md'
const QUINCE = 'notes/Quince.md'
const MEDLAR = 'notes/Medlar.md'
const SETTLE_MS = 5000
const MOST_PATHS_PER_CALL = 64

const BEYOND = 'notes/Beyond.md'

const createGraph = (
  path: string,
  related: readonly string[],
  depth: number | undefined,
): NoteGraph => ({
  focus: { path, title: path },
  focusType: 'note',
  related: [
    ...related.map((one) => ({ path: one, title: one, relation: 'child' as const, type: 'note' })),
    ...(depth === 2 && related[0]
      ? [
          {
            path: BEYOND,
            title: BEYOND,
            relation: 'child' as const,
            type: 'note',
            relatedTo: related[0],
          },
        ]
      : []),
  ],
  noteConnections: [],
})

const UNKNOWN: NoteGraph = {
  focus: { path: '', title: '' },
  focusType: 'note',
  related: [],
  noteConnections: [],
}

const getRelatedOf = (path: string) => `${path}/related.md`

interface Call {
  readonly paths: readonly string[]
  readonly depth: number | undefined
  resolve(graphs: readonly NoteGraph[]): void
  reject(error: unknown): void
}

/** One note of a call. The call is answered once every note of it is. */
interface Pending {
  readonly path: string
  readonly depth: number | undefined
  resolve(answer: NoteGraph): void
  reject(error: unknown): void
}

const createRig = () => {
  const calls: Call[] = []
  const pending: Pending[] = []
  const handlers = new Set<(event: VaultChangeEvent) => void | Promise<void>>()
  const reported: unknown[] = []
  const reader = createNotesReader({
    notes: {
      listRelatedNotes: (paths: readonly string[], depth?: 1 | 2) =>
        new Promise<readonly NoteGraph[]>((resolve, reject) => {
          calls.push({ paths, depth, resolve, reject })
          const graphs = new Map<string, NoteGraph>()
          for (const path of paths) {
            const resolveOne = (graph: NoteGraph) => {
              graphs.set(path, graph)
              if (graphs.size === paths.length) resolve(paths.map((one) => graphs.get(one)!))
            }
            pending.push({ path, depth, resolve: resolveOne, reject })
          }
        }),
    },
    events: {
      onVaultChange: (handler): Disposable => {
        handlers.add(handler)
        return {
          dispose: () => {
            handlers.delete(handler)
          },
        }
      },
    },
    reportFailure: (error) => reported.push(error),
  })
  const getReads = (path?: string) =>
    path === undefined ? pending : pending.filter((one) => one.path === path)
  const answered = new Set<Pending>()
  const answer = async (path: string, related: readonly string[]) => {
    await flushPromises()
    getReads(path)
      .filter((one) => !answered.has(one))
      .forEach((one) => {
        answered.add(one)
        one.resolve(createGraph(path, related, one.depth))
      })
    await flushPromises()
  }
  const answerCall = async (call: Call) => {
    call.resolve(call.paths.map((path) => createGraph(path, [getRelatedOf(path)], call.depth)))
    await flushPromises()
  }
  const emit = async (event: VaultChangeEvent) => {
    await Promise.all(
      [...handlers].map(async (one) => {
        await one(event)
      }),
    )
  }
  const settle = async () => {
    await vi.advanceTimersByTimeAsync(SETTLE_MS)
    await flushPromises()
  }
  return { reader, calls, getReads, answer, answerCall, emit, settle, reported, handlers }
}

const getRelatedPaths = (lease: NoteLease) => lease.noteGraph.value?.related.map((one) => one.path)

afterEach(() => {
  vi.useRealTimers()
})

describe('the reader of the related notes', () => {
  it('reads once a note that two views ask for before the answer arrives', async () => {
    const { reader, getReads } = createRig()

    reader.acquire(PEAR)
    reader.acquire(PEAR)
    await flushPromises()

    expect(getReads(PEAR)).toHaveLength(1)
  })

  it('reads the notes related to a note with depth 1, which names nothing beyond them', async () => {
    const { reader, getReads } = createRig()

    reader.acquire(PEAR)
    await flushPromises()

    expect(getReads(PEAR)[0]?.depth).toBe(1)
  })

  it('gives both views the one answer', async () => {
    const { reader, answer } = createRig()
    const above = reader.acquire(PEAR)
    const below = reader.acquire(PEAR)

    await answer(PEAR, ['notes/Rootstock list.md'])

    expect(getRelatedPaths(above)).toStrictEqual(['notes/Rootstock list.md'])
    expect(getRelatedPaths(below)).toStrictEqual(['notes/Rootstock list.md'])
  })

  it('gives a view that asks after the answer came that answer without reading again', async () => {
    const { reader, answer, getReads } = createRig()
    reader.acquire(PEAR)
    await answer(PEAR, ['notes/Rootstock list.md'])

    const late = reader.acquire(PEAR)

    expect(getRelatedPaths(late)).toStrictEqual(['notes/Rootstock list.md'])
    expect(getReads(PEAR)).toHaveLength(1)
  })

  it('starts the reads of several notes in the same tick, without waiting for one another', async () => {
    const { reader, getReads } = createRig()
    const paths = Array.from({ length: 5 }, (_, index) => `notes/Leaf ${index + 1}.md`)

    paths.forEach((one) => reader.acquire(one))
    await flushPromises()

    expect(getReads().map((one) => one.path)).toStrictEqual(paths)
  })

  it('answers each note with its own notes', async () => {
    const { reader, answer } = createRig()
    const pear = reader.acquire(PEAR)
    const quince = reader.acquire(QUINCE)

    await answer(QUINCE, ['notes/Jam.md'])
    await answer(PEAR, ['notes/Rootstock list.md'])

    expect(getRelatedPaths(pear)).toStrictEqual(['notes/Rootstock list.md'])
    expect(getRelatedPaths(quince)).toStrictEqual(['notes/Jam.md'])
  })

  it('reads nothing for a note without a path', () => {
    const { reader, getReads } = createRig()

    const lease = reader.acquire('')

    expect(getReads()).toHaveLength(0)
    expect(lease.noteGraph.value).toBeNull()
  })

  it('does not start a second read while an in-flight read is still running', async () => {
    const { reader, getReads } = createRig()

    reader.acquire(PEAR)
    await flushPromises()
    expect(getReads(PEAR)).toHaveLength(1)

    reader.acquire(PEAR)
    await flushPromises()
    expect(getReads(PEAR)).toHaveLength(1)
  })

  it('handles missing answer entries and clears isReading so a later acquire reads again', async () => {
    const listRelatedNotes = vi.fn(async () => [] as NoteGraph[])
    const reportFailure = vi.fn()
    const reader = createNotesReader({
      notes: { listRelatedNotes },
      events: { onVaultChange: () => ({ dispose: () => undefined }) },
      reportFailure,
    })

    const first = reader.acquire(PEAR)
    await flushPromises()
    expect(first.noteGraph.value).toBeNull()
    expect(first.isLoaded.value).toBe(true)
    expect(reportFailure).not.toHaveBeenCalled()

    reader.acquire(PEAR)
    await flushPromises()
    expect(listRelatedNotes).toHaveBeenCalledTimes(2)
  })

  it('marks a cached note from peekRelatedNote as loaded immediately', () => {
    const cached = createGraph(PEAR, ['notes/Rootstock list.md'], 1)
    const listRelatedNotes = vi.fn(async () => [cached])
    const reader = createNotesReader({
      notes: {
        listRelatedNotes,
        peekRelatedNote: (path) => (path === PEAR ? cached : undefined),
      },
      events: { onVaultChange: () => ({ dispose: () => undefined }) },
      reportFailure: () => undefined,
    })

    const lease = reader.acquire(PEAR)
    expect(lease.isLoaded.value).toBe(true)
    expect(lease.noteGraph.value).toStrictEqual(cached)
  })
})

describe('the reader while views come and go', () => {
  it('keeps the answer while one of two views still uses it', async () => {
    const { reader, answer, getReads } = createRig()
    const first = reader.acquire(PEAR)
    reader.acquire(PEAR)
    await answer(PEAR, ['notes/Rootstock list.md'])

    first.release()
    const third = reader.acquire(PEAR)

    expect(getRelatedPaths(third)).toStrictEqual(['notes/Rootstock list.md'])
    expect(getReads(PEAR)).toHaveLength(1)
  })

  it('forgets the answer when the last view that used it is gone', async () => {
    const { reader, answer, getReads } = createRig()
    const first = reader.acquire(PEAR)
    const second = reader.acquire(PEAR)
    await answer(PEAR, ['notes/Rootstock list.md'])

    first.release()
    second.release()
    const later = reader.acquire(PEAR)
    await flushPromises()

    expect(later.noteGraph.value).toBeNull()
    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('reads the note again for a view that asks after the view that began the read has left', async () => {
    const { reader, getReads } = createRig()
    const first = reader.acquire(PEAR)
    await flushPromises()
    first.release()

    reader.acquire(PEAR)
    await flushPromises()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('does not read again for a change of a note that no view uses any more', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { reader, answer, emit, settle, getReads } = createRig()
    const lease = reader.acquire(PEAR)
    await answer(PEAR, [])
    lease.release()

    await emit({ paths: [PEAR] })
    await settle()

    expect(getReads(PEAR)).toHaveLength(1)
  })

  it('drops a pending change when the last view leaves and another opens the same note', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { reader, answer, emit, settle, getReads } = createRig()
    const lease = reader.acquire(PEAR)
    await answer(PEAR, [])

    await emit({ paths: [PEAR] })
    lease.release()
    reader.acquire(PEAR)
    await answer(PEAR, ['notes/Compost.md'])
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('keeps no entry for a note that was released twice', async () => {
    const { reader, answer, getReads } = createRig()
    const first = reader.acquire(PEAR)
    const second = reader.acquire(PEAR)
    await answer(PEAR, [])

    first.release()
    first.release()
    const third = reader.acquire(PEAR)

    expect(third.noteGraph.value).not.toBeNull()
    expect(getReads(PEAR)).toHaveLength(1)
    second.release()
    third.release()
    reader.acquire(PEAR)
    await flushPromises()
    expect(getReads(PEAR)).toHaveLength(2)
  })
})

describe('the reader while the vault changes', () => {
  const setupRead = async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const rig = createRig()
    const above = rig.reader.acquire(PEAR)
    const below = rig.reader.acquire(PEAR)
    await rig.answer(PEAR, ['notes/Rootstock list.md'])
    return { ...rig, above, below }
  }

  it('reads a changed note once again for both views', async () => {
    const { emit, settle, getReads } = await setupRead()

    await emit({ paths: [PEAR] })
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('gives both views the answer of the new read', async () => {
    const { emit, settle, answer, above, below } = await setupRead()

    await emit({ paths: [PEAR] })
    await settle()
    await answer(PEAR, ['notes/Rootstock list.md', 'notes/Compost.md'])

    expect(getRelatedPaths(above)).toStrictEqual(['notes/Rootstock list.md', 'notes/Compost.md'])
    expect(getRelatedPaths(below)).toStrictEqual(['notes/Rootstock list.md', 'notes/Compost.md'])
  })

  it('reads the note again when a note related directly to it is the one that changed', async () => {
    const { emit, settle, getReads } = await setupRead()

    await emit({ paths: ['notes/Rootstock list.md'] })
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('reads the note once for a burst of changes', async () => {
    const { emit, settle, getReads } = await setupRead()

    for (let index = 0; index < 5; index += 1) await emit({ paths: [PEAR] })
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('reads the note again when a note that was not related to it is the one that changed, as it may link to it now', async () => {
    const { emit, settle, getReads } = await setupRead()

    await emit({ paths: ['notes/Beehives.md'] })
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('reads every note in use once for a change that does not say which notes changed', async () => {
    const { reader, answer, emit, settle, getReads } = await setupRead()
    reader.acquire(QUINCE)
    await answer(QUINCE, [])

    await emit({})
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
    expect(getReads(QUINCE)).toHaveLength(2)
  })

  it('reads every note in use again for a change of any note', async () => {
    const { reader, answer, emit, settle, getReads } = await setupRead()
    reader.acquire(QUINCE)
    await answer(QUINCE, ['notes/Jam.md'])

    await emit({ paths: [PEAR] })
    await settle()

    expect(getReads(PEAR)).toHaveLength(2)
    expect(getReads(QUINCE)).toHaveLength(2)
  })

  it('leaves the old answer in place while the new read is open', async () => {
    const { emit, settle, above } = await setupRead()

    await emit({ paths: [PEAR] })
    await settle()

    expect(getRelatedPaths(above)).toStrictEqual(['notes/Rootstock list.md'])
  })

  it('follows the vault through one subscription, however many views use notes', () => {
    const { reader, handlers } = createRig()

    reader.acquire(PEAR)
    reader.acquire(PEAR)
    reader.acquire(QUINCE)

    expect(handlers.size).toBe(1)
  })

  it('stops following the vault and reads nothing more once it is disposed', async () => {
    const { reader, answer, emit, settle, getReads, handlers } = await setupRead()
    reader.acquire(QUINCE)
    await answer(QUINCE, [])

    await emit({ paths: [PEAR] })
    reader.dispose()
    expect(vi.getTimerCount()).toBe(0)
    await settle()

    expect(handlers.size).toBe(0)
    expect(getReads()).toHaveLength(2)
  })

  it('schedules no timer when no entries exist, debounces bursts, and clears changed after flushing', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const clearSpy = vi.spyOn(globalThis, 'clearTimeout')
    const { reader, answer, emit, settle, getReads } = createRig()

    await emit({ paths: [PEAR] })
    expect(vi.getTimerCount()).toBe(0)
    expect(clearSpy).not.toHaveBeenCalled()

    const lease = reader.acquire(PEAR)
    await answer(PEAR, [])

    await emit({ paths: [PEAR] })
    expect(clearSpy).not.toHaveBeenCalled()
    expect(vi.getTimerCount()).toBe(1)

    await vi.advanceTimersByTimeAsync(300)
    await emit({ paths: [PEAR] })
    expect(clearSpy).toHaveBeenCalledTimes(1)

    await vi.advanceTimersByTimeAsync(300)
    expect(getReads(PEAR)).toHaveLength(1)

    await settle()
    expect(getReads(PEAR)).toHaveLength(2)

    lease.release()
    await emit({ paths: [PEAR] })
    expect(vi.getTimerCount()).toBe(0)
    clearSpy.mockRestore()
  })

  it('clears queued reads on dispose and does not call clearTimeout when no timer is pending', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const clearSpy = vi.spyOn(globalThis, 'clearTimeout')
    const { reader, getReads } = createRig()

    reader.acquire(PEAR)
    reader.dispose()
    await flushPromises()

    expect(getReads(PEAR)).toHaveLength(0)
    expect(clearSpy).not.toHaveBeenCalled()
    clearSpy.mockRestore()
  })
})

describe('the reader when a read fails', () => {
  it('reports a failed read once for the two views that use the note', async () => {
    const { reader, getReads, reported } = createRig()
    reader.acquire(PEAR)
    reader.acquire(PEAR)
    await flushPromises()

    getReads(PEAR)[0]?.reject(new Error('the vault is closed'))
    await flushPromises()

    expect(reported).toHaveLength(1)
    expect(reported[0]).toStrictEqual(new Error('the vault is closed'))
  })

  it('gives the views no names after the failure', async () => {
    const { reader, getReads } = createRig()
    const lease = reader.acquire(PEAR)
    await flushPromises()

    getReads(PEAR)[0]?.reject(new Error('the vault is closed'))
    await flushPromises()

    expect(lease.noteGraph.value).toBeNull()
  })

  it('reads the note again for a view that asks after the failure', async () => {
    const { reader, getReads } = createRig()
    reader.acquire(PEAR)
    await flushPromises()
    getReads(PEAR)[0]?.reject(new Error('the vault is closed'))
    await flushPromises()

    reader.acquire(PEAR)
    await flushPromises()

    expect(getReads(PEAR)).toHaveLength(2)
  })

  it('reports once and shows no names when the read of a change fails', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { reader, answer, emit, settle, getReads, reported } = createRig()
    const lease = reader.acquire(PEAR)
    await answer(PEAR, ['notes/Rootstock list.md'])

    await emit({ paths: [PEAR] })
    await settle()
    getReads(PEAR)[1]?.reject(new Error('the vault is closed'))
    await flushPromises()

    expect(reported).toHaveLength(1)
    expect(lease.noteGraph.value).toBeNull()
  })

  it('reads the note again for the next change of a related note after the read of a change failed', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { reader, answer, emit, settle, getReads } = createRig()
    const lease = reader.acquire(PEAR)
    await answer(PEAR, ['notes/Rootstock list.md'])
    await emit({ paths: [PEAR] })
    await settle()
    getReads(PEAR)[1]?.reject(new Error('the vault is closed'))
    await flushPromises()

    await emit({ paths: ['notes/Rootstock list.md'] })
    await settle()
    await answer(PEAR, ['notes/Rootstock list.md'])

    expect(getReads(PEAR)).toHaveLength(3)
    expect(getRelatedPaths(lease)).toStrictEqual(['notes/Rootstock list.md'])
  })
})

describe('the reader when a note is read again before the first read is answered', () => {
  const setupTwoReads = async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const rig = createRig()
    const lease = rig.reader.acquire(PEAR)
    await rig.emit({})
    await rig.settle()
    return { ...rig, lease }
  }

  it('shows the answer of the later read when the earlier read answers after it', async () => {
    const { getReads, lease } = await setupTwoReads()
    const [earlier, later] = getReads(PEAR)

    later?.resolve(createGraph(PEAR, ['notes/Compost.md'], later?.depth))
    await flushPromises()
    earlier?.resolve(createGraph(PEAR, ['notes/Rootstock list.md'], earlier?.depth))
    await flushPromises()

    expect(getRelatedPaths(lease)).toStrictEqual(['notes/Compost.md'])
  })

  it('does not report the failure of an earlier read that the later one replaced', async () => {
    const { getReads, lease, reported } = await setupTwoReads()
    const [earlier, later] = getReads(PEAR)

    later?.resolve(createGraph(PEAR, ['notes/Compost.md'], later?.depth))
    await flushPromises()
    earlier?.reject(new Error('the vault is closed'))
    await flushPromises()

    expect(reported).toHaveLength(0)
    expect(getRelatedPaths(lease)).toStrictEqual(['notes/Compost.md'])
  })
})

describe('the reads of the notes that views ask for in one tick', () => {
  it('reads the notes that views ask for in the same tick with one call holding all their paths', async () => {
    const { reader, calls } = createRig()

    reader.acquire(PEAR)
    reader.acquire(QUINCE)
    reader.acquire(MEDLAR)
    await flushPromises()

    expect(calls.map((one) => one.paths)).toStrictEqual([[PEAR, QUINCE, MEDLAR]])
  })

  it('makes no call before the tick that the views ask in has ended', () => {
    const { reader, calls } = createRig()

    reader.acquire(PEAR)
    reader.acquire(QUINCE)

    expect(calls).toHaveLength(0)
  })

  it('batches the next views together when they open during the first flush', async () => {
    const { reader, calls } = createRig()
    reader.acquire(PEAR)
    queueMicrotask(() => {
      reader.acquire(QUINCE)
    })
    reader.acquire(MEDLAR)
    queueMicrotask(() => {
      reader.acquire(BEYOND)
    })
    await flushPromises()

    expect(calls.map((one) => one.paths)).toStrictEqual([
      [PEAR, MEDLAR],
      [QUINCE, BEYOND],
    ])
  })

  it('reads the notes that views ask for in two ticks with two calls', async () => {
    const { reader, calls } = createRig()

    reader.acquire(PEAR)
    reader.acquire(QUINCE)
    await flushPromises()
    reader.acquire(MEDLAR)
    await flushPromises()

    expect(calls.map((one) => one.paths)).toStrictEqual([[PEAR, QUINCE], [MEDLAR]])
  })

  it('puts a note that two views ask for in one tick once in the call', async () => {
    const { reader, calls } = createRig()

    reader.acquire(PEAR)
    reader.acquire(QUINCE)
    reader.acquire(PEAR)
    await flushPromises()

    expect(calls.map((one) => one.paths)).toStrictEqual([[PEAR, QUINCE]])
  })

  it('leaves out of the call a note whose only view left before the call', async () => {
    const { reader, calls } = createRig()

    const gone = reader.acquire(PEAR)
    reader.acquire(QUINCE)
    gone.release()
    await flushPromises()

    expect(calls.map((one) => one.paths)).toStrictEqual([[QUINCE]])
  })

  it('makes no call when every view left before the call', async () => {
    const { reader, calls } = createRig()

    reader.acquire(PEAR).release()
    await flushPromises()

    expect(calls).toHaveLength(0)
  })
})

describe('the answers of a call', () => {
  it('gives each view the graph at the place of its note in the call', async () => {
    const { reader, calls, answerCall } = createRig()
    const pear = reader.acquire(PEAR)
    const quince = reader.acquire(QUINCE)
    const medlar = reader.acquire(MEDLAR)
    await flushPromises()

    expect(calls).toHaveLength(1)
    await answerCall(calls[0]!)

    expect(getRelatedPaths(pear)).toStrictEqual([getRelatedOf(PEAR)])
    expect(getRelatedPaths(quince)).toStrictEqual([getRelatedOf(QUINCE)])
    expect(getRelatedPaths(medlar)).toStrictEqual([getRelatedOf(MEDLAR)])
  })

  it('gives both views of one note the graph of the note', async () => {
    const { reader, calls, answerCall } = createRig()
    const above = reader.acquire(PEAR)
    const quince = reader.acquire(QUINCE)
    const below = reader.acquire(PEAR)
    await flushPromises()

    expect(calls).toHaveLength(1)
    await answerCall(calls[0]!)

    expect(getRelatedPaths(above)).toStrictEqual([getRelatedOf(PEAR)])
    expect(getRelatedPaths(below)).toStrictEqual([getRelatedOf(PEAR)])
    expect(getRelatedPaths(quince)).toStrictEqual([getRelatedOf(QUINCE)])
  })

  it('clears only the view of a note that is not in the vault', async () => {
    const { reader, calls, reported } = createRig()
    const pear = reader.acquire(PEAR)
    const quince = reader.acquire(QUINCE)
    const medlar = reader.acquire(MEDLAR)
    await flushPromises()

    expect(calls).toHaveLength(1)
    calls[0]!.resolve([
      createGraph(PEAR, [getRelatedOf(PEAR)], 1),
      UNKNOWN,
      createGraph(MEDLAR, [getRelatedOf(MEDLAR)], 1),
    ])
    await flushPromises()

    expect(getRelatedPaths(pear)).toStrictEqual([getRelatedOf(PEAR)])
    expect(quince.noteGraph.value).toBeNull()
    expect(getRelatedPaths(medlar)).toStrictEqual([getRelatedOf(MEDLAR)])
    expect(reported).toHaveLength(0)
  })

  it('reports a failed call once, however many views wait for it', async () => {
    const { reader, calls, reported } = createRig()
    const leases = [PEAR, QUINCE, MEDLAR].map((one) => reader.acquire(one))
    await flushPromises()

    expect(calls).toHaveLength(1)
    const failure = new Error('the vault is busy')
    calls[0]!.reject(failure)
    await flushPromises()

    expect(reported).toStrictEqual([failure])
    expect(leases.map((one) => one.noteGraph.value)).toStrictEqual([null, null, null])
  })

  it('reads again the notes of a failed call for a view that asks after it', async () => {
    const { reader, calls } = createRig()
    reader.acquire(PEAR)
    reader.acquire(QUINCE)
    await flushPromises()
    expect(calls).toHaveLength(1)
    calls[0]!.reject(new Error('the vault is busy'))
    await flushPromises()

    reader.acquire(PEAR)
    await flushPromises()

    expect(calls.map((one) => one.paths)).toStrictEqual([[PEAR, QUINCE], [PEAR]])
  })

  it('splits the notes of one tick into calls of at most 64 notes and gives each view its own graph', async () => {
    const { reader, calls, answerCall } = createRig()
    const paths = Array.from({ length: 70 }, (_, index) => `notes/Leaf ${index + 1}.md`)
    const leases = paths.map((one) => reader.acquire(one))
    await flushPromises()

    expect(calls.map((one) => one.paths.length)).toStrictEqual([MOST_PATHS_PER_CALL, 6])
    expect(calls.flatMap((one) => one.paths)).toStrictEqual(paths)
    for (const call of calls) await answerCall(call)

    expect(leases.map(getRelatedPaths)).toStrictEqual(paths.map((one) => [getRelatedOf(one)]))
  })
})

describe('the reads that the vault makes again', () => {
  it('reads the changed notes again with one call', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { reader, calls, answerCall, emit, settle } = createRig()
    reader.acquire(PEAR)
    reader.acquire(QUINCE)
    reader.acquire(MEDLAR)
    await flushPromises()
    expect(calls).toHaveLength(1)
    await answerCall(calls[0]!)

    await emit({ paths: [PEAR, MEDLAR] })
    await emit({ paths: [QUINCE] })
    await settle()

    expect(calls.map((one) => [...one.paths].sort())).toStrictEqual([
      [MEDLAR, PEAR, QUINCE].sort(),
      [MEDLAR, PEAR, QUINCE].sort(),
    ])
  })

  it('reads every note in use again with one call for a change that names no note', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const { reader, calls, answerCall, emit, settle } = createRig()
    reader.acquire(PEAR)
    reader.acquire(QUINCE)
    await flushPromises()
    expect(calls).toHaveLength(1)
    await answerCall(calls[0]!)

    await emit({})
    await settle()

    expect(calls.map((one) => [...one.paths].sort())).toStrictEqual([
      [PEAR, QUINCE].sort(),
      [PEAR, QUINCE].sort(),
    ])
  })
})
