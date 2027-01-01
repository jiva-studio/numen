import { syntaxTree } from '@codemirror/language'
import { Prec, StateEffect, StateField, type EditorState, type Range } from '@codemirror/state'
import { Decoration, EditorView, WidgetType, type DecorationSet } from '@codemirror/view'
import { doc } from '@numen/ui'
import { editorLivePreview } from '@numen/plugin-sdk'
import { readHeader } from '../lib/header'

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

function drawTitle(
  state: EditorState,
  from: number,
  to: number,
  label: string,
  isFoldable: boolean,
  isClosed: boolean,
) {
  const isEditing =
    !state.readOnly && state.selection.ranges.some((range) => range.from <= to && range.to >= from)
  if (isEditing && !isClosed) return
  const widget = new Title(label, isFoldable, isClosed)
  return Decoration.replace({ widget }).range(from, to)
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
      const isFoldable = header.isFoldable && node.to > line.to
      if (toggled.has(line.from)) active.add(line.from)
      const isClosed = isFoldable && header.isClosed !== toggled.has(line.from)
      const end = from + header.marker.length
      const label = end === line.to ? `${header.icon} ${header.name}` : header.icon
      const title = drawTitle(state, from, end, label, isFoldable, isClosed)
      if (title) marks.push(title)
      marks.push(Decoration.line({ class: 'cm-callout' }).range(line.from))
      if (isClosed) {
        hidden.push(Decoration.replace({ block: true }).range(line.to, node.to))
        return false
      }
    },
  })
  const folded = Decoration.set(hidden, true)
  return { marks: Decoration.set([...marks, ...hidden], true), hidden: folded, toggled: active }
}

export const calloutState = StateField.define<Callouts>({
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
  ],
})
