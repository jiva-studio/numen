/**
 * Paddle.js on the checkout page. Every checkout opens inline, in the element of class CHECKOUT_FRAME. Paddle.Initialize
 * also opens the checkout of a `_ptxn` transaction in the address with the same settings, which is how a purchase
 * started in the app reaches its checkout.
 */
const PADDLE_JS = 'https://cdn.paddle.com/paddle/v2/paddle.js'

export const CHECKOUT_FRAME = 'checkout-frame'

/** The height of the one-page card checkout once Paddle has drawn it, so the frame does not grow under the buyer. */
const FRAME_INITIAL_HEIGHT = 820

export type PaddleEnvironment = 'sandbox' | 'production'

export type Theme = 'light' | 'dark'

/** How an inline checkout looks: one page, in the theme of the site, in a frame that fills its element. */
export interface InlineSettings {
  displayMode: 'inline'
  variant: 'one-page'
  theme: Theme
  frameTarget: string
  frameInitialHeight: number
  frameStyle: string
  successUrl?: string
}

/** The part of a Paddle.js checkout event the site reads; Paddle documents the rest of `data`. */
export interface PaddleEvent {
  name?: string
  data?: unknown
}

/** The part of Paddle.js the site calls. */
export interface Paddle {
  Environment: { set(environment: 'sandbox'): void }
  Initialize(options: {
    token: string
    eventCallback: (event: PaddleEvent) => void
    checkout: { settings: InlineSettings }
  }): void
  Checkout: { open(options: { transactionId: string; settings: InlineSettings }): void; close(): void }
}

declare global {
  interface Window {
    Paddle?: Paddle
  }
}

/** Returns the settings of an inline checkout in the theme, returning to successUrl when one is given. */
export function getInlineSettings(theme: Theme, successUrl?: string): InlineSettings {
  const settings: InlineSettings = {
    displayMode: 'inline',
    variant: 'one-page',
    theme,
    frameTarget: CHECKOUT_FRAME,
    frameInitialHeight: FRAME_INITIAL_HEIGHT,
    frameStyle:
      'width: 100%; min-width: 286px; background-color: transparent; border: none; transition: height 0.25s ease;',
  }
  return successUrl ? { ...settings, successUrl } : settings
}

/** Sets the environment of Paddle.js and initializes it for inline checkouts that report their events to onEvent. */
export function initializePaddle(
  paddle: Paddle,
  options: {
    environment: PaddleEnvironment
    token: string
    theme: Theme
    onEvent: (event: PaddleEvent) => void
  },
): void {
  if (options.environment === 'sandbox') paddle.Environment.set('sandbox')
  paddle.Initialize({
    token: options.token,
    eventCallback: options.onEvent,
    checkout: { settings: getInlineSettings(options.theme) },
  })
}

/** Loads Paddle.js and initializes it; undefined when the script does not load. */
export function loadPaddle(options: {
  environment: PaddleEnvironment
  token: string
  theme: Theme
  onEvent: (event: PaddleEvent) => void
}): Promise<Paddle | undefined> {
  return new Promise((resolve) => {
    const script = document.createElement('script')
    script.src = PADDLE_JS
    script.addEventListener('error', () => resolve(undefined))
    script.addEventListener('load', () => {
      const paddle = window.Paddle
      if (!paddle) return resolve(undefined)
      initializePaddle(paddle, options)
      resolve(paddle)
    })
    document.head.append(script)
  })
}
