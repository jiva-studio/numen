/** Points the Subscribe button at the payment page of the plan that is chosen. */
export function initPricing(): void {
  const button = document.querySelector<HTMLAnchorElement>('.pricing__subscribe')
  if (!button) return
  for (const choice of document.querySelectorAll<HTMLInputElement>('.pricing__choice')) {
    const apply = (): void => {
      button.href = choice.dataset['checkout'] ?? '#pricing'
    }
    choice.addEventListener('change', apply)
    if (choice.checked) apply()
  }
}
