/** The subscription over a phone kept in memory: its plans, the current one and what can be done with it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { createSubscription } from '@/testing/settings/phone'
import { createAppStoreSubscription, createPlaySubscription } from '@/testing/settings/playSubscription'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from '@/testing/settings/settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Screens/Phone/Subscription/Subscription page', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

/** The Light plan by the month, which renews on the day the allowance resets. */
const LIGHT = {
  ...createSubscription('active'),
  plan: 'light-month',
  periodEndAt: '2027-01-13T12:00:00Z',
  quotaBytes: 2 * 2 ** 30,
  usedBytes: 0.6 * 2 ** 30,
}
const HALF_USED = { percent: 50, resetsAt: '2027-01-13T12:00:00Z' }

/** A subscription: its plan, the date it renews, the space used, and what can be done with it. */
export const Subscription: Story = { args: { start: ['subscription'] } }

/** A subscription bought on an iPhone, on a phone with Android: the sheet says where to cancel it. */
export const SubscriptionOfAnotherStore: Story = {
  args: { setup: { subscription: createAppStoreSubscription('active') }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    await userEvent.click(
      await getCanvas(canvasElement).findByRole('button', { name: 'Cancel subscription' }),
    )
    const sheet = await within(document.body).findByRole('dialog')
    await waitFor(() => expect(sheet).toBeVisible())
    await expect(sheet).toHaveTextContent('On your iPhone, open Settings')
  },
}

/** No subscription: what Numen Sync gives, and the plans at the prices of Google Play. */
export const SubscriptionNone: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription'] },
}

/** The page of plans, which nothing opens yet: Monthly and Yearly, and the plans with their prices. */
export const SubscriptionPlans: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription', 'plans'] },
}

/** Yearly shows the prices of a year in place of those of a month. */
export const SubscriptionYearly: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription', 'plans'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await expect(await canvas.findByText('6,00 €')).toBeVisible()
    await userEvent.click(canvas.getByRole('radio', { name: /Yearly/ }))
    await expect(await canvas.findByText('54,00 €')).toBeVisible()
    await expect(canvas.queryByText('6,00 €')).toBeNull()
  },
}

/** A plan chosen: the sheet says the price and that it renews by itself. */
export const SubscriptionChoose: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription', 'plans'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Plus/ }))
    const subscribe = await within(document.body).findByRole('button', { name: 'Subscribe' })
    await waitFor(() => expect(subscribe).toBeVisible())
  },
}

/** Another plan of a subscription: the current one is marked, and a switch asks first. */
export const SubscriptionChangePlan: Story = {
  args: { start: ['subscription', 'plans'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Max/ }))
    const sheet = within(document.body)
    await waitFor(() => expect(sheet.getByRole('button', { name: /Switch to Max/ })).toBeVisible())
  },
}

/** Cancel subscription asks first, in the alarm colour. */
export const SubscriptionCancel: Story = {
  args: { setup: { subscription: createPlaySubscription('active') }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Cancel subscription/ }))
    const keep = await within(document.body).findByRole('button', { name: 'Keep subscription' })
    await waitFor(() => expect(keep).toBeVisible())
  },
}

/** Cancelled in Google Play: it stays active until its date and does not renew. */
export const SubscriptionCancelled: Story = {
  args: { setup: { subscription: createPlaySubscription('cancelled') }, start: ['subscription'] },
}

/** A failed payment in Google Play heads the page, with the row that updates the payment method. */
export const SubscriptionPaymentFailed: Story = {
  args: { setup: { subscription: createPlaySubscription('paymentFailed') }, start: ['subscription'] },
}

/** On hold in Google Play: the payment failed and the vaults in the cloud can only be read; there is no date row. */
export const SubscriptionOnHold: Story = {
  args: { setup: { subscription: createPlaySubscription('onHold') }, start: ['subscription'] },
}

/** Expired: the vaults in the cloud can only be read, and the plans are offered again. */
export const SubscriptionExpired: Story = {
  args: { setup: { subscription: createSubscription('readOnly') }, start: ['subscription'] },
}

/** Half of the allowance of a monthly plan, which resets on the day the plan renews. */
export const UsageMonthly: Story = {
  args: { setup: { subscription: LIGHT, usage: HALF_USED }, start: ['subscription'] },
}

/** The allowance of a yearly plan resets every month, on the day of the month the plan was bought. */
export const UsageYearly: Story = {
  args: { setup: { usage: { ...HALF_USED, resetsAt: '2027-01-12T12:00:00Z' } }, start: ['subscription'] },
}

/** The allowance without a plan. */
export const UsageFree: Story = {
  args: { setup: { subscription: createSubscription('none'), usage: HALF_USED }, start: ['subscription'] },
}

const UNANSWERED = ['GetSubscription', 'ListPlans', 'GetUsage']

/** Before the first answer: placeholders in place of the plan and the allowance, and nothing that says there is no plan. */
export const SubscriptionNotKnown: Story = {
  args: { setup: { usage: HALF_USED, unansweredMethods: UNANSWERED }, start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await expect(await canvas.findByTestId('subscription-placeholder')).toBeInTheDocument()
    await expect(canvas.getByTestId('usage-placeholder')).toBeInTheDocument()
    await expect(canvas.queryByText(/Your vaults on all your devices/)).toBeNull()
  },
}
