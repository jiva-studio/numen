import { markdown } from '@codemirror/lang-markdown'
import { EditorState } from '@codemirror/state'
import { describe, expect, it } from 'vitest'
import help from '../../../help/callouts.md?raw'
import { readHeader } from '../lib/header'
import { calloutState } from './callouts'

const examples = [...help.matchAll(/^(`{3,})markdown\n([\s\S]*?)\n\1$/gmu)].map(
  (match) => match[2]!,
)

function readCallouts(text: string) {
  const state = EditorState.create({ doc: text, extensions: [markdown(), calloutState] })
  const { marks, hidden } = state.field(calloutState)
  return { marks: marks.size, folded: hidden.size }
}

describe('the examples of the help of callouts', () => {
  it('draws every example as a callout', () => {
    expect(examples).toHaveLength(4)
    for (const example of examples) expect(readCallouts(example).marks).toBeGreaterThan(0)
  })

  it('folds only the example marked with -', () => {
    expect(examples.map((example) => readCallouts(example).folded)).toEqual([0, 0, 1, 0])
  })

  it('has an icon of its own for each listed type except note', () => {
    const plain = readHeader('[!note]')?.icon
    for (const type of ['info', 'tip', 'warning', 'danger', 'quote', 'todo']) {
      expect(readHeader(`[!${type}]`)?.icon).not.toBe(plain)
    }
    expect(readHeader('[!station_2-a]')?.icon).toBe(plain)
  })

  it.each(['> [!note]Title\n> Body', '> Text [!note]\n> Body', '> [!two words]\n> Body'])(
    'reads %j as an ordinary quote',
    (text) => {
      expect(readCallouts(text).marks).toBe(0)
    },
  )

  it('does not fold a callout with no body', () => {
    expect(readCallouts('> [!note]- Title').folded).toBe(0)
  })
})
