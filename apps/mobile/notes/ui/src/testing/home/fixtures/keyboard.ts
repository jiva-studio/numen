/**
 * The on-screen keyboard over the phone screen of a story, at the outer edge of the page: the size the browser reports
 * and the pixels the keyboard takes.
 */
import { within } from 'storybook/test'

/**
 * What the phone does to the page: Android makes the page shorter by the keyboard, iOS leaves the page its size and
 * makes the visual viewport shorter.
 */
export type KeyboardEffect = 'shortens the page' | 'covers the page'

const KEYBOARD_SHARE = 0.42

const drawKeyboard = (phone: HTMLElement, height: number): void => {
  const keyboard = document.createElement('div')
  keyboard.dataset['testid'] = 'keyboard'
  keyboard.style.cssText = `position: fixed; inset: auto 0 0; z-index: 1000; block-size: ${height}px; background: var(--numen-edge)`
  phone.append(keyboard)
}

export const raiseKeyboard = (canvasElement: HTMLElement, effect: KeyboardEffect): void => {
  const phone = within(canvasElement).getByTestId('phone')
  const height = Math.round(innerHeight * KEYBOARD_SHARE)
  drawKeyboard(phone, height)
  if (effect === 'shortens the page') {
    phone.style.blockSize = `calc(100dvh - ${height}px)`
    window.dispatchEvent(new Event('resize'))
    return
  }
  const viewport = window.visualViewport
  if (!viewport) throw new Error('the browser has no visual viewport')
  Object.defineProperty(viewport, 'height', {
    configurable: true,
    get: () => innerHeight - height,
  })
  viewport.dispatchEvent(new Event('resize'))
}

/** Gives the visual viewport its own height back; the drawn keyboard goes with the story. */
export const lowerKeyboard = (): void => {
  if (window.visualViewport) Reflect.deleteProperty(window.visualViewport, 'height')
}
