import { getCheckoutPagePath, readStartedCheckout, writeStartedCheckout } from './checkout'
import { getCheckoutErrorText, startCheckout } from './syncBilling'

type Period = 'monthly' | 'yearly'

/**
 * Shows the monthly price of the chosen billing period, with the yearly total for a yearly plan, and opens the checkout
 * page of the chosen plan and period on Subscribe.
 */
export function initPricing(serverUrl: string): void {
  const button = document.querySelector<HTMLButtonElement>('.pricing__subscribe')
  const error = document.querySelector<HTMLDialogElement>('[data-pricing-error]')
  const errorText = error?.querySelector<HTMLElement>('[data-pricing-error-text]')
  const periods = document.querySelectorAll<HTMLInputElement>('.pricing__period-choice')
  const plans = [...document.querySelectorAll<HTMLInputElement>('.pricing__choice')]
  if (!button || !error || !errorText || periods.length === 0) return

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
    errorText.textContent = text
    error.showModal()
  }

  error.addEventListener('click', (event) => {
    if (event.target === error) error.close()
  })

  const subscribe = async (): Promise<void> => {
    const plan = plans.find((one) => one.checked)
    const priceId = plan?.dataset[`${getPeriod()}PriceId`]
    if (!priceId) return
    const started = readStartedCheckout(() => sessionStorage, priceId)
    if (started) return location.assign(getCheckoutPagePath(started))
    button.disabled = true
    try {
      const result = await startCheckout(serverUrl, priceId)
      if (!result.ok) return showError(getCheckoutErrorText(result))
      writeStartedCheckout(() => sessionStorage, priceId, result.value)
      location.assign(getCheckoutPagePath(result.value))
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
