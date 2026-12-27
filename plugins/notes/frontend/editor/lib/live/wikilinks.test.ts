import { describe, expect, it } from 'vitest'
import { EditorSelection, EditorState } from '@codemirror/state'
import { createState } from '../../fixtures/state'
import {
  findDrawnWikilinks,
  getWikilinkMarks,
  isLinkSelected,
  isWithin,
  renderBracketMatch,
} from './wikilinks'

interface DrawnMark {
  readonly from: number
  readonly to: number
  readonly name: string
}

function collectMarks(doc: string, caret: number, isConcealing: boolean): DrawnMark[] {
  const state = createState(doc, caret)
  const marks: DrawnMark[] = []
  getWikilinkMarks(state, 0, doc.length, isConcealing).between(0, doc.length, (from, to, deco) => {
    marks.push({
      from,
      to,
      name: (deco.spec as { class?: string }).class ?? 'hidden',
    })
  })
  return marks.sort((a, b) => a.from - b.from || b.to - a.to)
}

describe('isLinkSelected', () => {
  it('returns false when the caret is strictly before the link', () => {
    const state = createState('See [[Entropy]]', 0)
    const [link] = findDrawnWikilinks(state, 0, state.doc.length)
    expect(link).toBeDefined()
    expect(isLinkSelected(state, link!)).toBe(false)
  })

  it('returns true when any range in a multi-selection touches the link', () => {
    const doc = 'See [[Entropy]]'
    const base = createState(doc, 0)
    const [link] = findDrawnWikilinks(base, 0, doc.length)
    const multi = EditorState.create({
      doc,
      selection: EditorSelection.create([EditorSelection.cursor(0), EditorSelection.cursor(6)]),
      extensions: [EditorState.allowMultipleSelections.of(true)],
    })

    expect(isLinkSelected(multi, link!)).toBe(true)
  })
})

describe('isWithin', () => {
  const links = [{ at: 5, to: 15, address: 'A', shownFrom: 7, shownTo: 13 }]

  it('returns true at exact link bounds and inside them', () => {
    expect(isWithin(links, 5, 15)).toBe(true)
    expect(isWithin(links, 6, 14)).toBe(true)
  })

  it('returns false when either end lies outside the link', () => {
    expect(isWithin(links, 4, 10)).toBe(false)
    expect(isWithin(links, 10, 16)).toBe(false)
    expect(isWithin(links, 0, 3)).toBe(false)
    expect(isWithin(links, 16, 20)).toBe(false)
  })
})

describe('getWikilinkMarks', () => {
  it('returns empty decorations when the document has no wikilinks', () => {
    expect(collectMarks('plain text', 0, true)).toStrictEqual([])
  })

  it('shows marks for alias links when not concealing even with caret away', () => {
    const doc = '[[Entropy|disorder]]\n\nelsewhere'
    expect(collectMarks(doc, doc.length, false)).toStrictEqual([
      { from: 0, to: 20, name: 'cm-wikilink' },
      { from: 0, to: 2, name: 'cm-wikilink-mark' },
      { from: 2, to: 10, name: 'cm-wikilink-mark' },
      { from: 18, to: 20, name: 'cm-wikilink-mark' },
    ])
  })

  it('conceals marks when concealing and caret is away, and reveals them when selected', () => {
    const doc = 'See [[Entropy]]\n\nelsewhere'
    expect(collectMarks(doc, doc.length, true)).toStrictEqual([
      { from: 4, to: 6, name: 'hidden' },
      { from: 6, to: 13, name: 'cm-wikilink' },
      { from: 13, to: 15, name: 'hidden' },
    ])
    expect(collectMarks(doc, 6, true)).toStrictEqual([
      { from: 4, to: 15, name: 'cm-wikilink' },
      { from: 4, to: 6, name: 'cm-wikilink-mark' },
      { from: 13, to: 15, name: 'cm-wikilink-mark' },
    ])
  })

  it.each([0, 11])('shows the marks with the caret at the edge of the link, at %i', (caret) => {
    const doc = '[[Entropy]]\n\nelsewhere'
    expect(collectMarks(doc, caret, true)).toStrictEqual([
      { from: 0, to: 11, name: 'cm-wikilink' },
      { from: 0, to: 2, name: 'cm-wikilink-mark' },
      { from: 9, to: 11, name: 'cm-wikilink-mark' },
    ])
  })

  it('shows only the alias, and hides the brackets and the target before it', () => {
    const doc = '[[Entropy|disorder]]\n\nelsewhere'
    expect(collectMarks(doc, doc.length, true)).toStrictEqual([
      { from: 0, to: 10, name: 'hidden' },
      { from: 10, to: 18, name: 'cm-wikilink' },
      { from: 18, to: 20, name: 'hidden' },
    ])
  })

  it('shows the heading with the target', () => {
    const doc = '[[Entropy#Heat]]\n\nelsewhere'
    expect(collectMarks(doc, doc.length, true)).toStrictEqual([
      { from: 0, to: 2, name: 'hidden' },
      { from: 2, to: 14, name: 'cm-wikilink' },
      { from: 14, to: 16, name: 'hidden' },
    ])
  })

  it('draws two links of one line apart, one at the start and one at the end', () => {
    const doc = '[[A]] and [[B]]\n\nelsewhere'
    const links = collectMarks(doc, doc.length, true).filter((one) => one.name === 'cm-wikilink')
    expect(links).toStrictEqual([
      { from: 2, to: 3, name: 'cm-wikilink' },
      { from: 12, to: 13, name: 'cm-wikilink' },
    ])
  })

  it.each([
    ['an unfinished link', '[[b\n\nelsewhere'],
    ['a link inside code', '`[[A]]`\n\nelsewhere'],
  ])('leaves %s as plain text', (_name, doc) => {
    expect(collectMarks(doc, doc.length, true)).toStrictEqual([])
  })

  it('draws a wikilink with an empty alias', () => {
    const doc = '[[Entropy|]]\n\nelsewhere'
    expect(collectMarks(doc, doc.length, true)).toStrictEqual([
      { from: 0, to: 2, name: 'hidden' },
      { from: 2, to: 9, name: 'cm-wikilink' },
      { from: 9, to: 12, name: 'hidden' },
    ])
  })
})

describe('renderBracketMatch', () => {
  it('highlights ordinary brackets before, after, and immediately adjacent to a wikilink', () => {
    const lineState = createState('[x] [[A]] (y)', 0)

    const before = renderBracketMatch(
      { matched: true, start: { from: 0, to: 1 }, end: { from: 2, to: 3 } },
      lineState,
    )
    expect(
      before.map((r) => [r.from, r.to, (r.value.spec as { class?: string }).class]),
    ).toStrictEqual([
      [0, 1, 'cm-matchingBracket'],
      [2, 3, 'cm-matchingBracket'],
    ])

    const after = renderBracketMatch(
      { matched: true, start: { from: 10, to: 11 }, end: { from: 12, to: 13 } },
      lineState,
    )
    expect(
      after.map((r) => [r.from, r.to, (r.value.spec as { class?: string }).class]),
    ).toStrictEqual([
      [10, 11, 'cm-matchingBracket'],
      [12, 13, 'cm-matchingBracket'],
    ])

    const adjacentState = createState('[[A]][b]', 0)
    const adjacent = renderBracketMatch(
      { matched: true, start: { from: 5, to: 6 }, end: { from: 7, to: 8 } },
      adjacentState,
    )
    expect(
      adjacent.map((r) => [r.from, r.to, (r.value.spec as { class?: string }).class]),
    ).toStrictEqual([
      [5, 6, 'cm-matchingBracket'],
      [7, 8, 'cm-matchingBracket'],
    ])
  })

  it('highlights a single unmatched bracket outside wikilinks with nonmatching class', () => {
    const state = createState('[', 0)
    const marks = renderBracketMatch({ matched: false, start: { from: 0, to: 1 } }, state)
    expect(
      marks.map((r) => [r.from, r.to, (r.value.spec as { class?: string }).class]),
    ).toStrictEqual([[0, 1, 'cm-nonmatchingBracket']])
  })

  it('suppresses highlight for a single bracket at link start, second link on line, or mixed pair', () => {
    const singleState = createState('[[Entropy]]', 0)
    expect(
      renderBracketMatch({ matched: false, start: { from: 0, to: 1 } }, singleState),
    ).toStrictEqual([])

    const twoLinksState = createState('[[A]] and [[B]]', 0)
    expect(
      renderBracketMatch({ matched: false, start: { from: 10, to: 11 } }, twoLinksState),
    ).toStrictEqual([])

    const mixedState = createState('[ [[A]]', 0)
    expect(
      renderBracketMatch(
        { matched: true, start: { from: 0, to: 1 }, end: { from: 2, to: 3 } },
        mixedState,
      ),
    ).toStrictEqual([])
  })
})
