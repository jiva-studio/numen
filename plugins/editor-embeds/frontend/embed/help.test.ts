import { EditorState } from '@codemirror/state'
import { parser } from '@lezer/markdown'
import { createMockHostServices } from '@numen/plugin-sdk/testing'
import { describe, expect, it } from 'vitest'
import help from '../../help/embedded-notes.md?raw'
import { createEmbed } from './index'
import { readSection } from './lib/section'

const examples = [...help.matchAll(/^(`{3,})markdown\n([\s\S]*?)\n\1$/gmu)].map(
  (match) => match[2]!,
)

const log = '# Survey log\n\n## Conditions\n\nCalm.\n\n### Wind\n\nNone.\n\n## Depths\n\n4 m.\n'

function readTarget(source: string) {
  const state = EditorState.create({ doc: source })
  const node = parser.parse(source).topNode.firstChild!.firstChild!
  const embed = createEmbed(createMockHostServices())
  const input = { source, text: source, path: 'Day.md', language: '', isReadOnly: false }
  expect(embed.canRender?.(input)).toBe(true)
  return embed.create(state, node)
}

describe('the examples of the help of embedded notes', () => {
  it('reads the note and the section of each example', () => {
    expect(examples).toHaveLength(2)
    expect(readTarget(examples[0]!)).toMatchObject({
      reference: { name: 'Survey log', section: '' },
    })
    expect(readTarget(examples[1]!)).toMatchObject({
      reference: { name: 'Survey log', section: 'Conditions' },
    })
  })

  it('takes the text up to the next heading of the same level, ignoring case', () => {
    expect(readSection(log, 'conditions')?.body).toBe('\nCalm.\n\n### Wind\n\nNone.\n\n')
  })

  it.each(['Conditions#Wind', '^abc', 'Cond'])('finds no section %s', (title) => {
    expect(readSection(log, title)).toBeUndefined()
  })

  it('finds no heading inside a quote or a list', () => {
    expect(readSection('> ## Quoted\n\n- ## Listed\n', 'Quoted')).toBeUndefined()
    expect(readSection('> ## Quoted\n\n- ## Listed\n', 'Listed')).toBeUndefined()
  })

  it('leaves a target with an image extension to images', () => {
    const source = '![[pier.png]]'
    const input = { source, text: source, path: 'Day.md', language: '', isReadOnly: false }
    expect(createEmbed(createMockHostServices()).canRender?.(input)).toBe(false)
  })
})
