/** Shows the price of the chosen billing period and points Subscribe at the payment page of the chosen plan and period. */
export function initPricing(): void {
  const button = document.querySelector<HTMLAnchorElement>('.pricing__subscribe')
  const periods = document.querySelectorAll<HTMLInputElement>('.pricing__period-choice')
  const plans = document.querySelectorAll<HTMLInputElement>('.pricing__choice')
  if (!button || periods.length === 0) return

  const showPlan = (plan: HTMLInputElement, isYearly: boolean): void => {
    const row = plan.closest('.pricing__plan')
    const data = plan.dataset
    const period = isYearly ? 'Yearly' : 'Monthly'
    const billed = isYearly ? `billed ${data['billedYearly']} yearly` : 'billed monthly'
    row?.querySelector('[data-price]')?.replaceChildren(data[`price${period}`] ?? '')
    row?.querySelector('[data-billed]')?.replaceChildren(billed)
    if (plan.checked) button.href = data[`checkout${period}`] ?? '#pricing'
  }

  const apply = (): void => {
    const picked = document.querySelector<HTMLInputElement>('.pricing__period-choice:checked')
    for (const plan of plans) showPlan(plan, picked?.value === 'yearly')
  }

  for (const input of [...periods, ...plans]) input.addEventListener('change', apply)
  apply()
}
