import { describe, expect, it } from 'vitest'
import { getFrontmatterError } from './frontmatterError'

describe('the frontmatter a reader would refuse', () => {
  it('is none for a note without frontmatter', () => {
    expect(getFrontmatterError('# Tides\n')).toBe('')
  })

  it('is none for lists, nested maps and quoted values', () => {
    const note =
      '---\ntitle: "Tides: a study"\ntags: [moon,\n  sea]\nlinks:\n  - to: "[[Moon]]"\n---\nBody'

    expect(getFrontmatterError(note)).toBe('')
  })

  it('is reported for an unclosed bracket', () => {
    expect(getFrontmatterError('---\ntitle: [unclosed\n---\nBody')).toBe('frontmatter unreadable')
  })

  it('is reported for a key written twice', () => {
    expect(getFrontmatterError('---\ntitle: One\ntitle: Two\n---\nBody')).toBe(
      'frontmatter unreadable',
    )
    expect(getFrontmatterError('---\ntitle: One\ntitle : Two\n---\nBody')).toBe(
      'frontmatter unreadable',
    )
  })

  it('handles single-quoted values, escaped quotes, and unclosed single quotes', () => {
    expect(getFrontmatterError('---\ntitle: \'a [b] "c" #d\'\n---\nBody')).toBe('')
    expect(getFrontmatterError("---\ntitle: 'a' b\n---\nBody")).toBe('')
    expect(getFrontmatterError("---\ntitle: ''a\n---\nBody")).toBe('')
    expect(getFrontmatterError("---\ntitle: 'unclosed\n---\nBody")).toBe('frontmatter unreadable')
    expect(getFrontmatterError("---\ntitle: 'a''\n---\nBody")).toBe('frontmatter unreadable')
  })

  it('handles double-quoted values, backslash escapes, and unclosed double quotes', () => {
    expect(getFrontmatterError('---\ntitle: "say \\"hi\\""\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\ntitle: "path\\\\"\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\ntitle: "a # [b"\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\ntitle: "unclosed\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\ntitle: "unclosed \\"\n---\nBody')).toBe(
      'frontmatter unreadable',
    )
  })

  it('checks balanced and unbalanced braces and brackets', () => {
    expect(getFrontmatterError('---\nmeta: {a: 1}\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\nmeta: {\nkey\n}\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\nmeta: {a: 1\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\nmeta: } {\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\ntags: ] [\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\ntitle: a[\n---\nBody')).toBe('frontmatter unreadable')
  })

  it('stops scanning at inline comments outside quotes', () => {
    expect(getFrontmatterError('---\ntitle: Hello # [unclosed\n---\nBody')).toBe('')
  })

  it('distinguishes top-level key lines from indented, comment, and list lines', () => {
    expect(getFrontmatterError('---\nbody: |\n  no colon here\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\nbody: |\n\tno colon here\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\n# just a comment\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\n- item without colon\n---\nBody')).toBe('')

    expect(getFrontmatterError('---\nnot a mapping\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\n: empty key\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\nno colon \n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\nno colon\t\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\nno colon #\n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\nno colon -\n---\nBody')).toBe('frontmatter unreadable')
  })

  it('flags trailing colons except inside flow collections', () => {
    expect(getFrontmatterError('---\ntitle: nested:   \n---\nBody')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\ntitle: :a\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\nmeta: {key:\n  val}\n---\nBody')).toBe('')
    expect(getFrontmatterError('---\nitems: [key:\n  val]\n---\nBody')).toBe('')
  })

  it('handles CRLF, trailing spaces, EOF closing, unclosed, and non-leading blocks', () => {
    expect(getFrontmatterError('---\r\ntitle: [unclosed\r\n---\r\nBody')).toBe(
      'frontmatter unreadable',
    )
    expect(getFrontmatterError('---\ntitle: [unclosed\n---   \nBody')).toBe(
      'frontmatter unreadable',
    )
    expect(getFrontmatterError('---\ntitle: [unclosed\n---')).toBe('frontmatter unreadable')
    expect(getFrontmatterError('---\ntitle: [unclosed\nno closing')).toBe('')
    expect(getFrontmatterError('intro\n---\ntitle: [unclosed\n---\nBody')).toBe('')
    expect(getFrontmatterError('intro\n---\ntitle: [unclosed\n---\r\n')).toBe('')
  })
})
