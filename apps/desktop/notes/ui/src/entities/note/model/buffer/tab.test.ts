/**
 * Tab state-transition tests, run without a browser.
 *
 * Each case guards a failure the user sees as lost work: a caret that jumps
 * mid-sentence, a buffer emptied by a rename, or a response to an earlier state
 * rendered over the latest edit.
 */
import { describe, expect, it } from 'vitest'
import { getWriteDelay } from '@numen/ui'
import { isDirty, openTab, getState, applyTabEvent, type Tab } from './tab'

const tab = (overrides: Partial<Tab> = {}): Tab => ({
  path: 'Note.md',
  savedText: 'one',
  revision: 'a1',
  editorText: 'one',
  pendingWrite: null,
  unansweredText: null,
  hasPendingWrite: false,
  isDeleted: false,
  since: null,
  reading: 1,
  error: null,
  ...overrides,
})

describe('a tab as it opens', () => {
  it('has nothing read yet and asks for the note', () => {
    const next = openTab('Note.md')

    expect(getState(next.tab)).toBe('loading')
    expect(next.tab.hasPendingWrite).toBe(false)
    expect(next.effects).toEqual([{ kind: 'read', path: 'Note.md', generation: 1 }])
  })
})

describe('the states', () => {
  it('are read in order, so a tab that is all of them at once is the first', () => {
    const everything = tab({
      savedText: null,
      editorText: 'typed',
      pendingWrite: 'typed',
      error: 'tooLarge',
    })
    const readable = { ...everything, error: null }

    expect(getState(everything)).toBe('stuck')
    expect(getState(readable)).toBe('loading')
    expect(getState({ ...readable, savedText: 'one', isDeleted: true })).toBe('gone')
    expect(getState({ ...readable, savedText: 'one' })).toBe('saving')
    expect(getState({ ...readable, savedText: 'one', pendingWrite: null })).toBe('unsaved')
    expect(getState(tab())).toBe('clean')
  })
})

describe('a read answers with a body', () => {
  it('fills a loading tab and leaves it clean', () => {
    const next = applyTabEvent(tab({ savedText: null, editorText: '' }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'body', body: 'one', at: 'a1' },
    })

    expect(next.tab.savedText).toBe('one')
    expect(next.tab.revision).toBe('a1')
    expect(next.tab.editorText).toBe('one')
    expect(getState(next.tab)).toBe('clean')
    expect(next.effects).toEqual([{ kind: 'replace', body: 'one' }])
  })

  it('replaces the document when the body differs from what is shown', () => {
    const next = applyTabEvent(tab(), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'body', body: 'two', at: 'a2' },
    })

    expect(next.effects).toEqual([{ kind: 'replace', body: 'two' }])
    expect(next.tab.savedText).toBe('two')
    expect(next.tab.editorText).toBe('two')
  })

  it('replaces nothing when the body is what is already shown', () => {
    // The tab's own save returning. Replacing here collapses the caret
    // in the middle of a sentence.
    const next = applyTabEvent(tab(), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'body', body: 'one', at: 'a1' },
    })

    expect(next.effects).toEqual([])
    expect(next.tab).toEqual(tab())
  })

  it('is discarded while something is unsaved', () => {
    const unsaved = tab({ editorText: 'mine', since: 10 })
    const next = applyTabEvent(unsaved, {
      kind: 'read',
      generation: 1,
      answer: { kind: 'body', body: 'theirs', at: 'a2' },
    })

    expect(next.tab).toEqual(unsaved)
    expect(next.effects).toEqual([])
  })

  it('discards response when superseded by newer read request', () => {
    const initialTab = tab({ reading: 3 })
    const next = applyTabEvent(initialTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'body', body: 'stale', at: 'a2' },
    })

    expect(next.tab).toEqual(initialTab)
    expect(next.effects).toEqual([])
  })
})

describe('a read answers missing', () => {
  it('empties a loading tab, and the next write creates the file', () => {
    const next = applyTabEvent(tab({ savedText: null, editorText: '' }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'missing' },
    })

    expect(next.tab.savedText).toBe('')
    expect(next.tab.editorText).toBe('')
    expect(getState(next.tab)).toBe('clean')

    const editedTab = applyTabEvent(next.tab, { kind: 'edited', body: 'again', at: 0 })
    expect(applyTabEvent(editedTab.tab, { kind: 'timerFired' }).effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'again',
        baseline: null,
        unansweredText: null,
      },
    ])
  })

  it('leaves the buffer alone out of a re-read, and says the note is not there', () => {
    // The note was removed or renamed while its tab was open. The tab keeps
    // displaying its buffer and stops writing it.
    const initialTab = tab({ reading: 2 })
    const next = applyTabEvent(initialTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'missing' },
    })

    expect(next.tab.editorText).toBe(initialTab.editorText)
    expect(getState(next.tab)).toBe('gone')
    expect(next.effects).toEqual([])
  })

  it('leaves a tab standing on a live file alone where the read was stale', () => {
    // answers about the name the tab has left, and the file it is on is there.
    const initialTab = tab({ reading: 3 })
    const next = applyTabEvent(initialTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'missing' },
    })

    expect(next).toEqual({ tab: initialTab, effects: [] })
    expect(getState(next.tab)).toBe('clean')
  })
})

describe('a read answers an error', () => {
  it('sticks a loading tab', () => {
    const next = applyTabEvent(tab({ savedText: null, editorText: '' }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'error', error: 'notText' },
    })

    expect(next.tab.error).toBe('notText')
    expect(getState(next.tab)).toBe('stuck')
    expect(next.effects).toEqual([])
  })

  it('leaves a loading tab alone where the read was stale', () => {
    const initialTab = tab({ savedText: null, editorText: '', reading: 2 })
    const next = applyTabEvent(initialTab, {
      kind: 'read',
      generation: 1,
      answer: { kind: 'error', error: 'notText' },
    })

    expect(next).toEqual({ tab: initialTab, effects: [] })
    expect(getState(next.tab)).toBe('loading')
  })

  it('strands nothing: a tab that never read its note is not mended by typing', () => {
    // Clearing the error here would return the tab to loading, where the interval
    // does nothing, and the typed text would never be written.
    const stuck = applyTabEvent(tab({ savedText: null, editorText: '' }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'error', error: 'tooLarge' },
    }).tab

    const editedTab = applyTabEvent(stuck, { kind: 'edited', body: 'anything', at: 10 })

    expect(editedTab.tab.error).toBe('tooLarge')
    expect(getState(editedTab.tab)).toBe('stuck')
    expect(applyTabEvent(editedTab.tab, { kind: 'timerFired' }).effects).toEqual([])
    expect(applyTabEvent(editedTab.tab, { kind: 'close' }).effects).toEqual([
      { kind: 'reportError', error: 'tooLarge' },
      { kind: 'close' },
    ])
  })

  it('is discarded out of a re-read', () => {
    const initialTab = tab({ reading: 2 })
    const next = applyTabEvent(initialTab, {
      kind: 'read',
      generation: 2,
      answer: { kind: 'error', error: 'tooLarge' },
    })

    expect(next.tab).toEqual(initialTab)
    expect(next.effects).toEqual([])
  })
})

describe('the person types', () => {
  it('changes what is shown, marks when it began, and arms the interval', () => {
    const next = applyTabEvent(tab(), { kind: 'edited', body: 'onemore', at: 1000 })

    expect(next.tab.editorText).toBe('onemore')
    expect(next.tab.since).toBe(1000)
    expect(getState(next.tab)).toBe('unsaved')
    expect(next.effects).toEqual([{ kind: 'startTimer', after: getWriteDelay(0, 0) }])
  })

  it('keeps when the first unwritten change was made', () => {
    const next = applyTabEvent(tab({ editorText: 'on', since: 1000 }), {
      kind: 'edited',
      body: 'one',
      at: 1200,
    })

    expect(next.tab.since).toBe(1000)
  })

  it('puts the write off while a write is in the air', () => {
    const next = applyTabEvent(tab({ editorText: 'one!', pendingWrite: 'one', since: 1000 }), {
      kind: 'edited',
      body: 'one!!',
      at: 1100,
    })

    expect(next.tab.editorText).toBe('one!!')
    expect(getState(next.tab)).toBe('saving')
    expect(next.effects).toEqual([{ kind: 'startTimer', after: getWriteDelay(0, 0) }])
  })

  it('mends an error that is about the body', () => {
    const next = applyTabEvent(tab({ editorText: 'huge', error: 'tooLarge', since: 10 }), {
      kind: 'edited',
      body: 'small',
      at: 20,
    })

    expect(next.tab.error).toBeNull()
    expect(getState(next.tab)).toBe('unsaved')
  })

  it('leaves an error that is a condition of the file', () => {
    const next = applyTabEvent(tab({ editorText: 'edit', error: 'unreadable', since: 10 }), {
      kind: 'edited',
      body: 'edited',
      at: 20,
    })

    expect(next.tab.error).toBe('unreadable')
    expect(getState(next.tab)).toBe('stuck')
  })

  it('leaves the editor showing the text a tab that has not read its note holds', () => {
    const loading = tab({ savedText: null, editorText: '' })
    const next = applyTabEvent(loading, { kind: 'edited', body: 'early', at: 10 })
    const replaced = next.effects.find((effect) => effect.kind === 'replace')
    const shown = replaced?.kind === 'replace' ? replaced.body : 'early'

    expect(shown).toBe(next.tab.editorText)
  })
})

describe('the interval fires', () => {
  it('begins a write of what is on screen when something is unsaved', () => {
    const next = applyTabEvent(tab({ editorText: 'two', since: 10 }), { kind: 'timerFired' })

    expect(getState(next.tab)).toBe('saving')
    expect(next.tab.pendingWrite).toBe('two')
    expect(next.effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two',
        baseline: { prose: 'one', stat: 'a1' },
        unansweredText: null,
      },
    ])
  })

  it('has a write pending while one is in the air', () => {
    const next = applyTabEvent(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'timerFired',
    })

    expect(next.tab.hasPendingWrite).toBe(true)
    expect(next.effects).toEqual([])
  })

  it('writes nothing when nothing changed', () => {
    const next = applyTabEvent(tab(), { kind: 'timerFired' })

    expect(next.tab).toEqual(tab())
    expect(next.effects).toEqual([])
  })

  it('writes nothing for a tab that has not read its note', () => {
    const loading = tab({ savedText: null, editorText: '' })
    const next = applyTabEvent(loading, { kind: 'timerFired' })

    expect(next.tab).toEqual(loading)
    expect(next.effects).toEqual([])
  })

  it('writes nothing while the tab is stuck', () => {
    const stuck = tab({ editorText: 'two', error: 'unreadable', since: 10 })
    const next = applyTabEvent(stuck, { kind: 'timerFired' })

    expect(next.tab).toEqual(stuck)
    expect(next.effects).toEqual([])
  })

  it('is armed no later than the bound after the first unwritten change', () => {
    // Typing without a pause: every keystroke puts the write off, and the bound
    // is what makes one happen.
    let currentTab = tab()
    let after = getWriteDelay(0, 0)
    for (let offset = 0; offset <= 5000; offset += 100) {
      const next = applyTabEvent(currentTab, { kind: 'edited', body: `${offset}`, at: offset })
      currentTab = next.tab
      after = next.effects[0]?.kind === 'startTimer' ? next.effects[0].after : after
      expect(offset + after).toBeLessThanOrEqual(5000)
    }

    expect(after).toBe(0)
    expect(getState(applyTabEvent(currentTab, { kind: 'timerFired' }).tab)).toBe('saving')
  })
})

describe('a write answers ok', () => {
  it('takes the body it carried as written, and forgets when the change was made', () => {
    const next = applyTabEvent(tab({ editorText: 'two', pendingWrite: 'two', since: 10 }), {
      kind: 'written',
      answer: { kind: 'ok', at: 'a2' },
    })

    expect(next.tab.savedText).toBe('two')
    expect(next.tab.revision).toBe('a2')
    expect(next.tab.since).toBeNull()
    expect(getState(next.tab)).toBe('clean')
    expect(next.effects).toEqual([])
  })

  it('leaves the tab unsaved when the person typed while it was in the air', () => {
    const next = applyTabEvent(tab({ editorText: 'three', pendingWrite: 'two', since: 10 }), {
      kind: 'written',
      answer: { kind: 'ok', at: 'a2' },
    })

    expect(next.tab.savedText).toBe('two')
    expect(isDirty(next.tab)).toBe(true)
    expect(getState(next.tab)).toBe('unsaved')
  })

  it('begins the pending write', () => {
    const next = applyTabEvent(
      tab({ editorText: 'three', pendingWrite: 'two', hasPendingWrite: true, since: 10 }),
      {
        kind: 'written',
        answer: { kind: 'ok', at: 'a2' },
      },
    )

    expect(getState(next.tab)).toBe('saving')
    expect(next.tab.hasPendingWrite).toBe(false)
    expect(next.effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'three',
        baseline: { prose: 'two', stat: 'a2' },
        unansweredText: null,
      },
    ])
  })
})

describe('the fingerprint the file was read at', () => {
  it('is what the next write presents, taken from the write that answered', () => {
    // Two saves with no read between. The file is what this tab's own write left
    // behind, and the file stat that write answered with is its value.
    const first = applyTabEvent(applyTabEvent(tab(), { kind: 'edited', body: 'two', at: 0 }).tab, {
      kind: 'timerFired',
    })
    expect(first.effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'two',
        baseline: { prose: 'one', stat: 'a1' },
        unansweredText: null,
      },
    ])

    const writtenTab = applyTabEvent(first.tab, {
      kind: 'written',
      answer: { kind: 'ok', at: 'a2' },
    })
    const again = applyTabEvent(writtenTab.tab, { kind: 'edited', body: 'three', at: 100 })
    const second = applyTabEvent(again.tab, { kind: 'timerFired' })

    expect(second.effects).toEqual([
      {
        kind: 'write',
        path: 'Note.md',
        body: 'three',
        baseline: { prose: 'two', stat: 'a2' },
        unansweredText: null,
      },
    ])
  })

  it('is nothing for a file that was not there, and that write compares nothing', () => {
    const made = applyTabEvent(tab({ savedText: null, editorText: '' }), {
      kind: 'read',
      generation: 1,
      answer: { kind: 'missing' },
    })

    expect(made.tab.revision).toBeNull()
  })
})
