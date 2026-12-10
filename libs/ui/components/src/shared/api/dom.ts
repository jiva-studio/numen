/**
 * Browser platform ports: the window, the document, the navigator, the measurements of an element
 * and the clock. A module takes them from here.
 */
export const win: Window & typeof globalThis = globalThis.window

export const doc: Document = globalThis.document

export const nav: Navigator = globalThis.navigator

export const hasWindow = (): boolean => typeof globalThis.window !== 'undefined'

export const hasDocument = (): boolean => typeof globalThis.document !== 'undefined'

/** The inner size of the window now, and 800 by 600 where there is no window. */
export const measureWindow = (): { width: number; height: number } =>
  hasWindow()
    ? { width: globalThis.window.innerWidth, height: globalThis.window.innerHeight }
    : { width: 800, height: 600 }

export function measureElementRect(element: Element | Range): DOMRect {
  return element.getBoundingClientRect()
}

export function measureRect(el: Element): DOMRect
export function measureRect(el: Element | null | undefined): DOMRect | undefined
export function measureRect(el: Element | null | undefined): DOMRect | undefined {
  return el ? measureElementRect(el) : undefined
}

/**
 * The length a custom property holds on the element, in pixels, and 0 where it holds none. The
 * property has to be registered as a `<length>` for the browser to give it in pixels.
 */
export function measureLength(el: Element, property: string): number {
  const value = Number.parseFloat(globalThis.getComputedStyle(el).getPropertyValue(property))
  return Number.isFinite(value) ? value : 0
}

/** Milliseconds since the epoch. The only function that reads the wall clock; tests control it with fake timers. */
export function getNow(): number {
  return Date.now()
}

export const getCurrentDate = (): Date => new Date(getNow())
