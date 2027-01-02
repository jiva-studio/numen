import { markdown } from '@codemirror/lang-markdown'
import type { Extension } from '@codemirror/state'
import type { EditorExtensionEntry } from '@numen/plugin-sdk'
import {
  Autolink,
  Strikethrough,
  TaskList,
  parser,
  type MarkdownConfig,
  type MarkdownExtension,
} from '@lezer/markdown'
import { LANGUAGES } from './languages'

const base = [TaskList, Strikethrough, Autolink]
const baseParser = parser.configure(base)

// Some parser names have several corresponding node names.
const reserved = new Set([
  ...baseParser.nodeSet.types.map((type) => type.name),
  'ATXHeading',
  'SetextHeading',
  'IndentedCode',
  'LinkEnd',
  'HTMLTag',
  'Escape',
  'Entity',
  'TaskList',
  'Autolink',
  'HardBreak',
])

function isGroup(extension: MarkdownExtension): extension is readonly MarkdownExtension[] {
  return Array.isArray(extension)
}

function getRules(extension: MarkdownExtension): readonly MarkdownConfig[] {
  return isGroup(extension) ? extension.flatMap(getRules) : [extension]
}

function getNames(rule: MarkdownConfig): string[] {
  if (rule.remove?.length || rule.wrap)
    throw new Error('An extension must preserve the base parser')
  return [
    ...(rule.defineNodes?.map((node) => (typeof node === 'string' ? node : node.name)) ?? []),
    ...(rule.parseBlock?.map((block) => block.name) ?? []),
    ...(rule.parseInline?.map((inline) => inline.name) ?? []),
  ]
}

/** The first owner of a syntax rule supplies the whole grammar of that extension. */
export function selectSyntax(
  entries: readonly EditorExtensionEntry[],
  onError: (entry: EditorExtensionEntry, error: unknown) => void,
  onConflict: (entry: EditorExtensionEntry, error: Error) => void,
): { active: EditorExtensionEntry[]; syntax: MarkdownExtension[] } {
  const claimed = new Set(reserved)
  const active: EditorExtensionEntry[] = []
  const syntax: MarkdownExtension[] = []
  for (const entry of entries) {
    if (!entry.syntax) {
      active.push(entry)
      continue
    }
    try {
      const names = getRules(entry.syntax).flatMap(getNames)
      if (names.some((name) => reserved.has(name))) throw new Error('A Markdown rule is reserved')
      const conflict = names.find((name) => claimed.has(name))
      if (conflict) {
        onConflict(entry, new Error(`A Markdown rule is already registered: ${conflict}`))
        continue
      }
      // A rule can refer to the base grammar and its own rules.
      baseParser.configure(entry.syntax)
      active.push(entry)
      syntax.push(entry.syntax)
      for (const name of names) claimed.add(name)
    } catch (error) {
      onError(entry, error)
    }
  }
  return { active, syntax }
}

/** Markdown, with the code of a fence read in the language the fence names. */
export const createProseExtension = (syntax: readonly MarkdownExtension[] = []): Extension =>
  markdown({ extensions: [...base, ...syntax], codeLanguages: LANGUAGES })
