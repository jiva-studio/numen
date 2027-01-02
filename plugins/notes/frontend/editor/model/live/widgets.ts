/**
 * What is rendered in place of a mark.
 *
 * A widget holds only what it renders. Its current position is read from the
 * editor when it acts, so a widget kept from an earlier render still writes at
 * the correct position.
 */
import { doc } from '@numen/ui'
import { WidgetType } from '@codemirror/view'

/** The disc a bullet list is marked by. */
export class Bullet extends WidgetType {
  override eq() {
    return true
  }

  toDOM() {
    const dot = doc.createElement('span')
    dot.className = 'cm-bullet'
    dot.textContent = '•'
    return dot
  }
}

/** The horizontal rule that a `---` renders. */
export class Rule extends WidgetType {
  override eq() {
    return true
  }

  toDOM() {
    const rule = doc.createElement('div')
    rule.className = 'cm-rule'
    rule.appendChild(doc.createElement('hr'))
    return rule
  }
}
