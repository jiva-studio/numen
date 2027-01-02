import { markdown } from '@codemirror/lang-markdown'
import { EditorState } from '@codemirror/state'
import { describe, expect, it } from 'vitest'
import help from '../../../../help/links.md?raw'
import { getLinkAddressAt } from './address'
import { getWikilinks } from './wikilink'

const examples = [...help.matchAll(/^(`{3,})markdown\n([\s\S]*?)\n\1$/gmu)].flatMap((match) =>
  match[2]!.split('\n'),
)

describe('the examples of the help of links', () => {
  it('reads each example as one link to the named note', () => {
    expect(examples.map((example) => getWikilinks(example).map((link) => link.address))).toEqual([
      ['name://Thermodynamics'],
      ['name://Thermodynamics'],
      ['name://Thermodynamics'],
      ['name://physics/Thermodynamics'],
    ])
  })

  it.each(['[[#Heading]]', '[[]]'])('reads no link in %s', (text) => {
    expect(getWikilinks(text)).toEqual([])
  })

  it('follows no link inside code', () => {
    const text = '`[[Thermodynamics]]`'
    const state = EditorState.create({ doc: text, extensions: [markdown()] })
    expect(getLinkAddressAt(state, 5)).toBeNull()
  })
})
