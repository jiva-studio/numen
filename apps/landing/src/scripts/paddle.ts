/**
 * Paddle.js on the page. Paddle.Initialize also opens the checkout of a `_ptxn` transaction in the address, which is how a
 * purchase started in the app reaches its checkout: the default payment link of the Paddle account is /sync.
 */
const PADDLE_JS = 'https://cdn.paddle.com/paddle/v2/paddle.js'

export type PaddleEnvironment = 'sandbox' | 'production'

interface PricePreviewLine {
  price: { id: string }
  formattedTotals: { total: string }
}

/** How the overlay checkout looks: one page, in the theme of the site. */
interface CheckoutLook {
  variant: 'one-page'
  theme: 'light' | 'dark'
}

/** The part of Paddle.js the site calls. */
export interface Paddle {
  Environment: { set(environment: 'sandbox'): void }
  Initialize(options: { token: string; checkout?: { settings: CheckoutLook } }): void
  PricePreview(request: {
    items: { priceId: string; quantity: number }[]
  }): Promise<{ data: { details: { lineItems: PricePreviewLine[] } } }>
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

/** Returns Paddle's formatted total of each price, by price id. */
export async function getFormattedTotals(
  paddle: Paddle,
  priceIds: string[],
): Promise<Map<string, string>> {
  const preview = await paddle.PricePreview({
    items: priceIds.map((priceId) => ({ priceId, quantity: 1 })),
  })
  return new Map(
    preview.data.details.lineItems.map((line) => [line.price.id, line.formattedTotals.total]),
  )
}

function getCheckoutLook(): CheckoutLook {
  const theme = document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light'
  return { variant: 'one-page', theme }
}
