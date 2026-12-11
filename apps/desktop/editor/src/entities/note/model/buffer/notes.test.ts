import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue } from '@numen/result'
import { answerNotes, type NoteCore as Notes } from '@/testing/noteCore'
import { useOpenNotes, flattenOpenNotes, type OpenNotesOptions } from './notes'

const openNotes = (core: Partial<Notes>, how?: OpenNotesOptions) => {
  return flattenOpenNotes(useOpenNotes(answerNotes(core), how))
}

const statFile = (body: string): string => `1:0: 1 at:${body}`

function fake(overrides: Partial<Notes> = {}) {
  const files = new Map<string, string>()
  const wrote: { path: string; body: string }[] = []
  const core: Notes = {
    read: async (path) =>
      files.has(path)
        ? asValue({ body: files.get(path) ?? '', at: statFile(files.get(path) ?? '') })
        : asFailure('notFound'),
    write: async (path, body, seen) => {
      wrote.push({ path, body })
      const existing = files.get(path)
      // A note still holding either the prose or the file that prose came out of
      // is the note this caller read.
      if (
        seen &&
        existing !== undefined &&
        existing !== seen.prose &&
        statFile(existing) !== seen.stat
      ) {
        return asFailure('changed' as const)
      }
      files.set(path, body)
      return asValue({ body: '', at: statFile(body) })
    },
    ...overrides,
  }
  return { core, files, wrote }
}

/** The timer of the machine, kept from the fake timers some tests install. */
const turn = globalThis.setTimeout

const settle = async () => {
  for (let i = 0; i < 4; i++) await new Promise((resolve) => turn(resolve, 0))
}

const quick = { quiet: 1, bound: 5 }

describe('opening a note', () => {
  it('reads it, and shows what was returned', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'entropy grows')
    const notes = openNotes(core, { limits: quick })

    notes.open('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('entropy grows')
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
  })

  it('is done once for a note already open', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'first')
    const notes = openNotes(core, { limits: quick })

    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'mine')
    files.set('Heat.md', 'second')
    notes.open('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('mine')
  })

  it('leaves a note that is not there empty, and the next write makes it', async () => {
    const { core, wrote } = fake()
    const notes = openNotes(core, { limits: quick })

    notes.open('New.md')
    await settle()
    expect(notes.getOpenNote('New.md').body).toBe('')

    notes.setBody('New.md', 'a first line')
    await vi.waitFor(() => expect(wrote).toHaveLength(1))
    expect(wrote[0]).toEqual({ path: 'New.md', body: 'a first line' })
  })

  it('sticks on an error, and says why in words a person reads', async () => {
    const { core } = fake({ read: async () => asFailure('notText' as const) })
    const notes = openNotes(core, { limits: quick })

    notes.open('photo.md')
    await settle()

    expect(notes.getOpenNote('photo.md').state).toBe('stuck')
    expect(notes.getErrorMessage('photo.md')).toBe('not a text file')
  })
})

describe('typing', () => {
  it('writes once the text has been still', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    expect(wrote).toHaveLength(0)

    await vi.waitFor(() => expect(wrote).toHaveLength(1))
    expect(wrote[0]?.body).toBe('one two')
  })

  it('writes nothing for a buffer that did not move', async () => {
    vi.useFakeTimers()
    try {
      const { core, files, wrote } = fake()
      files.set('Heat.md', 'one')
      const notes = openNotes(core, { limits: quick })
      notes.open('Heat.md')
      await settle()

      notes.setBody('Heat.md', 'one')
      await vi.advanceTimersByTimeAsync(20)

      expect(wrote).toHaveLength(0)
    } finally {
      vi.useRealTimers()
    }
  })
})

describe('a change in the vault', () => {
  it('is read again, and the document is left alone where the text is the same', async () => {
    const requests: string[] = []
    const { core, files } = fake()
    files.set('Heat.md', 'unchanged')
    const notes = openNotes(
      { ...core, read: async (path) => (requests.push(path), core.read(path)) },
      { limits: quick },
    )
    notes.open('Heat.md')
    await settle()

    notes.applyPathChanges(['Heat.md'])
    await settle()

    expect(requests).toEqual(['Heat.md', 'Heat.md'])
    expect(notes.getOpenNote('Heat.md').body).toBe('unchanged')
  })

  it('reaches a note with nothing unsaved, and passes one with something', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'on disk')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'mine')
    files.set('Heat.md', 'somebody else')
    notes.applyPathChanges(['Heat.md'])
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('mine')
  })

  it('naming no paths at all reaches every note with nothing unsaved', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'before')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    files.set('Heat.md', 'after')
    notes.applyPathChanges([])
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('after')
  })

  it('naming other paths only reaches no listener', async () => {
    const requests: string[] = []
    const { core, files } = fake()
    files.set('Heat.md', 'x')
    const notes = openNotes(
      { ...core, read: async (path) => (requests.push(path), core.read(path)) },
      { limits: quick },
    )
    notes.open('Heat.md')
    await settle()

    notes.applyPathChanges(['Other.md'])
    await settle()

    expect(requests).toHaveLength(1)
  })
})

describe('closing', () => {
  it('writes the unsaved changes before the note is closed', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await notes.close('Heat.md')

    expect(wrote).toEqual([{ path: 'Heat.md', body: 'one two' }])
    expect(notes.getOpenIds()).toEqual([])
  })

  it('takes a note with nothing unsaved straight away', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    await notes.close('Heat.md')

    expect(wrote).toHaveLength(0)
    expect(notes.getOpenIds()).toEqual([])
  })

  it('by a flush leaves nothing open and nothing unwritten', async () => {
    const { core, files, wrote } = fake()
    files.set('a.md', 'a')
    files.set('b.md', 'b')
    const notes = openNotes(core, { limits: quick })
    notes.open('a.md')
    notes.open('b.md')
    await settle()

    notes.setBody('a.md', 'a changed')
    notes.setBody('b.md', 'b changed')
    await notes.flush()

    expect(wrote.map((w) => w.path).sort()).toEqual(['a.md', 'b.md'])
    expect(notes.getUnsavedTabs()).toEqual([])
  })

  it('by a flush names a note whose text the vault would not take', async () => {
    const { core, files } = fake({ write: async () => asFailure('tooLarge') })
    files.set('a.md', 'a')
    files.set('b.md', 'b')
    const notes = openNotes(core, { limits: quick })
    notes.open('a.md')
    notes.open('b.md')
    await settle()

    notes.setBody('a.md', 'a changed')

    await notes.flush()

    expect(notes.getUnsavedTabs()).toEqual(['a.md'])
    expect(notes.getOpenNote('a.md').body).toBe('a changed')
  })

  it('by a flush does not discard the text on a second flush', async () => {
    const { core, files } = fake({ write: async () => asFailure('unreachable') })
    files.set('a.md', 'a')
    const notes = openNotes(core, { limits: quick })
    notes.open('a.md')
    await settle()
    notes.setBody('a.md', 'a changed')
    await notes.flush()

    await notes.flush()

    expect(notes.getUnsavedTabs()).toEqual(['a.md'])
    expect(notes.has('a.md')).toBe(true)
  })

  it('returns the same result for two closes of one note', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')

    const answers = await Promise.all([notes.close('Heat.md'), notes.close('Heat.md')])

    expect(answers).toEqual([true, true])
  })

  it('answers a close whose write threw', async () => {
    const { core, files } = fake({
      write: async () => {
        throw new Error('down')
      },
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')

    expect(await notes.close('Heat.md')).toBe(false)
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')
  })
})

describe('a note whose file is about to be renamed or removed', () => {
  it('writes what is unsaved before it answers', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    let releaseWrite: () => void = vi.fn()
    const writeGate = new Promise<void>((done) => {
      releaseWrite = done
    })
    const notes = openNotes(
      {
        ...core,
        write: async (path, body, seen) => {
          await writeGate
          return core.write(path, body, seen)
        },
      },
      { limits: { quiet: 10_000, bound: 10_000 } },
    )
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    let isFlushed = false
    const flushing = notes.flushPending('Heat.md').then(() => {
      isFlushed = true
    })
    await settle()
    expect(isFlushed).toBe(false)

    releaseWrite()
    await flushing

    expect(wrote).toEqual([{ path: 'Heat.md', body: 'one two' }])
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
  })

  it('answers the changes a write in the air still has pending before it says it has flushed', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: { quiet: 10_000, bound: 10_000 } })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    notes.save('Heat.md')
    notes.setBody('Heat.md', 'one two three')
    await notes.flushPending('Heat.md')

    expect(wrote.map((one) => one.body)).toEqual(['one two', 'one two three'])
    expect(files.get('Heat.md')).toBe('one two three')
  })

  it('fires nothing at the path it is leaving once it has flushed', async () => {
    vi.useFakeTimers()
    try {
      const { core, files, wrote } = fake()
      files.set('Heat.md', 'one')
      let releaseWrite!: () => void
      const writeGate = new Promise<void>((resolve) => {
        releaseWrite = resolve
      })
      // A write slower than the interval armed by the keystroke before it.
      const slow: Notes = {
        ...core,
        write: async (path, body, seen) => {
          await writeGate
          return core.write(path, body, seen)
        },
      }
      const notes = openNotes(slow, { limits: quick })
      notes.open('Heat.md')
      await settle()

      notes.setBody('Heat.md', 'one two')
      const flushed = notes.flushPending('Heat.md')
      await vi.advanceTimersByTimeAsync(20)
      releaseWrite()
      await flushed
      await vi.advanceTimersByTimeAsync(20)

      expect(wrote).toEqual([{ path: 'Heat.md', body: 'one two' }])
    } finally {
      vi.useRealTimers()
    }
  })

  it('answers at once for a note with nothing unsaved, and for one it never retained', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    await notes.flushPending('Heat.md')
    await notes.flushPending('Nowhere.md')

    expect(wrote).toEqual([])
    expect(notes.getOpenIds()).toEqual(['Heat.md'])
  })

  it('leaves the tab open, so the note is followed wherever it went', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'one')
    files.set('Warmth.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    await notes.flushPending('Heat.md')
    notes.applyPathChanges(['Warmth.md'], [{ from: 'Heat.md', to: 'Warmth.md' }])
    await settle()

    expect(notes.getOpenIds()).toEqual(['Heat.md'])
    expect(notes.getPath('Heat.md')).toBe('Warmth.md')
  })
})

describe('two flushes of one tab', () => {
  const openGatedNotes = (core: Notes) => {
    let releaseWrite: () => void = vi.fn()
    const writeGate = new Promise<void>((done) => {
      releaseWrite = done
    })
    const notes = openNotes(
      {
        ...core,
        write: async (path, body, seen) => {
          await writeGate
          return core.write(path, body, seen)
        },
      },
      { limits: { quiet: 10_000, bound: 10_000 } },
    )
    return { notes, releaseWrite: () => releaseWrite() }
  }

  it('finishes two flushes of one tab during a write', async () => {
    const { core, files } = fake()
    files.set('Entropy.md', 'one')
    const { notes, releaseWrite } = openGatedNotes(core)
    notes.open('Entropy.md')
    await settle()

    notes.setBody('Entropy.md', 'one two')
    const done: string[] = []
    const first = notes.flushPending('Entropy.md').then(() => done.push('first'))
    await settle()
    const second = notes.flushPending('Entropy.md').then(() => done.push('second'))
    releaseWrite()
    await settle()

    expect(files.get('Entropy.md')).toBe('one two')
    expect(done.sort()).toEqual(['first', 'second'])
    await Promise.all([first, second])
  })

  it('moves a tab that navigates during a quit flush, and finishes the quit flush', async () => {
    const { core, files } = fake()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const { notes, releaseWrite } = openGatedNotes(core)
    notes.open('Entropy.md')
    await settle()

    notes.setBody('Entropy.md', 'one two')
    let isQuitFlushed = false
    const quitting = notes.flush().then(() => (isQuitFlushed = true))
    await settle()
    const navigating = notes
      .flushPending('Entropy.md')
      .then(() => notes.reload('Entropy.md', 'Enthalpy.md'))
    releaseWrite()
    await settle()

    expect(notes.getOpenNote('Entropy.md')).toMatchObject({
      path: 'Enthalpy.md',
      body: 'heat content',
    })
    expect(isQuitFlushed).toBe(true)
    await Promise.all([quitting, navigating])
  })
})

describe('where a note remains', () => {
  it('is the file its tab opened with while nothing has moved it', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    expect(notes.getPath('Heat.md')).toBe('Heat.md')
    expect(notes.getPath('Nowhere.md')).toBe('Nowhere.md')
  })

  it('follows each rename, so a note moved twice remains at the last of them', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.applyPathChanges([], [{ from: 'Heat.md', to: 'Warmth.md' }])
    await settle()
    notes.applyPathChanges([], [{ from: 'Warmth.md', to: 'Entropy.md' }])
    await settle()

    expect(notes.getPath('Heat.md')).toBe('Entropy.md')
  })

  /**
   * Whether the window holds the note at all is checked separately.
   */
  it('is answered for only while the window holds the note', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('member', 'Heat.md')
    await settle()

    expect(notes.has('member')).toBe(true)
    expect(notes.has('never opened')).toBe(false)

    await notes.close('member')

    expect(notes.has('member')).toBe(false)
  })
})

describe('a save requested for now', () => {
  it('writes what is unsaved without waiting for the text to be still', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: { quiet: 10_000, bound: 10_000 } })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    notes.save('Heat.md')
    await settle()

    expect(wrote).toEqual([{ path: 'Heat.md', body: 'one two' }])
  })

  it('writes nothing for a note nothing was typed into', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.save('Heat.md')
    await settle()

    expect(wrote).toEqual([])
  })
})
