import { describe, expect, it } from 'vitest'
import { CompletionContext } from '@codemirror/autocomplete'
import { ensureSyntaxTree, HighlightStyle } from '@codemirror/language'
import { EditorState, Text } from '@codemirror/state'
import { highlightTree, tags as t } from '@lezer/highlight'
import {
  createQueryCompletion,
  getQueryDiagnostics,
  queryHighlighting,
  queryLanguage,
  type QueryFunction,
} from './queryLanguage'

const CATALOG: readonly QueryFunction[] = [
  {
    name: 'words',
    kind: 'function',
    summary: 'passages with these words',
    description: 'Finds passages that contain the words you give.',
    example: 'words("seed tray")',
  },
  {
    name: 'hasTag',
    kind: 'function',
    summary: 'notes with this tag',
    description: 'Finds notes that carry the tag you give.',
    example: 'hasTag("garden")',
  },
  {
    name: 'path',
    kind: 'variable',
    summary: 'where the file lies',
    description: 'Where the file lies in the vault.',
    example: '',
  },
  {
    name: 'rerank',
    kind: 'stage',
    summary: 'reorder the best results with a reranking model',
    description: 'Reorders the best results with a reranking model.',
    example: 'words("spade").rerank()',
  },
  {
    name: 'top',
    kind: 'stage',
    summary: 'keep the first N',
    description: 'Keeps only the first results; give how many.',
    example: 'words("spade").top(5)',
  },
  {
    name: 'sortBy',
    kind: 'stage',
    summary: 'put the results in another order',
    description: 'Puts the results in order.',
    example: 'words("spade").sortBy("title")',
  },
]

const complete = (doc: string, explicit = false, pos = doc.length) => {
  const state = EditorState.create({ doc })
  const source = createQueryCompletion(() => CATALOG)
  return source(new CompletionContext(state, pos, explicit))
}

const PROBE_HIGHLIGHTING = HighlightStyle.define([
  { tag: t.function(t.variableName), color: 'red' },
  { tag: t.variableName, color: 'blue' },
  { tag: t.propertyName, color: 'green' },
  { tag: t.string, color: 'orange' },
  { tag: t.number, color: 'purple' },
  { tag: t.logicOperator, color: 'cyan' },
  { tag: t.derefOperator, color: 'magenta' },
  { tag: t.punctuation, color: 'gray' },
  { tag: t.comment, color: 'brown' },
])

const getProbeStyles = (doc: string): Array<[string, string]> => {
  const state = EditorState.create({ doc, extensions: queryLanguage })
  const tree = ensureSyntaxTree(state, doc.length, 1000)
  if (!tree) throw new Error('the query was not parsed')
  const styles: Array<[string, string]> = []
  highlightTree(tree, PROBE_HIGHLIGHTING, (from, to, classes) => {
    styles.push([state.sliceDoc(from, to), classes])
  })
  return styles
}

const getStyles = (doc: string): Array<[string, string]> => {
  const state = EditorState.create({ doc, extensions: queryLanguage })
  const tree = ensureSyntaxTree(state, doc.length, 1000)
  if (!tree) throw new Error('the query was not parsed')
  const styles: Array<[string, string]> = []
  highlightTree(tree, queryHighlighting, (from, to, classes) => {
    styles.push([state.sliceDoc(from, to), classes])
  })
  return styles
}

describe('createQueryCompletion', () => {
  it('lists the functions and variables of the catalog, each with what it does in a few words', () => {
    const result = complete('wo')

    expect(result?.from).toBe(0)
    expect(result?.options.map((option) => option.label)).toStrictEqual(['words', 'hasTag', 'path'])
    expect(result?.options[0]).toMatchObject({
      label: 'words',
      detail: 'passages with these words',
    })
  })

  it('carries the description and the example of each entry, and opens no info panel', () => {
    const option = complete('wo')?.options[0]

    expect(option).toMatchObject({
      entry: {
        description: 'Finds passages that contain the words you give.',
        example: 'words("seed tray")',
      },
    })
    expect(option?.info).toBeUndefined()
    expect(option?.type).toBeUndefined()
  })

  it('lists exactly the stages, in plain words, after a dot that follows a search', () => {
    const result = complete('meaning("x").')

    expect(result?.from).toBe(13)
    expect(result?.options.map((option) => [option.label, option.detail])).toStrictEqual([
      ['rerank', 'reorder the best results with a reranking model'],
      ['top', 'keep the first N'],
      ['sortBy', 'put the results in another order'],
    ])
  })

  it('lists the stages after a dot on the next line', () => {
    expect(complete('meaning("x")\n  .')?.options.map((option) => option.label)).toStrictEqual([
      'rerank',
      'top',
      'sortBy',
    ])
  })

  it('lists the methods of a text after a dot that follows a variable', () => {
    const result = complete('path.')

    expect(result?.options.map((option) => [option.label, option.detail])).toStrictEqual([
      ['startsWith', 'begins with this text'],
    ])
  })

  it('opens no list after the dot of a number', () => {
    expect(complete('top(1.')).toBeNull()
  })

  it('lists only the stages after a dot', () => {
    const result = complete('words("spade").t')

    expect(result?.from).toBe(15)
    expect(result?.options.map((option) => option.label)).toStrictEqual(['rerank', 'top', 'sortBy'])
  })

  it.each([['words("ta'], ["words('ta"], ['// ta'], ['hasTag("a") // wo']])(
    'offers no name inside a string or a comment: %s',
    (doc) => {
      expect(complete(doc)).toBeNull()
      expect(complete(doc, true)).toBeNull()
    },
  )

  it('offers names again after a closed string and on the line after a comment', () => {
    expect(complete('words("a") && wo')?.options).toHaveLength(3)
    expect(complete('// note\nwo')?.options).toHaveLength(3)
  })

  it('returns no completion after a space unless the completion is explicit', () => {
    expect(complete('words("spade") && ')).toBeNull()
    expect(complete('words("spade") && ', true)?.options).toHaveLength(3)
  })

  it('keeps completion valid for identifier characters only', () => {
    const validFor = complete('wo')?.validFor
    expect(validFor).toBeInstanceOf(RegExp)
    if (!(validFor instanceof RegExp)) return

    expect(validFor.test('')).toBe(true)
    expect(validFor.test('abc_1')).toBe(true)
    expect(validFor.test('a!')).toBe(false)
    expect(validFor.test('!a')).toBe(false)
  })

  it('lists text methods after a string literal or a variable separated by spaces', () => {
    expect(complete('"books/".')?.options.map((option) => option.label)).toStrictEqual([
      'startsWith',
    ])
    expect(complete('path  .')?.options.map((option) => option.label)).toStrictEqual(['startsWith'])
    expect(complete('path. ')?.options.map((option) => option.label)).toStrictEqual(['startsWith'])
    expect(complete('a.b && path.')?.options.map((option) => option.label)).toStrictEqual([
      'startsWith',
    ])
  })

  it('lists stages after a call even when a variable or number appeared earlier', () => {
    expect(complete('path && words("a").')?.options.map((option) => option.label)).toStrictEqual([
      'rerank',
      'top',
      'sortBy',
    ])
    expect(complete('words.')?.options.map((option) => option.label)).toStrictEqual([
      'rerank',
      'top',
      'sortBy',
    ])
    expect(complete('top(1.5).')?.options.map((option) => option.label)).toStrictEqual([
      'rerank',
      'top',
      'sortBy',
    ])
    expect(complete('words("a").  ')?.options.map((option) => option.label)).toStrictEqual([
      'rerank',
      'top',
      'sortBy',
    ])
  })

  it('opens no list after a dot followed by space in a decimal or after a completed stage', () => {
    expect(complete('top(1. ')).toBeNull()
    expect(complete('words("a").top(5) && ')).toBeNull()
  })

  it('handles escaped quotes, escaped backslashes, empty strings, and single slashes', () => {
    expect(complete('words("a\\"ta')).toBeNull()
    expect(complete('words("a\\\\") && wo')?.options).toHaveLength(3)
    expect(complete('words("") && wo')?.options).toHaveLength(3)
    expect(complete('a / wo')?.options).toHaveLength(3)
  })

  it('offers completions before a trailing comment on the first or a later line', () => {
    expect(complete('wo // note', false, 2)?.options).toHaveLength(3)
    expect(complete('words("a")\nwo // note', false, 13)?.options).toHaveLength(3)
  })
})

describe('getQueryDiagnostics', () => {
  it('underlines the name at the line and column of the problem', () => {
    const doc = Text.of(['words("seed")', '  && meanin("a shed")'])

    const [diagnostic] = getQueryDiagnostics(doc, [
      {
        line: 2,
        column: 6,
        message: 'searchQuery.unknownFunction',
        params: { name: 'meanin' },
        suggestion: 'meaning',
      },
    ])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('meanin')
    expect(diagnostic).toMatchObject({
      severity: 'error',
      message: 'Unknown function meanin: did you mean meaning?',
    })
  })

  it('underlines a whole string', () => {
    const doc = Text.of(['words("seed tray)'])

    const [diagnostic] = getQueryDiagnostics(doc, [{ line: 1, column: 7, message: 'unclosed' }])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('"seed tray)')
  })

  it('underlines the last character for a problem past the end of the query', () => {
    const doc = Text.of(['hasTag("garden")'])

    const [diagnostic] = getQueryDiagnostics(doc, [{ line: 4, column: 40, message: 'late' }])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe(')')
  })

  it('underlines to the end of the line from a place that is not a name or a string', () => {
    const doc = Text.of(['words("gale") && ) hasTag("pier")'])

    const [diagnostic] = getQueryDiagnostics(doc, [{ line: 1, column: 18, message: 'stray' }])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe(') hasTag("pier")')
  })

  it('underlines a problem with an end from its start through its last character', () => {
    const doc = Text.of(['meaning("a") && Мадхавендра Пури'])

    const [diagnostic] = getQueryDiagnostics(doc, [
      {
        line: 1,
        column: 17,
        endLine: 1,
        endColumn: 32,
        message: 'Put this text in quotes: Мадхавендра Пури',
      },
    ])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('Мадхавендра Пури')
  })

  it('counts the columns of a problem in characters, not in UTF-16 units', () => {
    const doc = Text.of(['words("🌱🌱") && meanin("a")'])

    const [diagnostic] = getQueryDiagnostics(doc, [
      { line: 1, column: 16, endLine: 1, endColumn: 21, message: 'unknown function meanin' },
    ])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('meanin')
  })

  it('ends a problem after the whole character at its end column', () => {
    const doc = Text.of(['words("a") && 🌱'])

    const [diagnostic] = getQueryDiagnostics(doc, [
      { line: 1, column: 15, endLine: 1, endColumn: 15, message: 'put this in quotes' },
    ])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('🌱')
  })

  it('underlines a problem with an end over the lines it spans', () => {
    const doc = Text.of(['words("a") && Мадхавендра', 'Пури || hasTag("b")'])

    const [diagnostic] = getQueryDiagnostics(doc, [
      { line: 1, column: 15, endLine: 2, endColumn: 4, message: 'Put this text in quotes' },
    ])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('Мадхавендра\nПури')
  })

  it('shows the text of the key the core sent', () => {
    const doc = Text.of(['words("gale")', 'e'])

    const [diagnostic] = getQueryDiagnostics(doc, [
      { line: 2, column: 1, message: 'searchQuery.outsideQuotes', params: { text: 'e' } },
    ])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('e')
    expect(diagnostic!.message).toBe('Put this text in quotes: e')
  })

  it('underlines the first name at offset zero when no end is given', () => {
    const doc = Text.of(['words("a")'])

    const [diagnostic] = getQueryDiagnostics(doc, [{ line: 1, column: 1, message: 'bad' }])

    expect(doc.sliceString(diagnostic!.from, diagnostic!.to)).toBe('words')
  })

  it('underlines the first character on an empty line and stays in bounds on an empty query', () => {
    const withEmptyFirst = Text.of(['', 'words("a")'])
    const [firstDiag] = getQueryDiagnostics(withEmptyFirst, [
      { line: 1, column: 1, message: 'empty' },
    ])
    expect(firstDiag).toMatchObject({ from: 0, to: 1 })

    const empty = Text.of([''])
    const [emptyDiag] = getQueryDiagnostics(empty, [{ line: 1, column: 1, message: 'empty' }])
    expect(emptyDiag).toMatchObject({ from: 0, to: 0 })
  })

  it('honors a single-character end at line 1 column 1 and ignores incomplete ends', () => {
    const doc = Text.of(['ab && c'])

    const [exact] = getQueryDiagnostics(doc, [
      { line: 1, column: 1, endLine: 1, endColumn: 1, message: 'first char' },
    ])
    expect(doc.sliceString(exact!.from, exact!.to)).toBe('a')

    const [noCol] = getQueryDiagnostics(doc, [
      { line: 1, column: 1, endLine: 1, message: 'no end col' },
    ])
    expect(doc.sliceString(noCol!.from, noCol!.to)).toBe('ab')

    const [noLine] = getQueryDiagnostics(doc, [
      { line: 1, column: 1, endColumn: 1, message: 'no end line' },
    ])
    expect(doc.sliceString(noLine!.from, noLine!.to)).toBe('ab')
  })

  it('clamps endLine past the document and endColumn past the end of its line', () => {
    const doc = Text.of(['words("a")', 'b'])

    const [pastDoc] = getQueryDiagnostics(doc, [
      { line: 1, column: 1, endLine: 5, endColumn: 1, message: 'past doc' },
    ])
    expect(doc.sliceString(pastDoc!.from, pastDoc!.to)).toBe('words("a")\nb')

    const [pastLine] = getQueryDiagnostics(doc, [
      { line: 1, column: 7, endLine: 1, endColumn: 50, message: 'past line' },
    ])
    expect(doc.sliceString(pastLine!.from, pastLine!.to)).toBe('"a")\n')
  })
})

describe('queryLanguage', () => {
  it('styles strings, names, operators and numbers apart, and stages as names', () => {
    const styles = new Map(getStyles('!words("seed") || hasTag("garden").top(5)'))

    expect(styles.get('"seed"')).toBeTruthy()
    expect(styles.get('words')).toBeTruthy()
    expect(styles.get('words')).not.toBe(styles.get('"seed"'))
    expect(styles.get('||')).toBeTruthy()
    expect(styles.get('!')).toBe(styles.get('||'))
    expect(styles.get('||')).not.toBe(styles.get('words'))
    expect(styles.get('top')).toBe(styles.get('words'))
    expect(styles.get('5')).toBeTruthy()
    expect(styles.get('5')).not.toBe(styles.get('"seed"'))
  })

  it.each([
    ['// x', '// x'],
    ['meaning("a") // x', '// x'],
  ])('styles the comment of %s as a comment', (query, comment) => {
    const styles = getStyles(query)
    const commentStyle = queryHighlighting.style([t.comment])

    expect(commentStyle).toBeTruthy()
    expect(new Map(styles).get(comment)).toBe(commentStyle)
    expect(styles.filter(([text]) => text.includes('x'))).toStrictEqual([[comment, commentStyle]])
  })

  it('distinguishes functions, variables, properties, operators, dots, punctuation, and strings', () => {
    const fnStyle = PROBE_HIGHLIGHTING.style([t.function(t.variableName)])
    const varStyle = PROBE_HIGHLIGHTING.style([t.variableName])
    const propStyle = PROBE_HIGHLIGHTING.style([t.propertyName])
    const strStyle = PROBE_HIGHLIGHTING.style([t.string])
    const logicStyle = PROBE_HIGHLIGHTING.style([t.logicOperator])
    const derefStyle = PROBE_HIGHLIGHTING.style([t.derefOperator])
    const punctStyle = PROBE_HIGHLIGHTING.style([t.punctuation])

    const tokens = getProbeStyles(
      'path && !words ("a\\"b") || hasTag(\'c\').top(5) && a.b c && ."x" d && .1 e && words("") && words("f\\\\")',
    )

    expect(tokens.some(([text]) => text.trim() === '')).toBe(false)
    expect(tokens).toContainEqual(['path', varStyle])
    expect(tokens).toContainEqual(['&&', logicStyle])
    expect(tokens).toContainEqual(['!', logicStyle])
    expect(tokens).toContainEqual(['||', logicStyle])
    expect(tokens).toContainEqual(['words', fnStyle])
    expect(tokens).toContainEqual(['hasTag', fnStyle])
    expect(tokens).toContainEqual(['"a\\"b"', strStyle])
    expect(tokens).toContainEqual(["'c'", strStyle])
    expect(tokens).toContainEqual(['.', derefStyle])
    expect(tokens).toContainEqual(['top', propStyle])
    expect(tokens).toContainEqual(['(', punctStyle])
    expect(tokens).toContainEqual([')', punctStyle])
    expect(tokens).toContainEqual(['b', propStyle])
    expect(tokens).toContainEqual(['c', varStyle])
    expect(tokens).toContainEqual(['d', varStyle])
    expect(tokens).toContainEqual(['e', varStyle])
    expect(tokens).toContainEqual(['""', strStyle])
    expect(tokens).toContainEqual(['"f\\\\"', strStyle])
  })
})
