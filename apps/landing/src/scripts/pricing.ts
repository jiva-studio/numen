/** Points the Subscribe button at the payment page of the plan that is chosen, and names the plan on it. */
export function initPricing(): void {
  const button = document.querySelector<HTMLAnchorElement>('.pricing__subscribe')
  const label = button?.querySelector('.pricing__subscribe-plan')
  if (!button || !label) return
  for (const choice of document.querySelectorAll<HTMLInputElement>('.pricing__choice')) {
    const apply = (): void => {
      button.href = choice.dataset['checkout'] ?? '#pricing'
      label.textContent = choice.dataset['label'] ?? ''
    }
    choice.addEventListener('change', apply)
    if (choice.checked) apply()
  }
}
