import { EditorState } from '@codemirror/state'
import { parser } from '@lezer/markdown'
import { createMockHostServices } from '@numen/plugin-sdk/testing'
import { expect, it } from 'vitest'
import { createEmbed } from './index'

it('leaves image embeds to the image renderer', () => {
  const embed = createEmbed(createMockHostServices())
  const source = '![[Images/lake.png|300]]'
  expect(
    embed.canRender?.({ source, text: source, path: 'Day.md', language: '', isReadOnly: false }),
  ).toBe(false)
})

it.each([
  ['![[Заметка#Раздел|подпись]]', 'Заметка', 'Раздел'],
  ['![[Заметка|подпись #тег]]', 'Заметка', ''],
  ['![[Заметка#Раздел]]', 'Заметка', 'Раздел'],
  ['![[Заметка]]', 'Заметка', ''],
])('resolves the note and section in %s', (source, name, section) => {
  const state = EditorState.create({ doc: source })
  const node = parser.parse(source).topNode.firstChild?.firstChild
  if (!node) throw new Error('Missing embed node')
  const embed = createEmbed(createMockHostServices())
  expect(embed.create(state, node)).toMatchObject({ reference: { name, section } })
  expect(state.doc.toString()).toBe(source)
})
