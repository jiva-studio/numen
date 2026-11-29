import { describe, expect, it } from 'vitest'
import { formatQuery } from './formatQuery'

const LONG_CHAIN =
  'words("seed tray") && hasTag("garden") && path.startsWith("books/") || meaning("a cold frame for seedlings")'

describe('formatQuery', () => {
  it.each(['0x1F', '1e3', '1.5e-3', '2E+4'])('keeps the number %s whole', (number) => {
    expect(formatQuery(`top( ${number} )`)).toBe(`top(${number})`)
  })

  it.each([
    [
      'a short query stays on one line',
      'words( "seed" )&&hasTag("garden")',
      'words("seed") && hasTag("garden")',
    ],
    [
      'a long chain breaks before each operator',
      LONG_CHAIN,
      [
        'words("seed tray")',
        '&& hasTag("garden")',
        '&& path.startsWith("books/")',
        '|| meaning("a cold frame for seedlings")',
      ].join('\n'),
    ],
    [
      'a group too long for its line opens over its own lines',
      '!(words("seed tray") || hasTag("garden") || meaning("a cold frame for the seedlings")) && hasTag("shed")',
      [
        '!(',
        '  words("seed tray")',
        '  || hasTag("garden")',
        '  || meaning("a cold frame for the seedlings")',
        ')',
        '&& hasTag("shed")',
      ].join('\n'),
    ],
    [
      'each stage of a broken query has its own line',
      'meaning("a cold frame for the seedlings in the greenhouse").rerank().top(5).sortBy("title")',
      [
        'meaning("a cold frame for the seedlings in the greenhouse")',
        '  .rerank()',
        '  .top(5)',
        '  .sortBy("title")',
      ].join('\n'),
    ],
    [
      'a comment stays on its line',
      '// beds\nwords("seed")   &&   hasTag("garden") // only the garden\n',
      '// beds\nwords("seed") && hasTag("garden") // only the garden',
    ],
    [
      'a comment inside a query breaks it after the comment',
      'words("seed") // seeds\n && hasTag("garden")',
      'words("seed") // seeds\n&& hasTag("garden")',
    ],
    [
      'a string with operators inside is kept as it is',
      'words("a  &&  b ,(x)")||hasTag(\'c || d\')',
      'words("a  &&  b ,(x)") || hasTag(\'c || d\')',
    ],
    [
      'an unclosed string leaves the query as it is',
      'words("seed && hasTag("garden"',
      'words("seed && hasTag("garden"',
    ],
    ['an unmatched bracket leaves the query as it is', 'words("seed"', 'words("seed"'],
    ['an unmatched opening bracket with spaces stays as it is', 'words( "seed"', 'words( "seed"'],
    ['an unmatched closing bracket stays as it is', 'words( "seed" ))', 'words( "seed" ))'],
    ['a mismatched bracket pair stays as it is', 'words( "seed" ]', 'words( "seed" ]'],
    [
      'an unknown symbol leaves the query as it is',
      'words( "a" ) @ words("b")',
      'words( "a" ) @ words("b")',
    ],
    ['a whitespace-only query stays as it is', '   ', '   '],
    ['a comment-only query stays as it is', '  // only a comment\n', '  // only a comment\n'],
    ['an empty string is formatted cleanly', 'words( "" )', 'words("")'],
    [
      'an escaped quote and escaped backslash stay intact',
      'words( "a\\"b" ) && hasTag( "c\\\\" )',
      'words("a\\"b") && hasTag("c\\\\")',
    ],
    ['a newline inside a string leaves the query as it is', 'words( "a\nb" )', 'words( "a\nb" )'],
    [
      'a triple-quoted string leaves the query as it is',
      'words( """seed""" )',
      'words( """seed""" )',
    ],
    [
      'a raw triple-quoted string leaves the query as it is',
      'words( r"""seed""" )',
      'words( r"""seed""" )',
    ],
    ['a raw string keeps its prefix and formats normally', 'words( r"seed" )', 'words(r"seed")'],
    [
      'a single-quoted string containing triple double quotes formats normally',
      'words( \'"""\' )',
      'words(\'"""\')',
    ],
    [
      'square brackets and commas format with standard spacing',
      'kind in [ "note" , "pdf" ] && count==5',
      'kind in["note", "pdf"] && count == 5',
    ],
    [
      'a standalone comment between lines stays on its own line',
      'words("seed")\n// garden   \n&& hasTag("garden")',
      'words("seed")\n// garden\n&& hasTag("garden")',
    ],
    [
      'a trailing comment inside an unsplittable group keeps indentation',
      '!(path // a\n== "books")',
      ['!(', '  path // a', '  == "books"', ')'].join('\n'),
    ],
    [
      'a leading comment inside an unsplittable group keeps indentation',
      '!(path\n// check\n== "books")',
      ['!(', '  path', '  // check', '  == "books"', ')'].join('\n'),
    ],
    [
      'a short group with an inner leading comment opens across lines',
      '!(words("a")\n// mid\n&& hasTag("b"))',
      ['!(', '  words("a")', '  // mid', '  && hasTag("b")', ')'].join('\n'),
    ],
    [
      'a short group with an inner trailing comment opens across lines',
      '!(words("a") // mid\n&& hasTag("b"))',
      ['!(', '  words("a") // mid', '  && hasTag("b")', ')'].join('\n'),
    ],
    [
      'a query of exactly 80 columns stays on one line',
      `words("${'a'.repeat(56)}") && hasTag("b")`,
      `words("${'a'.repeat(56)}") && hasTag("b")`,
    ],
    [
      'a long comma-separated call breaks after each comma',
      'words("seed tray in the greenhouse", "cold frame for seedlings", "garden shed in winter")',
      [
        'words(',
        '  "seed tray in the greenhouse",',
        '  "cold frame for seedlings",',
        '  "garden shed in winter"',
        ')',
      ].join('\n'),
    ],
    [
      'a long comma-separated call with a trailing comma drops the empty tail',
      'words("seed tray in the greenhouse", "cold frame for seedlings", "garden shed in winter",)',
      [
        'words(',
        '  "seed tray in the greenhouse",',
        '  "cold frame for seedlings",',
        '  "garden shed in winter",',
        ')',
      ].join('\n'),
    ],
    [
      'a long group starting with an opening parenthesis opens over its own lines',
      '(words("seed tray") || hasTag("garden") || meaning("a cold frame for the seedlings"))',
      [
        '(',
        '  words("seed tray")',
        '  || hasTag("garden")',
        '  || meaning("a cold frame for the seedlings")',
        ')',
      ].join('\n'),
    ],
    [
      'a single overlong string without brackets stays on one line',
      `"${'a'.repeat(85)}"`,
      `"${'a'.repeat(85)}"`,
    ],
    [
      'an overlong call with empty parentheses stays on one line',
      `${'a'.repeat(85)}()`,
      `${'a'.repeat(85)}()`,
    ],
    [
      'a comparison after a call is not treated as a stage',
      'words("a cold frame for the seedlings in the winter greenhouse") == hasTag("garden")',
      'words(\n  "a cold frame for the seedlings in the winter greenhouse"\n) == hasTag("garden")',
    ],
    [
      'a property access after a call is not treated as a stage',
      'words("a cold frame for the seedlings in the winter greenhouse by the shed").length == 5',
      'words(\n  "a cold frame for the seedlings in the winter greenhouse by the shed"\n).length == 5',
    ],
    [
      'a dot followed by a non-name before parens is not treated as a stage',
      'words("a cold frame for the seedlings in the winter greenhouse by the shed")."x"()',
      'words(\n  "a cold frame for the seedlings in the winter greenhouse by the shed"\n)."x" ()',
    ],
    [
      'a stage inside a parenthesized group breaks inside the group',
      '!(words("a cold frame for the seedlings in the winter greenhouse by the shed").top(5))',
      [
        '!(',
        '  words("a cold frame for the seedlings in the winter greenhouse by the shed")',
        '    .top(5)',
        ')',
      ].join('\n'),
    ],
  ])('%s', (_name, query, formatted) => {
    expect(formatQuery(query)).toBe(formatted)
  })

  it.each([
    LONG_CHAIN,
    '!(words("seed tray") || hasTag("garden") || meaning("a cold frame for the seedlings")) && hasTag("shed")',
    'meaning("a cold frame for the seedlings in the greenhouse").rerank().top(5).sortBy("title")',
    '// beds\nwords("seed")   &&   hasTag("garden") // only the garden\n',
  ])('gives the same text when it formats twice: %s', (query) => {
    const once = formatQuery(query)

    expect(formatQuery(once)).toBe(once)
  })
})
