import { describe, expect, it, vi } from 'vitest'
import { effectScope, shallowRef } from 'vue'
import type { NoteHeading } from '@numen/plugin-sdk'
import { useHeadings, type HeadingsSource } from './useHeadings'

function createDeferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

const SAMPLE: readonly NoteHeading[] = [{ text: 'Intro', level: 1, line: 1 }]

function createSource(overrides: Partial<HeadingsSource> = {}) {
  const getHeadings = vi.fn<HeadingsSource['notes']['getHeadings']>(
    async (paths) => new Map(paths.map((p) => [p, SAMPLE])),
  )
  const open = vi.fn<HeadingsSource['open']>()
  const reportFailure = vi.fn<HeadingsSource['reportFailure']>()
  const wait = vi.fn<HeadingsSource['wait']>(async () => undefined)
  const source: HeadingsSource = {
    notes: { getHeadings },
    settings: { headingLimit: shallowRef(6) },
    open,
    reportFailure,
    wait,
    hoverWait: 500,
    leaveGrace: 150,
    ...overrides,
  }
  return { source, getHeadings, open, reportFailure, wait }
}

describe('useHeadings', () => {
  it('ignores enter while a read is already in flight or headings are already loaded', async () => {
    const req = createDeferred<Map<string, readonly NoteHeading[]>>()
    const { source, getHeadings } = createSource({
      notes: {
        getHeadings: vi.fn(() => req.promise),
      },
    })
    const { headings, enter } = useHeadings(source, () => 'note.md')

    const first = enter()
    await enter()
    expect(source.notes.getHeadings).toHaveBeenCalledTimes(1)

    req.resolve(new Map([['note.md', SAMPLE]]))
    await first
    expect(headings.value).toStrictEqual(SAMPLE)

    await enter()
    expect(source.notes.getHeadings).toHaveBeenCalledTimes(1)
    expect(getHeadings).not.toHaveBeenCalled()
  })

  it('allows a new read after an empty result completes', async () => {
    const getHeadings = vi.fn<HeadingsSource['notes']['getHeadings']>(
      async () => new Map([['note.md', []]]),
    )
    const { source } = createSource({ notes: { getHeadings } })
    const { headings, enter } = useHeadings(source, () => 'note.md')

    await enter()
    expect(headings.value).toStrictEqual([])

    await enter()
    expect(getHeadings).toHaveBeenCalledTimes(2)
  })

  it('shows no headings when the answer arrives after the pointer left', async () => {
    const req = createDeferred<Map<string, readonly NoteHeading[]>>()
    const { source } = createSource({ notes: { getHeadings: vi.fn(() => req.promise) } })
    const { headings, enter, leave } = useHeadings(source, () => 'note.md')

    const pending = enter()
    await leave()
    req.resolve(new Map([['note.md', SAMPLE]]))
    await pending

    expect(headings.value).toStrictEqual([])
  })

  it('keeps the headings of the later read when an earlier answer arrives after them', async () => {
    const req = createDeferred<Map<string, readonly NoteHeading[]>>()
    const fresh: readonly NoteHeading[] = [{ text: 'Fresh', level: 1, line: 2 }]
    const getHeadings = vi
      .fn<HeadingsSource['notes']['getHeadings']>()
      .mockReturnValueOnce(req.promise)
      .mockResolvedValueOnce(new Map([['note.md', fresh]]))
    const { source } = createSource({ notes: { getHeadings } })
    const { headings, enter, leave } = useHeadings(source, () => 'note.md')

    const pending = enter()
    await leave()
    await enter()
    req.resolve(new Map([['note.md', SAMPLE]]))
    await pending

    expect(headings.value).toStrictEqual(fresh)
  })

  it('does not report failure for a request cancelled before it rejects', async () => {
    const req = createDeferred<Map<string, readonly NoteHeading[]>>()
    const { source, reportFailure } = createSource({
      notes: { getHeadings: vi.fn(() => req.promise) },
    })
    const { enter, leave } = useHeadings(source, () => 'note.md')

    const pending = enter()
    await leave()
    req.reject(new Error('late error'))
    await pending

    expect(reportFailure).not.toHaveBeenCalled()
  })

  it('keeps isReading true when a cancelled earlier request finishes while a new read is in flight', async () => {
    const req1 = createDeferred<Map<string, readonly NoteHeading[]>>()
    const req2 = createDeferred<Map<string, readonly NoteHeading[]>>()
    const getHeadings = vi
      .fn<HeadingsSource['notes']['getHeadings']>()
      .mockReturnValueOnce(req1.promise)
      .mockReturnValueOnce(req2.promise)
    const { source } = createSource({ notes: { getHeadings } })
    const { enter, leave } = useHeadings(source, () => 'note.md')

    const first = enter()
    await leave()
    const second = enter()

    req1.resolve(new Map([['note.md', SAMPLE]]))
    await first

    await enter()
    expect(getHeadings).toHaveBeenCalledTimes(2)

    req2.resolve(new Map([['note.md', SAMPLE]]))
    await second
  })

  it('does not close when an older leave timer expires after a re-enter and second leave', async () => {
    const waits: ReturnType<typeof createDeferred<void>>[] = []
    const { source } = createSource({
      wait: vi.fn((ms: number) => {
        if (ms === 150) {
          const d = createDeferred<void>()
          waits.push(d)
          return d.promise
        }
        return Promise.resolve()
      }),
    })
    const { headings, enter, leave } = useHeadings(source, () => 'note.md')

    await enter()
    expect(headings.value).toStrictEqual(SAMPLE)

    const leave1 = leave()
    await enter()
    const leave2 = leave()

    waits[0]!.resolve()
    await leave1
    expect(headings.value).toStrictEqual(SAMPLE)

    waits[1]!.resolve()
    await leave2
    expect(headings.value).toStrictEqual([])
  })

  it('cancels an in-flight read when its effect scope is disposed', async () => {
    const req = createDeferred<Map<string, readonly NoteHeading[]>>()
    const { source } = createSource({
      notes: { getHeadings: vi.fn(() => req.promise) },
    })
    const scope = effectScope()
    const { headings, enter } = scope.run(() => useHeadings(source, () => 'note.md'))!

    const pending = enter()
    scope.stop()
    req.resolve(new Map([['note.md', SAMPLE]]))
    await pending

    expect(headings.value).toStrictEqual([])
  })
})
