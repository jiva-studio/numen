import { describe, expect, it } from 'vitest'
import { EditorSelection, EditorState, Transaction } from '@codemirror/state'
import { replace } from './replace'

const DOC = 'one\ntwo\nthree\nfour'

/** A user can place a caret in several places at once. */
const SEVERAL = EditorState.allowMultipleSelections.of(true)

const replaceIn = (doc: string, selection: EditorSelection, newText: string) => {
  const state = EditorState.create({ doc, selection, extensions: [SEVERAL] })
  const updatedState = state.update(replace(state, newText)).state
  const place = (pos: number) => {
    const line = updatedState.doc.lineAt(pos)
    return [line.number, pos - line.from]
  }
  return {
    text: updatedState.doc.toString(),
    ranges: updatedState.selection.ranges.map((range) => [place(range.anchor), place(range.head)]),
    main: updatedState.selection.mainIndex,
  }
}

const caret = (doc: string, line: number, column: number) =>
  EditorSelection.single(EditorState.create({ doc }).doc.line(line).from + column)

const applyChange = (doc: string, newText: string) => {
  const state = EditorState.create({ doc })
  const found: [number, number, string][] = []
  state.update(replace(state, newText)).changes.iterChanges((from, to, _at, _to, insert) => {
    found.push([from, to, insert.toString()])
  })
  return found
}

describe('a document put in over another', () => {
  it('is the text it was given', () => {
    expect(replaceIn(DOC, caret(DOC, 1, 0), 'replacement\ntext').text).toBe('replacement\ntext')
  })

  it('is no step to undo', () => {
    const state = EditorState.create({ doc: DOC })
    expect(state.update(replace(state, 'replacement')).annotation(Transaction.addToHistory)).toBe(
      false,
    )
  })

  it('changes what differs and no more than that', () => {
    expect(applyChange(DOC, 'one\ntwo again\nthree\nfour')).toEqual([[7, 7, ' again']])
  })

  it('changes the lines that were added at the end', () => {
    expect(applyChange(DOC, `${DOC}\nfive`)).toEqual([[18, 18, '\nfive']])
  })

  it('changes what was taken from the middle', () => {
    expect(applyChange(DOC, 'one\nfour')).toEqual([[4, 14, '']])
  })

  it('changes everything when the text shares no line with it', () => {
    expect(applyChange(DOC, 'a\nb')).toEqual([[0, 18, 'a\nb']])
  })

  it('holds text that is nothing but one line', () => {
    expect(applyChange('one', 'two')).toEqual([[0, 3, 'two']])
    expect(applyChange('', 'one')).toEqual([[0, 0, 'one']])
    expect(applyChange('one', '')).toEqual([[0, 3, '']])
  })
})

describe('the caret', () => {
  it('arrives back at its line and column', () => {
    const nextDoc = 'one is longer now\ntwo\nthree\nfour'
    expect(replaceIn(DOC, caret(DOC, 3, 4), nextDoc).ranges).toEqual([
      [
        [3, 4],
        [3, 4],
      ],
    ])
  })

  it('stops at the end of a line that is now shorter', () => {
    expect(replaceIn(DOC, caret(DOC, 3, 5), 'one\ntwo\nthr\nfour').ranges).toEqual([
      [
        [3, 3],
        [3, 3],
      ],
    ])
  })

  it('stops at the end of the text when the text lost the line it was on', () => {
    expect(replaceIn(DOC, caret(DOC, 4, 2), 'one\ntwo').ranges).toEqual([
      [
        [2, 3],
        [2, 3],
      ],
    ])
  })

  it('goes with its line when a line is added above it', () => {
    expect(replaceIn(DOC, caret(DOC, 3, 4), 'zero\none\ntwo\nthree\nfour').ranges).toEqual([
      [
        [4, 4],
        [4, 4],
      ],
    ])
  })

  it('stays at the start of the text it was at the start of', () => {
    expect(replaceIn(DOC, caret(DOC, 1, 0), 'a whole other note').ranges).toEqual([
      [
        [1, 0],
        [1, 0],
      ],
    ])
  })
})

describe('a selection', () => {
  it('keeps both of its ends, each on its own line', () => {
    const doc = DOC
    const state = EditorState.create({ doc })
    const anchor = state.doc.line(2).from + 1
    const head = state.doc.line(4).from + 3
    const nextDoc = 'one\ntwo is longer now\nthree\nfour'

    expect(replaceIn(doc, EditorSelection.single(anchor, head), nextDoc).ranges).toEqual([
      [
        [2, 1],
        [4, 3],
      ],
    ])
  })

  it('keeps every range, and which of them is the main one', () => {
    const state = EditorState.create({ doc: DOC })
    const getOffset = (line: number, column: number) => state.doc.line(line).from + column
    const selection = EditorSelection.create(
      [
        EditorSelection.range(getOffset(1, 1), getOffset(1, 2)),
        EditorSelection.range(getOffset(3, 1), getOffset(3, 3)),
        EditorSelection.range(getOffset(4, 0), getOffset(4, 2)),
      ],
      1,
    )

    const replacedDoc = replaceIn(DOC, selection, 'one and more\ntwo\nthree and more\nfour')
    expect(replacedDoc.ranges).toEqual([
      [
        [1, 1],
        [1, 2],
      ],
      [
        [3, 1],
        [3, 3],
      ],
      [
        [4, 0],
        [4, 2],
      ],
    ])
    expect(replacedDoc.main).toBe(1)
  })

  it('holds ranges that fell together to one place', () => {
    const state = EditorState.create({ doc: DOC })
    const getOffset = (line: number, column: number) => state.doc.line(line).from + column
    const selection = EditorSelection.create(
      [EditorSelection.cursor(getOffset(3, 4)), EditorSelection.cursor(getOffset(3, 5))],
      0,
    )

    expect(replaceIn(DOC, selection, 'one\ntwo\nthr\nfour').ranges).toEqual([
      [
        [3, 3],
        [3, 3],
      ],
    ])
  })
})

/**
 * A note's body always ends with a line break, so a replacement whose shared
 * lines reach the first line is the ordinary case and not a corner.
 */
describe('a document whose shared lines reach the first', () => {
  const shapes: [string, string][] = [
    ['', '# Title\n'],
    ['a\nb\n', 'x\na\nb\n'],
    ['draft\nHello\n', 'Hello\n'],
    ['gone\n', ''],
    ['one\ntwo\n', 'one\ntwo\nthree\n'],
    ['x\n', 'x\n'],
    ['a', 'b'],
  ]

  for (const [was, now] of shapes) {
    it(`is ${JSON.stringify(now)} after ${JSON.stringify(was)}`, () => {
      const state = EditorState.create({ doc: was })
      expect(state.update(replace(state, now)).state.doc.toString()).toBe(now)
    })
  }
})

describe('a pair of halves standing for one character', () => {
  it('is not cut where only its trailing half is shared at the end', () => {
    expect(applyChange('a\u{1F600}b', 'a\u{1FA00}b')).toEqual([[1, 3, '\u{1FA00}']])
  })

  it('is not cut where only its leading half is shared at the start', () => {
    expect(applyChange('a\u{1F600}b', 'a\u{1F601}b')).toEqual([[1, 3, '\u{1F601}']])
  })

  it('is cut after its leading half where that half remains alone', () => {
    expect(applyChange('a\uD800b', 'a\uD800c')).toEqual([[1, 3, '\uD800c']])
  })

  it('is cut before its trailing half where that half remains alone', () => {
    expect(applyChange('x\uDC00b', 'y\uDC00b')).toEqual([[0, 2, 'y\uDC00']])
  })

  it('leaves a character that is one unit at its current position', () => {
    expect(applyChange('abc', 'aXc')).toEqual([[1, 2, 'X']])
  })
})

describe('the edges of the halves of a pair', () => {
  it('cuts after the highest leading half where that half remains alone', () => {
    expect(applyChange('a\uDBFFb', 'a\uDBFFc')).toEqual([[1, 3, '\uDBFFc']])
  })

  it('does not accept the first unit after the leading halves for one', () => {
    expect(applyChange('a\uDC00x', 'a\uDC00y')).toEqual([[2, 3, 'y']])
  })

  it('cuts before the highest trailing half where that half remains alone', () => {
    expect(applyChange('x\uDFFFb', 'y\uDFFFb')).toEqual([[0, 2, 'y\uDFFF']])
  })

  it('does not accept the first unit after the trailing halves for one', () => {
    expect(applyChange('xb', 'yb')).toEqual([[0, 1, 'y']])
  })
})
