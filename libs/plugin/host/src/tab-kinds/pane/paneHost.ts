/**
 * What a pane of a plugin view takes from the window: the path its state names as `path`, its layout,
 * and the stylesheets of the window.
 */
import { createSheet } from '../../styles'

/** The path a tab state names as `path`; the state is the plugin's own, so its shape is checked. */
export function parseStatePath(state: unknown): string {
  if (typeof state !== 'object' || state === null) return ''
  const path = 'path' in state ? Reflect.get(state, 'path') : undefined
  return typeof path === 'string' ? path : ''
}

/** The one rule of the layout of a pane: the wrapper, the shadow host and the container fill the pane and shrink with it. */
export const PANE_LAYOUT_STYLE =
  ':host, .plugin-pane-wrapper, .plugin-view-container { display: flex; flex-direction: column; flex: 1 1 0%; width: 100%; height: 100%; min-width: 0; min-height: 0; }'

/** Constructed copies of the window's own sheets, by the sheet they copy. */
const hostSheetCopies = new WeakMap<CSSStyleSheet, CSSStyleSheet>()

function copyHostSheet(sheet: CSSStyleSheet): CSSStyleSheet | undefined {
  const cached = hostSheetCopies.get(sheet)
  if (cached) return cached
  let text: string
  try {
    text = [...sheet.cssRules].map((rule) => rule.cssText).join('\n')
    if (sheet.media.length > 0) text = `@media ${sheet.media.mediaText} {\n${text}\n}`
  } catch {
    return undefined
  }
  const copy = createSheet(text, sheet.href ?? undefined)
  // Stryker disable next-line ConditionalExpression: WeakMap lookup checks truthiness of cached sheet
  if (copy) hostSheetCopies.set(sheet, copy)
  return copy
}

/**
 * CodeMirror prefixes every class it generates with U+037C and writes the rules of an editor drawn
 * in the window into the window's head. An editor in a pane adds the same rules to its own shadow
 * root, so a copy of the window's set, adopted after them, would override the theme of that editor.
 */
const CODE_EDITOR_CLASS_PREFIX = '.\u037c'

function isCodeEditorSheet(sheet: CSSStyleSheet): boolean {
  let hasEditorRule = false
  try {
    for (const rule of sheet.cssRules) {
      if (!(rule instanceof CSSStyleRule)) continue
      if (!rule.selectorText.includes(CODE_EDITOR_CLASS_PREFIX)) return false
      hasEditorRule = true
    }
  } catch {
    return false
  }
  return hasEditorRule
}

function copyHostSheets(): CSSStyleSheet[] | undefined {
  const copies: CSSStyleSheet[] = []
  for (const sheet of [...document.styleSheets]) {
    if (sheet.disabled) continue
    const owner = sheet.ownerNode
    if (owner instanceof Element && owner.hasAttribute('data-plugin-id')) continue
    if (owner instanceof Element && !owner.closest('head')) continue
    if (isCodeEditorSheet(sheet)) continue
    const copy = copyHostSheet(sheet)
    if (!copy) return undefined
    copies.push(copy)
  }
  return copies
}

export function adoptHostStyles(shadowRoot: ShadowRoot): void {
  // Stryker disable next-line ConditionalExpression,EqualityOperator,StringLiteral: JSDOM always defines document
  if (typeof document === 'undefined') return
  const copies = 'adoptedStyleSheets' in shadowRoot ? copyHostSheets() : undefined
  if (copies) {
    shadowRoot.adoptedStyleSheets = [...copies, ...shadowRoot.adoptedStyleSheets]
    return
  }
  const hostStyles = document.querySelectorAll<HTMLStyleElement | HTMLLinkElement>(
    'head style:not([data-plugin-id]), head link[rel="stylesheet"]:not([data-plugin-id])',
  )
  for (const node of hostStyles) {
    if (node instanceof HTMLStyleElement && node.sheet && isCodeEditorSheet(node.sheet)) continue
    shadowRoot.appendChild(node.cloneNode(true))
  }
}

/**
 * The attributes of the root of the page that a shadow host carries too. `:root` matches nothing
 * in a shadow tree, so a rule of the window's sheets gated on one of them names `:host()` beside it.
 */
const ROOT_ATTRIBUTES = ['data-scroll-bars']

/** Copies the attributes of the root onto a shadow host now and whenever the root's change, until the returned stop. */
export function followRootAttributes(host: HTMLElement): () => void {
  const root = document.documentElement
  const copy = () => {
    for (const name of ROOT_ATTRIBUTES) {
      const value = root.getAttribute(name)
      if (value === null) host.removeAttribute(name)
      else host.setAttribute(name, value)
    }
  }
  copy()
  const observer = new MutationObserver(copy)
  observer.observe(root, { attributes: true, attributeFilter: ROOT_ATTRIBUTES })
  return () => observer.disconnect()
}
