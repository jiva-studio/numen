import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { markdown } from '@codemirror/lang-markdown'
import { ensureSyntaxTree } from '@codemirror/language'
import {
  Compartment,
  EditorSelection,
  EditorState,
  StateEffect,
  type ChangeSpec,
} from '@codemirror/state'
import { GFM, type MarkdownConfig } from '@lezer/markdown'
import { getGrid, moveBlock } from '../table/grid'
import { createHandlers } from './handlers'
import { RegisteredWidget } from './registeredWidget'
import { LANGUAGES } from '../../lib/config/languages'
import { wholeLines } from './live'
import { blockMarks } from './marks'
import { Rule } from './widgets'

const TABLE = '| a | b |\n|---|---|\n| 1 | 2 |'
const OTHER = '| c | d |\n|---|---|\n| 3 | 4 |'

const create = (doc: string, caret = doc.length) => {
  const empty = EditorState.create({
    extensions: [markdown({ extensions: GFM, codeLanguages: LANGUAGES }), wholeLines],
  })
  const state = empty.update({
    changes: { from: 0, insert: doc },
    selection: { anchor: Math.min(caret, doc.length) },
  }).state
  ensureSyntaxTree(state, doc.length, 5000)
  return state
}

const describeMarks = (state: EditorState, source: 'field' | 'full') => {
  const activeSet = source === 'field' ? state.field(wholeLines).marks : blockMarks(state)
  const found: unknown[] = []
  activeSet.between(0, state.doc.length, (from, to, mark) => {
    const widget = mark.spec.widget as { table?: unknown; isWritable?: boolean } | undefined
    found.push({
      from,
      to,
      kind: widget?.constructor.name,
      table: widget?.table,
      isWritable: widget?.isWritable,
    })
  })
  return found
}

const expectRebuiltEqual = (state: EditorState) =>
  expect(describeMarks(state, 'field')).toEqual(describeMarks(state, 'full'))

const apply = (state: EditorState, changes?: ChangeSpec, caret?: number) =>
  state.update({
    ...(changes === undefined ? {} : { changes }),
    ...(caret === undefined ? {} : { selection: { anchor: caret } }),
  }).state

const getRules = (state: EditorState) => {
  const rules: unknown[] = []
  state.field(wholeLines).marks.between(0, state.doc.length, (_from, _to, mark) => {
    if (mark.spec.widget instanceof Rule) rules.push(mark.spec.widget)
  })
  return rules
}

const isRedrawn = (before: readonly unknown[], after: readonly unknown[]) =>
  before.length > 0 && !before.some((rule) => after.includes(rule))

// The parser reparses an edit within a time budget read from Date.now, and a tree left partial
// changes the tables found. A clock that does not move gives it all the time it needs.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] })
})

afterEach(() => {
  vi.useRealTimers()
})

describe('the marks of whole lines', () => {
  const doc = `first\n\n${TABLE}\n\n---\n\nlast`

  it('are not drawn again for typing in a paragraph away from every table', () => {
    const state = create(doc, 3)
    const before = getRules(state)
    const next = apply(state, { from: 3, insert: 'xyz' })
    expect(before.length).toBeGreaterThan(0)
    expect(getRules(next)).toHaveLength(before.length)
    expect(getRules(next).every((rule, index) => rule === before[index])).toBe(true)
    expectRebuiltEqual(next)
  })

  it('are drawn again when the parser leaves the tables after an edit unparsed', () => {
    const state = create(doc, 3)
    const before = getRules(state)
    let now = 0
    vi.spyOn(Date, 'now').mockImplementation(() => (now += 1000))
    const next = apply(state, { from: 3, insert: 'xyz' })
    expect(isRedrawn(before, getRules(next))).toBe(true)
  })

  it('keep the position of a table that typing above it has moved', () => {
    const next = apply(create(doc, 3), { from: 3, insert: 'xyz' })
    const [grid] = describeMarks(next, 'field') as {
      table: { from: number; head: { from: number }[] }
    }[]
    expect(grid?.table.from).toBe(next.doc.toString().indexOf('| a |'))
    expect(grid?.table.head[0]?.from).toBe(next.doc.toString().indexOf('a |'))
  })

  it('are not drawn again for a caret that moves between paragraphs', () => {
    const state = create(doc, 1)
    const before = state.field(wholeLines)
    const next = apply(state, undefined, doc.length)
    expect(next.field(wholeLines)).toBe(before)
  })

  it.each([
    [
      'typing inside a table',
      (s: EditorState) => apply(s, { from: s.doc.toString().indexOf('1 |'), insert: 'x' }),
    ],
    [
      'a table added',
      (s: EditorState) => apply(s, { from: s.doc.length, insert: `\n\n${OTHER}\n\nend` }),
    ],
    [
      'a table deleted',
      (s: EditorState) => {
        const pos = s.doc.toString().indexOf(TABLE)
        return apply(s, { from: pos, to: pos + TABLE.length })
      },
    ],
    ['a rule added', (s: EditorState) => apply(s, { from: 5, insert: '\n\n***' })],
    [
      'a rule removed',
      (s: EditorState) => {
        const pos = s.doc.toString().indexOf('---\n')
        return apply(s, { from: pos, to: pos + 4 })
      },
    ],
    ['a fence opened above a table', (s: EditorState) => apply(s, { from: 0, insert: '```\n' })],
  ])('are drawn again for %s, as a whole rebuild draws them', (_name, edit) => {
    const state = create(doc, 3)
    const before = getRules(state)
    const next = edit(state)
    expect(isRedrawn(before, getRules(next))).toBe(true)
    expectRebuiltEqual(next)
  })

  it('keep the same table when a caret enters and leaves it', () => {
    const inside = create(doc, doc.indexOf('| 1 |') + 2)
    expectRebuiltEqual(inside)
    const next = apply(inside, undefined, 1)
    expect(next.field(wholeLines).marks).toBe(inside.field(wholeLines).marks)
    expectRebuiltEqual(next)
    const back = apply(next, undefined, doc.indexOf('| 1 |') + 2)
    expect(back.field(wholeLines).marks).toBe(inside.field(wholeLines).marks)
    expectRebuiltEqual(back)
  })

  it('are drawn again when a change merges two tables', () => {
    const two = `${TABLE}\n\n${OTHER}\n\ntail`
    const state = create(two, two.length)
    const pos = two.indexOf(OTHER)
    const next = apply(state, { from: TABLE.length, to: pos, insert: '\n' })
    expectRebuiltEqual(next)
  })

  it('are drawn for tables standing in a list and in a quote', () => {
    const nested = `- item\n\n  ${TABLE.replaceAll('\n', '\n  ')}\n\n> ${TABLE.replaceAll('\n', '\n> ')}\n\nend`
    const state = create(nested, nested.length)
    expectRebuiltEqual(state)
    expectRebuiltEqual(apply(state, { from: nested.length - 1, insert: 'x' }))
    expectRebuiltEqual(apply(state, { from: 0, to: 2 }))
  })
})

const createLinesState = (doc: string, caret = doc.length) => {
  const language = new Compartment()
  const state = EditorState.create({
    doc,
    selection: { anchor: caret },
    extensions: [
      language.of(markdown({ extensions: GFM })),
      EditorState.allowMultipleSelections.of(true),
      wholeLines,
    ],
  })
  ensureSyntaxTree(state, doc.length, 5000)
  return { state, language }
}

interface Standing {
  readonly from: number
  readonly to: number
  readonly deco: { spec: { widget?: unknown; block?: boolean } }
}

const getStandingMarks = (state: EditorState): Standing[] => {
  const found: Standing[] = []
  state.field(wholeLines).marks.between(0, state.doc.length, (from, to, deco) => {
    found.push({ from, to, deco })
  })
  return found
}

describe('the marks of whole lines retained in the state', () => {
  const RULE = 'a\n\n---\n\nb\n\nelse'
  const INTRO = 'intro\n\n| a | b |\n|---|---|\n| c | d |\n\nelse'

  it('lets the registered table keep its cells when text before it moves them', () => {
    const owner = {
      id: 'grid',
      pluginId: 'md.example',
      widgets: [
        {
          node: 'Table',
          display: 'block' as const,
          create: getGrid,
          map: moveBlock,
          isPersistent: true,
        },
      ],
    }
    const { state } = createLinesState(INTRO, INTRO.indexOf('c |'))
    const handlers = createHandlers([owner], vi.fn())
    const decorated = state.update({ effects: StateEffect.appendConfig.of(handlers ?? []) }).state
    const [before] = getStandingMarks(decorated)
    expect(before?.deco.spec.widget).toBeInstanceOf(RegisteredWidget)
    const [after] = getStandingMarks(apply(decorated, { from: 0, insert: 'x' }))
    const grid = (after?.deco.spec.widget as RegisteredWidget).widget as {
      table?: { from: number }
    }
    expect(grid.table?.from).toBe(INTRO.indexOf('| a |') + 1)
  })

  it('carry on unchanged when text is typed before a rule', () => {
    const { state } = createLinesState(RULE)
    const [was] = getStandingMarks(state)
    const [now] = getStandingMarks(state.update({ changes: { from: 0, insert: 'xy' } }).state)
    expect(now?.deco).toBe(was?.deco)
    expect([now?.from, now?.to]).toEqual([was ? was.from + 2 : -1, was ? was.to + 2 : -1])
  })

  it('carry on unchanged when text is typed after a rule', () => {
    const { state } = createLinesState(RULE)
    const [was] = getStandingMarks(state)
    const [now] = getStandingMarks(
      state.update({ changes: { from: RULE.length, insert: 'xy' } }).state,
    )
    expect(now?.deco).toBe(was?.deco)
  })

  it('are drawn again when text is typed at the first character of a rule', () => {
    const { state } = createLinesState(RULE)
    const [was] = getStandingMarks(state)
    const [now] = getStandingMarks(
      state.update({ changes: { from: was?.from ?? 0, insert: '\n' } }).state,
    )
    expect(now?.deco.spec.widget).toBeInstanceOf(Rule)
    expect(now?.deco.spec.widget).not.toBe(was?.deco.spec.widget)
  })

  it('move a table with the text before it', () => {
    const { state } = createLinesState(INTRO)
    const [was] = getStandingMarks(state)
    const [now] = getStandingMarks(state.update({ changes: { from: 0, insert: 'x' } }).state)
    const table = (now?.deco.spec.widget as { table: { from: number } }).table
    expect(table.from).toBe((was?.from ?? 0) + 1)
    expect(now?.from).toBe((was?.from ?? 0) + 1)
    expect(now?.deco.spec.block).toBe(true)
  })

  it('show a rule as written when a second caret remains in it', () => {
    const { state } = createLinesState(RULE)
    expect(getStandingMarks(state)).toHaveLength(1)

    const moved = state.update({
      selection: EditorSelection.create([
        EditorSelection.cursor(RULE.length),
        EditorSelection.cursor(4),
      ]),
    }).state
    expect(getStandingMarks(moved)).toHaveLength(0)
  })

  it('keep their marks and take the nodes of the new parse when the same blocks are found', () => {
    const { state, language } = createLinesState(RULE)
    const was = state.field(wholeLines)

    const swapped = state.update({ effects: language.reconfigure(markdown()) }).state
    const now = swapped.field(wholeLines)
    expect(now.marks).toBe(was.marks)
    expect(now.nodes).toEqual([{ name: 'HorizontalRule', from: 3, to: 6 }])
    expect(now.nodes).not.toBe(was.nodes)
  })

  it('follow the parser when it is swapped without the text changing', () => {
    const { state, language } = createLinesState(INTRO)
    expect(getStandingMarks(state)).toHaveLength(1)

    const swapped = state.update({ effects: language.reconfigure(markdown()) }).state
    expect(getStandingMarks(swapped)).toHaveLength(0)
  })
})

const readRulesAt = (lead: string, insetFrom = 0, insetTo = 0): MarkdownConfig => ({
  parseBlock: [
    {
      name: 'LeadRule',
      before: 'HorizontalRule',
      parse: (cx, line) => {
        if (!line.text.startsWith(lead)) return false
        const from = cx.lineStart
        while (cx.nextLine() && line.text.startsWith(lead)) continue
        cx.addElement(cx.elt('HorizontalRule', from + insetFrom, cx.prevLineEnd() - insetTo))
        return true
      },
    },
  ],
})

describe('the marks of whole lines when the parser finds other blocks in the same text', () => {
  const swapTo = (doc: string, config: MarkdownConfig) => {
    const { state, language } = createLinesState(doc)
    const swapped = state.update({
      effects: language.reconfigure(markdown({ extensions: [GFM, config] })),
    }).state
    return {
      was: getStandingMarks(state),
      now: getStandingMarks(swapped),
      nodes: swapped.field(wholeLines).nodes,
    }
  }

  it('are drawn again when a table is found to be a rule', () => {
    const { was, now } = swapTo('| a | b |\n|---|---|\n| c | d |\n\nelse', readRulesAt('|'))
    expect(was[0]?.deco.spec.widget).not.toBeInstanceOf(Rule)
    expect(now).toHaveLength(1)
    expect(now[0]?.deco.spec.widget).toBeInstanceOf(Rule)
  })

  it('are drawn again when a rule is found to start later', () => {
    const { was, now, nodes } = swapTo('a\n\n---\n\nb\n\nelse', readRulesAt('-', 1))
    expect(now[0]?.deco).not.toBe(was[0]?.deco)
    expect(nodes).toEqual([{ name: 'HorizontalRule', from: 4, to: 6 }])
  })

  it('are drawn again when a rule is found to end earlier', () => {
    const { was, now, nodes } = swapTo('a\n\n---\n\nb\n\nelse', readRulesAt('-', 0, 1))
    expect(now[0]?.deco).not.toBe(was[0]?.deco)
    expect(nodes).toEqual([{ name: 'HorizontalRule', from: 3, to: 5 }])
  })

  it('are drawn again when a change far away makes a rule of what was code', () => {
    const doc = '---\n\n```\np\n\n---\n\n```\n\nz\n'
    const { state } = createLinesState(doc)
    const [was] = getStandingMarks(state)

    const [now, ...others] = getStandingMarks(state.update({ changes: { from: 0, to: 9 } }).state)
    expect(others).toHaveLength(0)
    expect([now?.from, now?.to]).toEqual([3, 6])
    expect(now?.deco.spec.widget).toBeInstanceOf(Rule)
    expect(now?.deco.spec.widget).not.toBe(was?.deco.spec.widget)
  })
})

describe('the marks of whole lines under edits', () => {
  const FRAGMENTS = [
    'word ',
    '\n',
    '\n\n',
    `${TABLE}\n`,
    '| x | y |\n|---|---|\n',
    '|',
    '---\n',
    '***\n',
    '```\n',
    '> ',
    '- ',
    '  ',
    '# ',
  ]

  /** A small deterministic generator, so a failure repeats. */
  const createRandom = (seed: number) => {
    let value = seed
    return (limit: number) => {
      value = (value + 0x6d2b79f5) | 0
      let t = Math.imul(value ^ (value >>> 15), 1 | value)
      t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
      return Math.floor((((t ^ (t >>> 14)) >>> 0) / 4294967296) * limit)
    }
  }

  const SEEDS = [1, 2, 3, 4, 5, 6, 7, 8]
  const STEPS = 120

  it.each(SEEDS)(
    'equal a whole rebuild after every one of a run of random edits (seed %i)',
    (seed) => {
      const random = createRandom(seed)
      let state = create(
        `intro\n\n${TABLE}\n\n---\n\nouter\n\n- ${TABLE.replaceAll('\n', '\n  ')}\n`,
        0,
      )
      for (let step = 0; step < STEPS; step++) {
        const length = state.doc.length
        const pos = random(length + 1)
        const kind = random(3)
        if (kind === 0) {
          state = apply(state, { from: pos, insert: FRAGMENTS[random(FRAGMENTS.length)] as string })
        } else if (kind === 1) {
          const to = Math.min(length, pos + random(12))
          state = apply(state, { from: pos, to })
        } else {
          state = apply(state, undefined, pos)
        }
        expectRebuiltEqual(state)
      }
    },
  )
})
