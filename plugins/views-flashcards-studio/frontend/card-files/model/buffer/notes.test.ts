import { describe, expect, it, vi } from 'vitest'
import { asFailure, asValue, isUnsavedBuffersError } from '@numen/plugin-sdk'
import { openNotes } from './notes'
import type { NoteResult } from '../../../lib/buffer/noteResult'
import type { Notes } from '../../../lib/buffer/types'

const isSameText: Notes['isSameText'] = (read, sent) => read === sent

describe('openNotes for flashcards studio', () => {
  it('opens note and loads body asynchronously', async () => {
    const notes: Notes = {
      isSameText,
      read: vi.fn(async (_path) => asValue({ body: 'deck content', at: 'v1' })),
      write: vi.fn(async () => asValue({ body: '', at: 'v2' })),
    }
    const store = openNotes(notes)

    store.open('tab-1', 'Animals.md')
    expect(store.getOpenIds()).toStrictEqual(['tab-1'])
    expect(store.getPath('tab-1')).toBe('Animals.md')
    expect(store.getOpenNote('tab-1').state).toBe('loading')

    await vi.waitFor(() => {
      expect(store.getOpenNote('tab-1').state).toBe('clean')
    })

    expect(store.getOpenNote('tab-1').body).toBe('deck content')
    expect(store.getFilePath('tab-1')).toBe('v1')
  })

  it('takes no edit while the file is read, so the read replaces nothing', async () => {
    let answerRead = (): void => undefined
    const notes: Notes = {
      isSameText,
      read: vi.fn(
        () =>
          new Promise<NoteResult>((resolve) => {
            answerRead = () => resolve(asValue({ body: 'deck content', at: 'v1' }))
          }),
      ),
      write: vi.fn(async () => asValue({ body: '', at: 'v2' })),
    }
    const store = openNotes(notes)

    store.open('tab-1', 'Animals.md')
    store.setBody('tab-1', 'typed before the read')
    expect(store.getOpenNote('tab-1')).toMatchObject({ body: '', state: 'loading' })

    answerRead()
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))
    await store.flush()
    expect(store.getOpenNote('tab-1').body).toBe('deck content')
    expect(notes.write).not.toHaveBeenCalled()
  })

  it('takes no edit where the first read failed', async () => {
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asFailure('notADeck')),
      write: vi.fn(async () => asValue({ body: '', at: 'v2' })),
    }
    const store = openNotes(notes)

    store.open('tab-1', 'bad.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('error'))
    store.setBody('tab-1', 'typed after the read failed')
    await store.flush()

    expect(store.getOpenNote('tab-1')).toMatchObject({ body: '', state: 'error', isRead: false })
    expect(notes.write).not.toHaveBeenCalled()
  })

  it('is read once a read answered with the body', async () => {
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asValue({ body: 'deck content', at: 'v1' })),
      write: vi.fn(async () => asValue({ body: '', at: 'v2' })),
    }
    const store = openNotes(notes)

    store.open('tab-1', 'Animals.md')
    expect(store.getOpenNote('tab-1').isRead).toBe(false)
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').isRead).toBe(true))
  })

  it('writes an edit made after a write failed with a retryable error', async () => {
    const write = vi
      .fn<Notes['write']>()
      .mockResolvedValueOnce(asFailure('unreachable'))
      .mockResolvedValue(asValue({ body: '', at: 'v2' }))
    const notes: Notes = {
      read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
      write,
      isSameText,
    }
    const store = openNotes(notes)
    store.open('tab-1', 'Decks.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))

    store.setBody('tab-1', 'first edit')
    await store.flushPending('tab-1')
    expect(store.getOpenNote('tab-1')).toMatchObject({ state: 'error', error: 'unreachable' })

    store.setBody('tab-1', 'second edit')
    expect(store.getOpenNote('tab-1')).toMatchObject({ state: 'unsaved', error: null })
    await store.flushPending('tab-1')

    expect(write).toHaveBeenLastCalledWith('Decks.md', 'second edit', {
      prose: 'initial',
      stat: 'v1',
    })
    expect(store.getOpenNote('tab-1').state).toBe('clean')
  })

  it('keeps a write error that an edit cannot fix, and writes nothing', async () => {
    const write = vi.fn<Notes['write']>().mockResolvedValue(asFailure('notADeck'))
    const notes: Notes = {
      read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
      write,
      isSameText,
    }
    const store = openNotes(notes)
    store.open('tab-1', 'Decks.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))

    store.setBody('tab-1', 'first edit')
    await store.flushPending('tab-1')
    store.setBody('tab-1', 'second edit')
    await store.flushPending('tab-1')

    expect(store.getOpenNote('tab-1')).toMatchObject({ state: 'error', error: 'notANote' })
    expect(write).toHaveBeenCalledTimes(1)
  })

  it('marks error when read fails or throws', async () => {
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asFailure('notADeck')),
      write: vi.fn(async () => asValue({ body: '', at: '' })),
    }
    const store = openNotes(notes)

    store.open('tab-1', 'bad.md')
    await vi.waitFor(() => {
      expect(store.getOpenNote('tab-1').state).toBe('error')
    })
    expect(store.getOpenNote('tab-1').error).toBe('notANote')

    // Thrown error
    const failingNotes: Notes = {
      isSameText,
      read: vi.fn(async () => {
        throw new Error('network down')
      }),
      write: vi.fn(async () => asValue({ body: '', at: '' })),
    }
    const store2 = openNotes(failingNotes)
    store2.open('tab-2', 'down.md')
    await vi.waitFor(() => {
      expect(store2.getOpenNote('tab-2').state).toBe('error')
    })
    expect(store2.getOpenNote('tab-2').error).toBe('unreachable')
  })

  it('transitions to unsaved and writes on flush', async () => {
    const writes: Array<{ path: string; body: string }> = []
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
      write: vi.fn(async (path, body) => {
        writes.push({ path, body })
        return asValue({ body: '', at: 'v2' })
      }),
    }
    const store = openNotes(notes)
    store.open('tab-1', 'Decks.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))

    store.setBody('tab-1', 'updated body')
    expect(store.getOpenNote('tab-1').state).toBe('unsaved')

    await store.flushPending('tab-1')
    expect(store.getOpenNote('tab-1').state).toBe('clean')
    expect(writes).toHaveLength(1)
    expect(writes[0]?.body).toBe('updated body')
  })

  it('rejects the flush while the vault would not take the text, and writes it on the next', async () => {
    let isDown = true
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
      write: vi.fn(async () => (isDown ? asFailure('tooLarge') : asValue({ body: '', at: 'v2' }))),
    }
    const store = openNotes(notes)
    store.open('tab-1', 'Decks.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))
    store.setBody('tab-1', 'updated body')

    await expect(store.flush()).rejects.toThrow('Decks.md')
    expect(store.getOpenNote('tab-1')).toMatchObject({ state: 'error', body: 'updated body' })

    isDown = false
    await store.flush()

    expect(store.getOpenNote('tab-1').state).toBe('clean')
  })

  it('rejects the flush with the notes it could not write, and the ways to settle them', async () => {
    let isDown = true
    const written: string[] = []
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
      write: vi.fn(async (_path: string, body: string) => {
        if (isDown) return asFailure('unreachable')
        written.push(body)
        return asValue({ body: '', at: 'v2' })
      }),
    }
    const store = openNotes(notes)
    store.open('tab-1', 'Decks.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))
    store.setBody('tab-1', 'updated body')

    const error: unknown = await store.flush().catch((caught: unknown) => caught)

    expect(isUnsavedBuffersError(error)).toBe(true)
    const unsaved = isUnsavedBuffersError(error) ? error.unsaved : []
    expect(unsaved.map((one) => one.name)).toEqual(['Decks.md'])

    isDown = false
    await unsaved[0]?.keep()

    expect(written).toEqual(['updated body'])
    expect(store.getOpenNote('tab-1').state).toBe('clean')
  })

  it('handles renames and external modifications in applyPathChanges', async () => {
    const notes: Notes = {
      isSameText,
      read: vi.fn(async () => asValue({ body: 'disk text', at: 'v1' })),
      write: vi.fn(async () => asValue({ body: '', at: 'v2' })),
    }
    const store = openNotes(notes)
    store.open('tab-1', 'Old.md')
    await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))

    // Rename
    store.applyPathChanges([], [{ from: 'Old.md', to: 'New.md' }])
    expect(store.getPath('tab-1')).toBe('New.md')

    store.setBody('tab-1', 'unsaved changes')
    store.applyPathChanges(['New.md'])
    expect(store.getOpenNote('tab-1')).toMatchObject({ state: 'unsaved', body: 'unsaved changes' })
  })

  it('writes the body set once the edits pause, with no flush requested', async () => {
    vi.useFakeTimers()
    try {
      const writes: string[] = []
      const notes: Notes = {
        isSameText,
        read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
        write: vi.fn(async (_path, body) => {
          writes.push(body)
          return asValue({ body: '', at: 'v2' })
        }),
      }
      const store = openNotes(notes, { limits: { debounceMs: 100, maxWaitMs: 1000 } })
      store.open('tab-1', 'Decks.md')
      await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))

      store.setBody('tab-1', 'first edit')
      store.setBody('tab-1', 'second edit')
      expect(writes).toStrictEqual([])
      await vi.advanceTimersByTimeAsync(100)

      expect(writes).toStrictEqual(['second edit'])
      expect(store.getOpenNote('tab-1').state).toBe('clean')
    } finally {
      vi.useRealTimers()
    }
  })

  it('keeps an edit made while a write is in flight unsaved, and writes it next', async () => {
    vi.useFakeTimers()
    try {
      const writes: string[] = []
      let finishWrite = (): void => undefined
      const notes: Notes = {
        isSameText,
        read: vi.fn(async () => asValue({ body: 'initial', at: 'v1' })),
        write: vi.fn(async (_path, body) => {
          writes.push(body)
          if (writes.length === 1) await new Promise<void>((resolve) => (finishWrite = resolve))
          return asValue({ body: '', at: `v${writes.length + 1}` })
        }),
      }
      const store = openNotes(notes, { limits: { debounceMs: 100, maxWaitMs: 1000 } })
      store.open('tab-1', 'Decks.md')
      await vi.waitFor(() => expect(store.getOpenNote('tab-1').state).toBe('clean'))
      store.setBody('tab-1', 'first edit')
      await vi.advanceTimersByTimeAsync(100)
      expect(store.getOpenNote('tab-1').state).toBe('saving')

      store.setBody('tab-1', 'second edit')
      finishWrite()
      await vi.advanceTimersByTimeAsync(0)
      expect(store.getOpenNote('tab-1').state).toBe('unsaved')
      await vi.advanceTimersByTimeAsync(100)

      expect(writes).toStrictEqual(['first edit', 'second edit'])
      expect(store.getOpenNote('tab-1').state).toBe('clean')
    } finally {
      vi.useRealTimers()
    }
  })
})

const createFile = (text: string) => {
  let version = 1
  const file = {
    text: text as string | null,
    isReachable: true,
    failure: null as string | null,
    answer: Promise.resolve(),
    writes: [] as { body: string; seen: string | null }[],
    change: (next: string | null) => {
      version += 1
      file.text = next
    },
  }
  const notes: Notes = {
    isSameText,
    read: async () => {
      if (!file.isReachable) throw new Error('out of reach')
      return file.text === null
        ? asFailure('notFound')
        : asValue({ body: file.text, at: `v${version}` })
    },
    write: async (_path, body, observed) => {
      file.writes.push({ body, seen: observed?.stat ?? null })
      if (file.failure !== null) return asFailure(file.failure)
      if (file.text === null && observed !== null) return asFailure('notFound')
      file.change(body)
      const at = `v${version}`
      await file.answer
      return asValue({ body: '', at })
    },
  }
  return { file, notes }
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0))

const openFile = async (text = 'initial', options?: Parameters<typeof openNotes>[1]) => {
  const { file, notes } = createFile(text)
  const store = openNotes(notes, options)
  store.open('tab-1', 'Decks.md')
  await settle()
  const change = async (next: string | null) => {
    file.change(next)
    store.applyPathChanges(['Decks.md'])
    await settle()
  }
  return { file, notes, store, change, getTab: () => store.getOpenNote('tab-1') }
}

describe('a file that changes elsewhere', () => {
  it('is saved over by the unsaved text, with the version the tab read and no question', async () => {
    const { file, store, change, getTab } = await openFile()
    store.setBody('tab-1', 'my text')

    await change('their text')
    expect(getTab()).toMatchObject({ state: 'unsaved', body: 'my text', error: null })
    await store.flush()

    expect(file.writes).toStrictEqual([{ body: 'my text', seen: 'v1' }])
    expect(getTab()).toMatchObject({ state: 'clean', body: 'my text' })
  })

  it('is shown at once in a tab with nothing unsaved', async () => {
    const onReplaced = vi.fn()
    const { change, getTab } = await openFile('initial', { onReplaced })

    await change('their text')

    expect(getTab()).toMatchObject({ state: 'clean', body: 'their text' })
    expect(onReplaced).toHaveBeenCalledWith('Decks.md')
  })

  it('does not replace a text typed while it is read', async () => {
    const { file, store, getTab } = await openFile()

    file.change('their text')
    store.applyPathChanges(['Decks.md'])
    store.setBody('tab-1', 'my text')
    await settle()

    expect(getTab()).toMatchObject({ state: 'unsaved', body: 'my text' })
    await store.flush()
    expect(file.writes).toStrictEqual([{ body: 'my text', seen: 'v1' }])
  })

  it('is shown as the last of two changes left it', async () => {
    const { file, store, getTab } = await openFile()

    file.change('first')
    store.applyPathChanges(['Decks.md'])
    file.change('second')
    store.applyPathChanges(['Decks.md'])
    await settle()

    expect(getTab()).toMatchObject({ state: 'clean', body: 'second' })
  })

  it('leaves the text unsaved where it changed at every attempt, and is written on the next edit', async () => {
    const { file, store, getTab } = await openFile()
    file.failure = 'changed'
    store.setBody('tab-1', 'my text')
    await store.flushPending('tab-1')

    expect(getTab()).toMatchObject({ state: 'error', error: 'changed', body: 'my text' })
    expect(await store.close('tab-1')).toBe(false)

    file.failure = null
    store.setBody('tab-1', 'my text again')
    await store.flush()
    expect(file.text).toBe('my text again')
  })
})

describe('a file that is removed', () => {
  it('keeps the unsaved text in the tab, and is not created by a save or an edit', async () => {
    const { file, store, change, getTab } = await openFile()
    store.setBody('tab-1', 'my text')
    await change(null)
    await store.flushPending('tab-1')

    expect(getTab()).toMatchObject({ state: 'gone', error: null, body: 'my text' })
    expect(store.isHoldingText('tab-1')).toBe(true)
    expect(await store.close('tab-1')).toBe(false)

    store.setBody('tab-1', 'my text again')
    await store.flushPending('tab-1')
    expect(getTab()).toMatchObject({ state: 'gone', body: 'my text again' })
    expect(file.text).toBeNull()
  })

  it('is created again with the text when the person asks', async () => {
    const { file, store, change, getTab } = await openFile()
    await change(null)
    expect(getTab().state).toBe('gone')
    expect(store.isHoldingText('tab-1')).toBe(false)

    await store.keep('tab-1')

    expect(file.writes).toStrictEqual([{ body: 'initial', seen: null }])
    expect(file.text).toBe('initial')
    expect(getTab().state).toBe('clean')

    store.setBody('tab-1', 'my text')
    await store.flush()
    expect(file.writes.at(-1)).toStrictEqual({ body: 'my text', seen: 'v3' })
  })

  it('stops the quit with the unsaved text, which the person gives up', async () => {
    const { file, store, change, getTab } = await openFile()
    store.setBody('tab-1', 'my text')
    await change(null)

    const error: unknown = await store.flush().catch((caught: unknown) => caught)
    const unsaved = isUnsavedBuffersError(error) ? error.unsaved : []
    expect(unsaved.map((one) => one.name)).toStrictEqual(['Decks.md'])
    await unsaved[0]?.take()

    expect(getTab()).toMatchObject({ state: 'gone', body: 'initial' })
    await store.flush()
    expect(file.text).toBeNull()
    expect(await store.close('tab-1')).toBe(true)
  })

  it('is read again when it is back, and unsaved text is written over it', async () => {
    const clean = await openFile()
    await clean.change(null)
    await clean.change('their text')
    expect(clean.getTab()).toMatchObject({ state: 'clean', body: 'their text' })

    const dirty = await openFile()
    dirty.store.setBody('tab-1', 'my text')
    await dirty.change(null)
    await dirty.store.flushPending('tab-1')
    await dirty.change('their text')
    expect(dirty.getTab()).toMatchObject({ state: 'unsaved', body: 'my text' })
    await dirty.store.flush()
    expect(dirty.file.writes.at(-1)).toStrictEqual({ body: 'my text', seen: 'v1' })
    expect(dirty.file.text).toBe('my text')
  })

  it('takes the file version of a text that could not be written', async () => {
    const { file, store, getTab } = await openFile()
    file.failure = 'tooLarge'
    store.setBody('tab-1', 'my text')

    const error: unknown = await store.flush().catch((caught: unknown) => caught)
    await (isUnsavedBuffersError(error) ? error.unsaved[0]?.take() : undefined)

    expect(getTab()).toMatchObject({ state: 'clean', body: 'initial', error: null })
  })
})

describe('a tab closed with edits', () => {
  it.each([
    ['deckTooLarge', 'tooLarge'],
    ['bodyUnwritable', 'bodyUnwritable'],
    ['unreachable', 'unreachable'],
    ['changed', 'changed'],
  ])('stays with its text after a write failed as %s, until it is written', async (code, error) => {
    const { file, store, getTab } = await openFile()
    file.failure = code
    store.setBody('tab-1', 'my text')
    await store.flushPending('tab-1')

    expect(await store.close('tab-1')).toBe(false)
    expect(getTab()).toMatchObject({ state: 'error', error, body: 'my text' })

    file.failure = null
    store.setBody('tab-1', 'my shorter text')
    expect(await store.close('tab-1')).toBe(true)
    expect(file.text).toBe('my shorter text')
    expect(store.getOpenIds()).toStrictEqual([])
  })

  it('stays at every close while the write fails, and closes once a close writes it', async () => {
    const { file, store, getTab } = await openFile()
    file.failure = 'tooLarge'
    store.setBody('tab-1', 'my text')

    expect(await store.close('tab-1')).toBe(false)
    expect(await store.close('tab-1')).toBe(false)
    expect(getTab()).toMatchObject({ state: 'error', body: 'my text', hasUnsavedText: true })
    expect(file.writes).toHaveLength(2)

    file.failure = null
    expect(await store.close('tab-1')).toBe(true)
    expect(file.text).toBe('my text')
  })

  it('closes with the text last saved after the person takes the file of a vault that does not answer', async () => {
    const { file, notes, store, getTab } = await openFile()
    notes.write = () => Promise.reject(new Error('out of reach'))
    file.isReachable = false
    store.setBody('tab-1', 'my text')
    expect(await store.close('tab-1')).toBe(false)

    store.take('tab-1')

    expect(getTab()).toMatchObject({ body: 'initial', hasUnsavedText: false })
    await settle()
    expect(getTab()).toMatchObject({ state: 'error', error: 'unreachable', body: 'initial' })
    expect(await store.close('tab-1')).toBe(true)
  })

  it('keeps an edit made while the file taken is read', async () => {
    const { file, store, getTab } = await openFile()
    file.failure = 'tooLarge'
    store.setBody('tab-1', 'my text')
    await store.flushPending('tab-1')

    store.take('tab-1')
    store.setBody('tab-1', 'my new text')
    await settle()

    expect(getTab()).toMatchObject({ state: 'unsaved', body: 'my new text' })
  })

  it('is dropped with its text where its file was moved to the trash', async () => {
    const { file, store } = await openFile()
    store.setBody('tab-1', 'my text')

    store.discard('tab-1')
    await store.flush()

    expect(file.writes).toStrictEqual([])
    expect(store.getOpenIds()).toStrictEqual([])
  })

  it('writes the pending edits before the tab closes', async () => {
    const { file, store } = await openFile()
    store.setBody('tab-1', 'my text')

    expect(await store.close('tab-1')).toBe(true)

    expect(file.writes).toStrictEqual([{ body: 'my text', seen: 'v1' }])
    expect(store.getOpenIds()).toStrictEqual([])
  })

  it('waits for the running write, and writes the edits made during it', async () => {
    const { file, store } = await openFile()
    let answerWrite = (): void => undefined
    file.answer = new Promise((resolve) => (answerWrite = resolve))
    store.setBody('tab-1', 'first')
    const written = store.flushPending('tab-1')
    const closed = store.close('tab-1')
    await settle()
    expect(store.getOpenIds()).toStrictEqual(['tab-1'])

    store.setBody('tab-1', 'second')
    answerWrite()
    await written

    expect(await closed).toBe(true)
    expect(file.text).toBe('second')
    expect(store.getOpenIds()).toStrictEqual([])
  })

  it('stays after two closes during a write that fails', async () => {
    const { store, notes, getTab } = await openFile()
    let failWrite = (): void => undefined
    notes.write = () =>
      new Promise((_resolve, reject) => {
        failWrite = () => reject(new Error('out of reach'))
      })
    store.setBody('tab-1', 'my text')

    const closes = [store.close('tab-1'), store.close('tab-1')]
    failWrite()

    expect(await Promise.all(closes)).toStrictEqual([false, false])
    expect(getTab()).toMatchObject({ state: 'error', error: 'unreachable', body: 'my text' })
  })

  it('stays after an error that no edit can fix, until the person takes the file', async () => {
    const { file, store, getTab } = await openFile()
    file.failure = 'notADeck'
    store.setBody('tab-1', 'my text')

    expect(await store.close('tab-1')).toBe(false)
    expect(await store.close('tab-1')).toBe(false)
    expect(getTab()).toMatchObject({ state: 'error', body: 'my text' })

    store.take('tab-1')
    expect(await store.close('tab-1')).toBe(true)
  })
})

describe('a tab closed without edits', () => {
  it('closes at once and writes nothing', async () => {
    const { file, store } = await openFile()

    expect(await store.close('tab-1')).toBe(true)

    expect(file.writes).toStrictEqual([])
    expect(store.getOpenIds()).toStrictEqual([])
  })

  it('closes when its file could not be read', async () => {
    const { file, notes } = createFile('initial')
    file.isReachable = false
    const store = openNotes(notes)
    store.open('tab-1', 'Decks.md')
    await settle()
    expect(store.getOpenNote('tab-1').error).toBe('unreachable')

    expect(await store.close('tab-1')).toBe(true)
  })
})

describe('the writes of one tab', () => {
  it('run one after another, each over the version of the one before', async () => {
    const { file, store, getTab } = await openFile()
    let finish = (): void => undefined
    file.answer = new Promise((resolve) => (finish = resolve))
    store.setBody('tab-1', 'first')
    const first = store.flushPending('tab-1')
    store.setBody('tab-1', 'second')
    const second = store.flushPending('tab-1')
    await settle()
    expect(file.writes).toHaveLength(1)

    finish()
    await Promise.all([first, second])

    expect(file.writes).toStrictEqual([
      { body: 'first', seen: 'v1' },
      { body: 'second', seen: 'v2' },
    ])
    expect(getTab().state).toBe('clean')
  })

  it('take the text of a write without an answer for their own', async () => {
    const { file, store, getTab } = await openFile()
    file.answer = Promise.reject(new Error('no answer'))
    store.setBody('tab-1', 'first')
    await store.flushPending('tab-1')
    expect(getTab()).toMatchObject({ state: 'error', error: 'unreachable' })

    file.answer = Promise.resolve()
    store.setBody('tab-1', 'second')
    await store.flush()

    expect(file.writes.at(-1)).toStrictEqual({ body: 'second', seen: 'v2' })
  })

  it('present the version the tab read where a write without an answer did not reach the file', async () => {
    const { file, store } = await openFile()
    file.answer = Promise.reject(new Error('no answer'))
    store.setBody('tab-1', 'first')
    await store.flushPending('tab-1')

    file.answer = Promise.resolve()
    file.change('their text')
    store.setBody('tab-1', 'second')
    await store.flush()

    expect(file.writes.at(-1)).toStrictEqual({ body: 'second', seen: 'v1' })
  })

  it('wait until the vault can be read after a write without an answer', async () => {
    const { file, store, getTab } = await openFile()
    file.answer = Promise.reject(new Error('no answer'))
    store.setBody('tab-1', 'first')
    await store.flushPending('tab-1')

    file.isReachable = false
    store.setBody('tab-1', 'second')
    await store.flushPending('tab-1')

    expect(file.writes).toHaveLength(1)
    expect(getTab()).toMatchObject({ state: 'error', error: 'unreachable', body: 'second' })
  })

  it('go to the new path of a file renamed during a write', async () => {
    const paths: string[] = []
    const store = openNotes({
      isSameText,
      read: async () => asValue({ body: 'initial', at: 'v1' }),
      write: async (path) => {
        paths.push(path)
        if (path === 'New.md') return asValue({ body: '', at: 'v2' })
        store.applyPathChanges([], [{ from: 'Old.md', to: 'New.md' }])
        return asFailure('notFound')
      },
    })
    store.open('tab-1', 'Old.md')
    await settle()
    store.setBody('tab-1', 'my text')

    await store.flushPending('tab-1')

    expect(paths).toStrictEqual(['Old.md', 'New.md'])
    expect(store.getOpenNote('tab-1').state).toBe('clean')
  })
})
