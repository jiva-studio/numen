import type { ChangeDesc } from '@codemirror/state'
import { EditorView, WidgetType } from '@codemirror/view'
import type { EditorExtensionEntry, EditorWidget } from '@numen/plugin-sdk'

const mounted = new WeakMap<EditorExtensionEntry, Set<HTMLElement>>()

/** Let the active field finish composing while its editor can still accept changes. */
export function releaseWidgetFocus(owner: EditorExtensionEntry): void {
  for (const element of mounted.get(owner) ?? []) {
    const root = element.getRootNode()
    if (!(root instanceof Document || root instanceof ShadowRoot)) continue
    const active = root.activeElement
    if (active instanceof HTMLElement && element.contains(active)) active.blur()
  }
}

/** Keep DOM reuse within the registration that created the widget. */
export class RegisteredWidget extends WidgetType {
  constructor(
    readonly owner: EditorExtensionEntry,
    readonly handler: EditorWidget,
    readonly widget: WidgetType,
  ) {
    super()
  }

  private hasSameOwner(other: RegisteredWidget): boolean {
    return (
      this.owner === other.owner &&
      this.handler === other.handler &&
      this.widget.constructor === other.widget.constructor
    )
  }

  override eq(other: RegisteredWidget): boolean {
    return this.hasSameOwner(other) && this.widget.eq(other.widget)
  }

  override toDOM(view: EditorView): HTMLElement {
    const element = this.widget.toDOM(view)
    const elements = mounted.get(this.owner) ?? new Set<HTMLElement>()
    elements.add(element)
    mounted.set(this.owner, elements)
    return element
  }

  override updateDOM(element: HTMLElement, view: EditorView, previous: this): boolean {
    return this.hasSameOwner(previous) && this.widget.updateDOM(element, view, previous.widget)
  }

  override destroy(element: HTMLElement): void {
    mounted.get(this.owner)?.delete(element)
    this.widget.destroy(element)
  }

  override ignoreEvent(event: Event): boolean {
    return this.widget.ignoreEvent(event)
  }

  override get estimatedHeight(): number {
    return this.widget.estimatedHeight
  }

  override get lineBreaks(): number {
    return this.widget.lineBreaks
  }

  override coordsAt(element: HTMLElement, pos: number, side: number) {
    return this.widget.coordsAt(element, pos, side)
  }

  map(changes: ChangeDesc): RegisteredWidget {
    const widget = this.handler.map?.(this.widget, changes)
    return !widget || widget === this.widget
      ? this
      : new RegisteredWidget(this.owner, this.handler, widget)
  }
}
