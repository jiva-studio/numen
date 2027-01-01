import type { Disposable } from '@numen/plugin-sdk'

/** A document supplies the fonts of its shadow roots. Each formula holds one use of the sheet. */
export function createFontSheet() {
  let sheet: HTMLStyleElement | undefined
  let count = 0
  return (owner: Document, css: string): Disposable => {
    if (!sheet) {
      sheet = owner.createElement('style')
      sheet.textContent = css.match(/@font-face\s*\{[^}]+\}/gu)?.join('\n') ?? ''
      owner.head.append(sheet)
    }
    count++
    return {
      dispose: () => {
        count--
        if (count > 0) return
        sheet?.remove()
        sheet = undefined
      },
    }
  }
}
