/**
 * What one plex is showing, and what travelling evaluates to.
 *
 * Every one of these has a failure that looks like nothing at all: a plex
 * showing something stale, with no error and no way back.
 */
import { describe, expect, it } from 'vitest'
import { usePlexView, type RelatedNoteQueries } from './usePlexView'
import type { NoteGraph } from '../lib/noteGraph'

const answer = (path: string): NoteGraph => ({
  focus: { path, title: path },
  focusType: 'note',
  related: [],
  noteConnections: [],
})

const createEmptyNoteGraph = (): NoteGraph => ({
  focus: { path: '', title: '' },
  focusType: 'note',
  related: [],
  noteConnections: [],
})

const fake = (read: (path: string) => Promise<NoteGraph>): RelatedNoteQueries => ({
  listRelatedNotes: async ([path]) => [await read(path!)],
})

describe('a plex still being read', () => {
  it('says so until the first answer lands, and no longer', async () => {
    const plex = usePlexView(fake(async (path) => answer(path)))

    expect(plex.isLoading.value).toBe(true)

    await plex.go('Root.md')

    expect(plex.isLoading.value).toBe(false)
  })

  it('goes on saying so while an older answer is release', async () => {
    let releaseSlow: () => void = () => undefined
    const plex = usePlexView(
      fake(async (path) => {
        if (path === 'Slow') await new Promise<void>((resolve) => (releaseSlow = resolve))
        return answer(path)
      }),
    )

    const slow = plex.go('Slow')
    await plex.go('Fast')

    expect(plex.isLoading.value).toBe(false)

    releaseSlow()
    await slow
  })
})

describe('a plex whose first answer is stale', () => {
  it('goes on loading until the answer to the last question lands', async () => {
    let releaseSecond: () => void = () => undefined
    const plex = usePlexView(
      fake(async (path) => {
        if (path === 'Second') await new Promise<void>((resolve) => (releaseSecond = resolve))
        return answer(path)
      }),
    )

    const first = plex.go('First')
    const second = plex.go('Second')
    await first

    expect(plex.isLoading.value).toBe(true)

    releaseSecond()
    await second

    expect(plex.isLoading.value).toBe(false)
  })
})

describe('two questions in flight', () => {
  it('keeps the answer to the last one requested, however they are returned', async () => {
    let releaseSlow: () => void = () => undefined
    const plex = usePlexView(
      fake(async (path) => {
        if (path === 'Slow') await new Promise<void>((resolve) => (releaseSlow = resolve))
        return answer(path)
      }),
    )

    const slow = plex.go('Slow')
    const fast = plex.go('Fast')
    await fast
    releaseSlow()
    await slow

    expect(plex.here.value).toBe('Fast')
    expect(plex.noteGraph.value?.focus.path).toBe('Fast')
  })
})

describe('a question in flight', () => {
  it('names its note until the answer lands', async () => {
    let release: () => void = () => undefined
    const plex = usePlexView(
      fake(async (path) => {
        await new Promise<void>((resolve) => (release = resolve))
        return answer(path)
      }),
    )

    const going = plex.go('Quantum')
    expect(plex.nextPath.value).toBe('Quantum')
    expect(plex.here.value).toBe('')

    release()
    await going
    expect(plex.nextPath.value).toBe('')
    expect(plex.here.value).toBe('Quantum')
  })
})

describe('a note that moved while a question was in flight', () => {
  it('releases the answer about where it was', async () => {
    let release: () => void = () => undefined
    let pendingGate: Promise<void> | null = null
    const plex = usePlexView(
      fake(async (path) => {
        if (pendingGate) await pendingGate
        return answer(path)
      }),
    )
    await plex.go('Note.md')

    pendingGate = new Promise<void>((resolve) => (release = resolve))
    const goPromise = plex.go('Note.md')
    plex.lifecycle.followMoves([{ from: 'Note.md', to: 'moved/Note.md' }])
    release()
    await goPromise

    expect(plex.here.value).toBe('moved/Note.md')
    expect(plex.noteGraph.value?.focus.path).toBe('Note.md')
  })

  it('holds on to an answer about a note nothing moved', async () => {
    let release: () => void = () => undefined
    let pendingGate: Promise<void> | null = null
    const plex = usePlexView(
      fake(async (path) => {
        if (pendingGate) await pendingGate
        return answer(path)
      }),
    )

    pendingGate = new Promise<void>((resolve) => (release = resolve))
    const goPromise = plex.go('Note.md')
    plex.lifecycle.followMoves([{ from: 'Elsewhere.md', to: 'moved/Elsewhere.md' }])
    release()
    await goPromise

    expect(plex.here.value).toBe('Note.md')
  })
})

describe('the note in focus goes away', () => {
  it('says so, keeps what it is showing, and can return to it', async () => {
    let holds = true
    const plex = usePlexView(fake(async (path) => (holds ? answer(path) : createEmptyNoteGraph())))

    await plex.go('Note.md')
    expect(plex.here.value).toBe('Note.md')

    holds = false
    await plex.go('Note.md')
    expect(plex.error.value).toContain('Note.md')
    // The requested path is kept, so the user can return to it.
    expect(plex.here.value).toBe('Note.md')
    expect(plex.noteGraph.value?.focus.path).toBe('Note.md')

    holds = true
    await plex.go('Note.md')
    expect(plex.error.value).toBe('')
  })
})

describe('a plex whose tab has closed', () => {
  it('says nothing about the answer that was on its way', async () => {
    const plex = usePlexView(
      fake(async () => {
        await new Promise((resolve) => setTimeout(resolve, 0))
        return createEmptyNoteGraph()
      }),
    )

    const going = plex.go('Gone.md')
    plex.lifecycle.close()
    await going

    expect(plex.error.value).toBe('')
  })

  it('travels nowhere else', async () => {
    const request: string[] = []
    const plex = usePlexView(
      fake(async (path) => {
        request.push(path)
        return answer(path)
      }),
    )

    plex.lifecycle.close()
    await plex.go('Note.md')

    expect(request).toStrictEqual([])
    expect(plex.here.value).toBe('')
  })
})

describe('two plexes', () => {
  it('travel apart from one another', async () => {
    const vault = fake(async (path) => answer(path))
    const one = usePlexView(vault)
    const two = usePlexView(vault)

    await one.go('One.md')
    await two.go('Two.md')

    expect(one.here.value).toBe('One.md')
    expect(two.here.value).toBe('Two.md')
    expect(one.noteGraph.value?.focus.path).toBe('One.md')
    expect(two.noteGraph.value?.focus.path).toBe('Two.md')
  })
})

describe('a vault that changed somewhere else', () => {
  it('leaves the picture on screen standing, answer for answer', async () => {
    const plex = usePlexView(fake(async (path) => answer(path)))
    await plex.go('Entropy.md')
    const previous = plex.noteGraph.value

    await plex.go('Entropy.md')

    expect(plex.noteGraph.value).toBe(previous)
  })

  it('draws again where what is around the note is different', async () => {
    let related: string[] = []
    const plex = usePlexView(
      fake(async (path) => ({
        focus: { path, title: path },
        focusType: 'note',
        related: related.map((to) => ({
          path: to,
          title: to,
          type: 'note' as const,
          relation: 'child' as const,
        })),
        noteConnections: [],
      })),
    )
    await plex.go('Entropy.md')
    const initial = plex.noteGraph.value

    related = ['Heat.md']
    await plex.go('Entropy.md')

    expect(plex.noteGraph.value).not.toBe(initial)
    expect(plex.noteGraph.value?.related).toHaveLength(1)
  })
})

describe('a plex whose vault failed to answer', () => {
  it('says why, and stops loading', async () => {
    const plex = usePlexView(
      fake(async () => {
        throw new Error('vault is closed')
      }),
    )

    await plex.go('Root.md')

    expect(plex.error.value).not.toBe('')
    expect(plex.isLoading.value).toBe(false)
  })

  it('says nothing of a failure that a newer question has overtaken', async () => {
    let fail: () => void = () => undefined
    const plex = usePlexView(
      fake(async (path) => {
        if (path === 'First')
          await new Promise<void>((_, reject) => (fail = () => reject(new Error('late'))))
        return answer(path)
      }),
    )

    const first = plex.go('First')
    await plex.go('Second')
    fail()
    await first

    expect(plex.error.value).toBe('')
    expect(plex.here.value).toBe('Second')
  })
})

describe('a note the vault does not hold yet', () => {
  it('is kept as the missing path until an answer holds it', async () => {
    const indexed = new Set<string>()
    const plex = usePlexView(
      fake(async (path) => (indexed.has(path) ? answer(path) : createEmptyNoteGraph())),
    )

    await plex.go('Quantum.md')
    expect(plex.nextPath.value).toBe('Quantum.md')

    indexed.add('Quantum.md')
    await plex.go(plex.nextPath.value)

    expect(plex.nextPath.value).toBe('')
    expect(plex.here.value).toBe('Quantum.md')
  })
})

describe('a plex reading its focus', () => {
  it('loads the focus with one path and the depth it shows', async () => {
    const asked: { paths: readonly string[]; depth: 1 | 2 | undefined }[] = []
    const plex = usePlexView({
      listRelatedNotes: async (paths, depth) => {
        asked.push({ paths, depth })
        return paths.map(answer)
      },
    })

    await plex.go('Root.md')

    expect(asked).toEqual([{ paths: ['Root.md'], depth: 1 }])
  })
})
