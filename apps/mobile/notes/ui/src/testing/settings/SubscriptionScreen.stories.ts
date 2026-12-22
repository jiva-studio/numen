/** The subscription over a phone kept in memory: its plans, the current one and what can be done with it. */
import type { Meta, StoryObj } from '@storybook/vue3-vite'
import { expect, userEvent, waitFor, within } from 'storybook/test'
import { createSubscription } from './phone'
import { getCanvas, SETTINGS_STORY, type SettingsKnobs } from './settingsStory'

const meta: Meta<SettingsKnobs> = { title: 'Phone/Settings/Subscription', ...SETTINGS_STORY }
export default meta
type Story = StoryObj<SettingsKnobs>

/** A subscription: its plan, the date it renews, the space used, and what can be done with it. */
export const Subscription: Story = { args: { start: ['subscription'] } }

/** No subscription: what Numen Sync gives; the plans are hidden until Play Billing is wired. */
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
    await expect(await canvas.findByText('$5 / month')).toBeVisible()
    await userEvent.click(canvas.getByRole('radio', { name: /Yearly/ }))
    await expect(await canvas.findByText('$50 / year')).toBeVisible()
    await expect(canvas.queryByText('$5 / month')).toBeNull()
  },
}

/** A plan chosen: the sheet says the price and that it renews by itself; no payment is connected yet. */
export const SubscriptionChoose: Story = {
  args: { setup: { subscription: createSubscription('none') }, start: ['subscription', 'plans'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /100 GB/ }))
    const subscribe = await within(document.body).findByRole('button', { name: 'Subscribe' })
    await waitFor(() => expect(subscribe).toBeVisible())
  },
}

/** Another plan of a subscription: the current one is marked, and a switch asks first. */
export const SubscriptionChangePlan: Story = {
  args: { start: ['subscription', 'plans'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /250 GB/ }))
    const sheet = within(document.body)
    await waitFor(() => expect(sheet.getByRole('button', { name: /Switch to 250 GB yearly/ })).toBeVisible())
  },
}

/** Cancel subscription asks first, in the alarm colour. */
export const SubscriptionCancel: Story = {
  args: { start: ['subscription'] },
  play: async ({ canvasElement }) => {
    const canvas = getCanvas(canvasElement)
    await userEvent.click(await canvas.findByRole('button', { name: /Cancel subscription/ }))
    const keep = await within(document.body).findByRole('button', { name: 'Keep subscription' })
    await waitFor(() => expect(keep).toBeVisible())
  },
}

/** Cancelled: it stays active until its date and does not renew. */
export const SubscriptionCancelled: Story = {
  args: { setup: { subscription: createSubscription('active', true) }, start: ['subscription'] },
}

/** A failed payment heads the page, with the row that updates the payment method. */
export const SubscriptionPaymentFailed: Story = {
  args: { setup: { subscription: createSubscription('grace') }, start: ['subscription'] },
}

/** Expired: the vaults in the cloud can only be read, and the plans are offered again. */
export const SubscriptionExpired: Story = {
  args: { setup: { subscription: createSubscription('readOnly') }, start: ['subscription'] },
}
