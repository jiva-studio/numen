import { describe, expect, it } from 'vitest'
import {
  isDirty,
  getState,
  transitionTab,
  DEFAULT_WRITE_LIMITS,
  type Effect,
  type Tab,
} from './tab'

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

describe('a write answers changed', () => {
  it('overtakes the tab and leaves what was shown where it is', () => {
    const next = transitionTab(tab({ editorText: 'mine', pendingWrite: 'mine', since: 10 }), {
      kind: 'written',
      answer: { kind: 'changed' },
    })

    expect(getState(next.tab)).toBe('stale')
    expect(next.tab.pendingWrite).toBeNull()
    expect(next.tab.editorText).toBe('mine')
    expect(next.tab.savedText).toBe('one')
    expect(next.effects).toEqual([])
  })

  it('drops the pending write', () => {
    const next = transitionTab(
      tab({ editorText: 'mine', pendingWrite: 'was', hasPendingWrite: true, since: 10 }),
      { kind: 'written', answer: { kind: 'changed' } },
    )

    expect(next.tab.hasPendingWrite).toBe(false)
    expect(next.effects).toEqual([])
  })

  it('arms nothing while the person types into a stale tab', () => {
    const next = transitionTab(createStaleTab(), {
      kind: 'edited',
      body: 'mine and more',
      at: 2000,
    })

    expect(next.tab.editorText).toBe('mine and more')
    expect(getState(next.tab)).toBe('stale')
    expect(next.effects).toEqual([])
  })

  it('writes nothing when an interval armed before it fires', () => {
    const staleTab = createStaleTab()
    const next = transitionTab(staleTab, { kind: 'timerFired' })

    expect(next.tab).toEqual(staleTab)
    expect(next.effects).toEqual([])
  })

  it('reads nothing when the vault changes under it', () => {
    const staleTab = createStaleTab()

    expect(transitionTab(staleTab, { kind: 'changed', paths: ['Note.md'], renamed: [] })).toEqual({
      tab: staleTab,
      effects: [],
    })
    expect(transitionTab(staleTab, { kind: 'changed', paths: [], renamed: [] })).toEqual({
      tab: staleTab,
      effects: [],
    })
  })

  it('holds a tab that the person types back to what was written', () => {
    const staleTab = createStaleTab()
    const back = transitionTab(staleTab, { kind: 'edited', body: 'one', at: 2000 }).tab

    expect(isDirty(back)).toBe(false)
    expect(getState(back)).toBe('stale')
    expect(transitionTab(back, { kind: 'keepLocal' }).effects).toEqual([
      { kind: 'write', path: 'Note.md', body: 'one', baseline: null },
    ])
  })

  it('discards an answer to a write it is no longer waiting on', () => {
    const staleTab = createStaleTab()
    const next = transitionTab(staleTab, {
      kind: 'written',
      answer: { kind: 'error', error: 'tooLarge' },
    })

    expect(next.tab).toEqual(staleTab)
    expect(getState(next.tab)).toBe('stale')
  })
})

describe('the person keeps theirs', () => {
  it('writes what is shown, comparing nothing', () => {
    const next = transitionTab(createStaleTab(), { kind: 'keepLocal' })

    expect(next.effects).toEqual([{ kind: 'write', path: 'Note.md', body: 'mine', baseline: null }])
    expect(getState(next.tab)).toBe('saving')
    expect(next.tab.isStale).toBe(false)
  })

  it('takes what that write answers with, and the tab is clean', () => {
    const writing = transitionTab(createStaleTab(), { kind: 'keepLocal' }).tab
    const next = transitionTab(writing, { kind: 'written', answer: { kind: 'ok', at: 'a3' } })

    expect(next.tab.savedText).toBe('mine')
    expect(next.tab.revision).toBe('a3')
    expect(getState(next.tab)).toBe('clean')
  })

  it('does nothing to a tab that was not stale', () => {
    const unsaved = tab({ editorText: 'two', since: 10 })

    expect(transitionTab(unsaved, { kind: 'keepLocal' })).toEqual({ tab: unsaved, effects: [] })
  })
})

describe("the person takes the file's", () => {
  it('reads again, and the tab stays stale until that read lands', () => {
    const next = transitionTab(createStaleTab(), { kind: 'takeFile' })

    expect(next.tab.reading).toBe(2)
    expect(getState(next.tab)).toBe('stale')
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('replaces the buffer with what the read answers, unsaved as the tab is', () => {
    const reloadTab = transitionTab(createStaleTab(), { kind: 'takeFile' }).tab
    const next = transitionTab(reloadTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'body', body: 'theirs', at: 'a2' },
    })

    expect(next.effects).toEqual([{ kind: 'replace', body: 'theirs' }])
    expect(next.tab.editorText).toBe('theirs')
    expect(next.tab.savedText).toBe('theirs')
    expect(next.tab.revision).toBe('a2')
    expect(getState(next.tab)).toBe('clean')
  })

  it('leaves the bound to start again with the next change', () => {
    const typing = transitionTab(createStaleTab(), {
      kind: 'edited',
      body: 'mine and more',
      at: 1000,
    }).tab
    const reloadTab = transitionTab(typing, { kind: 'takeFile' }).tab
    const took = transitionTab(reloadTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'body', body: 'theirs', at: 'a2' },
    }).tab

    expect(took.since).toBeNull()
    expect(
      transitionTab(took, { kind: 'edited', body: 'theirs and mine', at: 9000 }).effects,
    ).toEqual([{ kind: 'startTimer', after: DEFAULT_WRITE_LIMITS.quiet }])
  })

  it('stays stale for a read that is out of date', () => {
    const reloadTab = transitionTab(createStaleTab(), { kind: 'takeFile' }).tab
    const next = transitionTab(reloadTab, {
      kind: 'read',
      generation: 1,
      answer: { kind: 'body', body: 'stale', at: 'a0' },
    })

    expect(next.tab).toEqual(reloadTab)
    expect(getState(next.tab)).toBe('stale')
  })

  it('says the note is not there where the file is gone, since there is nothing to take', () => {
    const reloadTab = transitionTab(createStaleTab(), { kind: 'takeFile' }).tab
    const next = transitionTab(reloadTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'missing' },
    })

    expect(next.tab.editorText).toBe(reloadTab.editorText)
    expect(getState(next.tab)).toBe('gone')
  })

  it('does nothing to a tab that was not stale', () => {
    const clean = tab()

    expect(transitionTab(clean, { kind: 'takeFile' })).toEqual({ tab: clean, effects: [] })
  })
})

describe('a save is requested for', () => {
  it('writes what is unsaved now', () => {
    const next = transitionTab(tab({ editorText: 'two', since: 10 }), { kind: 'save' })

    expect(next.effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two',
        baseline: { prose: 'one', stat: 'a1' },
      },
    ])
    expect(getState(next.tab)).toBe('saving')
  })

  it('has one pending while a write is in the air', () => {
    const next = transitionTab(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'save',
    })

    expect(next.tab.hasPendingWrite).toBe(true)
    expect(next.effects).toEqual([])
  })

  it('writes nothing when nothing changed', () => {
    const clean = tab()

    expect(transitionTab(clean, { kind: 'save' })).toEqual({ tab: clean, effects: [] })
  })

  it('writes nothing for a tab that has not read its note', () => {
    const loading = tab({ savedText: null, editorText: '' })

    expect(transitionTab(loading, { kind: 'save' })).toEqual({ tab: loading, effects: [] })
  })

  it('writes nothing while the tab is stuck', () => {
    const stuck = tab({ editorText: 'two', error: 'unreadable', since: 10 })

    expect(transitionTab(stuck, { kind: 'save' })).toEqual({ tab: stuck, effects: [] })
  })

  it('writes nothing for a stale tab, which the person answers', () => {
    const staleTab = createStaleTab()

    expect(transitionTab(staleTab, { kind: 'save' })).toEqual({ tab: staleTab, effects: [] })
  })
})

describe('a file about to be renamed or removed', () => {
  it('clears the interval it is waiting on', () => {
    const clean = tab()

    expect(transitionTab(clean, { kind: 'flush' })).toEqual({
      tab: clean,
      effects: [{ kind: 'cancelTimer' }],
    })
  })

  it('writes what is unsaved to the path it still remains at', () => {
    const next = transitionTab(tab({ editorText: 'two', since: 10 }), { kind: 'flush' })

    expect(next.effects).toEqual([
      { kind: 'cancelTimer' },
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two',
        baseline: { prose: 'one', stat: 'a1' },
      },
    ])
    expect(getState(next.tab)).toBe('saving')
  })

  it('has a write pending for what is unsaved behind one already in the air', () => {
    const next = transitionTab(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'flush',
    })

    expect(next.tab.hasPendingWrite).toBe(true)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('has nothing pending behind a write that carries everything typed', () => {
    const next = transitionTab(tab({ pendingWrite: 'one' }), { kind: 'flush' })

    expect(next.tab.hasPendingWrite).toBe(false)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('writes nothing for a stale tab, whose question is the person to answer', () => {
    const staleTab = createStaleTab()
    const next = transitionTab(staleTab, { kind: 'flush' })

    expect(next.tab).toEqual(staleTab)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('writes nothing for a tab whose note is no longer there', () => {
    const missing = transitionTab(tab({ reading: 1 }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'missing' },
    }).tab
    const next = transitionTab(missing, { kind: 'flush' })

    expect(next.tab).toEqual(missing)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('leaves the tab where it is, so the note is followed wherever it went', () => {
    const flushed = transitionTab(tab(), { kind: 'flush' }).tab
    const next = transitionTab(flushed, {
      kind: 'changed',
      paths: [],
      renamed: [{ from: 'Note.md', to: 'Moved.md' }],
    })

    expect(next.tab.path).toBe('Moved.md')
  })
})

describe('a write answers an error', () => {
  it('sticks the tab, drops what was pending, and leaves the buffer editable', () => {
    const next = transitionTab(
      tab({ editorText: 'two', pendingWrite: 'two', hasPendingWrite: true, since: 10 }),
      {
        kind: 'written',
        answer: { kind: 'error', error: 'tooLarge' },
      },
    )

    expect(getState(next.tab)).toBe('stuck')
    expect(next.tab.hasPendingWrite).toBe(false)
    expect(next.tab.editorText).toBe('two')

    const editedTab = transitionTab(next.tab, { kind: 'edited', body: 'small', at: 20 })
    expect(editedTab.tab.editorText).toBe('small')
  })
})

describe('the vault changes', () => {
  it('reads again when the change names this path and nothing is unsaved', () => {
    const next = transitionTab(tab({ reading: 1 }), {
      kind: 'changed',
      paths: ['Other.md', 'Note.md'],
      renamed: [],
    })

    expect(next.tab.reading).toBe(2)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('reads again for a reload, which is empty at all', () => {
    const next = transitionTab(tab({ reading: 1 }), { kind: 'changed', paths: [], renamed: [] })

    expect(next.tab.reading).toBe(2)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('reads again when a gone tab is changed on disk', () => {
    const deletedTab = tab({ isDeleted: true, reading: 1 })
    const next = transitionTab(deletedTab, {
      kind: 'changed',
      paths: ['Note.md'],
      renamed: [],
    })

    expect(next.tab.reading).toBe(2)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('does nothing to a tab with something unsaved, reload or not', () => {
    const unsaved = tab({ editorText: 'mine', since: 10 })

    expect(transitionTab(unsaved, { kind: 'changed', paths: ['Note.md'], renamed: [] })).toEqual({
      tab: unsaved,
      effects: [],
    })
    expect(transitionTab(unsaved, { kind: 'changed', paths: [], renamed: [] })).toEqual({
      tab: unsaved,
      effects: [],
    })
  })

  it('does nothing while loading, saving or stuck', () => {
    const tabs: Tab[] = [
      tab({ savedText: null, editorText: '' }),
      tab({ editorText: 'two', pendingWrite: 'two', since: 10 }),
      tab({ error: 'unreadable' }),
    ]

    for (const one of tabs) {
      expect(transitionTab(one, { kind: 'changed', paths: [], renamed: [] })).toEqual({
        tab: one,
        effects: [],
      })
    }
  })

  it('does nothing when the change names other paths only', () => {
    const clean = tab()
    const next = transitionTab(clean, {
      kind: 'changed',
      paths: ['Somewhere/Else.md'],
      renamed: [],
    })

    expect(next.tab).toEqual(clean)
    expect(next.effects).toEqual([])
  })
})
