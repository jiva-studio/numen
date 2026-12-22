import { getCheckoutPagePath, readStartedCheckout, writeStartedCheckout } from './checkout'
import { getCheckoutErrorText, startCheckout } from './syncBilling'

type Period = 'monthly' | 'yearly'

/**
 * Shows the monthly price of the chosen billing period, with the yearly total for a yearly plan, and opens the checkout
 * page of a plan and the chosen period on its Subscribe button.
 */
export function initPricing(serverUrl: string): void {
  const buttons = [...document.querySelectorAll<HTMLButtonElement>('.pricing__subscribe')]
  const error = document.querySelector<HTMLDialogElement>('[data-pricing-error]')
  const errorText = error?.querySelector<HTMLElement>('[data-pricing-error-text]')
  const periods = document.querySelectorAll<HTMLInputElement>('.pricing__period-choice')
  if (buttons.length === 0 || !error || !errorText || periods.length === 0) return

  const getPeriod = (): Period =>
    document.querySelector<HTMLInputElement>('.pricing__period-choice:checked')?.value === 'yearly'
      ? 'yearly'
      : 'monthly'

  const apply = (): void => {
    const period = getPeriod()
    for (const button of buttons) {
      const row = button.closest('.pricing__plan')
      row?.querySelector('[data-price]')?.replaceChildren(button.dataset[`${period}Price`] ?? '')
      row?.querySelector('[data-billed]')?.replaceChildren(
        period === 'yearly' ? `billed ${button.dataset['billedYearly'] ?? ''} yearly` : 'billed monthly',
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

  const subscribe = async (button: HTMLButtonElement): Promise<void> => {
    const priceId = button.dataset[`${getPeriod()}PriceId`]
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

  for (const input of periods) input.addEventListener('change', apply)
  for (const button of buttons) {
    button.addEventListener('click', () => {
      subscribe(button).catch(() => showError(getCheckoutErrorText({ error: 'unexpected' })))
    })
  }
  apply()
}
