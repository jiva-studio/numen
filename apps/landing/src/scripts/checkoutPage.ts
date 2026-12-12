import {
  forgetStartedCheckout,
  getCheckoutSource,
  getCheckoutSummary,
  openCheckout,
  reopenCheckout,
  type CheckoutSummary,
} from './checkout'
import { loadPaddle, type PaddleEnvironment, type PaddleEvent, type Theme } from './paddle'

const PADDLE_MISSING_TEXT = 'The checkout could not load. Reload the page and try again.'

interface CheckoutPage {
  summary: HTMLElement
  plan: HTMLElement
  period: HTMLElement
  lines: HTMLElement
  total: HTMLElement
  error: HTMLElement
  empty: HTMLElement
  panel: HTMLElement
}

function findPage(): CheckoutPage | undefined {
  const summary = document.querySelector<HTMLElement>('[data-checkout-summary]')
  const page = {
    summary,
    plan: summary?.querySelector<HTMLElement>('[data-checkout-plan]'),
    period: summary?.querySelector<HTMLElement>('[data-checkout-period]'),
    lines: summary?.querySelector<HTMLElement>('[data-checkout-lines]'),
    total: summary?.querySelector<HTMLElement>('[data-checkout-total]'),
    error: document.querySelector<HTMLElement>('[data-checkout-error]'),
    empty: document.querySelector<HTMLElement>('[data-checkout-empty]'),
    panel: document.querySelector<HTMLElement>('[data-checkout-panel]'),
  }
  return Object.values(page).every(Boolean) ? (page as CheckoutPage) : undefined
}

function showSummary(page: CheckoutPage, summary: CheckoutSummary): void {
  page.plan.textContent = summary.plan
  page.period.textContent = summary.period
  page.lines.replaceChildren(
    ...summary.lines.flatMap((line) => {
      const label = document.createElement('dt')
      const amount = document.createElement('dd')
      label.textContent = line.label
      amount.textContent = line.amount
      return [label, amount]
    }),
  )
  page.total.textContent = summary.total
  page.summary.removeAttribute('aria-busy')
}

function getTheme(): Theme {
  return document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light'
}

/**
 * Opens the inline Paddle checkout of the transaction the address names, in the theme the site has when the page
 * opens and again whenever the theme changes, and keeps the order summary in step with the checkout.
 */
export async function initCheckoutPage(options: {
  environment: PaddleEnvironment
  token: string
  serverUrl: string
}): Promise<void> {
  const page = findPage()
  if (!page) return
  const source = getCheckoutSource(location.search)
  if (source.kind === 'none') {
    page.summary.hidden = true
    page.panel.hidden = true
    page.empty.hidden = false
    return
  }

  const theme = getTheme()
  const paddle = await loadPaddle({
    environment: options.environment,
    token: options.token,
    theme,
    onEvent: (event: PaddleEvent) => {
      if (source.kind === 'transaction' && (event.name === 'checkout.completed' || event.name === 'checkout.error')) {
        forgetStartedCheckout(() => sessionStorage, source.transactionId)
      }
      const summary = getCheckoutSummary(event)
      if (summary) showSummary(page, summary)
    },
  })
  if (!paddle) {
    page.summary.hidden = true
    page.panel.hidden = true
    page.error.textContent = PADDLE_MISSING_TEXT
    page.error.hidden = false
    return
  }
  openCheckout(paddle, source, options.serverUrl, theme)
  new MutationObserver(() => reopenCheckout(paddle, source, options.serverUrl, getTheme())).observe(
    document.documentElement,
    { attributes: true, attributeFilter: ['data-theme'] },
  )
}
