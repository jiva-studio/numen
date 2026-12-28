import type { Ref } from 'vue'
import type { EditorSettings } from '@numen/plugin-sdk'
import { createTextView, type TextView } from './createTextView'

/** The text of a tab: in an editor once it is drawn, and held without one after the editor is removed. */
export interface TextScreen {
  getText(this: void): string
  /** Whether the keyboard composes a word, which a change of the text would cut. */
  isComposing(this: void): boolean
  /** Shows the text, and draws the editor for the first one. */
  show(this: void, text: string): void
  /** Draws the editor where none is drawn yet. */
  draw(this: void): void
  applySettings(this: void, settings: EditorSettings): void
  /** Destroys the editor and keeps its text. */
  remove(this: void): void
}

export interface TextScreenOptions {
  readonly host: Readonly<Ref<HTMLElement | null>>
  readonly settings: Readonly<Ref<EditorSettings | undefined>>
  readonly onEdit: () => void
}

export function createTextScreen({ host, settings, onEdit }: TextScreenOptions): TextScreen {
  let textView: TextView | null = null
  let heldText = ''
  let isRemoved = false

  const draw = (): void => {
    if (textView || isRemoved || !host.value) return
    textView = createTextView(host.value, heldText, settings.value, onEdit)
  }

  const getText = (): string => textView?.document.getText() ?? heldText

  return {
    getText,
    isComposing: () => textView?.document.isComposing() ?? false,
    show: (text) => {
      if (textView) {
        textView.document.replace(text)
        return
      }
      heldText = text
      draw()
    },
    draw,
    applySettings: (next) => textView?.applySettings(next),
    remove: () => {
      heldText = getText()
      isRemoved = true
      textView?.destroy()
      textView = null
    },
  }
}
