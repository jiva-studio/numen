/**
 * The person at the card of the subscription on the page "Identity and licenses": buys a plan, changes it and reads what the card
 * says. With no subscription yet the card opens the plans in the dialog "Choose a plan"; after a subscription ended it lists them as rows.
 */
import { expect, type Locator, type Page } from 'playwright/test'
import type { Scenario } from './scenario.js'
import type { SettingsDriver } from './settings.js'
import { getCheckoutId, readPlans, sendPayment, sendSubscriptionStatus, requireStack } from './sync-stack.js'

const PAGE = 'Identity and licenses'
const SUBSCRIPTION_TITLE = 'Numen Sync'
const CHOOSE = /^Choose /
const CHOOSE_ROW = /^Choose \d+ GB/
const CHOOSE_A_PLAN = 'Choose a plan'
const PLAN_TILE = /^\d+ GB$/
/** What "Choose a plan" says in place of the plans: the server sells none, or the plans could not be loaded. */
const PLANS_PROBLEM = /^(The sync server sells no plans\.|The plans could not be loaded: .+)$/
const SUBSCRIBE = 'Subscribe'
const CHANGE_PLAN = 'Change plan'
const MONTHLY = 'monthly'
const CURRENT_PLAN = 'Current plan'
const SWITCH_QUESTION = /^Switch to .+\?$/
const CANCEL = 'Cancel'
const RENEWS = 'Renews'
const PAYMENT_ROUTE = /\/pay\//
/** The plugin reads the subscription when the card opens and every 3 seconds while a payment is awaited. */
const SUBSCRIPTION_LIMIT_MS = 20_000

/** The name of the row of the card that chooses the plan of a size in GB, such as "Choose 100 GB, $10 / month". */
export const getChoosePattern = (gigabytes: number): RegExp => new RegExp(`^Choose ${gigabytes} GB(,|$)`)

/** The plan row of the card: the size in GB, then the price and how it is billed. */
export const getPlanLinePattern = (gigabytes: number): RegExp => new RegExp(`^${gigabytes} GB(,|$)`)

/** The name of the row of "Change plan" of a plan of a size in GB: "Choose" and the size, or the size of the current plan. */
export const getPlanItemPattern = (gigabytes: number): RegExp => new RegExp(`^(Choose )?${gigabytes} GB(,| |$)`)

const getGigabytes = async (name: string): Promise<number> => {
  const plan = (await readPlans(requireStack())).find((one) => one.name === name)
  if (plan === undefined) throw new Error(`the stand-in sells no plan "${name}"`)
  return plan.gigabytes
}

export class SubscriptionDriver {
  private purchasedSubscriptionId: string | undefined

  constructor(
    private readonly scenario: Scenario,
    private readonly settings: SettingsDriver,
  ) {}

  private async showPage(): Promise<Locator> {
    return this.settings.showPage(PAGE)
  }

  /** Opens the page anew: the card reads the subscription when it opens, and not again while it is ready. */
  async openPage(): Promise<void> {
    await this.settings.openPage(PAGE)
  }

  private getCard(panel: Locator): Locator {
    return panel.getByRole('region', { name: SUBSCRIPTION_TITLE, exact: true })
  }

  /** Expects the card to show the plan of a size in GB: the size in front in the plan row. */
  async expectPlan(gigabytes: number): Promise<void> {
    const card = this.getCard(await this.showPage())
    await expect(card.getByText(getPlanLinePattern(gigabytes)).first()).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
  }

  /** Expects the card of the subscription to show the badge or the text; the plugin asks the server every 3 seconds while a payment is awaited. */
  async expectSubscription(text: string): Promise<void> {
    const card = this.getCard(await this.showPage())
    await expect(card.getByText(text, { exact: true }).first()).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
  }

  /** Whether the card of the subscription shows the badge or the text now; it shows the page first. */
  async isShown(text: string): Promise<boolean> {
    const card = this.getCard(await this.showPage())
    return card.getByText(text, { exact: true }).first().isVisible()
  }

  async expectOffer(isOffered: boolean): Promise<void> {
    const card = this.getCard(await this.showPage())
    const buy = card.getByRole('button', { name: CHOOSE })
    if (isOffered) await expect(buy.first()).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
    else {
      await expect(card.getByText(SUBSCRIPTION_TITLE).first()).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
      await expect(buy).toHaveCount(0)
    }
  }

  private async openPlans(card: Locator): Promise<Locator | undefined> {
    const start = card.getByRole('button', { name: CHOOSE_A_PLAN, exact: true })
    await expect(start.or(card.getByRole('button', { name: CHOOSE_ROW })).first()).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
    if (!(await start.isVisible())) return undefined
    await start.click()
    const dialog = this.scenario.page.getByRole('dialog', { name: CHOOSE_A_PLAN, exact: true })
    await expect(dialog).toBeVisible()
    return dialog
  }

  /**
   * Opens "Choose a plan" from the card, waits until the dialog shows the plans or says why it has none, and closes
   * it, so the card shows what it learned from the server.
   */
  async openPlanChoice(): Promise<void> {
    const card = this.getCard(await this.showPage())
    const start = card.getByRole('button', { name: CHOOSE_A_PLAN, exact: true })
    await expect(start).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
    await start.click()
    const dialog = this.scenario.page.getByRole('dialog', { name: CHOOSE_A_PLAN, exact: true })
    await expect(dialog).toBeVisible()
    const answer = dialog.getByRole('radio', { name: PLAN_TILE }).first().or(dialog.getByText(PLANS_PROBLEM).first())
    await expect(answer).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
    await this.scenario.page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
  }

  private async openPayment(): Promise<Page> {
    const card = this.getCard(await this.showPage())
    const dialog = await this.openPlans(card)
    if (dialog === undefined) return this.openCheckout(card.getByRole('button', { name: CHOOSE_ROW }).first())
    await dialog.getByRole('radio', { name: PLAN_TILE }).first().click()
    return this.openCheckout(dialog.getByRole('button', { name: SUBSCRIBE, exact: true }))
  }

  private async openCheckout(button: Locator): Promise<Page> {
    await expect(button).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
    const [payment] = await Promise.all([
      this.scenario.page.waitForEvent('popup', { timeout: SUBSCRIPTION_LIMIT_MS }),
      button.click({ timeout: SUBSCRIPTION_LIMIT_MS }),
    ])
    return payment
  }

  private async completePayment(payment: Page, periodEnd?: number): Promise<void> {
    await payment.waitForURL(PAYMENT_ROUTE, { timeout: SUBSCRIPTION_LIMIT_MS })
    this.purchasedSubscriptionId = await sendPayment(requireStack(), getCheckoutId(payment.url()), periodEnd)
    await payment.close()
  }

  /** The provider ID of the subscription purchased in this scenario. */
  getPurchasedSubscriptionId(): string {
    if (this.purchasedSubscriptionId === undefined) throw new Error('the person has not bought a subscription')
    return this.purchasedSubscriptionId
  }

  /** Cancels the purchased subscription at the payment stand-in, as the person does on the page of the provider. */
  async cancel(): Promise<void> {
    await sendSubscriptionStatus(requireStack(), this.getPurchasedSubscriptionId(), 'canceled')
  }

  /** Resumes the canceled subscription at the payment stand-in, as the person does on the page of the provider. */
  async resume(): Promise<void> {
    await sendSubscriptionStatus(requireStack(), this.getPurchasedSubscriptionId(), 'active')
  }

  /** Pays at the stand-in and waits until the card shows the subscription as active. */
  async startPurchase(): Promise<void> {
    await this.completePayment(await this.openPayment())
    await this.expectActive()
  }

  async startPastPurchase(daysAgo: number): Promise<void> {
    if (!Number.isSafeInteger(daysAgo) || daysAgo < 1) throw new Error('the paid period must end a whole number of days ago')
    const periodEnd = Math.floor(Date.now() / 1000) - daysAgo * 24 * 3600
    await this.completePayment(await this.openPayment(), periodEnd)
    const card = this.getCard(await this.showPage())
    await card.getByRole('button', { name: CANCEL, exact: true }).click({ timeout: SUBSCRIPTION_LIMIT_MS })
    await this.openPage()
    await this.expectSubscription('Deleted')
  }

  /** Expects the card to show an active subscription: the row with the day it renews. */
  async expectActive(): Promise<void> {
    await this.expectSubscription(RENEWS)
  }

  /** Expects the card, without opening the page anew, to show no subscription: no row of the day it renews. */
  async expectNoSubscription(): Promise<void> {
    const card = this.getCard(await this.showPage())
    await expect(card.getByText(SUBSCRIPTION_TITLE).first()).toBeVisible()
    await expect(card.getByText(RENEWS, { exact: true })).toHaveCount(0, { timeout: SUBSCRIPTION_LIMIT_MS })
  }

  /** Buys the monthly plan of a name at the stand-in and waits until the card shows the subscription as active. */
  async choosePlan(name: string): Promise<void> {
    const gigabytes = await getGigabytes(name)
    const card = this.getCard(await this.showPage())
    const dialog = await this.openPlans(card)
    if (dialog === undefined) {
      await this.completePayment(await this.openCheckout(card.getByRole('button', { name: getChoosePattern(gigabytes) })))
    } else {
      await dialog.getByRole('radio', { name: `${gigabytes} GB`, exact: true }).click()
      await this.completePayment(await this.openCheckout(dialog.getByRole('button', { name: SUBSCRIBE, exact: true })))
    }
    await this.expectActive()
  }

  /** Expects the card to offer to choose a monthly plan of a size in GB: a tile in "Choose a plan", or a row after a subscription ended. */
  async expectBuyOffer(gigabytes: number): Promise<void> {
    const card = this.getCard(await this.showPage())
    const dialog = await this.openPlans(card)
    if (dialog === undefined) {
      await expect(card.getByRole('button', { name: getChoosePattern(gigabytes) })).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
      return
    }
    await expect(dialog.getByRole('radio', { name: `${gigabytes} GB`, exact: true })).toBeVisible()
    await this.scenario.page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
  }

  /** Expects the card to offer to buy no plan, after it showed the subscription. */
  async expectNoBuyOffer(): Promise<void> {
    const card = this.getCard(await this.showPage())
    await expect(card.getByText(SUBSCRIPTION_TITLE).first()).toBeVisible({ timeout: SUBSCRIPTION_LIMIT_MS })
    await expect(card.getByRole('button', { name: CHOOSE })).toHaveCount(0)
  }

  private getChangeAction(card: Locator): Locator {
    return card.getByRole('button', { name: CHANGE_PLAN, exact: true })
  }

  private async openChangeItem(card: Locator, name: string): Promise<Locator> {
    const gigabytes = await getGigabytes(name)
    await this.getChangeAction(card).click({ timeout: SUBSCRIPTION_LIMIT_MS })
    const plans = this.scenario.page.getByRole('dialog', { name: CHANGE_PLAN, exact: true })
    return plans.getByRole('button', { name: getPlanItemPattern(gigabytes) })
  }

  /** Expects "Change plan" of the card to offer, or not to offer, the monthly plan of a name: the current plan is listed and cannot be chosen. */
  async expectChangeOffer(name: string, isOffered: boolean): Promise<void> {
    const card = this.getCard(await this.showPage())
    const item = await this.openChangeItem(card, name)
    if (isOffered) await expect(item).toBeEnabled()
    else await expect(item).toBeDisabled()
    await this.scenario.page.keyboard.press('Escape')
  }

  async expectNoChangeAction(): Promise<void> {
    const card = this.getCard(await this.showPage())
    await expect(this.getChangeAction(card)).toHaveCount(0)
  }

  /** Expects "Change plan" of the card to mark the plan of a name as the current plan. */
  async expectCurrentPlan(name: string): Promise<void> {
    const card = this.getCard(await this.showPage())
    const item = await this.openChangeItem(card, name)
    await expect(item).toBeDisabled()
    await expect(item).toContainText(CURRENT_PLAN)
    await this.scenario.page.keyboard.press('Escape')
  }

  /** Chooses the monthly plan of a name in "Change plan" of the card, which asks to confirm the switch. */
  async chooseChange(name: string): Promise<void> {
    const card = this.getCard(await this.showPage())
    await (await this.openChangeItem(card, name)).click()
    await expect(this.getSwitchQuestion(await getGigabytes(name))).toBeVisible()
  }

  private getSwitchQuestion(gigabytes: number): Locator {
    return this.scenario.page.getByRole('alertdialog', { name: `Switch to ${gigabytes} GB ${MONTHLY}?`, exact: true })
  }

  /** Confirms the switch to the monthly plan of a name and waits until the card shows that plan. */
  async confirmChange(name: string): Promise<void> {
    const gigabytes = await getGigabytes(name)
    const question = this.getSwitchQuestion(gigabytes)
    await question.getByRole('button', { name: `Switch to ${gigabytes} GB ${MONTHLY}`, exact: true }).click()
    await expect(question).toHaveCount(0)
    await this.expectPlan(gigabytes)
  }

  /** Cancels the switch the card asks about. */
  async cancelChange(): Promise<void> {
    const question = this.scenario.page.getByRole('alertdialog', { name: SWITCH_QUESTION })
    await question.getByRole('button', { name: CANCEL, exact: true }).click()
    await expect(question).toHaveCount(0)
  }

  /** Changes the plan from the header of the card, confirms the switch and waits until the card shows the plan of the name. */
  async changePlan(name: string): Promise<void> {
    await this.chooseChange(name)
    await this.confirmChange(name)
  }

  /** Opens the page of the payment and stops its load before the stand-in is asked, so nothing is paid. */
  async openPaymentWithoutPaying(): Promise<void> {
    const context = this.scenario.page.context()
    await context.route(PAYMENT_ROUTE, (route) => route.abort())
    try {
      const payment = await this.openPayment()
      await payment.close()
    } finally {
      await context.unroute(PAYMENT_ROUTE)
    }
  }
}
