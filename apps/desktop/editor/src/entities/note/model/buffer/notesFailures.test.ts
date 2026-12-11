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

describe('a note that changed on disk under a save', () => {
  /** A note open and typed into, whose file moved before the write landed. */
  const createCaughtSave = async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'mine')
    files.set('Heat.md', 'theirs')
    notes.save('Heat.md')
    await settle()
    return { notes, files, wrote }
  }

  it('is put to the person, and nothing more is written', async () => {
    vi.useFakeTimers()
    try {
      const { notes, wrote } = await createCaughtSave()

      expect(notes.getOpenNote('Heat.md').state).toBe('stale')
      expect(notes.stale('Heat.md')?.says).toBe('saving paused: the note changed on disk')
      expect(notes.getOpenNote('Heat.md').body).toBe('mine')

      notes.setBody('Heat.md', 'mine and more')
      await vi.advanceTimersByTimeAsync(20)

      expect(wrote).toHaveLength(1)
      expect(notes.getOpenNote('Heat.md').state).toBe('stale')
    } finally {
      vi.useRealTimers()
    }
  })

  it('keeps what the person has, and the file takes it', async () => {
    const { notes, files } = await createCaughtSave()

    notes.keep('Heat.md')
    await settle()

    expect(files.get('Heat.md')).toBe('mine')
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
    expect(notes.stale('Heat.md')).toBeNull()
  })

  it("takes the file's, and what it holds replaces what was typed", async () => {
    const { notes } = await createCaughtSave()

    notes.take('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('theirs')
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
    expect(notes.stale('Heat.md')).toBeNull()
  })

  it('does not stop a note whose own two saves follow each other', async () => {
    const { core, files, wrote } = fake()
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await vi.waitFor(() => expect(wrote).toHaveLength(1))
    notes.setBody('Heat.md', 'one two three')
    await vi.waitFor(() => expect(wrote).toHaveLength(2))

    expect(files.get('Heat.md')).toBe('one two three')
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
  })
})

describe('a core that cannot be reached', () => {
  it('sticks the note and not leaving it loading for ever', async () => {
    const { core } = fake({
      read: async () => {
        throw new Error('no transport')
      },
    })
    const notes = openNotes(core, { limits: quick })

    notes.open('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')
  })
})

describe('a save that failed', () => {
  it('says why in the tab it failed on, for as long as that tab is open', async () => {
    const { core, files } = fake({
      write: async () => asFailure('bodyUnwritable' as const),
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', '---\nnot a body\n---\n')
    await vi.waitFor(() => expect(notes.getOpenNote('Heat.md').state).toBe('stuck'))

    expect(notes.getErrorMessage('Heat.md')).toBe('text cannot start with frontmatter')
  })

  it('says the vault was out of reach when the core did not answer', async () => {
    const { core, files } = fake({
      write: async () => {
        throw new Error('no transport')
      },
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await vi.waitFor(() => expect(notes.getOpenNote('Heat.md').state).toBe('stuck'))

    expect(notes.getErrorMessage('Heat.md')).toBe('vault unreachable, note not saved')
  })
})

describe('a note of a vault that is read only', () => {
  it('opens as read only and as one that is not, by what the window reports of its vault', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'one')
    let isReadOnly = true
    const notes = openNotes(core, { isReadOnly: () => isReadOnly })
    notes.open('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').isReadOnly).toBe(true)
    isReadOnly = false
    expect(notes.getOpenNote('Heat.md').isReadOnly).toBe(false)
  })

  it('says the vault is read only where the core refuses a write', async () => {
    const { core, files } = fake({
      write: async () => asFailure('readOnly' as const),
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await vi.waitFor(() => expect(notes.getOpenNote('Heat.md').state).toBe('stuck'))

    expect(notes.getErrorMessage('Heat.md')).toBe('This vault is read only')
  })
})
describe('closing a note that could not be written', () => {
  it('holds it once and says why, and releases it when it is requested again', async () => {
    const { core, files } = fake({
      write: async () => {
        throw new Error('no transport')
      },
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core, { limits: quick })
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await vi.waitFor(() => expect(notes.getOpenNote('Heat.md').state).toBe('stuck'))

    await notes.close('Heat.md')
    expect(notes.getOpenIds()).toEqual(['Heat.md'])
    expect(notes.getErrorMessage('Heat.md')).toBe('vault unreachable, note not saved')

    await notes.close('Heat.md')
    expect(notes.getOpenIds()).toEqual([])
  })

  it('lets a note it could never read go the first time', async () => {
    const { core } = fake({ read: async () => asFailure('notText' as const) })
    const notes = openNotes(core, { limits: quick })
    notes.open('photo.md')
    await settle()

    await notes.close('photo.md')

    expect(notes.getOpenIds()).toEqual([])
  })
})

describe('reloading a note', () => {
  it('clears previous body and reloads new path', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', 'second body')
    const notes = openNotes(core, { limits: quick })

    notes.open('Heat.md')
    await settle()
    expect(notes.getOpenNote('Heat.md').body).toBe('first body')

    notes.reload('Heat.md', 'Cold.md')
    await settle()
    expect(notes.getOpenNote('Heat.md').body).toBe('second body')
  })

  it('drops a read of the previous note after a reload', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', 'second body')
    const reads: { path: string; answer: () => void }[] = []
    const notes = openNotes(
      {
        ...core,
        read: (path) =>
          new Promise((done) => {
            reads.push({ path, answer: () => done(core.read(path)) })
          }),
      },
      { limits: quick },
    )
    notes.open('tab', 'Heat.md')
    await settle()
    await notes.flushPending('tab')
    notes.reload('tab', 'Cold.md')
    await settle()
    expect(reads.map((read) => read.path)).toEqual(['Heat.md', 'Cold.md'])

    reads[1]!.answer()
    await settle()
    reads[0]!.answer()
    await settle()

    expect(notes.getOpenNote('tab')).toMatchObject({ path: 'Cold.md', body: 'second body' })
  })

  it('drops a read of a closed note when another note opens under its id', async () => {
    const { core, files } = fake()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', 'second body')
    const reads: { path: string; answer: () => void }[] = []
    const notes = openNotes(
      {
        ...core,
        read: (path) =>
          new Promise((done) => {
            reads.push({ path, answer: () => done(core.read(path)) })
          }),
      },
      { limits: quick },
    )
    notes.open('tab', 'Heat.md')
    await settle()
    expect(await notes.close('tab')).toBe(true)
    notes.open('tab', 'Cold.md')
    await settle()
    expect(reads.map((read) => read.path)).toEqual(['Heat.md', 'Cold.md'])

    reads[1]!.answer()
    await settle()
    reads[0]!.answer()
    await settle()

    expect(notes.getOpenNote('tab')).toMatchObject({ path: 'Cold.md', body: 'second body' })
  })
})

describe('navigating a tab that holds text the vault does not have', () => {
  const navigate = async (notes: ReturnType<typeof openNotes>, id: string, next: string) => {
    await notes.flushPending(id)
    notes.reload(id, next)
    await settle()
  }

  it('keeps the text of a stale tab when it navigates to another note', async () => {
    const { core, files, wrote } = fake()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const notes = openNotes(core, { limits: quick })
    notes.open('Entropy.md')
    await settle()
    notes.setBody('Entropy.md', 'mine')
    files.set('Entropy.md', 'theirs')
    notes.save('Entropy.md')
    await settle()
    expect(notes.getOpenNote('Entropy.md').state).toBe('stale')

    await navigate(notes, 'Entropy.md', 'Enthalpy.md')

    expect(notes.getOpenNote('Entropy.md')).toMatchObject({
      path: 'Entropy.md',
      body: 'mine',
      state: 'stale',
    })
    expect(notes.stale('Entropy.md')?.says).toBe('saving paused: the note changed on disk')
    expect(wrote).toHaveLength(1)
  })

  it('keeps the unsaved text of a gone tab when it navigates to another note', async () => {
    const { core, files, wrote } = fake()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const notes = openNotes(core, { limits: quick })
    notes.open('Entropy.md')
    await settle()
    files.delete('Entropy.md')
    notes.applyPathChanges(['Entropy.md'])
    await settle()
    notes.setBody('Entropy.md', 'mine')
    await settle()
    expect(notes.getOpenNote('Entropy.md').state).toBe('gone')

    await navigate(notes, 'Entropy.md', 'Enthalpy.md')

    expect(notes.getOpenNote('Entropy.md')).toMatchObject({
      path: 'Entropy.md',
      body: 'mine',
      state: 'gone',
    })
    expect(wrote).toEqual([])
  })

  it('moves a clean tab to the other note', async () => {
    const { core, files } = fake()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const notes = openNotes(core, { limits: quick })
    notes.open('Entropy.md')
    await settle()

    await navigate(notes, 'Entropy.md', 'Enthalpy.md')

    expect(notes.getOpenNote('Entropy.md')).toMatchObject({
      path: 'Enthalpy.md',
      body: 'heat content',
      state: 'clean',
    })
  })
})
