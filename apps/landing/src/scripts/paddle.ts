/**
 * Paddle.js on the page. Paddle.Initialize also opens the checkout of a `_ptxn` transaction in the address, which is how a
 * purchase started in the app reaches its checkout: the default payment link of the Paddle account is /sync.
 */
const PADDLE_JS = 'https://cdn.paddle.com/paddle/v2/paddle.js'

export type PaddleEnvironment = 'sandbox' | 'production'

/** How the overlay checkout looks: one page, in the theme of the site. */
interface CheckoutLook {
  variant: 'one-page'
  theme: 'light' | 'dark'
}

/** The part of Paddle.js the site calls. */
export interface Paddle {
  Environment: { set(environment: 'sandbox'): void }
  Initialize(options: { token: string; checkout?: { settings: CheckoutLook } }): void
  Checkout: { open(options: { transactionId: string; settings: { successUrl: string } }): void }
}

declare global {
  interface Window {
    Paddle?: Paddle
  }
}

/** Loads Paddle.js and initializes it for the environment; undefined when the script does not load. */
export function loadPaddle(
  environment: PaddleEnvironment,
  token: string,
): Promise<Paddle | undefined> {
  return new Promise((resolve) => {
    const script = document.createElement('script')
    script.src = PADDLE_JS
    script.addEventListener('error', () => resolve(undefined))
    script.addEventListener('load', () => {
      const paddle = window.Paddle
      if (!paddle) return resolve(undefined)
      if (environment === 'sandbox') paddle.Environment.set('sandbox')
      paddle.Initialize({ token, checkout: { settings: getCheckoutLook() } })
      resolve(paddle)
    })
    document.head.append(script)
  })
}

function getCheckoutLook(): CheckoutLook {
  const theme = document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light'
  return { variant: 'one-page', theme }
}
