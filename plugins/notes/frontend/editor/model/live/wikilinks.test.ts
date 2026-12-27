import { describe, expect, it } from 'vitest'
import { getMarks } from './marks'
import { createState } from '../../fixtures/state'

interface Drawn {
  readonly from: number
  readonly to: number
  readonly name: string
}

const getDrawnWikilinks = (doc: string, caret: number): Drawn[] => {
  const state = createState(doc, caret)
  const found: Drawn[] = []
  getMarks(state, 0, doc.length).between(0, doc.length, (from, to, deco) => {
    found.push({ from, to, name: (deco.spec as { class?: string }).class ?? 'hidden' })
  })
  return found.sort((a, b) => a.from - b.from || b.to - a.to)
}

const ELSEWHERE = '\n\nelsewhere'

describe('a wikilink with the caret away from it', () => {
  it('hides both brackets and links only the target', () => {
    const doc = `See [[Entropy]].${ELSEWHERE}`
    expect(getDrawnWikilinks(doc, doc.length)).toStrictEqual([
      { from: 4, to: 6, name: 'hidden' },
      { from: 6, to: 13, name: 'cm-wikilink' },
      { from: 13, to: 15, name: 'hidden' },
    ])
  })

  it('draws nothing of the single brackets the markdown parser reads inside the link', () => {
    const doc = `[[Entropy]]${ELSEWHERE}`
    expect(getDrawnWikilinks(doc, doc.length).some((one) => one.name === 'cm-link')).toBe(false)
  })
})
