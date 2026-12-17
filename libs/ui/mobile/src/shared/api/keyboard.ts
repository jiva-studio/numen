/**
 * The height the on-screen keyboard covers at the foot of the page, read from
 * the visual viewport. A component takes it as a parameter, so a test can
 * raise and lower a keyboard at will.
 */
export interface Keyboard {
  readonly getInset: () => number
  readonly watch: (run: () => void) => () => void
}

/** The keyboard of the browser; one without a visual viewport never covers the page. */
export const browserKeyboard: Keyboard = {
  getInset: () => {
    const viewport = globalThis.visualViewport
    if (!viewport) return 0
    return Math.max(0, globalThis.innerHeight - viewport.height - viewport.offsetTop)
  },
  watch: (run) => {
    const viewport = globalThis.visualViewport
    if (!viewport) return () => undefined
    viewport.addEventListener('resize', run)
    viewport.addEventListener('scroll', run)
    return () => {
      viewport.removeEventListener('resize', run)
      viewport.removeEventListener('scroll', run)
    }
  },
}
