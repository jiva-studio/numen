/**
 * What each mark of the markdown is drawn as.
 *
 * is shown as it is written. Standing in it means a selection touches it, so
 * the getMarks are returned under the caret and nowhere else. Nothing here changes
 * the text: the file is what was typed, mark for mark.
 */
import { syntaxTree } from '@codemirror/language'
import type { EditorState, Range, Text } from '@codemirror/state'
import { Decoration, type DecorationSet, type WidgetType } from '@codemirror/view'
import type { SyntaxNode, SyntaxNodeRef } from '@lezer/common'
import { findChild } from '../../lib/extensions/address'
import { getGrid } from '../table/grid'
import { findHandler, hasBlockHandlers, type Match } from './handlers'
import { RegisteredWidget } from './registeredWidget'
import { RenderWidget } from './renderer'
import {
  BULLET,
  HEADING,
  HIDDEN,
  INLINE,
  createLineStyle,
  mark,
  CARET_ONLY,
} from '../../lib/live/styles'
import { isSelected } from '../../lib/live/selection'
import { Bullet, Picture, Rule } from './widgets'
import {
  drawWikilink,
  findDrawnWikilinks,
  isLinkSelected,
  isWithin,
} from '../../lib/live/wikilinks'
import type { Wikilink } from '../../lib/extensions/wikilink'

/** The nodes the markdown parser makes of the inner brackets of a wikilink. */
const LINK_NODES = new Set(['Link', 'LinkMark', 'LinkLabel', 'URL', 'LinkTitle'])

/** The block nodes that hold other blocks; a Table or a HorizontalRule is allowed only in these. */
const BLOCK_CONTAINERS = new Set([
  'Document',
  'Blockquote',
  'BulletList',
  'OrderedList',
  'ListItem',
])

/** The nodes that show other text in place of their address. */
const ADDRESSED = new Set(['Link', 'Image'])

const getParent = (node: SyntaxNodeRef): SyntaxNode => node.node.parent as SyntaxNode

/** A node drawn as whole lines. */
export interface BlockNode {
  readonly name: string
  readonly from: number
  readonly to: number
  readonly isPersistent?: boolean
}

/**
 * What is drawn between `from` and `to`.
 *
 * A widget replacing whole lines must come from the state; everything else is drawn
 * for the lines on screen. `pass` selects which of the two this pass collects.
 */
interface MarkSpan {
  readonly from: number
  readonly to: number
}

class MarkBuilder {
  readonly found: Range<Decoration>[] = []
  links: readonly Wikilink[] = []
  private readonly doc: Text
  private readonly blocks: boolean
  private readonly hasBlocks: boolean
  private readonly replaced: MarkSpan[] = []

  constructor(
    private readonly state: EditorState,
    pass: 'blocks' | 'getMarks',
  ) {
    this.doc = state.doc
    this.blocks = pass === 'blocks'
    this.hasBlocks = this.blocks && hasBlockHandlers(state)
  }

  private isOutsideSelection(node: SyntaxNodeRef): boolean {
    return !isSelected(this.state, node.from, node.to)
  }

  private isParentSelected(node: SyntaxNodeRef): boolean {
    const parent = getParent(node)
    return isSelected(this.state, parent.from, parent.to)
  }

  private hide(start: number, end: number): void {
    const after = this.doc.sliceString(end, end + 1) === ' ' ? end + 1 : end
    this.found.push(HIDDEN.range(start, after))
  }

  private eachLine(
    start: number,
    end: number,
    add: (pos: number, first: boolean, isLast: boolean) => void,
  ): void {
    for (let offset = start, first = true; ; first = false) {
      const row = this.doc.lineAt(offset)
      const isLast = row.to >= end
      add(row.from, first, isLast)
      if (isLast) break
      offset = row.to + 1
    }
  }

  private block(node: SyntaxNodeRef, widget: WidgetType): Range<Decoration> {
    return Decoration.replace({ widget, block: true }).range(
      this.doc.lineAt(node.from).from,
      this.doc.lineAt(node.to).to,
    )
  }

  takeBlock(node: SyntaxNodeRef): boolean | null {
    switch (node.name) {
      case 'HorizontalRule':
        if (this.blocks && this.isOutsideSelection(node))
          this.found.push(this.block(node, new Rule()))
        return false

      case 'Table':
        if (this.blocks) this.found.push(this.block(node, getGrid(this.state, node.node)))
        return false
    }
    return null
  }

  private createWidget(node: SyntaxNode, match: Match): WidgetType | undefined {
    const { handler, owner, input, fail } = match
    if ('render' in handler) return new RenderWidget(owner, handler, input)
    try {
      return new RegisteredWidget(owner, handler, handler.create(this.state, node))
    } catch (error) {
      fail(owner, error)
      return undefined
    }
  }

  private takeHandler(node: SyntaxNodeRef, match: Match): boolean {
    const { handler } = match
    const block = handler.display === 'block'
    if (!this.blocks) this.replaced.push({ from: node.from, to: node.to })
    if (this.blocks !== block) return false
    if (!('isPersistent' in handler && handler.isPersistent) && !this.isOutsideSelection(node))
      return false
    const widget = this.createWidget(node.node, match)
    if (widget) this.found.push(Decoration.replace({ widget, block }).range(node.from, node.to))
    return false
  }

  drawLinks(): void {
    for (const link of this.links) {
      if (this.replaced.some((span) => link.at < span.to && link.to > span.from)) continue
      this.found.push(...drawWikilink(link, isLinkSelected(this.state, link)))
    }
  }

  takeLine(node: SyntaxNodeRef): boolean | null {
    const heading = HEADING.exec(node.name)
    if (heading) {
      this.found.push(
        createLineStyle(`cm-heading cm-heading-${heading[1]}`).range(
          this.doc.lineAt(node.from).from,
        ),
      )
      return true
    }

    if (node.name === 'Blockquote') {
      this.eachLine(node.from, node.to, (pos) =>
        this.found.push(createLineStyle('cm-quote').range(pos)),
      )
      return true
    }

    if (node.name === 'FencedCode') {
      this.eachLine(node.from, node.to, (pos, first, isLast) => {
        const edge = `${first ? ' cm-code-first' : ''}${isLast ? ' cm-code-last' : ''}`
        this.found.push(createLineStyle(`cm-code${edge}`).range(pos))
      })
      return true
    }

    return null
  }

  takeWidget(node: SyntaxNodeRef): boolean | null {
    switch (node.name) {
      case 'ListMark': {
        if (BULLET.test(this.doc.sliceString(node.from, node.to)))
          this.found.push(Decoration.replace({ widget: new Bullet() }).range(node.from, node.to))
        return false
      }
    }
    return null
  }

  takeImage(node: SyntaxNodeRef): boolean | null {
    if (node.name !== 'Image') return null

    const address = findChild(node.node, 'URL')
    if (!address || !this.isOutsideSelection(node)) return true
    this.found.push(
      Decoration.replace({
        widget: new Picture(this.doc.sliceString(address.from, address.to)),
      }).range(node.from, node.to),
    )
    return false
  }

  private isCodeMarkHidden(node: SyntaxNodeRef): boolean {
    return getParent(node).name === 'InlineCode'
      ? !this.isParentSelected(node)
      : this.state.readOnly
  }

  getShyState(node: SyntaxNodeRef): boolean | null {
    if (node.name === 'URL' && !ADDRESSED.has(getParent(node).name)) {
      const isMarked = getParent(node).name === 'Autolink'
      this.found.push(
        mark(isMarked ? 'cm-address' : 'cm-link cm-address').range(node.from, node.to),
      )
      return false
    }

    if (CARET_ONLY.has(node.name)) {
      if (!this.isParentSelected(node)) this.found.push(HIDDEN.range(node.from, node.to))
      return false
    }

    if (node.name === 'CodeMark' || node.name === 'CodeInfo') {
      if (this.isCodeMarkHidden(node)) this.found.push(HIDDEN.range(node.from, node.to))
      return false
    }

    return null
  }

  isSpacedMark(node: SyntaxNodeRef): boolean | null {
    if (node.name === 'HeaderMark') {
      if (getParent(node).name.startsWith('Setext')) return false
      if (!this.isParentSelected(node)) this.hide(node.from, node.to)
      return false
    }

    if (node.name === 'QuoteMark') {
      if (!this.isParentSelected(node)) this.hide(node.from, node.to)
      return false
    }

    return null
  }

  takeInline(node: SyntaxNodeRef): boolean | null {
    const name = INLINE.get(node.name)
    if (!name) return null

    this.found.push(mark(name).range(node.from, node.to))
    return true
  }

  takeText(node: SyntaxNodeRef): boolean {
    return (
      this.takeLine(node) ??
      this.takeWidget(node) ??
      this.takeImage(node) ??
      this.getShyState(node) ??
      this.isSpacedMark(node) ??
      this.takeInline(node) ??
      true
    )
  }

  enter(node: SyntaxNodeRef): boolean {
    const match = findHandler(this.state, node)
    if (match) return this.takeHandler(node, match)
    const asBlock = this.takeBlock(node)
    if (asBlock !== null) return asBlock
    if (this.blocks) return this.hasBlocks || BLOCK_CONTAINERS.has(node.name)
    if (LINK_NODES.has(node.name) && isWithin(this.links, node.from, node.to)) return false

    return this.takeText(node)
  }
}

const build = (state: EditorState, span: MarkSpan, pass: 'blocks' | 'getMarks'): DecorationSet => {
  const builder = new MarkBuilder(state, pass)
  if (pass === 'getMarks') {
    builder.links = findDrawnWikilinks(state, span.from, span.to)
  }
  syntaxTree(state).iterate({
    from: span.from,
    to: span.to,
    enter: (node) => builder.enter(node),
  })
  builder.drawLinks()

  return Decoration.set(builder.found, true)
}

/** What is drawn inside the lines: the marks, and the widgets that replace them. */
export const getMarks = (state: EditorState, from: number, to: number) =>
  build(state, { from, to }, 'getMarks')

/** What is drawn in place of whole lines: a rule, a table. */
export const blockMarks = (state: EditorState) =>
  build(state, { from: 0, to: state.doc.length }, 'blocks')

/** The tables and rules of the document, in order, with the stretch each one is written in. */
export const findBlocks = (state: EditorState): BlockNode[] => {
  const found: BlockNode[] = []
  const hasBlocks = hasBlockHandlers(state)
  syntaxTree(state).iterate({
    enter: (node) => {
      const match = findHandler(state, node)
      if (match) {
        const { handler } = match
        if (handler.display === 'block')
          found.push({
            name: node.name,
            from: node.from,
            to: node.to,
            isPersistent: 'isPersistent' in handler && handler.isPersistent === true,
          })
        return false
      }
      if (node.name === 'Table') {
        found.push({ name: node.name, from: node.from, to: node.to, isPersistent: true })
        return false
      }
      if (node.name === 'HorizontalRule') {
        found.push({ name: node.name, from: node.from, to: node.to })
        // Stryker disable next-line BooleanLiteral: true descends into a Table or HorizontalRule, which has no Table or HorizontalRule below it
        return false
      }
      return hasBlocks || BLOCK_CONTAINERS.has(node.name)
    },
  })
  return found
}
