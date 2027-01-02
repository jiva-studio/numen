import type { Disposable } from '@numen/plugin-sdk'

interface Sheet {
  readonly style: HTMLStyleElement
  count: number
}

const sheets = new WeakMap<HTMLElement | ShadowRoot, Sheet>()

function retainSheet(target: HTMLElement | ShadowRoot, css: string): Disposable {
  let sheet = sheets.get(target)
  if (!sheet) {
    const style = target.ownerDocument.createElement('style')
    style.textContent = css
    target.append(style)
    sheet = { style, count: 0 }
    sheets.set(target, sheet)
  }
  sheet.count++
  return {
    dispose: () => {
      sheet.count--
      if (sheet.count > 0) return
      sheet.style.remove()
      sheets.delete(target)
    },
  }
}

/** Fonts belong to the document. Each shadow root needs its own layout rules. */
export function createMathStyles(css: string) {
  const faces = /@font-face\s*\{[^}]+\}/gu
  const fonts = css.match(faces)?.join('\n') ?? ''
  const layout = css.replace(faces, '')
  return (element: HTMLElement): Disposable => {
    const root = element.getRootNode()
    const head = element.ownerDocument.head
    const fontSheet = retainSheet(head, fonts)
    const layoutSheet = retainSheet(
      root instanceof ShadowRoot ? root : element.ownerDocument.body,
      layout,
    )
    return {
      dispose: () => {
        layoutSheet.dispose()
        fontSheet.dispose()
      },
    }
  }
}
