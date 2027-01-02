import { insertNewlineContinueMarkup, markdown } from '@codemirror/lang-markdown'
import { EditorState } from '@codemirror/state'
import { editorLivePreview } from '@numen/plugin-sdk'
import { describe, expect, it } from 'vitest'
import { calloutState } from './callouts'

function openNote(text: string) {
  return EditorState.create({ doc: text, extensions: [markdown(), calloutState] })
}

function pressEnter(text: string, at: number) {
  let state = openNote(text).update({ selection: { anchor: at } }).state
  const handled = insertNewlineContinueMarkup({
    state,
    dispatch: (transaction) => {
      state = transaction.state
    },
  })
  expect(handled).toBe(true)
  return state
}

describe('callouts in a note', () => {
  it('hides the body of a closed callout and keeps its text', () => {
    const text = '> [!note]- Title\n> Body'
    const state = openNote(text)
    expect(state.field(calloutState).hidden.size).toBe(1)
    expect(state.field(calloutState).hidden.iter().from).toBe(text.indexOf('> Body'))
    expect(state.doc.toString()).toBe(text)
  })

  it('keeps the title visible while editing the open body', () => {
    const state = openNote('> [!note]+ Title\n> Body')
    const next = state.update({ selection: { anchor: state.doc.length } }).state
    expect(next.field(calloutState).hidden.size).toBe(0)
    expect(next.field(calloutState).marks.size).toBe(2)
  })

  it('moves Enter at the end of a folded title past its body', () => {
    const text = '> [!note]- Title\n> Body\n\nNext'
    const at = text.indexOf('\n')
    const state = openNote(text).update({ selection: { anchor: at } }).state
    const next = state.update({
      changes: { from: at, insert: '\n> ' },
      selection: { anchor: at + 3 },
      userEvent: 'input',
    }).state
    expect(next.doc.toString()).toBe('> [!note]- Title\n> Body\n\n\nNext')
    expect(next.selection.main.head).toBe(text.indexOf('Body') + 5)
    expect(next.field(calloutState).hidden.size).toBe(1)
  })

  it.each(['Field notes', 'notes', ''])(
    'keeps a nested callout folded when splitting before %s',
    (tail) => {
      const text = '> > [!note]- Field notes\n> > Body\n\nNext'
      const at = text.indexOf('\n') - tail.length
      const next = pressEnter(text, at)
      const expected = text.slice(0, at).trimEnd() + '\n> > Body\n' + tail + '\n\nNext'
      expect(next.doc.toString()).toBe(expected)
      expect(next.selection.main.head).toBe(expected.indexOf('\n> > Body') + '\n> > Body\n'.length)
      expect(next.field(calloutState).hidden.size).toBe(1)
    },
  )

  it.each(['>\n> Outside', '> Outside'])(
    'keeps an outer paragraph visible after a folded quote: %s',
    (outside) => {
      const block = '> > [!note]- Field notes\n> > Body'
      const text = block + '\n' + outside
      expect(openNote(text).field(calloutState).hidden.iter().to).toBe(block.length)
      const next = pressEnter(text, text.indexOf('notes'))
      const expected = '> > [!note]- Field\n> > Body\nnotes\n' + outside
      expect(next.doc.toString()).toBe(expected)
      expect(next.field(calloutState).hidden.iter().to).toBe(expected.indexOf('\nnotes'))
      expect(next.selection.main.head).toBe(expected.indexOf('notes'))
    },
  )

  it('keeps the marker intact when Enter is pressed inside the type', () => {
    const text = '> [!note]- Field notes\n> Body'
    const next = pressEnter(text, text.indexOf('note'))
    expect(next.doc.toString()).toBe('\n' + text)
    expect(next.field(calloutState).hidden.size).toBe(1)
  })

  it.each([
    ['Field notes', ''],
    ['notes', ' Field'],
    ['tes', ' Field no'],
  ])('keeps %s visible after the folded body when Enter splits the title', (tail, title) => {
    const text = '> [!note]- Field notes\n> First\n> Second\n\nNext'
    const next = pressEnter(text, text.indexOf(tail))
    const expected = `> [!note]-${title}\n> First\n> Second\n${tail}\n\nNext`
    expect(next.doc.toString()).toBe(expected)
    expect(next.selection.main.head).toBe(expected.indexOf(tail))
    expect(next.field(calloutState).hidden.iter().to).toBe(expected.indexOf('\n' + tail))
  })

  it('keeps a quoted title suffix visible after a folded body', () => {
    const text = '> [!note]- Compare > baseline\n> Body'
    const at = text.indexOf('> baseline')
    const state = openNote(text).update({ selection: { anchor: at } }).state
    const next = state.update({
      changes: { from: at, insert: '\n> ' },
      selection: { anchor: at + 3 },
      userEvent: 'input',
    }).state
    const expected = '> [!note]- Compare \n> Body\n\n> baseline'
    expect(next.doc.toString()).toBe(expected)
    expect(next.selection.main.head).toBe(expected.indexOf('> baseline'))
    expect(next.field(calloutState).hidden.iter().to).toBe(expected.indexOf('\n\n'))
  })

  it.each(['', '\n'])(
    'keeps text typed after the last folded line outside the body %s',
    (ending) => {
      const text = '> [!note]- Title\n> Body'
      const state = openNote(text + ending)
      const end = state.doc.length
      const next = state.update({ selection: { anchor: end } }).state.update({
        changes: { from: end, insert: 'Next' },
        selection: { anchor: end + 4 },
        userEvent: 'input.type',
      }).state
      expect(next.doc.toString()).toBe(text + '\nNext')
      expect(next.selection.main.head).toBe(next.doc.length)
      expect(next.field(calloutState).hidden.iter().to).toBe(text.length)
    },
  )

  it('shows the type for editing while the body stays folded', () => {
    const text = '> [!note]- Title\n> Body'
    const state = openNote(text)
    const editing = state.update({ selection: { anchor: text.indexOf('note') } }).state
    expect(editing.field(calloutState).hidden.size).toBe(1)
    expect(editing.field(calloutState).marks.size).toBe(2)
    expect(editing.doc.toString()).toBe(text)
  })

  it.each(['\n> Body', '\n\n'])(
    'reveals the folded text before deleting the separator at %s',
    (separator) => {
      const text = '> [!note]- Title\n> Body\n\nNext paragraph'
      const state = openNote(text)
      const from = text.indexOf(separator)
      const next = state.update({ selection: { anchor: from } }).state.update({
        changes: { from, to: from + 1 },
        userEvent: 'delete.forward',
      }).state
      expect(next.doc.toString()).toBe(text)
      expect(next.field(calloutState).hidden.size).toBe(0)
    },
  )

  it('leaves a normal quote alone', () => {
    expect(openNote('> Text').field(calloutState).marks.size).toBe(0)
  })

  it('shows the complete text of a folded quote in source mode', () => {
    const state = EditorState.create({
      doc: '> [!note]- Title\n> Body',
      extensions: [markdown(), calloutState, editorLivePreview.of(false)],
    })
    expect(state.field(calloutState).marks.size).toBe(0)
  })
})
