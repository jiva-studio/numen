import type { Paddle } from './paddle'
import { getCheckoutErrorText, getSuccessUrl, startCheckout } from './syncBilling'

type Period = 'monthly' | 'yearly'

const PADDLE_MISSING_TEXT = 'The checkout could not load. Reload the page and try again.'

/**
 * Shows the monthly price of the chosen billing period, with the yearly total for a yearly plan, and opens the Paddle
 * checkout of the chosen plan and period on Subscribe.
 */
export function initPricing(options: {
  paddle: Promise<Paddle | undefined>
  serverUrl: string
}): void {
  const button = document.querySelector<HTMLButtonElement>('.pricing__subscribe')
  const error = document.querySelector<HTMLElement>('[data-pricing-error]')
  const periods = document.querySelectorAll<HTMLInputElement>('.pricing__period-choice')
  const plans = [...document.querySelectorAll<HTMLInputElement>('.pricing__choice')]
  if (!button || !error || periods.length === 0) return

  const getPeriod = (): Period =>
    document.querySelector<HTMLInputElement>('.pricing__period-choice:checked')?.value === 'yearly'
      ? 'yearly'
      : 'monthly'

  const apply = (): void => {
    const period = getPeriod()
    for (const plan of plans) {
      const row = plan.closest('.pricing__plan')
      row?.querySelector('[data-price]')?.replaceChildren(plan.dataset[`${period}Price`] ?? '')
      row?.querySelector('[data-billed]')?.replaceChildren(
        period === 'yearly' ? `billed ${plan.dataset['billedYearly'] ?? ''} yearly` : 'billed monthly',
      )
    }
  }

  const showError = (text: string): void => {
    error.textContent = text
    error.hidden = false
  }

  const subscribe = async (): Promise<void> => {
    const plan = plans.find((one) => one.checked)
    const priceId = plan?.dataset[`${getPeriod()}PriceId`]
    if (!priceId) return
    error.hidden = true
    button.disabled = true
    try {
      const paddle = await options.paddle
      if (!paddle) return showError(PADDLE_MISSING_TEXT)
      const result = await startCheckout(options.serverUrl, priceId)
      if (!result.ok) return showError(getCheckoutErrorText(result))
      paddle.Checkout.open({
        transactionId: result.value,
        settings: { successUrl: getSuccessUrl(options.serverUrl, result.value) },
      })
    } finally {
      button.disabled = false
    }
  }

  for (const input of [...periods, ...plans]) input.addEventListener('change', apply)
  button.addEventListener('click', () => {
    subscribe().catch(() => showError(getCheckoutErrorText({ error: 'unexpected' })))
  })
  apply()
}
