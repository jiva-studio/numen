import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asFailure } from '@numen/result'
import { getWriteDelay } from '@numen/ui'
import { answerNotes, createNoteFiles, type NoteCore as Notes } from '@/testing/noteCore'
import { useOpenNotes, flattenOpenNotes, type OpenNotesOptions } from './notes'

const openNotes = (core: Partial<Notes>, how?: OpenNotesOptions) => {
  return flattenOpenNotes(useOpenNotes(answerNotes(core), how))
}

/** The timer of the machine, kept from the fake timers of the tests. */
const turn = globalThis.setTimeout

const settle = async () => {
  for (let i = 0; i < 4; i++) await new Promise((resolve) => turn(resolve, 0))
}

const waitForSave = async () => {
  await vi.advanceTimersByTimeAsync(getWriteDelay(0, 0))
  await settle()
}

beforeEach(() => vi.useFakeTimers())
afterEach(() => vi.useRealTimers())

describe('a note that changed on disk under a save', () => {
  /** A note open and typed into, whose file moved before the write landed. */
  const createCaughtSave = async () => {
    const { core, files, wrote, copies } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'mine')
    files.set('Heat.md', 'theirs')
    notes.save('Heat.md')
    await settle()
    return { notes, files, wrote, copies }
  }

  it('keeps the text of the person and puts the other version in a copy', async () => {
    const { notes, files, copies } = await createCaughtSave()

    expect(files.get('Heat.md')).toBe('mine')
    expect(copies).toEqual([{ path: 'Heat.md', body: 'theirs' }])
    expect(notes.getOpenNote('Heat.md')).toMatchObject({ body: 'mine', state: 'clean' })
    expect(notes.getErrorMessage('Heat.md')).toBe('')
  })

  it('follows its file again once it is written', async () => {
    const { notes, files, wrote } = await createCaughtSave()

    files.set('Heat.md', 'theirs again')
    notes.applyPathChanges(['Heat.md'])
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('theirs again')
    expect(wrote).toHaveLength(1)
  })

  it('makes no copy when the file has the text of the person', async () => {
    const { core, files, copies } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'mine')
    files.set('Heat.md', 'mine')
    notes.save('Heat.md')
    await settle()

    expect(copies).toEqual([])
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
  })

  it('keeps the text unsaved and says why when the note changes at every attempt', async () => {
    const { core, files } = createNoteFiles({ write: async () => asFailure('changed') })
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'mine')
    notes.save('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md')).toMatchObject({ body: 'mine', state: 'stuck' })
    expect(notes.getErrorMessage('Heat.md')).toBe('not saved: the note changed on disk')
    expect(notes.getUnsavedTabs()).toEqual(['Heat.md'])
  })

  it('does not stop a note whose own two saves follow each other', async () => {
    const { core, files, wrote } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await waitForSave()
    expect(wrote).toHaveLength(1)
    notes.setBody('Heat.md', 'one two three')
    await waitForSave()
    expect(wrote).toHaveLength(2)

    expect(files.get('Heat.md')).toBe('one two three')
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
  })
})

describe('a save whose answer is lost', () => {
  /** A note whose save reaches the disk, or does not, and gets no answer; later saves are answered. */
  const createLostSave = async (isWritten: boolean) => {
    const base = createNoteFiles()
    base.files.set('Heat.md', 'one')
    let isLost = true
    const notes = openNotes({
      ...base.core,
      write: async (path, body, observed, isOtherVersionKept) => {
        if (!isLost) return base.core.write(path, body, observed, isOtherVersionKept)
        isLost = false
        if (isWritten) base.files.set(path, `${body}\n`)
        throw new Error('no transport')
      },
    })
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')
    notes.save('Heat.md')
    await settle()
    return { ...base, notes }
  }

  it('makes no copy of the text of the person when the save is repeated', async () => {
    const { notes, files, copies } = await createLostSave(true)

    notes.setBody('Heat.md', 'one two three')
    notes.save('Heat.md')
    await settle()

    expect(files.get('Heat.md')).toBe('one two three')
    expect(copies).toEqual([])
  })

  it('keeps a version another program wrote before the save is repeated', async () => {
    const { notes, files, copies } = await createLostSave(false)
    files.set('Heat.md', 'theirs')

    notes.setBody('Heat.md', 'one two three')
    notes.save('Heat.md')
    await settle()

    expect(files.get('Heat.md')).toBe('one two three')
    expect(copies).toEqual([{ path: 'Heat.md', body: 'theirs' }])
  })

  it('writes the text the person went back to over the text that got no answer', async () => {
    const { notes, files, copies } = await createLostSave(true)

    notes.setBody('Heat.md', 'one')
    notes.save('Heat.md')
    await settle()

    expect(files.get('Heat.md')).toBe('one')
    expect(copies).toEqual([])
  })
})

describe('a note removed while its text is unsaved', () => {
  const createRemovedNote = async () => {
    const base = createNoteFiles()
    base.files.set('Heat.md', 'one')
    const notes = openNotes(base.core)
    notes.open('Heat.md')
    await waitForSave()
    notes.setBody('Heat.md', 'mine')
    base.files.delete('Heat.md')
    await waitForSave()
    return { ...base, notes }
  }

  it('is not made again by a save after a pause, and is when the person recreates it', async () => {
    const { notes, files } = await createRemovedNote()
    notes.setBody('Heat.md', 'mine and more')
    await waitForSave()

    expect(files.has('Heat.md')).toBe(false)
    expect(notes.getOpenNote('Heat.md').state).toBe('gone')

    notes.keep('Heat.md')
    await waitForSave()
    expect(files.get('Heat.md')).toBe('mine and more')
  })

  it('is written after a pause when its file is there again, with the other version in a copy', async () => {
    const { notes, files, copies } = await createRemovedNote()

    files.set('Heat.md', 'theirs')
    notes.applyPathChanges(['Heat.md'])
    await settle()
    await waitForSave()

    expect(files.get('Heat.md')).toBe('mine')
    expect(copies).toEqual([{ path: 'Heat.md', body: 'theirs' }])
  })
})

describe('a core that cannot be reached', () => {
  it('sticks the note and not leaving it loading for ever', async () => {
    const { core } = createNoteFiles({
      read: async () => {
        throw new Error('no transport')
      },
    })
    const notes = openNotes(core)

    notes.open('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')
  })
})

describe('a save that failed', () => {
  it('says why in the tab it failed on, for as long as that tab is open', async () => {
    const { core, files } = createNoteFiles({
      write: async () => asFailure('bodyUnwritable' as const),
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', '---\nnot a body\n---\n')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')

    expect(notes.getErrorMessage('Heat.md')).toBe('text cannot start with frontmatter')
  })

  it('says the vault was out of reach when the core did not answer', async () => {
    const { core, files } = createNoteFiles({
      write: async () => {
        throw new Error('no transport')
      },
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')

    expect(notes.getErrorMessage('Heat.md')).toBe('vault unreachable, note not saved')
  })
})

describe('a note of a vault that is read only', () => {
  it('opens as read only and as one that is not, by what the window reports of its vault', async () => {
    const { core, files } = createNoteFiles()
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
    const { core, files } = createNoteFiles({
      write: async () => asFailure('readOnly' as const),
    })
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.setBody('Heat.md', 'one two')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')

    expect(notes.getErrorMessage('Heat.md')).toBe('This vault is read only')
  })
})
describe('closing a note that could not be written', () => {
  /** A note with unsaved text in a vault that answers nothing after the first read. */
  const openUnreachableNote = async () => {
    const { core, files } = createNoteFiles()
    const vault = { isDown: false }
    const answer = <T>(call: () => Promise<T>): Promise<T> =>
      vault.isDown ? Promise.reject(new Error('no transport')) : call()
    files.set('Heat.md', 'one')
    const notes = openNotes({
      read: (path) => answer(() => core.read(path)),
      write: (path, body, seen, isOtherVersionKept) =>
        answer(() => core.write(path, body, seen, isOtherVersionKept)),
    })
    notes.open('Heat.md')
    await settle()
    vault.isDown = true
    notes.setBody('Heat.md', 'one two')
    return { notes, files, vault }
  }

  it('keeps it open with its text and the reason at every close', async () => {
    const { notes } = await openUnreachableNote()

    expect(await notes.close('Heat.md')).toBe(false)
    expect(await notes.close('Heat.md')).toBe(false)

    expect(notes.getOpenNote('Heat.md').body).toBe('one two')
    expect(notes.hasUnsavedText('Heat.md')).toBe(true)
    expect(notes.getErrorMessage('Heat.md')).toBe('vault unreachable, note not saved')
  })

  it('saves its text and closes it once the vault answers again', async () => {
    const { notes, files, vault } = await openUnreachableNote()
    await notes.close('Heat.md')

    vault.isDown = false

    expect(await notes.close('Heat.md')).toBe(true)
    expect(files.get('Heat.md')).toBe('one two')
  })

  it('goes back to the text last saved when the person takes the file, and then closes', async () => {
    const { notes, files } = await openUnreachableNote()
    await notes.close('Heat.md')

    notes.take('Heat.md')

    expect(notes.getOpenNote('Heat.md')).toMatchObject({ body: 'one', state: 'clean' })
    expect(notes.hasUnsavedText('Heat.md')).toBe(false)
    await settle()
    expect(await notes.close('Heat.md')).toBe(true)
    expect(files.get('Heat.md')).toBe('one')
  })

  it('shows the version on disk when the person takes the file and it can be read', async () => {
    const { notes, files, vault } = await openUnreachableNote()
    await notes.close('Heat.md')
    files.set('Heat.md', 'theirs')
    vault.isDown = false

    notes.take('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md')).toMatchObject({ body: 'theirs', state: 'clean' })
  })

  it('goes back to the text last saved when the person takes a deleted file, and then closes', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()
    files.delete('Heat.md')
    notes.setBody('Heat.md', 'one two')
    expect(await notes.close('Heat.md')).toBe(false)

    notes.take('Heat.md')
    await settle()

    expect(notes.getOpenNote('Heat.md')).toMatchObject({ body: 'one', state: 'gone' })
    expect(await notes.close('Heat.md')).toBe(true)
    expect(files.has('Heat.md')).toBe(false)
  })

  it('closes it without a write when its file was moved to the trash', async () => {
    const { notes, files } = await openUnreachableNote()
    await notes.close('Heat.md')

    notes.discard('Heat.md')

    expect(notes.getOpenIds()).toEqual([])
    expect(files.get('Heat.md')).toBe('one')
  })

  it('lets a note it could never read go the first time', async () => {
    const { core } = createNoteFiles({ read: async () => asFailure('notText' as const) })
    const notes = openNotes(core)
    notes.open('photo.md')
    await settle()

    await notes.close('photo.md')

    expect(notes.getOpenIds()).toEqual([])
  })
})

describe('reloading a note', () => {
  it('clears previous body and reloads new path', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', 'second body')
    const notes = openNotes(core)

    notes.open('Heat.md')
    await settle()
    expect(notes.getOpenNote('Heat.md').body).toBe('first body')

    notes.reload('Heat.md', 'Cold.md')
    await settle()
    expect(notes.getOpenNote('Heat.md').body).toBe('second body')
  })

  it('drops a read of the previous note after a reload', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', 'second body')
    const reads: { path: string; answer: () => void }[] = []
    const notes = openNotes({
      ...core,
      read: (path) =>
        new Promise((done) => {
          reads.push({ path, answer: () => done(core.read(path)) })
        }),
    })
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
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', 'second body')
    const reads: { path: string; answer: () => void }[] = []
    const notes = openNotes({
      ...core,
      read: (path) =>
        new Promise((done) => {
          reads.push({ path, answer: () => done(core.read(path)) })
        }),
    })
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

  it('writes the text over a changed file when it navigates, and keeps the other version', async () => {
    const { core, files, copies } = createNoteFiles()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const notes = openNotes(core)
    notes.open('Entropy.md')
    await settle()
    notes.setBody('Entropy.md', 'mine')
    files.set('Entropy.md', 'theirs')

    await navigate(notes, 'Entropy.md', 'Enthalpy.md')

    expect(notes.getOpenNote('Entropy.md')).toMatchObject({ path: 'Enthalpy.md', state: 'clean' })
    expect(files.get('Entropy.md')).toBe('mine')
    expect(copies).toEqual([{ path: 'Entropy.md', body: 'theirs' }])
  })

  it('keeps the unsaved text of a gone tab when it navigates to another note', async () => {
    const { core, files, wrote } = createNoteFiles()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const notes = openNotes(core)
    notes.open('Entropy.md')
    await settle()
    files.delete('Entropy.md')
    notes.applyPathChanges(['Entropy.md'])
    await settle()
    notes.setBody('Entropy.md', 'mine')
    await waitForSave()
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
    const { core, files } = createNoteFiles()
    files.set('Entropy.md', 'one')
    files.set('Enthalpy.md', 'heat content')
    const notes = openNotes(core)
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
