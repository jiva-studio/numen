import { describe, expect, it } from 'vitest'
import { getWriteDelay } from '@numen/ui'
import { createBufferTab as tab, editTab } from '@/testing/bufferTab'
import { isDirty, getState, applyTabEvent, type Effect, type Tab } from './tab'

const kinds = (effects: readonly Effect[]) => effects.map((effect) => effect.kind)

const createUnansweredTab = (): Tab =>
  applyTabEvent(tab({ editorText: 'two', pendingWrite: 'two', since: 10 }), {
    kind: 'written',
    answer: { kind: 'unanswered' },
  }).tab

describe('a write answers that the note is gone', () => {
  const writing = tab({ editorText: 'mine', pendingWrite: 'mine', since: 10 })
  const missing = { kind: 'written', answer: { kind: 'missing', path: 'Note.md' } } as const

  it('keeps the text and writes nothing by itself', () => {
    const next = applyTabEvent(writing, missing)

    expect(getState(next.tab)).toBe('gone')
    expect(next.tab.editorText).toBe('mine')
    expect(next.effects).toEqual([])
    expect(applyTabEvent(next.tab, { kind: 'timerFired' }).effects).toEqual([])
    expect(applyTabEvent(next.tab, { kind: 'save' }).effects).toEqual([])
  })

  it('writes the text at the new path when the note was renamed during the write', () => {
    const renamed = applyTabEvent(writing, {
      kind: 'changed',
      paths: ['Note.md', 'Moved.md'],
      renamed: [{ from: 'Note.md', to: 'Moved.md' }],
    }).tab

    const next = applyTabEvent(renamed, missing)

    expect(getState(next.tab)).toBe('saving')
    expect(next.effects).toEqual([
      {
        kind: 'write',
        path: 'Moved.md',
        body: 'mine',
        baseline: { text: 'one', at: 'a1' },
        unansweredText: null,
      },
    ])
  })

  it('writes the text after a pause when the rename is reported after the answer', () => {
    const gone = applyTabEvent(writing, missing).tab

    const next = applyTabEvent(gone, {
      kind: 'changed',
      paths: ['Note.md', 'Moved.md'],
      renamed: [{ from: 'Note.md', to: 'Moved.md' }],
    })

    expect(next.tab.path).toBe('Moved.md')
    expect(getState(next.tab)).toBe('unsaved')
    expect(next.effects).toEqual([{ kind: 'startTimer', after: getWriteDelay(0, 0) }])
  })

  it('writes what is shown over nothing when the person recreates the note', () => {
    const next = applyTabEvent(applyTabEvent(writing, missing).tab, { kind: 'keepLocal' })

    expect(getState(next.tab)).toBe('gone')
    expect(next.effects).toEqual([
      { kind: 'write', path: 'Note.md', body: 'mine', baseline: null, unansweredText: null },
    ])
    const written = applyTabEvent(next.tab, { kind: 'written', answer: { kind: 'ok', at: 'a3' } })
    expect(getState(written.tab)).toBe('clean')
  })

  it('recreates no note that is there', () => {
    const unsaved = tab({ editorText: 'two', since: 10 })

    expect(applyTabEvent(unsaved, { kind: 'keepLocal' })).toEqual({ tab: unsaved, effects: [] })
  })
})

describe('a write that got no answer', () => {
  it('sticks the tab until the next edit, which writes again after a pause', () => {
    const stuck = createUnansweredTab()
    expect(getState(stuck)).toBe('stuck')
    expect(stuck.error).toBe('unreachable')

    const edited = editTab(stuck, 'two three', 20)
    expect(kinds(edited.effects)).toEqual(['startTimer'])

    expect(applyTabEvent(edited.tab, { kind: 'timerFired' }).effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two three',
        baseline: { text: 'one', at: 'a1' },
        unansweredText: 'two',
      },
    ])
  })

  it('is still unsaved when the person types back the text written before it', () => {
    const back = editTab(createUnansweredTab(), 'one', 20).tab

    expect(isDirty(back)).toBe(true)
    expect(getState(back)).toBe('unsaved')
  })

  it('counts its text as saved when the core wrote it', () => {
    const next = applyTabEvent(createUnansweredTab(), {
      kind: 'checked',
      written: { text: 'two\n', at: 'a2' },
    }).tab

    expect(next).toMatchObject({ savedText: 'two\n', revision: 'a2', unansweredText: null })
  })

  it('keeps the text saved before it when the core did not write it', () => {
    const next = applyTabEvent(createUnansweredTab(), { kind: 'checked', written: null }).tab

    expect(next).toMatchObject({ savedText: 'one', revision: 'a1', unansweredText: null })
  })

  it('leaves no unanswered text when the next write is answered or the person drops the text', () => {
    const stuck = createUnansweredTab()
    const writing = applyTabEvent(stuck, { kind: 'flush' }).tab

    const written = applyTabEvent(writing, { kind: 'written', answer: { kind: 'ok', at: 'a3' } })
    const dropped = applyTabEvent(stuck, { kind: 'takeFile' })

    expect(getState(written.tab)).toBe('clean')
    expect(getState(dropped.tab)).toBe('clean')
    expect(dropped.effects).toEqual([
      { kind: 'cancelTimer' },
      { kind: 'replace', body: 'one' },
      { kind: 'read', path: 'Note.md', generation: 2 },
    ])
  })
})

describe('a tab with nothing unsaved', () => {
  it('has no text to drop', () => {
    const clean = tab()

    expect(applyTabEvent(clean, { kind: 'takeFile' })).toEqual({ tab: clean, effects: [] })
  })
})

describe('a save is requested for', () => {
  it('writes what is unsaved now', () => {
    const next = applyTabEvent(tab({ editorText: 'two', since: 10 }), { kind: 'save' })

    expect(next.effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two',
        baseline: { text: 'one', at: 'a1' },
        unansweredText: null,
      },
    ])
    expect(getState(next.tab)).toBe('saving')
  })

  it('has one pending while a write is in the air', () => {
    const next = applyTabEvent(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'save',
    })

    expect(next.tab.hasPendingWrite).toBe(true)
    expect(next.effects).toEqual([])
  })

  it('writes nothing when nothing changed', () => {
    const clean = tab()

    expect(applyTabEvent(clean, { kind: 'save' })).toEqual({ tab: clean, effects: [] })
  })

  it('writes nothing for a tab that has not read its note', () => {
    const loading = tab({ savedText: null, editorText: '' })

    expect(applyTabEvent(loading, { kind: 'save' })).toEqual({ tab: loading, effects: [] })
  })

  it('writes nothing while the tab is stuck', () => {
    const stuck = tab({ editorText: 'two', error: 'unreadable', since: 10 })

    expect(applyTabEvent(stuck, { kind: 'save' })).toEqual({ tab: stuck, effects: [] })
  })
})

describe('a file about to be renamed or removed', () => {
  it('clears the interval it is waiting on', () => {
    const clean = tab()

    expect(applyTabEvent(clean, { kind: 'flush' })).toEqual({
      tab: clean,
      effects: [{ kind: 'cancelTimer' }],
    })
  })

  it('writes what is unsaved to the path it still remains at', () => {
    const next = applyTabEvent(tab({ editorText: 'two', since: 10 }), { kind: 'flush' })

    expect(next.effects).toEqual([
      { kind: 'cancelTimer' },
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two',
        baseline: { text: 'one', at: 'a1' },
        unansweredText: null,
      },
    ])
    expect(getState(next.tab)).toBe('saving')
  })

  it('has a write pending for what is unsaved behind one already in the air', () => {
    const next = applyTabEvent(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'flush',
    })

    expect(next.tab.hasPendingWrite).toBe(true)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('has nothing pending behind a write that carries everything typed', () => {
    const next = applyTabEvent(tab({ pendingWrite: 'one' }), { kind: 'flush' })

    expect(next.tab.hasPendingWrite).toBe(false)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('writes nothing for a tab whose note is no longer there', () => {
    const missing = applyTabEvent(tab({ reading: 1 }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'missing' },
    }).tab
    const next = applyTabEvent(missing, { kind: 'flush' })

    expect(next.tab).toEqual(missing)
    expect(kinds(next.effects)).toEqual(['cancelTimer'])
  })

  it('leaves the tab where it is, so the note is followed wherever it went', () => {
    const flushed = applyTabEvent(tab(), { kind: 'flush' }).tab
    const next = applyTabEvent(flushed, {
      kind: 'changed',
      paths: [],
      renamed: [{ from: 'Note.md', to: 'Moved.md' }],
    })

    expect(next.tab.path).toBe('Moved.md')
  })
})

describe('a write answers an error', () => {
  it('sticks the tab, drops what was pending, and leaves the buffer editable', () => {
    const next = applyTabEvent(
      tab({ editorText: 'two', pendingWrite: 'two', hasPendingWrite: true, since: 10 }),
      {
        kind: 'written',
        answer: { kind: 'error', error: 'tooLarge' },
      },
    )

    expect(getState(next.tab)).toBe('stuck')
    expect(next.tab.hasPendingWrite).toBe(false)
    expect(next.tab.editorText).toBe('two')

    const editedTab = editTab(next.tab, 'small', 20)
    expect(editedTab.tab.editorText).toBe('small')
  })
})

describe('the vault changes', () => {
  it('reads again when the change names this path and nothing is unsaved', () => {
    const next = applyTabEvent(tab({ reading: 1 }), {
      kind: 'changed',
      paths: ['Other.md', 'Note.md'],
      renamed: [],
    })

    expect(next.tab.reading).toBe(2)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('ignores a read that started before a write and answers after it', () => {
    const reading = applyTabEvent(tab({ reading: 1 }), {
      kind: 'changed',
      paths: ['Note.md'],
      renamed: [],
    }).tab
    const writing = applyTabEvent({ ...reading, editorText: 'two', since: 10 }, { kind: 'save' }).tab
    const written = applyTabEvent(writing, { kind: 'written', answer: { kind: 'ok', at: 'a2' } }).tab

    const next = applyTabEvent(written, {
      kind: 'read',
      generation: reading.reading,
      answer: { kind: 'body', body: 'one', at: 'a1' },
    })

    expect(next.tab.editorText).toBe('two')
    expect(next.effects).toEqual([])
  })

  it('reads again for a reload, which is empty at all', () => {
    const next = applyTabEvent(tab({ reading: 1 }), { kind: 'changed', paths: [], renamed: [] })

    expect(next.tab.reading).toBe(2)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('reads again when a gone tab is changed on disk', () => {
    const deletedTab = tab({ isDeleted: true, reading: 1 })
    const next = applyTabEvent(deletedTab, {
      kind: 'changed',
      paths: ['Note.md'],
      renamed: [],
    })

    expect(next.tab.reading).toBe(2)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 2 }])
  })

  it('does nothing to a tab with something unsaved, reload or not', () => {
    const unsaved = tab({ editorText: 'mine', since: 10 })

    expect(applyTabEvent(unsaved, { kind: 'changed', paths: ['Note.md'], renamed: [] })).toEqual({
      tab: unsaved,
      effects: [],
    })
    expect(applyTabEvent(unsaved, { kind: 'changed', paths: [], renamed: [] })).toEqual({
      tab: unsaved,
      effects: [],
    })
  })

  it('does nothing while loading or stuck', () => {
    const tabs: Tab[] = [
      tab({ savedText: null, editorText: '' }),
      tab({ error: 'unreadable' }),
    ]

    for (const one of tabs) {
      expect(applyTabEvent(one, { kind: 'changed', paths: [], renamed: [] })).toEqual({
        tab: one,
        effects: [],
      })
    }
  })

  describe('while a write is on its way', () => {
    const writing = tab({ editorText: 'two', pendingWrite: 'two', since: 10 })
    const written = { kind: 'written', answer: { kind: 'ok', at: 'a2' } } as const
    const changeFile = (one: Tab) =>
      applyTabEvent(one, { kind: 'changed', paths: ['Note.md'], renamed: [] })

    it('reads the file once when the write is done, however many changes arrived', () => {
      const first = changeFile(writing)
      const second = changeFile(first.tab)
      expect([...first.effects, ...second.effects]).toEqual([])

      const next = applyTabEvent(second.tab, written)

      expect(next.effects).toEqual([
        { kind: 'read', path: 'Note.md', generation: next.tab.reading },
      ])
      expect(next.tab.reading).toBe(writing.reading + 1)
      expect(next.tab.hasPendingRead).toBe(false)
    })

    it('reads nothing when newer text waits, which the next write compares with the file', () => {
      const changed = changeFile(writing).tab

      const next = applyTabEvent({ ...changed, editorText: 'three' }, written)
      const pending = applyTabEvent(
        { ...changed, editorText: 'three', hasPendingWrite: true },
        written,
      )

      expect(next.effects).toEqual([])
      expect(kinds(pending.effects)).toEqual(['write'])
      expect(pending.tab.hasPendingRead).toBe(false)
    })
  })

  it('does nothing when the change names other paths only', () => {
    const clean = tab()
    const next = applyTabEvent(clean, {
      kind: 'changed',
      paths: ['Somewhere/Else.md'],
      renamed: [],
    })

    expect(next.tab).toEqual(clean)
    expect(next.effects).toEqual([])
  })
})
