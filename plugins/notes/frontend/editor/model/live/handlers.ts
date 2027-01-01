import { Facet, type EditorState, type Extension } from '@codemirror/state'
import type { SyntaxNode, SyntaxNodeRef } from '@lezer/common'
import {
  editorNotePath,
  type EditorExtensionEntry,
  type EditorRenderer,
  type EditorRenderInput,
  type EditorWidget,
} from '@numen/plugin-sdk'
import { findChild } from '../../lib/extensions/address'

type Handler = EditorRenderer | EditorWidget
type ReportFailure = (entry: EditorExtensionEntry, error: unknown) => void

interface Registration {
  readonly owner: EditorExtensionEntry
  readonly handler: Handler
  readonly fail: ReportFailure
}

export interface Match extends Registration {
  readonly input: EditorRenderInput
}

const handlers = Facet.define<
  ReadonlyMap<string, Registration[]>,
  ReadonlyMap<string, Registration[]>
>({
  combine: (values) => values[0] ?? new Map(),
})

export function createHandlers(
  entries: readonly EditorExtensionEntry[],
  fail: ReportFailure,
): Extension | undefined {
  const byNode = new Map<string, Registration[]>()
  for (const owner of entries) {
    for (const handler of [...(owner.renderers ?? []), ...(owner.widgets ?? [])]) {
      const group = byNode.get(handler.node) ?? []
      group.push({ owner, handler, fail })
      byNode.set(handler.node, group)
    }
  }
  return byNode.size ? handlers.of(byNode) : undefined
}

export function hasChangedHandlers(before: EditorState, after: EditorState): boolean {
  return (
    before.facet(handlers) !== after.facet(handlers) ||
    before.facet(editorNotePath) !== after.facet(editorNotePath)
  )
}

function getInput(state: EditorState, node: SyntaxNode): EditorRenderInput {
  const source = state.sliceDoc(node.from, node.to)
  const input = {
    source,
    text: source,
    path: state.facet(editorNotePath),
    isReadOnly: state.readOnly,
  }
  if (node.name !== 'FencedCode') return { ...input, language: '' }
  const info = findChild(node, 'CodeInfo')
  const language = info ? state.sliceDoc(info.from, info.to).trim().split(/\s+/u)[0] : ''
  const text = node
    .getChildren('CodeText')
    .map((part) => state.sliceDoc(part.from, part.to))
    .join('')
  return { ...input, language: language?.toLowerCase() ?? '', text }
}

export function findHandler(state: EditorState, node: SyntaxNodeRef): Match | undefined {
  const group = state.facet(handlers).get(node.name)
  if (!group) return undefined
  const input = getInput(state, node.node)
  for (const registration of group) {
    const { handler, owner, fail } = registration
    if (handler.language !== undefined && handler.language.toLowerCase() !== input.language)
      continue
    try {
      if (!handler.canRender || handler.canRender(input)) return { ...registration, input }
    } catch (error) {
      fail(owner, error)
    }
  }
  return undefined
}

export function hasBlockHandlers(state: EditorState): boolean {
  for (const group of state.facet(handlers).values()) {
    if (group.some(({ handler }) => handler.display === 'block')) return true
  }
  return false
}
