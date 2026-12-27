import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { asValue } from '@numen/result'
import { getWriteDelay } from '@numen/ui'
import { computed, watch } from 'vue'
import {
  answerNotes,
  createNoteFiles,
  statFile,
  type NoteCore as Notes,
} from '@/testing/noteCore'
import { useOpenNotes, flattenOpenNotes, type OpenNotesOptions } from './notes'

const openNotes = (core: Partial<Notes>, how?: OpenNotesOptions) => {
  return flattenOpenNotes(useOpenNotes(answerNotes(core), how))
}

function rethrow(error: unknown): never {
  throw error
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

describe('a reader of one open note', () => {
  /** Two notes open, each with a computed that counts how often it is evaluated. */
  const createReaders = async () => {
    const { core, files } = createNoteFiles()
    files.set('A.md', 'a')
    files.set('B.md', 'b')
    const notes = openNotes(core)
    notes.open('A.md')
    notes.open('B.md')
    await settle()

    const runs = { A: 0, B: 0, ids: 0 }
    const noteA = computed(() => (runs.A++, notes.getOpenNote('A.md')))
    const noteB = computed(() => (runs.B++, notes.getOpenNote('B.md')))
    const ids = computed(() => (runs.ids++, notes.getOpenIds()))
    const read = () => [noteA.value, noteB.value, ids.value] as const
    read()
    return { notes, files, runs, read, noteA, noteB, ids }
  }

  it('is not evaluated again when another note is typed into', async () => {
    const { notes, runs, read, noteA, noteB } = await createReaders()
    const before = { ...runs }

    notes.setBody('A.md', 'a and more')
    read()

    expect(noteA.value.body).toBe('a and more')
    expect(noteB.value.body).toBe('b')
    expect(runs.A).toBe(before.A + 1)
    expect(runs.B).toBe(before.B)
    expect(runs.ids).toBe(before.ids)
  })

  it('is not evaluated again when another note is replaced by its file', async () => {
    const { notes, files, runs, read } = await createReaders()
    const before = { ...runs }

    files.set('A.md', 'changed on disk')
    notes.applyPathChanges(['A.md'])
    await settle()
    read()

    expect(notes.getOpenNote('A.md').body).toBe('changed on disk')
    expect(runs.B).toBe(before.B)
    expect(runs.ids).toBe(before.ids)
  })
})

describe('the ids of the open notes', () => {
  it('are read again when a note is opened or closed, and only then', async () => {
    const { core, files } = createNoteFiles()
    files.set('A.md', 'a')
    files.set('B.md', 'b')
    const notes = openNotes(core)
    const observed: string[][] = []
    const stop = watch(
      () => [...notes.getOpenIds()],
      (ids) => observed.push(ids),
      { flush: 'sync' },
    )

    notes.open('A.md')
    await settle()
    notes.setBody('A.md', 'a2')
    notes.open('B.md')
    await settle()
    notes.setBody('B.md', 'b2')
    expect(observed.at(-1)).toEqual(['A.md', 'B.md'])
    const afterOpen = observed.length

    notes.setBody('A.md', 'a3')
    expect(observed).toHaveLength(afterOpen)

    await notes.close('A.md')
    expect(observed.at(-1)).toEqual(['B.md'])
    stop()
  })

  it('keep the order of opening and the history of a note across typing', async () => {
    const { core, files, wrote } = createNoteFiles()
    files.set('A.md', 'a')
    const notes = openNotes(core)
    notes.open('A.md')
    await settle()

    notes.setBody('A.md', 'a1')
    notes.setBody('A.md', 'a12')
    expect(notes.getOpenNote('A.md')).toMatchObject({ body: 'a12', state: 'unsaved' })
    expect(notes.getOpenIds()).toEqual(['A.md'])

    await waitForSave()
    expect(wrote.at(-1)?.body).toBe('a12')
    expect(notes.getOpenNote('A.md').state).toBe('clean')
  })
})

describe('an id the store does not hold', () => {
  it('is turned by nothing that is sent to it', () => {
    const { core } = createNoteFiles()
    const notes = openNotes(core)

    expect(() => {
      notes.setBody('ghost.md', 'text')
      notes.save('ghost.md')
      notes.keep('ghost.md')
      notes.take('ghost.md')
    }).not.toThrow()
    expect(notes.getOpenIds()).toEqual([])
  })

  it('is closed at once', async () => {
    const { core } = createNoteFiles()
    const notes = openNotes(core)

    expect(await notes.close('ghost.md')).toBe(true)
  })

  it('is a note still loading, standing at no path or file, with nothing to say', () => {
    const { core } = createNoteFiles()
    const notes = openNotes(core)

    expect(notes.getOpenNote('ghost.md')).toEqual({
      path: '',
      body: '',
      state: 'loading',
      error: null,
      isReadOnly: false,
    })
    expect(notes.getRevision('ghost.md')).toBe('')
    expect(notes.getErrorMessage('ghost.md')).toBe('')
  })
})

describe('a note with nothing wrong', () => {
  it('has no error message', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    expect(notes.getErrorMessage('Heat.md')).toBe('')
  })
})

describe('a note replaced by what its file holds', () => {
  it('is announced by the path it remains at', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'entropy grows')
    const onReplaced = vi.fn<(path: string) => void>()
    const notes = openNotes(core, { onReplaced })

    notes.open('tab-1', 'Heat.md')
    await settle()

    expect(onReplaced).toHaveBeenCalledTimes(1)
    expect(onReplaced).toHaveBeenCalledWith('Heat.md')
  })
})

describe('reloading a note that retained something', () => {
  it('shows an empty file as empty', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'first body')
    files.set('Cold.md', '')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()

    notes.reload('Heat.md', 'Cold.md')
    await settle()

    expect(notes.getOpenNote('Heat.md').body).toBe('')
  })

  it('leaves no timer running for the text typed before it', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')
    expect(vi.getTimerCount()).toBe(1)

    notes.reload('Heat.md')

    expect(vi.getTimerCount()).toBe(0)
  })
})

describe('closing a note', () => {
  it('leaves no timer running for the text it wrote', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'one')
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')

    expect(await notes.close('Heat.md')).toBe(true)

    expect(vi.getTimerCount()).toBe(0)
  })

  it('leaves no text behind', async () => {
    const { core } = createNoteFiles({
      read: async () =>
        asValue({
          body: 'What I made of it.',
          at: statFile('What I made of it.'),
        }),
    })
    const notes = openNotes(core)
    notes.open('Entropy.md')
    await settle()

    await notes.close('Entropy.md')

    expect(notes.getOpenNote('Entropy.md').body).toBe('')
  })

  it('is not answered while a write in the air is still being waited on', async () => {
    const base = createNoteFiles()
    base.files.set('Heat.md', 'one')
    let release: () => void = vi.fn()
    const gate = new Promise<void>((done) => {
      release = done
    })
    let calls = 0
    const core: Notes = {
      ...base.core,
      write: async (path, body, seen, isOtherVersionKept) => {
        calls += 1
        if (calls === 1) await gate
        return base.core.write(path, body, seen, isOtherVersionKept)
      },
    }
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')
    const answers: boolean[] = []
    notes
      .close('Heat.md')
      .then((closedResult) => answers.push(closedResult))
      .catch(rethrow)

    notes.setBody('Heat.md', 'one two three')
    await settle()
    expect(answers).toEqual([])

    release()
    await settle()
    expect(answers).toEqual([true])
    expect(base.files.get('Heat.md')).toBe('one two three')
  })

  it('writes the text over a changed file and closes, with the other version in a copy', async () => {
    const base = createNoteFiles()
    base.files.set('Heat.md', 'one')
    const notes = openNotes(base.core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'mine')
    base.files.set('Heat.md', 'theirs')

    expect(await notes.close('Heat.md')).toBe(true)

    expect(base.files.get('Heat.md')).toBe('mine')
    expect(base.copies).toEqual([{ path: 'Heat.md', body: 'theirs' }])
  })

  it('answers that a removed note with unsaved text was kept open, every time', async () => {
    const base = createNoteFiles()
    base.files.set('Heat.md', 'one')
    const notes = openNotes(base.core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'mine')
    base.files.delete('Heat.md')

    expect(await notes.close('Heat.md')).toBe(false)
    expect(await notes.close('Heat.md')).toBe(false)
    expect(notes.has('Heat.md')).toBe(true)
  })
})

describe('a note that could not be written, closed, and opened again', () => {
  /** A core whose writes fail while `down.on` is set and succeed when it is cleared. */
  const createFlakyCore = () => {
    const base = createNoteFiles()
    base.files.set('Heat.md', 'one')
    const down = { on: true }
    const core: Notes = {
      ...base.core,
      write: async (path, body, seen, isOtherVersionKept) => {
        if (down.on) throw new Error('no transport')
        return base.core.write(path, body, seen, isOtherVersionKept)
      },
    }
    return { core, down }
  }

  it('is retained again, and is not closed by the writes of the note it was', async () => {
    const { core, down } = createFlakyCore()
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')
    expect(await notes.close('Heat.md')).toBe(false)
    expect(await notes.close('Heat.md')).toBe(true)

    down.on = false
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'three')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('clean')
    expect(notes.has('Heat.md')).toBe(true)

    down.on = true
    notes.setBody('Heat.md', 'four')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')
    expect(await notes.close('Heat.md')).toBe(false)
  })

  it('is retained again once it is reloaded and fails again', async () => {
    const { core } = createFlakyCore()
    const notes = openNotes(core)
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')
    expect(await notes.close('Heat.md')).toBe(false)

    notes.reload('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'three')
    await waitForSave()
    expect(notes.getOpenNote('Heat.md').state).toBe('stuck')

    expect(await notes.close('Heat.md')).toBe(false)
  })
})

describe('the open note of an id the store does not hold', () => {
  it('has no path, so the id of a tab is never taken for one', () => {
    const notes = openNotes({
      read: async () => ({ ok: false, error: 'notFound' }),
      write: async () => ({ ok: false, error: 'notFound' }),
    })

    expect(notes.getOpenNote('note:dd.md').path).toBe('')
  })
})

describe('a note closed while its write is in flight', () => {
  const openGatedNotes = (core: Notes) => {
    const reads: string[] = []
    let releaseWrite: () => void = vi.fn()
    const writeGate = new Promise<void>((done) => {
      releaseWrite = done
    })
    const notes = openNotes({
      read: async (path) => (reads.push(path), core.read(path)),
      write: async (path, body, seen, isOtherVersionKept) => {
        await writeGate
        return core.write(path, body, seen, isOtherVersionKept)
      },
    })
    return { notes, reads, releaseWrite: () => releaseWrite() }
  }

  const closeDuringSave = async (notes: ReturnType<typeof openNotes>, release: () => void) => {
    notes.open('Heat.md')
    await settle()
    notes.setBody('Heat.md', 'one two')
    notes.save('Heat.md')
    expect(notes.getOpenNote('Heat.md').state).toBe('saving')
    const closed = notes.close('Heat.md')
    await settle()
    release()
    await closed
    await settle()
  }

  it('removes a note closed while its write is in flight', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'one')
    const { notes, releaseWrite } = openGatedNotes(core)

    await closeDuringSave(notes, releaseWrite)

    expect(files.get('Heat.md')).toBe('one two')
    expect(notes.getOpenIds()).toEqual([])
    expect(notes.has('Heat.md')).toBe(false)
  })

  it('does not read the closed note again on a change in the vault', async () => {
    const { core, files } = createNoteFiles()
    files.set('Heat.md', 'one')
    const { notes, reads, releaseWrite } = openGatedNotes(core)
    await closeDuringSave(notes, releaseWrite)

    files.set('Heat.md', 'somebody else')
    notes.applyPathChanges(['Heat.md'])
    await settle()

    expect(reads).toEqual(['Heat.md'])
  })
})
