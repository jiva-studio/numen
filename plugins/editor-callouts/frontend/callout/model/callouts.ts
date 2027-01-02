import { syntaxTree } from '@codemirror/language'
import {
  EditorState,
  Prec,
  StateEffect,
  StateField,
  type Range,
  type Transaction,
} from '@codemirror/state'
import { Decoration, EditorView, WidgetType, type DecorationSet } from '@codemirror/view'
import { doc } from '@numen/ui'
import { editorLivePreview } from '@numen/plugin-sdk'
import { readHeader, type Header } from '../lib/header'

const toggle = StateEffect.define<number>({ map: (position, changes) => changes.mapPos(position) })

class Title extends WidgetType {
  constructor(
    readonly label: string,
    readonly isFoldable: boolean,
    readonly isClosed: boolean,
  ) {
    super()
  }

  override eq(other: Title): boolean {
    return (
      this.label === other.label &&
      this.isClosed === other.isClosed &&
      this.isFoldable === other.isFoldable
    )
  }

  toDOM(view: EditorView): HTMLElement {
    const title = doc.createElement(this.isFoldable ? 'button' : 'span')
    title.className = 'cm-callout-title'
    title.textContent = this.label
    if (title instanceof HTMLButtonElement) {
      title.type = 'button'
      title.setAttribute('aria-expanded', String(!this.isClosed))
      title.addEventListener('click', () => {
        const position = view.state.doc.lineAt(view.posAtDOM(title)).from
        view.dispatch({ effects: toggle.of(position) })
      })
    }
    return title
  }
}

interface Callouts {
  readonly marks: DecorationSet
  readonly toggled: ReadonlySet<number>
  readonly hidden: DecorationSet
}

function drawTitle(state: EditorState, from: number, header: Header, isClosed: boolean) {
  const to = from + header.marker.length
  const isEditing =
    !state.readOnly && state.selection.ranges.some((range) => range.from <= to && range.to >= from)
  if (isEditing) return
  const label = to === state.doc.lineAt(from).to ? `${header.icon} ${header.name}` : header.icon
  const widget = new Title(label, header.isFoldable, isClosed)
  return Decoration.replace({ widget }).range(from, to)
}

function getQuotePrefix(text: string): string {
  return /^(?:\s*>)+\s*/u.exec(text)?.[0] ?? ''
}

function getBodyEnd(state: EditorState, first: number, end: number) {
  const title = state.doc.line(first)
  const depth = getQuotePrefix(title.text).split('>').length
  let last = title.to
  while (last < end) {
    const next = state.doc.lineAt(last + 1)
    if (getQuotePrefix(next.text).split('>').length < depth) break
    last = next.to
  }
  return last
}

function drawCallouts(state: EditorState, toggled: ReadonlySet<number>): Callouts {
  if (!state.facet(editorLivePreview)) {
    return { marks: Decoration.none, hidden: Decoration.none, toggled }
  }
  const marks: Range<Decoration>[] = []
  const hidden: Range<Decoration>[] = []
  const active = new Set<number>()
  syntaxTree(state).iterate({
    enter(node) {
      if (node.name !== 'Blockquote') return
      const line = state.doc.lineAt(node.from)
      const text = state.sliceDoc(node.from, line.to)
      const prefix = /^>\s*/u.exec(text)?.[0].length ?? 0
      const header = readHeader(text.slice(prefix))
      if (!header) return
      const from = node.from + prefix
      const end = getBodyEnd(state, line.number, node.to)
      const isFoldable = header.isFoldable && end > line.to
      if (toggled.has(line.from)) active.add(line.from)
      const isClosed = isFoldable && header.isClosed !== toggled.has(line.from)
      const title = drawTitle(state, from, { ...header, isFoldable }, isClosed)
      if (title) marks.push(title)
      const kind = header.name.toLowerCase()
      marks.push(Decoration.line({ class: `cm-callout cm-callout-${kind}` }).range(line.from))
      if (isClosed) {
        // The title keeps its line break during native text input.
        hidden.push(Decoration.replace({ block: true, inclusive: false }).range(line.to + 1, end))
        return false
      }
    },
  })
  const folded = Decoration.set(hidden, true)
  return { marks: Decoration.set([...marks, ...hidden], true), hidden: folded, toggled: active }
}

function hasFoldedEnd(state: EditorState) {
  const end = state.doc.length
  let isFoldedEnd = false
  state.field(calloutState).hidden.between(end, end, (_, to) => {
    isFoldedEnd = to === end
  })
  return isFoldedEnd
}

function insertLineAfterCallout(tr: Transaction) {
  if (!tr.docChanged || !tr.isUserEvent('input')) return tr
  const { doc, selection } = tr.startState
  const end = doc.length
  if (!selection.main.empty || selection.main.head !== end) return tr
  if (!tr.changes.touchesRange(end) || !hasFoldedEnd(tr.startState)) return tr
  if (tr.newDoc.length <= end || tr.newDoc.sliceString(end, end + 1) === '\n') return tr
  return [tr, { changes: { from: end, insert: '\n' }, sequential: true }]
}

function getBreakStart(tr: Transaction, at: number): number | undefined {
  if (!tr.docChanged || !tr.isUserEvent('input') || tr.isUserEvent('input.paste')) return
  const { selection } = tr.startState
  if (!selection.main.empty || selection.ranges.length !== 1) return
  let start: number | undefined
  tr.changes.iterChangedRanges((from, to, newFrom, newTo) => {
    if (to !== at || !/^\n(?:[ \t]*>)*[ \t]*$/u.test(tr.newDoc.sliceString(newFrom, newTo))) return
    if (/^\s*$/u.test(tr.startState.sliceDoc(from, to))) start = from
  })
  return start
}

function moveBreakAfterBody(tr: Transaction) {
  const at = tr.startState.selection.main.head
  const start = getBreakStart(tr, at)
  if (start === undefined) return tr
  const line = tr.startState.doc.lineAt(at)
  const body = tr.startState.field(calloutState).hidden.iter(line.to + 1)
  if (body.from !== line.to + 1) return tr
  const prefix = getQuotePrefix(line.text).length
  const header = readHeader(line.text.slice(prefix))
  if (!header) return tr
  const markerEnd = line.from + prefix + header.marker.trimEnd().length
  if (at < markerEnd) {
    return {
      changes: { from: line.from, insert: '\n' },
      selection: { anchor: line.from },
      userEvent: 'input',
      scrollIntoView: true,
    }
  }
  const split = Math.max(markerEnd, start)
  const tail = tr.startState.sliceDoc(at, line.to)
  const separator = /^\s*>/u.test(tail) ? '\n\n' : '\n'
  return {
    changes: [
      { from: split, to: line.to },
      { from: body.to, insert: separator + tail },
    ],
    selection: { anchor: body.to + separator.length - (line.to - split) },
    userEvent: 'input',
    scrollIntoView: true,
  }
}

function onCompositionStart(_event: CompositionEvent, view: EditorView) {
  const { doc, selection, readOnly } = view.state
  if (readOnly || !selection.main.empty || selection.main.head !== doc.length) return
  if (!hasFoldedEnd(view.state)) return
  view.dispatch({
    changes: { from: doc.length, insert: '\n' },
    selection: { anchor: doc.length + 1 },
  })
}

function revealBeforeDelete(tr: Transaction) {
  if (!tr.isUserEvent('delete') || tr.startState.selection.ranges.some((range) => !range.empty)) {
    return tr
  }
  const { hidden } = tr.startState.field(calloutState)
  if (!hidden.size) return tr
  const effects: StateEffect<number>[] = []
  tr.changes.iterChangedRanges((start, end) => {
    hidden.between(start, end, (from) => {
      effects.push(toggle.of(tr.startState.doc.lineAt(from - 1).from))
    })
  })
  return effects.length ? { effects } : tr
}

export const calloutState: StateField<Callouts> = StateField.define<Callouts>({
  create: (state) => drawCallouts(state, new Set()),
  update: (before, tr) => {
    if (
      !tr.docChanged &&
      !tr.selection &&
      !tr.effects.some((effect) => effect.is(toggle)) &&
      tr.startState.readOnly === tr.state.readOnly &&
      tr.startState.facet(editorLivePreview) === tr.state.facet(editorLivePreview) &&
      syntaxTree(tr.startState) === syntaxTree(tr.state)
    )
      return before
    const toggled = new Set([...before.toggled].map((pos) => tr.changes.mapPos(pos, 1)))
    for (const effect of tr.effects) {
      if (!effect.is(toggle)) continue
      if (!toggled.delete(effect.value)) toggled.add(effect.value)
    }
    return drawCallouts(tr.state, toggled)
  },
  provide: (field) => [
    Prec.high(EditorView.decorations.from(field, (state) => state.marks)),
    EditorView.atomicRanges.of((view) => view.state.field(field).hidden),
    EditorState.transactionFilter.of(revealBeforeDelete),
    EditorState.transactionFilter.of(moveBreakAfterBody),
    EditorView.domEventHandlers({ compositionstart: onCompositionStart }),
    EditorState.transactionFilter.of(insertLineAfterCallout),
  ],
})
