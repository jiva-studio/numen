import { doc } from '@numen/ui'
import type {
  EditorRenderer,
  EditorRenderInput,
  Disposable,
  EditorExtensionEntry,
} from '@numen/plugin-sdk'
import { EditorView, WidgetType } from '@codemirror/view'

function revealSource(view: EditorView, element: HTMLElement, length: number): void {
  if (view.state.readOnly) return
  const start = view.posAtDOM(element)
  const anchor = Math.min(start + Math.floor(length / 2), view.state.doc.length)
  view.dispatch({ selection: { anchor }, scrollIntoView: true })
  view.focus()
}

function createScrollBlock(content: HTMLElement): HTMLElement {
  const block = doc.createElement('div')
  block.className = 'cm-scroll-block'
  content.className = 'cm-scroll-content'
  block.append(content)
  return block
}

// CodeMirror can reuse the same element for a new, equal widget.
const disposals = new WeakMap<HTMLElement, () => void>()

/** Each call owns its output until CodeMirror removes the widget. */
export class RenderWidget extends WidgetType {
  constructor(
    readonly owner: EditorExtensionEntry,
    readonly renderer: EditorRenderer,
    readonly input: EditorRenderInput,
  ) {
    super()
  }

  override eq(other: RenderWidget): boolean {
    return (
      this.owner === other.owner &&
      this.renderer === other.renderer &&
      this.input.source === other.input.source &&
      this.input.text === other.input.text &&
      this.input.path === other.input.path &&
      this.input.isReadOnly === other.input.isReadOnly
    )
  }

  toDOM(view: EditorView): HTMLElement {
    const isBlock = this.renderer.display === 'block'
    const element = doc.createElement(isBlock ? 'div' : 'span')
    const container = isBlock ? createScrollBlock(element) : element
    const controller = new AbortController()
    let result: Disposable | undefined
    const onClick = () => revealSource(view, element, this.input.source.length)
    container.addEventListener('click', onClick)
    disposals.set(container, () => {
      controller.abort()
      container.removeEventListener('click', onClick)
      result?.dispose()
    })
    const onReady = (value: Disposable | void) => {
      if (controller.signal.aborted) {
        value?.dispose()
        return
      }
      result = value ?? undefined
      view.requestMeasure()
    }
    const onError = (error: unknown) => {
      if (controller.signal.aborted) return
      element.textContent = this.input.source
      const message = doc.createElement('span')
      message.textContent = error instanceof Error ? error.message : String(error)
      element.append(' ', message)
      element.classList.add('cm-render-error')
      view.requestMeasure()
    }
    try {
      Promise.resolve(this.renderer.render(this.input, element, controller.signal)).then(
        onReady,
        onError,
      )
    } catch (error) {
      onError(error)
    }
    return container
  }

  override destroy(element: HTMLElement): void {
    const dispose = disposals.get(element)
    disposals.delete(element)
    dispose?.()
  }
}
