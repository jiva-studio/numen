import { markdown } from '@codemirror/lang-markdown'
import { EditorState } from '@codemirror/state'
import { describe, expect, it } from 'vitest'
import { calloutState } from './callouts'

function openNote(text: string) {
  return EditorState.create({ doc: text, extensions: [markdown(), calloutState] })
}

describe('callouts in a note', () => {
  it('hides the body of a closed callout and keeps its text', () => {
    const text = '> [!note]- Title\n> Body'
    const state = openNote(text)
    expect(state.field(calloutState).hidden.size).toBe(1)
    expect(state.doc.toString()).toBe(text)
  })

  it('keeps the title visible while editing the open body', () => {
    const state = openNote('> [!note]+ Title\n> Body')
    const next = state.update({ selection: { anchor: state.doc.length } }).state
    expect(next.field(calloutState).hidden.size).toBe(0)
    expect(next.field(calloutState).marks.size).toBe(2)
  })

  it('leaves a normal quote alone', () => {
    expect(openNote('> Text').field(calloutState).marks.size).toBe(0)
  })
})
