import { describe, expect, it } from 'vitest'
import { isUnsavedTab, openTab, getState, transitionTab, type Effect, type Tab } from './tab'

const tab = (overrides: Partial<Tab> = {}): Tab => ({
  path: 'Note.md',
  savedText: 'one',
  revision: 'a1',
  editorText: 'one',
  pendingWrite: null,
  hasPendingWrite: false,
  isDeleted: false,
  isStale: false,
  since: null,
  reading: 1,
  error: null,
  ...overrides,
})

const kinds = (effects: readonly Effect[]) => effects.map((effect) => effect.kind)

const createStaleTab = (overrides: Partial<Tab> = {}): Tab =>
  transitionTab(tab({ editorText: 'mine', pendingWrite: 'mine', since: 10, ...overrides }), {
    kind: 'written',
    answer: { kind: 'changed' },
  }).tab

describe('a close is requested for', () => {
  it('writes what is unsaved and holds the tab', () => {
    const next = transitionTab(tab({ editorText: 'two', since: 10 }), { kind: 'close' })

    expect(kinds(next.effects)).toEqual(['write', 'keepOpen'])
    expect(next.effects[0]).toEqual({
      kind: 'write',
      path: 'Note.md',
      body: 'two',
      baseline: { prose: 'one', stat: 'a1' },
    })
    expect(getState(next.tab)).toBe('saving')
  })

  it('holds a tab with a write in the air, and keeps what was typed since pending', () => {
    const next = transitionTab(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'close',
    })

    expect(next.effects).toEqual([{ kind: 'keepOpen' }])
    expect(next.tab.hasPendingWrite).toBe(true)
  })

  it('closes a tab with nothing unsaved', () => {
    const next = transitionTab(tab(), { kind: 'close' })

    expect(next.effects).toEqual([{ kind: 'close' }])
  })

  it('closes a tab that has not read its note, which has nothing pending', () => {
    const next = transitionTab(tab({ savedText: null, editorText: '' }), { kind: 'close' })

    expect(next.effects).toEqual([{ kind: 'close' }])
  })

  it('holds a stale tab, writing nothing and leaving the question standing', () => {
    const next = transitionTab(createStaleTab(), { kind: 'close' })

    expect(kinds(next.effects)).toEqual(['keepOpen'])
    expect(getState(next.tab)).toBe('stale')
    expect(next.tab.editorText).toBe('mine')
  })

  it('says why a stuck tab cannot be written before it is closed', () => {
    const next = transitionTab(tab({ editorText: 'two', error: 'unreadable', since: 10 }), {
      kind: 'close',
    })

    expect(next.effects).toEqual([{ kind: 'reportError', error: 'unreadable' }, { kind: 'close' }])
  })
})

describe('a flush is requested for a stuck tab', () => {
  const stuck = (error: Tab['error']) => tab({ editorText: 'two', error, since: 10 })

  it.each(['tooLarge', 'bodyUnwritable', 'unreachable'] as const)(
    'writes again where the error is %s',
    (error) => {
      const next = transitionTab(stuck(error), { kind: 'flush' })

      expect(kinds(next.effects)).toEqual(['cancelTimer', 'write'])
      expect(getState(next.tab)).toBe('saving')
    },
  )

  it('writes nothing where the error is a condition of the file', () => {
    const next = transitionTab(stuck('notText'), { kind: 'flush' })

    expect(kinds(next.effects)).toEqual(['cancelTimer'])
    expect(getState(next.tab)).toBe('stuck')
  })

  it("gives up the unwritten text when the person takes the file's", () => {
    const next = transitionTab(stuck('tooLarge'), { kind: 'takeFile' })

    expect(next.effects).toEqual([{ kind: 'cancelTimer' }, { kind: 'replace', body: 'one' }])
    expect(getState(next.tab)).toBe('clean')
  })
})

describe('a note that moved', () => {
  it('is followed to where it went', () => {
    const next = transitionTab(tab(), {
      kind: 'changed',
      paths: ['Note.md', 'Renamed.md'],
      renamed: [{ from: 'Note.md', to: 'Renamed.md' }],
    })
    expect(next.tab.path).toBe('Renamed.md')
    expect(next.effects).toEqual([{ kind: 'read', path: 'Renamed.md', generation: 2 }])
  })

  it('follows a rename for a tab with unsaved text and keeps the text', () => {
    const next = transitionTab(tab({ editorText: 'mine', since: 10 }), {
      kind: 'changed',
      paths: [],
      renamed: [{ from: 'Note.md', to: 'Renamed.md' }],
    })
    expect(next.tab.path).toBe('Renamed.md')
    // The typed text is the user's, and a move does not justify overwriting it.
    expect(next.tab.editorText).toBe('mine')
    expect(kinds(next.effects)).toEqual([])
  })

  it('leaves a tab that is not the one that moved where it is', () => {
    const next = transitionTab(tab(), {
      kind: 'changed',
      paths: ['Other.md'],
      renamed: [{ from: 'Other.md', to: 'Elsewhere.md' }],
    })
    expect(next.tab.path).toBe('Note.md')
    expect(kinds(next.effects)).toEqual([])
  })
})

describe('a note that is no longer there', () => {
  const applyMissingRead = (overrides: Partial<Tab> = {}) =>
    transitionTab(tab({ reading: 2, ...overrides }), {
      kind: 'read',
      generation: 2,
      answer: { kind: 'missing' },
    }).tab

  it('leaves what the person has on the screen', () => {
    expect(applyMissingRead({ editorText: 'mine', since: 10 }).editorText).toBe('mine')
  })

  it('is a state of its own, so the tab can say so', () => {
    expect(getState(applyMissingRead())).toBe('gone')
  })

  it('stops the unasked save, so nothing is written back without being requested', () => {
    const next = transitionTab(applyMissingRead({ editorText: 'mine', since: 10 }), {
      kind: 'timerFired',
    })
    expect(kinds(next.effects)).toEqual([])
  })

  it('is not written by typing either', () => {
    const editedTab = transitionTab(applyMissingRead(), { kind: 'edited', body: 'more', at: 20 })
    expect(getState(editedTab.tab)).toBe('gone')
    expect(kinds(transitionTab(editedTab.tab, { kind: 'timerFired' }).effects)).toEqual([])
  })

  it('counts as unsaved once the person has edited it, and not before', () => {
    expect(isUnsavedTab(applyMissingRead())).toBe(false)
    expect(isUnsavedTab(applyMissingRead({ editorText: 'mine' }))).toBe(true)
  })

  it('is not closed while it holds edits, since the file is no longer there to hold them', () => {
    const next = transitionTab(applyMissingRead({ editorText: 'mine' }), { kind: 'close' })
    expect(kinds(next.effects)).toEqual(['keepOpen'])
  })

  it('is closed when it holds no edits', () => {
    const next = transitionTab(applyMissingRead(), { kind: 'close' })
    expect(kinds(next.effects)).toEqual(['close'])
  })

  it('gives the edits up when the person takes the version the file last had', () => {
    const next = transitionTab(applyMissingRead({ editorText: 'mine', since: 10 }), {
      kind: 'takeFile',
    })
    expect(next.tab.editorText).toBe('one')
    expect(isUnsavedTab(next.tab)).toBe(false)
    expect(next.effects).toEqual([{ kind: 'cancelTimer' }, { kind: 'replace', body: 'one' }])
  })

  it('is made again at the name it had when the person says to keep it', () => {
    const next = transitionTab(applyMissingRead({ editorText: 'mine', since: 10 }), {
      kind: 'keepLocal',
    })
    expect(next.effects).toEqual([{ kind: 'write', path: 'Note.md', body: 'mine', baseline: null }])
  })

  it('is itself again once the note arrives back', () => {
    const back = transitionTab(applyMissingRead(), {
      kind: 'changed',
      paths: ['Note.md'],
      renamed: [],
    })
    const read = transitionTab(back.tab, {
      kind: 'read',
      generation: back.tab.reading,
      answer: { kind: 'body', body: 'theirs', at: 'a2' },
    })
    expect(getState(read.tab)).toBe('clean')
    expect(read.tab.editorText).toBe('theirs')
  })

  it('keeps unsaved text of a deleted note when its file is restored', () => {
    const back = transitionTab(applyMissingRead({ editorText: 'mine', since: 10 }), {
      kind: 'changed',
      paths: ['Note.md'],
      renamed: [],
    })
    const read = transitionTab(back.tab, {
      kind: 'read',
      generation: back.tab.reading,
      answer: { kind: 'body', body: 'theirs', at: 'a2' },
    })
    expect(read.tab.editorText).toBe('mine')
    expect(kinds(read.effects)).toEqual([])
    expect(getState(read.tab)).toBe('stale')
  })

  it('keeps a gone tab gone when an older read finds the file', () => {
    const older = transitionTab(tab(), { kind: 'changed', paths: ['Note.md'], renamed: [] })
    const newer = transitionTab(older.tab, { kind: 'changed', paths: ['Note.md'], renamed: [] })
    const gone = transitionTab(newer.tab, {
      kind: 'read',
      generation: newer.tab.reading,
      answer: { kind: 'missing' },
    })
    const late = transitionTab(gone.tab, {
      kind: 'read',
      generation: older.tab.reading,
      answer: { kind: 'body', body: 'one', at: 'a2' },
    })
    expect(getState(late.tab)).toBe('gone')
  })
})

describe('a tab that has requested for nothing to be written', () => {
  it('asks for nothing when the first read finds no file', () => {
    const next = transitionTab(openTab('Note.md').tab, {
      kind: 'read',
      generation: 1,
      answer: { kind: 'missing' },
    })

    expect(next.effects).toEqual([])
  })
})

describe('a write that failed', () => {
  it('asks for nothing further', () => {
    const next = transitionTab(tab({ editorText: 'two', pendingWrite: 'two', since: 10 }), {
      kind: 'written',
      answer: { kind: 'error', error: 'tooLarge' },
    })

    expect(next.effects).toEqual([])
  })
})

describe('a rename of the file under a tab', () => {
  it('reads the file at its new path, though the change names only the old one', () => {
    const next = transitionTab(tab({ reading: 1 }), {
      kind: 'changed',
      paths: ['Note.md'],
      renamed: [{ from: 'Note.md', to: 'Moved.md' }],
    })

    expect(next.tab.path).toBe('Moved.md')
    expect(next.effects).toEqual([{ kind: 'read', path: 'Moved.md', generation: 2 }])
  })
})
